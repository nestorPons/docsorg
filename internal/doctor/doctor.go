// Package doctor runs read-only diagnostic checks on a project.
package doctor

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"docsorg/internal/config"
	"docsorg/internal/embedding"
	"docsorg/internal/storage"
)

// Status is the result of a single check.
type Status string

const (
	OK   Status = "ok"
	Warn Status = "warn"
	Fail Status = "fail"
)

// Check is a named diagnostic result.
type Check struct {
	Name   string
	Status Status
	Detail string
}

// Run executes all diagnostic checks for the project at root.
func Run(root string) []Check {
	orgDir := filepath.Join(root, config.DirName)
	cfgPath := filepath.Join(orgDir, config.DefaultFileName)

	cfg, err := config.Load(cfgPath)
	if err != nil {
		return []Check{
			{Name: "config", Status: Fail, Detail: err.Error() + " — run `docsorg init`"},
			checkStructure(orgDir),
		}
	}

	checks := []Check{
		{Name: "config", Status: OK, Detail: fmt.Sprintf("version %d", cfg.Version)},
		checkStructure(orgDir),
		localityCheck(orgDir, cfg),
	}

	prov, err := embedding.New(cfg.Embedding)
	if err != nil {
		checks = append(checks, Check{Name: "embedding", Status: Fail, Detail: err.Error()})
		prov = nil
	} else {
		checks = append(checks, embeddingCheck(prov))
	}

	db, err := storage.Open(filepath.Join(orgDir, cfg.Storage.Database))
	if err != nil {
		checks = append(checks, Check{Name: "database", Status: Fail, Detail: err.Error()})
		checks = append(checks, Check{Name: "consistency", Status: Fail, Detail: "database unavailable"})
		return checks
	}
	defer db.Close()
	store := storage.NewStore(db)

	checks = append(checks, databaseCheck(store))
	checks = append(checks, consistencyCheck(store, prov))
	return checks
}

func checkStructure(orgDir string) Check {
	if info, err := os.Stat(orgDir); err != nil || !info.IsDir() {
		return Check{Name: "structure", Status: Warn, Detail: "missing .docsorg/ — run `docsorg init`"}
	}
	if info, err := os.Stat(filepath.Join(orgDir, "generated")); err != nil || !info.IsDir() {
		return Check{Name: "structure", Status: Warn, Detail: "missing generated/ — run `docsorg index`"}
	}
	return Check{Name: "structure", Status: OK, Detail: "directory structure present"}
}

func localityCheck(orgDir string, cfg config.Config) Check {
	dbPath := filepath.Clean(filepath.Join(orgDir, cfg.Storage.Database))
	rel, err := filepath.Rel(orgDir, dbPath)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return Check{Name: "locality", Status: Fail, Detail: "database resolves outside .docsorg/"}
	}
	return Check{Name: "locality", Status: OK, Detail: "data inside .docsorg/ (" + filepath.ToSlash(rel) + ")"}
}

func databaseCheck(store *storage.Store) Check {
	v, err := store.SchemaVersion()
	if err != nil {
		return Check{Name: "database", Status: Fail, Detail: err.Error()}
	}
	latest := storage.LatestSchemaVersion()
	if v < latest {
		return Check{Name: "database", Status: Fail, Detail: fmt.Sprintf("schema %d is behind latest %d — run `docsorg rebuild`", v, latest)}
	}
	return Check{Name: "database", Status: OK, Detail: fmt.Sprintf("schema %d (latest)", v)}
}

func embeddingCheck(prov embedding.Provider) Check {
	if prov == nil {
		return Check{Name: "embedding", Status: OK, Detail: "disabled (textual search only)"}
	}
	return Check{Name: "embedding", Status: OK, Detail: fmt.Sprintf("%s (%s), %d dims", prov.Name(), prov.Model(), prov.Dimension())}
}

func consistencyCheck(store *storage.Store, prov embedding.Provider) Check {
	orphanChunks, err := store.OrphanChunks()
	if err != nil {
		return Check{Name: "consistency", Status: Fail, Detail: err.Error()}
	}
	orphanEmb, err := store.OrphanEmbeddings()
	if err != nil {
		return Check{Name: "consistency", Status: Fail, Detail: err.Error()}
	}
	if orphanChunks > 0 || orphanEmb > 0 {
		return Check{Name: "consistency", Status: Warn,
			Detail: fmt.Sprintf("%d orphan chunks, %d orphan embeddings — run `docsorg rebuild`", orphanChunks, orphanEmb)}
	}

	sig := ""
	if prov != nil {
		sig = fmt.Sprintf("%s|%s|%s|%d", prov.Name(), prov.Model(), prov.Version(), prov.Dimension())
	}
	prev, err := store.GetMeta("embedding.signature")
	if err != nil {
		return Check{Name: "consistency", Status: Fail, Detail: err.Error()}
	}
	if sig != prev {
		return Check{Name: "consistency", Status: Warn, Detail: "embedding model changed — run `docsorg index`"}
	}
	return Check{Name: "consistency", Status: OK, Detail: "no orphans, embedding signature current"}
}
