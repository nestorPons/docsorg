package cli

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"docsorg/internal/config"
	"docsorg/internal/embedding"
	"docsorg/internal/kbase"
	"docsorg/internal/manifest"
	"docsorg/internal/repository"
	"docsorg/internal/storage"
)

func runInit(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var (
		dir         = fs.String("dir", ".", "project directory to initialize")
		name        = fs.String("name", "", "project name (default: directory name)")
		description = fs.String("description", "", "project description")
		force       = fs.Bool("force", false, "reinitialize even if already initialized")
		noReadme    = fs.Bool("no-readme", false, "do not add the DocsOrg notice to README.md")
		noOpenCode  = fs.Bool("no-opencode", false, "do not register the docsorg MCP server in opencode.json")
	)
	if err := fs.Parse(args); err != nil {
		return 2
	}

	root, err := resolveRoot(*dir)
	if err != nil {
		fmt.Fprintf(stderr, "docsorg init: %v\n", err)
		return 1
	}

	orgDir := filepath.Join(root, config.DirName)
	cfgPath := filepath.Join(orgDir, config.DefaultFileName)

	if _, err := os.Stat(cfgPath); err == nil && !*force {
		fmt.Fprintf(stderr, "docsorg init: %s already exists; use --force to reinitialize\n", cfgPath)
		return 1
	}

	if err := createStructure(orgDir); err != nil {
		fmt.Fprintf(stderr, "docsorg init: %v\n", err)
		return 1
	}

	if *name == "" {
		*name = filepath.Base(root)
	}

	cfg := config.Default()
	cfg.Project.Name = *name
	cfg.Project.Description = *description
	cfg.Exclude = append(config.DefaultExcludes(), repository.SensitivePatterns()...)

	if err := config.Save(cfgPath, cfg); err != nil {
		fmt.Fprintf(stderr, "docsorg init: %v\n", err)
		return 1
	}

	manPath := filepath.Join(orgDir, manifest.FileName)
	if err := manifest.Save(manPath, manifest.New(*name)); err != nil {
		fmt.Fprintf(stderr, "docsorg init: %v\n", err)
		return 1
	}

	dbPath := filepath.Join(orgDir, cfg.Storage.Database)
	if err := storage.Initialize(dbPath); err != nil {
		fmt.Fprintf(stderr, "docsorg init: %v\n", err)
		return 1
	}

	seeded, err := seedKnowledge(dbPath, cfg)
	if err != nil {
		fmt.Fprintf(stderr, "docsorg init: %v\n", err)
		return 1
	}

	if err := ensureGitignore(root); err != nil {
		fmt.Fprintf(stderr, "docsorg init: %v\n", err)
		return 1
	}

	if !*noReadme {
		changed, err := ensureReadmeNotice(root)
		if err != nil {
			fmt.Fprintf(stderr, "docsorg init: %v\n", err)
			return 1
		}
		if changed {
			fmt.Fprintf(stdout, "  readme:   %s (DocsOrg notice added)\n", filepath.Join(root, "README.md"))
		}
	}

	if !*noOpenCode {
		res, err := ensureOpenCodeMCP(root)
		if err != nil {
			fmt.Fprintf(stderr, "docsorg init: opencode: %v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "  opencode: %s\n", openCodeNote(res))
		if !docsorgInPath() {
			fmt.Fprintln(stderr, "docsorg init: warning: docsorg is not in PATH; the MCP server will not start until it is")
		}
	}

	fmt.Fprintf(stdout, "Initialized DocsOrg in %s\n", root)
	fmt.Fprintf(stdout, "  config:   %s\n", cfgPath)
	fmt.Fprintf(stdout, "  manifest: %s\n", manPath)
	fmt.Fprintf(stdout, "  database: %s\n", dbPath)
	fmt.Fprintf(stdout, "  docs:     %d seeded (DB-first; no Markdown files created)\n", seeded)
	return 0
}

func resolveRoot(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", fmt.Errorf("%s: %w", dir, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%s is not a directory", dir)
	}
	root, _ := repository.FindGitRoot(abs)
	return root, nil
}

func createStructure(orgDir string) error {
	for _, d := range []string{orgDir, filepath.Join(orgDir, "generated")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	return nil
}

// seedKnowledge inserts the canonical documents into the database if they
// do not exist yet. Existing content is never overwritten.
func seedKnowledge(dbPath string, cfg config.Config) (int, error) {
	db, err := storage.Open(dbPath)
	if err != nil {
		return 0, err
	}
	defer db.Close()

	prov, err := embedding.New(cfg.Embedding)
	if err != nil {
		return 0, err
	}
	svc := &kbase.Service{
		Store:            storage.NewStore(db),
		Provider:         prov,
		MaxFragmentChars: cfg.Limits.MaxFragmentChars,
	}

	seeded := 0
	for id, content := range knowledgeSeeds {
		if _, ok, err := svc.Get(id); err != nil {
			return seeded, err
		} else if ok {
			continue
		}
		if _, err := svc.Write(storage.StoredDocument{ID: id, Content: content}); err != nil {
			return seeded, err
		}
		seeded++
	}
	return seeded, nil
}

// knowledgeSeeds is the minimal, dense document set created by init. All
// content lives in the database; no Markdown files are written.
var knowledgeSeeds = map[string]string{
	"project":      "# Proyecto\n\n- **Propósito:**\n- **Alcance:**\n- **Usuarios y casos de uso:**\n- **Estado:** `planned`\n",
	"architecture": "# Arquitectura\n\n- **Componentes:**\n- **Dependencias entre capas:**\n- **Decisiones relevantes:**\n",
	"modules":      "# Módulos\n\n- **Módulo:** responsabilidad y dependencias.\n",
	"data-model":   "# Modelo de datos\n\n- **Entidades y relaciones:**\n",
	"workflows":    "# Flujos de trabajo\n\n- **Flujo:** pasos y casos límite.\n",
	"guide":        "# Guía de uso\n\nLa documentación vive en esta base de datos. No leas ficheros\nMarkdown para documentarte: consulta la base.\n\n## Flujo recomendado\n\n1. `list_documents` — ver qué hay (id, título, secciones, tamaño).\n2. `search_knowledge` — buscar por términos o significado.\n3. `get_section` — leer solo la sección relevante.\n4. Cita siempre la fuente (`documento > sección`).\n\n## Autoría\n\n- `write_document` para crear o actualizar documentación.\n- Documentos densos y con encabezados claros; evita duplicar.\n- Un tema por documento, no un fichero por tarea.\n",
}

func ensureGitignore(root string) error {
	entry := config.DirName + "/generated/"
	p := filepath.Join(root, ".gitignore")
	data, err := os.ReadFile(p)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if bytes.Contains(data, []byte(entry)) {
		return nil
	}
	var out bytes.Buffer
	if len(data) > 0 {
		out.Write(data)
		if data[len(data)-1] != '\n' {
			out.WriteByte('\n')
		}
	}
	out.WriteString(entry)
	out.WriteByte('\n')
	return os.WriteFile(p, out.Bytes(), 0o644)
}

// Markers delimit the DocsOrg notice inside the project README so it can be
// updated or removed without duplicating it.
const (
	readmeStartMarker = "<!-- docsorg:start -->"
	readmeEndMarker   = "<!-- docsorg:end -->"
)

// ensureReadmeNotice adds (or updates) a DocsOrg section in the project's
// README.md so developers know the documentation lives in the database.
// It is idempotent and never removes the rest of the README.
func ensureReadmeNotice(root string) (bool, error) {
	p := filepath.Join(root, "README.md")
	data, err := os.ReadFile(p)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	content := string(data)
	block := readmeNotice()

	if start := strings.Index(content, readmeStartMarker); start >= 0 {
		if end := strings.Index(content, readmeEndMarker); end > start {
			end += len(readmeEndMarker)
			updated := content[:start] + block + content[end:]
			if updated == content {
				return false, nil
			}
			return true, os.WriteFile(p, []byte(updated), 0o644)
		}
	}

	if content == "" {
		content = "# Proyecto\n\n"
	} else {
		if !strings.HasSuffix(content, "\n") {
			content += "\n"
		}
		content += "\n"
	}
	content += block + "\n"
	return true, os.WriteFile(p, []byte(content), 0o644)
}

func readmeNotice() string {
	return readmeStartMarker + "\n" +
		"## Documentación del proyecto (DocsOrg)\n\n" +
		"Este proyecto usa **DocsOrg** para gestionar su documentación técnica.\n\n" +
		"- La documentación **no** está en ficheros `.md`: vive en `.docsorg/knowledge.db`.\n" +
		"- Consúltala con `docsorg doc list`, `docsorg search \"<tema>\"` o el servidor MCP (`docsorg mcp`).\n" +
		"- Edítala con `docsorg doc set <id> --from <fichero|->` o con las herramientas MCP.\n" +
		"- Registra el trabajo como **logs** en la base (tipo `logs`): `docsorg log add --from -` o MCP `write_log`. **No** crees ficheros `.md` de log.\n" +
		"- Los PDF de documentación de usuario, si existen, están en `docs/usuario/`.\n\n" +
		"No edites `.docsorg/knowledge.db` a mano; usa la CLI o MCP.\n" +
		readmeEndMarker
}
