package document

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadExtractsTitleAndHash(t *testing.T) {
	path := filepath.Join(t.TempDir(), "doc.md")
	if err := os.WriteFile(path, []byte("# Hello World\n\nbody\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	d, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if d.Kind != KindMarkdown {
		t.Fatalf("kind = %q", d.Kind)
	}
	if d.Title != "Hello World" {
		t.Fatalf("title = %q, want %q", d.Title, "Hello World")
	}
	if d.Hash == "" {
		t.Fatal("hash is empty")
	}
}

func TestReadNormalizesCRLF(t *testing.T) {
	path := filepath.Join(t.TempDir(), "doc.md")
	os.WriteFile(path, []byte("# T\r\n\r\nline\r\n"), 0o644)
	d, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := d.Content, "# T\n\nline\n"; got != want {
		t.Fatalf("content = %q, want %q", got, want)
	}
}

func TestHashStable(t *testing.T) {
	if Hash("a") != Hash("a") {
		t.Fatal("hash must be deterministic")
	}
	if Hash("a") == Hash("b") {
		t.Fatal("different content must produce different hashes")
	}
}
