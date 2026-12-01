package indexer

import (
	"os"
	"path/filepath"
	"testing"

	"docsorg/internal/config"
	"docsorg/internal/kbase"
	"docsorg/internal/retriever"
	"docsorg/internal/storage"
)

const authDoc = "# Auth\n\nLogin flow uses tokens.\n\n## Password reset\n\nUsers reset via email.\n"

func setupProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	cfg := config.Default()
	cfg.Project.Name = "demo"
	if err := config.Save(filepath.Join(root, config.DirName, config.DefaultFileName), cfg); err != nil {
		t.Fatal(err)
	}

	db, err := storage.Open(filepath.Join(root, config.DirName, cfg.Storage.Database))
	if err != nil {
		t.Fatal(err)
	}
	svc := &kbase.Service{Store: storage.NewStore(db), MaxFragmentChars: 2000}
	for id, content := range map[string]string{
		"auth":   authDoc,
		"README": "# Demo\n\nA demo project.\n",
	} {
		if _, err := svc.Write(storage.StoredDocument{ID: id, Content: content}); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()

	if err := os.WriteFile(filepath.Join(root, "main.go"),
		[]byte("package main\n\nfunc Run() error { return nil }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func openDB(t *testing.T, root string) *storage.DB {
	t.Helper()
	db, err := storage.Open(filepath.Join(root, config.DirName, "knowledge.db"))
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func TestIndexAndSearch(t *testing.T) {
	root := setupProject(t)
	if _, err := Index(root, false); err != nil {
		t.Fatal(err)
	}

	db := openDB(t, root)
	defer db.Close()

	res, err := retriever.SearchText(storage.NewStore(db), "tokens", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(res) == 0 {
		t.Fatal("expected results for 'tokens'")
	}
	if res[0].Path != "auth" {
		t.Fatalf("path = %q, want auth", res[0].Path)
	}
	if res[0].Section == "" {
		t.Fatal("section should not be empty")
	}
}

func TestIndexExtractsSymbols(t *testing.T) {
	root := setupProject(t)
	stats, err := Index(root, false)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Symbols == 0 {
		t.Fatal("expected symbols to be extracted")
	}

	db := openDB(t, root)
	defer db.Close()
	recs, err := storage.NewStore(db).FindSymbols("Run", "", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) == 0 {
		t.Fatal("expected to find symbol 'Run'")
	}
	if recs[0].Path != "main.go" {
		t.Fatalf("path = %q, want main.go", recs[0].Path)
	}
}

func TestIndexIsIncremental(t *testing.T) {
	root := setupProject(t)
	if _, err := Index(root, false); err != nil {
		t.Fatal(err)
	}
	stats, err := Index(root, false)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Indexed != 0 || stats.Unchanged != 1 {
		t.Fatalf("second index should skip unchanged code, got %+v", stats)
	}
}

func TestIndexRemovesDeletedCode(t *testing.T) {
	root := setupProject(t)
	if _, err := Index(root, false); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	stats, err := Index(root, false)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Deleted != 1 {
		t.Fatalf("deleted = %d, want 1", stats.Deleted)
	}

	db := openDB(t, root)
	defer db.Close()
	recs, _ := storage.NewStore(db).FindSymbols("Run", "", 10)
	if len(recs) != 0 {
		t.Fatalf("symbols should be gone, got %d", len(recs))
	}
}

func TestRebuildRedrivesDocuments(t *testing.T) {
	root := setupProject(t)
	if _, err := Index(root, false); err != nil {
		t.Fatal(err)
	}
	stats, err := Index(root, true)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Reindexed != 2 {
		t.Fatalf("reindexed = %d, want 2", stats.Reindexed)
	}
	if stats.Chunks == 0 {
		t.Fatal("expected chunks to be derived")
	}

	db := openDB(t, root)
	defer db.Close()
	docs, _ := storage.NewStore(db).DocumentCount()
	if docs != 2 {
		t.Fatalf("documents = %d, want 2 (content must be preserved)", docs)
	}
}
