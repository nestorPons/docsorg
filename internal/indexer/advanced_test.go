package indexer

import (
	"path/filepath"
	"testing"

	"docsorg/internal/config"
	"docsorg/internal/embedding"
	"docsorg/internal/kbase"
	"docsorg/internal/retriever"
	"docsorg/internal/storage"
)

func TestIndexWithEmbeddingsAndHybridSearch(t *testing.T) {
	root := t.TempDir()
	cfg := config.Default()
	cfg.Project.Name = "demo"
	cfg.Embedding.Provider = "hashing"
	cfg.Embedding.Dimension = 64
	if err := config.Save(filepath.Join(root, config.DirName, config.DefaultFileName), cfg); err != nil {
		t.Fatal(err)
	}

	db, err := storage.Open(filepath.Join(root, config.DirName, cfg.Storage.Database))
	if err != nil {
		t.Fatal(err)
	}
	prov, err := embedding.New(cfg.Embedding)
	if err != nil {
		t.Fatal(err)
	}
	svc := &kbase.Service{Store: storage.NewStore(db), Provider: prov, MaxFragmentChars: 2000}
	if _, err := svc.Write(storage.StoredDocument{ID: "auth", Content: "# Auth\n\nLogin uses tokens and sessions.\n"}); err != nil {
		t.Fatal(err)
	}
	db.Close()

	if _, err := Index(root, false); err != nil {
		t.Fatal(err)
	}

	db2 := openDB(t, root)
	defer db2.Close()
	store := storage.NewStore(db2)
	res, err := retriever.SearchHybrid(store, "tokens", 10, prov)
	if err != nil {
		t.Fatal(err)
	}
	if len(res) == 0 {
		t.Fatal("expected hybrid results")
	}
}

func TestIndexIsPortableAcrossPaths(t *testing.T) {
	a := setupProject(t)
	sa, err := Index(a, false)
	if err != nil {
		t.Fatal(err)
	}
	b := setupProject(t) // identical content, different absolute path
	sb, err := Index(b, false)
	if err != nil {
		t.Fatal(err)
	}
	if sa.Indexed != sb.Indexed || sa.Chunks != sb.Chunks || sa.Symbols != sb.Symbols {
		t.Fatalf("results differ across paths: a=%+v b=%+v", sa, sb)
	}

	dbA := openDB(t, a)
	defer dbA.Close()
	dbB := openDB(t, b)
	defer dbB.Close()
	ra, _ := retriever.SearchText(storage.NewStore(dbA), "tokens", 10)
	rb, _ := retriever.SearchText(storage.NewStore(dbB), "tokens", 10)
	if len(ra) != len(rb) || (len(ra) > 0 && ra[0].Path != rb[0].Path) {
		t.Fatalf("search results differ across paths: %+v vs %+v", ra, rb)
	}
}

func TestRebuildDerivedData(t *testing.T) {
	root := setupProject(t)
	if _, err := Index(root, false); err != nil {
		t.Fatal(err)
	}

	db := openDB(t, root)
	if err := storage.NewStore(db).ClearDerived(); err != nil {
		t.Fatal(err)
	}
	db.Close()

	stats, err := Index(root, true)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Reindexed != 2 || stats.Chunks == 0 {
		t.Fatalf("rebuild = %+v, want documents re-derived", stats)
	}
}
