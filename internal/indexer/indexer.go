// Package indexer coordinates incremental indexing of a project.
//
// Documents are stored in the database (DB-first); this package derives the
// searchable indexes from them and extracts code symbols from source files.
package indexer

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"docsorg/internal/config"
	"docsorg/internal/embedding"
	"docsorg/internal/kbase"
	"docsorg/internal/manifest"
	"docsorg/internal/parser"
	"docsorg/internal/scanner"
	"docsorg/internal/storage"
)

// Stats summarizes an indexing run.
type Stats struct {
	Scanned   int // files inventoried
	Reindexed int // documents re-derived from their content
	Indexed   int // code files whose symbols were (re)extracted
	Unchanged int // code files skipped (unchanged)
	Deleted   int // files removed from the inventory
	Chunks    int
	Symbols   int
	Embedded  int
}

// Index derives the indexes for the project at root. When clear is true it
// rebuilds every derived index from the stored documents and the source
// code; stored document content is never deleted.
func Index(root string, clear bool) (Stats, error) {
	orgDir := filepath.Join(root, config.DirName)
	cfg, err := config.Load(filepath.Join(orgDir, config.DefaultFileName))
	if err != nil {
		return Stats{}, fmt.Errorf("load config: %w", err)
	}
	db, err := storage.Open(filepath.Join(orgDir, cfg.Storage.Database))
	if err != nil {
		return Stats{}, err
	}
	defer db.Close()
	store := storage.NewStore(db)

	prov, err := embedding.New(cfg.Embedding)
	if err != nil {
		return Stats{}, err
	}
	svc := &kbase.Service{Store: store, Provider: prov, MaxFragmentChars: cfg.Limits.MaxFragmentChars}

	var stats Stats

	// Recover legacy documents whose content lived only in chunks.
	if err := migrateLegacyDocs(store, svc); err != nil {
		return Stats{}, err
	}

	man, err := loadManifest(root)
	if err != nil {
		return Stats{}, err
	}

	if clear {
		if err := store.ClearDerived(); err != nil {
			return Stats{}, err
		}
		man.Files = map[string]manifest.FileEntry{}
		docs, err := store.AllStoredDocuments()
		if err != nil {
			return Stats{}, err
		}
		for _, d := range docs {
			if strings.TrimSpace(d.Content) == "" {
				continue
			}
			res, err := svc.Write(d)
			if err != nil {
				return Stats{}, err
			}
			stats.Reindexed++
			stats.Chunks += res.Chunks
			stats.Embedded += res.Embedded
		}
	}

	// Inventory files and extract code symbols incrementally.
	files, err := scanner.Walk(root, cfg)
	if err != nil {
		return Stats{}, err
	}
	stats.Scanned = len(files)
	current := map[string]scanner.File{}
	for _, f := range files {
		current[f.Path] = f
	}

	for _, f := range files {
		if !parser.Supported(f.Language) {
			continue
		}
		prev, known := man.Files[f.Path]
		if known && prev.Hash == f.Hash && !clear {
			stats.Unchanged++
			continue
		}
		n, err := indexSymbols(store, root, f)
		if err != nil {
			return Stats{}, err
		}
		stats.Symbols += n
		stats.Indexed++
	}

	// Remove symbols of files that no longer exist.
	for path := range man.Files {
		if _, ok := current[path]; !ok {
			if err := store.DeleteSymbols(path); err != nil {
				return Stats{}, err
			}
			stats.Deleted++
		}
	}

	// Keep embeddings consistent when the model changed (incremental runs).
	if !clear {
		n, err := ensureEmbeddings(store, prov)
		if err != nil {
			return Stats{}, err
		}
		if n > 0 {
			stats.Embedded = n
		}
		if prov == nil {
			if err := disableEmbeddings(store); err != nil {
				return Stats{}, err
			}
		}
	}

	updateManifest(&man, current)
	if err := saveManifest(root, man); err != nil {
		return Stats{}, err
	}

	syms, err := store.AllSymbols()
	if err != nil {
		return Stats{}, err
	}
	if err := writeCodeMap(root, files, syms); err != nil {
		return Stats{}, err
	}

	return stats, nil
}

func indexSymbols(store *storage.Store, root string, f scanner.File) (int, error) {
	syms, err := parser.Parse(filepath.Join(root, f.Path), f.Language)
	if err != nil {
		// A file that no longer parses is skipped, not fatal.
		return 0, nil
	}
	if len(syms) == 0 {
		if err := store.DeleteSymbols(f.Path); err != nil {
			return 0, err
		}
		return 0, nil
	}
	recs := make([]storage.Symbol, 0, len(syms))
	for _, s := range syms {
		recs = append(recs, storage.Symbol{
			Path:   f.Path,
			Name:   s.Name,
			Kind:   s.Kind,
			Parent: s.Parent,
			Detail: s.Detail,
			Line:   s.Line,
		})
	}
	if err := store.ReplaceSymbols(f.Path, f.Language, recs); err != nil {
		return 0, err
	}
	return len(recs), nil
}

// migrateLegacyDocs reconstructs content for documents created before the
// content column existed, using their stored chunks.
func migrateLegacyDocs(store *storage.Store, svc *kbase.Service) error {
	docs, err := store.AllStoredDocuments()
	if err != nil {
		return err
	}
	for _, d := range docs {
		if strings.TrimSpace(d.Content) != "" {
			continue
		}
		chunks, err := store.DocumentChunks(d.ID)
		if err != nil {
			return err
		}
		if len(chunks) == 0 {
			continue
		}
		d.Content = reconstruct(chunks)
		if _, err := svc.Write(d); err != nil {
			return err
		}
	}
	return nil
}

func reconstruct(chunks []storage.Chunk) string {
	var b strings.Builder
	last := ""
	for _, c := range chunks {
		if c.Section != "" && c.Section != last {
			b.WriteString("## " + c.Section + "\n\n")
			last = c.Section
		}
		b.WriteString(strings.TrimSpace(c.Text))
		b.WriteString("\n\n")
	}
	return strings.TrimSpace(b.String())
}

// ensureEmbeddings re-embeds all chunks when the model signature changed.
func ensureEmbeddings(store *storage.Store, prov embedding.Provider) (int, error) {
	sig := ""
	if prov != nil {
		sig = fmt.Sprintf("%s|%s|%s|%d", prov.Name(), prov.Model(), prov.Version(), prov.Dimension())
	}
	prev, err := store.GetMeta("embedding.signature")
	if err != nil {
		return 0, err
	}
	if prev == sig {
		return 0, nil
	}
	if prov == nil {
		return 0, nil
	}
	chunks, err := store.AllChunks()
	if err != nil {
		return 0, err
	}
	meta := storage.EmbeddingMeta{Provider: prov.Name(), Model: prov.Model(), Version: prov.Version(), Dim: prov.Dimension()}
	recs := make([]storage.Embedding, 0, len(chunks))
	for _, c := range chunks {
		v, err := prov.Embed(c.Text)
		if err != nil {
			return 0, err
		}
		recs = append(recs, storage.Embedding{ChunkID: c.ID, Vector: v})
	}
	if err := store.ReplaceEmbeddings(meta, recs); err != nil {
		return 0, err
	}
	if err := store.SetMeta("embedding.signature", sig); err != nil {
		return 0, err
	}
	return len(recs), nil
}

// disableEmbeddings clears vectors when no provider is configured.
func disableEmbeddings(store *storage.Store) error {
	prev, err := store.GetMeta("embedding.signature")
	if err != nil {
		return err
	}
	if prev == "" {
		return nil
	}
	if err := store.ClearEmbeddings(); err != nil {
		return err
	}
	return store.SetMeta("embedding.signature", "")
}

func loadManifest(root string) (manifest.Manifest, error) {
	p := filepath.Join(root, config.DirName, manifest.FileName)
	m, err := manifest.Load(p)
	if errors.Is(err, os.ErrNotExist) {
		return manifest.New(""), nil
	}
	if err != nil {
		return manifest.Manifest{}, err
	}
	if m.Files == nil {
		m.Files = map[string]manifest.FileEntry{}
	}
	return m, nil
}

func saveManifest(root string, m manifest.Manifest) error {
	return manifest.Save(filepath.Join(root, config.DirName, manifest.FileName), m)
}

func updateManifest(m *manifest.Manifest, current map[string]scanner.File) {
	now := time.Now().UTC().Format(time.RFC3339)
	next := map[string]manifest.FileEntry{}
	for path, f := range current {
		indexed := now
		if prev, ok := m.Files[path]; ok && prev.Hash == f.Hash {
			indexed = prev.Indexed
		}
		next[path] = manifest.FileEntry{Hash: f.Hash, Indexed: indexed}
	}
	m.Files = next
}

type codeMap struct {
	Version     int                    `json:"version"`
	GeneratedAt string                 `json:"generated_at"`
	Summary     codeMapSummary         `json:"summary"`
	Files       map[string]codeMapFile `json:"files"`
}

type codeMapSummary struct {
	Files     int            `json:"files"`
	Symbols   int            `json:"symbols"`
	Languages map[string]int `json:"languages"`
}

type codeMapFile struct {
	Language string   `json:"language"`
	Symbols  []string `json:"symbols"`
}

func writeCodeMap(root string, files []scanner.File, syms []storage.SymbolRecord) error {
	cm := codeMap{
		Version:     1,
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Summary: codeMapSummary{
			Files:     len(files),
			Symbols:   len(syms),
			Languages: map[string]int{},
		},
		Files: map[string]codeMapFile{},
	}
	for _, f := range files {
		if f.Language == "" {
			continue
		}
		cm.Summary.Languages[f.Language]++
		cm.Files[f.Path] = codeMapFile{Language: f.Language, Symbols: []string{}}
	}
	for _, s := range syms {
		entry := cm.Files[s.Path]
		entry.Symbols = append(entry.Symbols, s.Name)
		cm.Files[s.Path] = entry
	}

	data, err := json.MarshalIndent(cm, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Join(root, config.DirName, "generated")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "code-map.json"), append(data, '\n'), 0o644)
}
