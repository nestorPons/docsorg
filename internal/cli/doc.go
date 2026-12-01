package cli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"docsorg/internal/config"
	"docsorg/internal/document"
	"docsorg/internal/embedding"
	"docsorg/internal/kbase"
	"docsorg/internal/repository"
	"docsorg/internal/storage"
)

// openKB opens the project database and returns a knowledge base service.
func openKB(root string, cfg config.Config) (*kbase.Service, *storage.DB, error) {
	db, err := openStore(root, cfg)
	if err != nil {
		return nil, nil, err
	}
	prov, err := embedding.New(cfg.Embedding)
	if err != nil {
		db.Close()
		return nil, nil, err
	}
	svc := &kbase.Service{
		Store:            storage.NewStore(db),
		Provider:         prov,
		MaxFragmentChars: cfg.Limits.MaxFragmentChars,
	}
	return svc, db, nil
}

func runDoc(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "docsorg doc: missing subcommand (list, show, set, rm)")
		return 2
	}
	switch args[0] {
	case "list":
		return runDocList(args[1:], stdout, stderr)
	case "show":
		return runDocShow(args[1:], stdout, stderr)
	case "set":
		return runDocSet(args[1:], stdout, stderr)
	case "rm":
		return runDocRm(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "docsorg doc: unknown subcommand %q\n", args[0])
		return 2
	}
}

func runDocList(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("doc list", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", ".", "project directory")
	if err := fs.Parse(reorderArgs(args, map[string]bool{"dir": true})); err != nil {
		return 2
	}
	root, cfg, err := locateProject(*dir)
	if err != nil {
		fmt.Fprintf(stderr, "docsorg doc list: %v\n", err)
		return 1
	}
	svc, db, err := openKB(root, cfg)
	if err != nil {
		fmt.Fprintf(stderr, "docsorg doc list: %v\n", err)
		return 1
	}
	defer db.Close()

	docs, err := svc.List()
	if err != nil {
		fmt.Fprintf(stderr, "docsorg doc list: %v\n", err)
		return 1
	}
	if len(docs) == 0 {
		fmt.Fprintln(stdout, "No documents.")
		return 0
	}
	for _, d := range docs {
		title := d.Title
		if title == "" {
			title = "(no title)"
		}
		fmt.Fprintf(stdout, "%-24s %5d chars  %2d sections  %s\n", d.ID, d.Size, len(d.Sections), title)
	}
	return 0
}

func runDocShow(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("doc show", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", ".", "project directory")
	section := fs.String("section", "", "only print this section")
	if err := fs.Parse(reorderArgs(args, map[string]bool{"dir": true, "section": true})); err != nil {
		return 2
	}
	id := strings.TrimSpace(fs.Arg(0))
	if id == "" {
		fmt.Fprintln(stderr, "docsorg doc show: missing document id")
		return 2
	}
	root, cfg, err := locateProject(*dir)
	if err != nil {
		fmt.Fprintf(stderr, "docsorg doc show: %v\n", err)
		return 1
	}
	svc, db, err := openKB(root, cfg)
	if err != nil {
		fmt.Fprintf(stderr, "docsorg doc show: %v\n", err)
		return 1
	}
	defer db.Close()

	if *section != "" {
		chunks, err := svc.Section(id, *section)
		if err != nil {
			fmt.Fprintf(stderr, "docsorg doc show: %v\n", err)
			return 1
		}
		if len(chunks) == 0 {
			fmt.Fprintf(stderr, "docsorg doc show: section %q not found in %q\n", *section, id)
			return 1
		}
		for i, c := range chunks {
			if i > 0 {
				fmt.Fprintln(stdout)
			}
			fmt.Fprintln(stdout, c.Text)
		}
		return 0
	}

	doc, ok, err := svc.Get(id)
	if err != nil {
		fmt.Fprintf(stderr, "docsorg doc show: %v\n", err)
		return 1
	}
	if !ok {
		fmt.Fprintf(stderr, "docsorg doc show: document %q not found\n", id)
		return 1
	}
	fmt.Fprint(stdout, doc.Content)
	if !strings.HasSuffix(doc.Content, "\n") {
		fmt.Fprintln(stdout)
	}
	return 0
}

func runDocSet(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("doc set", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", ".", "project directory")
	title := fs.String("title", "", "document title")
	kind := fs.String("kind", "", "document kind")
	state := fs.String("state", "", "document state")
	from := fs.String("from", "", "read content from this file (use - for stdin)")
	if err := fs.Parse(reorderArgs(args, map[string]bool{"dir": true, "title": true, "kind": true, "state": true, "from": true})); err != nil {
		return 2
	}
	id := strings.TrimSpace(fs.Arg(0))
	if id == "" {
		fmt.Fprintln(stderr, "docsorg doc set: missing document id")
		return 2
	}

	content, err := readContent(*from)
	if err != nil {
		fmt.Fprintf(stderr, "docsorg doc set: %v\n", err)
		return 1
	}

	root, cfg, err := locateProject(*dir)
	if err != nil {
		fmt.Fprintf(stderr, "docsorg doc set: %v\n", err)
		return 1
	}
	svc, db, err := openKB(root, cfg)
	if err != nil {
		fmt.Fprintf(stderr, "docsorg doc set: %v\n", err)
		return 1
	}
	defer db.Close()

	res, err := svc.Write(storage.StoredDocument{
		ID:      id,
		Title:   *title,
		Kind:    *kind,
		State:   *state,
		Content: content,
	})
	if err != nil {
		fmt.Fprintf(stderr, "docsorg doc set: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "Saved %q: %d chunks", id, res.Chunks)
	if res.Embedded > 0 {
		fmt.Fprintf(stdout, ", %d embedded", res.Embedded)
	}
	fmt.Fprintln(stdout)
	return 0
}

func runDocRm(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("doc rm", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", ".", "project directory")
	if err := fs.Parse(reorderArgs(args, map[string]bool{"dir": true})); err != nil {
		return 2
	}
	id := strings.TrimSpace(fs.Arg(0))
	if id == "" {
		fmt.Fprintln(stderr, "docsorg doc rm: missing document id")
		return 2
	}
	root, cfg, err := locateProject(*dir)
	if err != nil {
		fmt.Fprintf(stderr, "docsorg doc rm: %v\n", err)
		return 1
	}
	svc, db, err := openKB(root, cfg)
	if err != nil {
		fmt.Fprintf(stderr, "docsorg doc rm: %v\n", err)
		return 1
	}
	defer db.Close()

	if _, ok, err := svc.Get(id); err != nil {
		fmt.Fprintf(stderr, "docsorg doc rm: %v\n", err)
		return 1
	} else if !ok {
		fmt.Fprintf(stderr, "docsorg doc rm: document %q not found\n", id)
		return 1
	}
	if err := svc.Delete(id); err != nil {
		fmt.Fprintf(stderr, "docsorg doc rm: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "Deleted %q\n", id)
	return 0
}

func readContent(from string) (string, error) {
	switch from {
	case "":
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			return "", err
		}
		if strings.TrimSpace(string(data)) == "" {
			return "", fmt.Errorf("empty content (use --from <file> or pipe content via stdin)")
		}
		return string(data), nil
	case "-":
		data, err := io.ReadAll(os.Stdin)
		return string(data), err
	default:
		data, err := os.ReadFile(from)
		return string(data), err
	}
}

func runImport(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("import", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", ".", "project directory")
	consume := fs.Bool("consume", false, "delete each source file after it is imported successfully")
	dryRun := fs.Bool("dry-run", false, "show what would be imported without writing or deleting")
	if err := fs.Parse(reorderArgs(args, map[string]bool{"dir": true})); err != nil {
		return 2
	}
	if fs.NArg() == 0 {
		fmt.Fprintln(stderr, "docsorg import: missing path (file or directory)")
		return 2
	}

	root, cfg, err := locateProject(*dir)
	if err != nil {
		fmt.Fprintf(stderr, "docsorg import: %v\n", err)
		return 1
	}
	svc, db, err := openKB(root, cfg)
	if err != nil {
		fmt.Fprintf(stderr, "docsorg import: %v\n", err)
		return 1
	}
	defer db.Close()

	matcher := repository.NewMatcher(cfg.Exclude)
	targets, err := markdownFiles(root, fs.Args(), matcher)
	if err != nil {
		fmt.Fprintf(stderr, "docsorg import: %v\n", err)
		return 1
	}
	if len(targets) == 0 {
		fmt.Fprintln(stdout, "No Markdown files found.")
		return 0
	}

	imported, deleted, failed := 0, 0, 0
	for _, file := range targets {
		target, err := importTargetFor(root, file)
		if err != nil {
			fmt.Fprintf(stderr, "docsorg import: %v\n", err)
			failed++
			continue
		}
		rel, _ := filepath.Rel(root, file)
		rel = filepath.ToSlash(rel)
		if *dryRun {
			fmt.Fprintf(stdout, "would import %s -> %s (%s)\n", rel, target.ID, target.Kind)
			continue
		}

		doc, err := document.Read(file)
		if err != nil {
			fmt.Fprintf(stderr, "docsorg import: %s: %v\n", file, err)
			failed++
			continue
		}
		if _, err := svc.Write(storage.StoredDocument{
			ID:      target.ID,
			Kind:    target.Kind,
			Content: doc.Content,
		}); err != nil {
			fmt.Fprintf(stderr, "docsorg import: %s: %v\n", file, err)
			failed++
			continue
		}
		imported++
		fmt.Fprintf(stdout, "imported %s -> %s (%s)\n", rel, target.ID, target.Kind)

		if *consume {
			if err := os.Remove(file); err != nil {
				fmt.Fprintf(stderr, "docsorg import: delete %s: %v\n", file, err)
				failed++
				continue
			}
			deleted++
			removeEmptyParents(root, filepath.Dir(file))
		}
	}

	if *dryRun {
		fmt.Fprintf(stdout, "Would import %d document(s); nothing written or deleted.\n", len(targets))
		return 0
	}
	fmt.Fprintf(stdout, "Imported %d document(s) into the database", imported)
	if *consume {
		fmt.Fprintf(stdout, "; deleted %d source file(s)", deleted)
	}
	fmt.Fprintln(stdout)
	if failed > 0 {
		return 1
	}
	return 0
}

// importTarget maps a Markdown file to its database id and kind. Files
// living under a "log" or "logs" directory become logs/<relative path>,
// so they appear in `docsorg log list` and the MCP `logs` filters.
type importTarget struct {
	ID   string
	Kind string
}

func importTargetFor(root, file string) (importTarget, error) {
	rel, err := filepath.Rel(root, file)
	if err != nil {
		return importTarget{}, err
	}
	rel = filepath.ToSlash(rel)
	if rel == ".." || strings.HasPrefix(rel, "../") {
		return importTarget{}, fmt.Errorf("%s is outside the project root", file)
	}
	noExt := strings.TrimSuffix(rel, path.Ext(rel))

	id := noExt
	kind := document.KindMarkdown
	parts := strings.Split(noExt, "/")
	for i, part := range parts {
		if !strings.EqualFold(part, "log") && !strings.EqualFold(part, "logs") {
			continue
		}
		tail := strings.Join(parts[i+1:], "/")
		if tail == "" {
			break
		}
		id = kbase.KindLogs + "/" + tail
		kind = kbase.KindLogs
		break
	}
	id = strings.TrimPrefix(id, config.DirName+"/knowledge/")
	return importTarget{ID: id, Kind: kind}, nil
}

// markdownFiles expands the given paths into Markdown files inside root,
// honouring the project exclusions. Root-level README/AGENTS-style files
// are never imported implicitly because they are project-facing
// instructions, not knowledge-base content.
func markdownFiles(root string, paths []string, matcher *repository.Matcher) ([]string, error) {
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var out []string
	add := func(p string) error {
		abs, err := filepath.Abs(p)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(rootAbs, abs)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel == ".." || strings.HasPrefix(rel, "../") {
			return fmt.Errorf("%s is outside the project root", p)
		}
		if matcher.Excluded(rel) || seen[abs] {
			return nil
		}
		seen[abs] = true
		out = append(out, abs)
		return nil
	}

	for _, arg := range paths {
		p := arg
		if !filepath.IsAbs(p) {
			p = filepath.Join(rootAbs, p)
		}
		info, err := os.Stat(p)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			if isMarkdown(p) {
				if err := add(p); err != nil {
					return nil, err
				}
			}
			continue
		}
		err = filepath.WalkDir(p, func(current string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(rootAbs, current)
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			if d.IsDir() {
				if d.Name() == config.DirName || d.Name() == ".git" || matcher.Excluded(rel) {
					return filepath.SkipDir
				}
				return nil
			}
			if !isMarkdown(current) || matcher.Excluded(rel) || isProtectedDoc(rel) {
				return nil
			}
			return add(current)
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// isProtectedDoc reports whether an implicitly discovered file must stay
// in the repository: agent instructions and the root README.
func isProtectedDoc(rel string) bool {
	base := path.Base(rel)
	switch base {
	case "AGENTS.md", "CLAUDE.md", "GEMINI.md":
		return true
	case "README.md", "README.markdown":
		return !strings.Contains(rel, "/")
	}
	return false
}

// removeEmptyParents deletes directories emptied by --consume, stopping
// at the project root or at the first non-empty directory.
func removeEmptyParents(root, dir string) {
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return
	}
	for {
		dir = filepath.Clean(dir)
		if dir == rootAbs || !strings.HasPrefix(dir, rootAbs+string(filepath.Separator)) {
			return
		}
		entries, err := os.ReadDir(dir)
		if err != nil || len(entries) > 0 {
			return
		}
		if err := os.Remove(dir); err != nil {
			return
		}
		dir = filepath.Dir(dir)
	}
}

func isMarkdown(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".md", ".markdown":
		return true
	}
	return false
}
