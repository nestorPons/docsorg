package kbase

import (
	"path/filepath"
	"testing"

	"docsorg/internal/config"
	"docsorg/internal/embedding"
	"docsorg/internal/storage"
)

func newService(t *testing.T, provider bool) (*Service, func()) {
	t.Helper()
	db, err := storage.Open(filepath.Join(t.TempDir(), "kb.db"))
	if err != nil {
		t.Fatal(err)
	}
	var prov embedding.Provider
	if provider {
		prov, err = embedding.New(config.Embedding{Provider: "hashing", Dimension: 64})
		if err != nil {
			t.Fatal(err)
		}
	}
	return &Service{Store: storage.NewStore(db), Provider: prov, MaxFragmentChars: 2000}, func() { db.Close() }
}

func TestWriteAndRead(t *testing.T) {
	svc, done := newService(t, false)
	defer done()

	content := "# Title\n\nBody text here.\n\n## Section\n\nMore text.\n"
	if _, err := svc.Write(storage.StoredDocument{ID: "doc", Content: content}); err != nil {
		t.Fatal(err)
	}
	doc, ok, err := svc.Get("doc")
	if err != nil || !ok {
		t.Fatalf("Get: ok=%v err=%v", ok, err)
	}
	if doc.Content != content {
		t.Fatalf("content mismatch: %q", doc.Content)
	}
	if doc.Title != "Title" {
		t.Fatalf("title = %q, want Title", doc.Title)
	}
}

func TestListAndSections(t *testing.T) {
	svc, done := newService(t, false)
	defer done()

	if _, err := svc.Write(storage.StoredDocument{ID: "a", Content: "# A\n\nx\n\n## S1\n\ny\n"}); err != nil {
		t.Fatal(err)
	}
	docs, err := svc.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(docs) != 1 {
		t.Fatalf("docs = %d, want 1", len(docs))
	}
	if len(docs[0].Sections) != 2 {
		t.Fatalf("sections = %v, want 2", docs[0].Sections)
	}
	chunks, err := svc.Section("a", "A > S1")
	if err != nil {
		t.Fatal(err)
	}
	if len(chunks) == 0 {
		t.Fatal("expected section chunks")
	}
}

func TestDelete(t *testing.T) {
	svc, done := newService(t, false)
	defer done()

	if _, err := svc.Write(storage.StoredDocument{ID: "a", Content: "# A\n\nx\n"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.Delete("a"); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := svc.Get("a"); ok {
		t.Fatal("document should be deleted")
	}
	if n, _ := svc.Store.ChunkCount(); n != 0 {
		t.Fatalf("chunks = %d, want 0", n)
	}
}

func TestWriteWithEmbeddings(t *testing.T) {
	svc, done := newService(t, true)
	defer done()

	res, err := svc.Write(storage.StoredDocument{ID: "a", Content: "# A\n\nsome tokens here\n"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Embedded == 0 {
		t.Fatal("expected embeddings")
	}
	if sig, _ := svc.Store.GetMeta("embedding.signature"); sig == "" {
		t.Fatal("embedding signature should be set")
	}
}

func TestRewriteReplacesChunks(t *testing.T) {
	svc, done := newService(t, false)
	defer done()

	if _, err := svc.Write(storage.StoredDocument{ID: "a", Content: "# A\n\nold text\n"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Write(storage.StoredDocument{ID: "a", Content: "# A\n\nnew text only\n"}); err != nil {
		t.Fatal(err)
	}
	chunks, err := svc.Store.DocumentChunks("a")
	if err != nil {
		t.Fatal(err)
	}
	if len(chunks) != 1 {
		t.Fatalf("chunks = %d, want 1", len(chunks))
	}
}
