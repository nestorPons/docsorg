package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"docsorg/internal/storage"
)

func TestEnsureReadmeNoticeCreates(t *testing.T) {
	root := t.TempDir()
	changed, err := ensureReadmeNotice(root)
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("expected README to be created")
	}
	data, err := os.ReadFile(filepath.Join(root, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), readmeStartMarker) || !strings.Contains(string(data), readmeEndMarker) {
		t.Fatal("README missing DocsOrg markers")
	}
}

func TestEnsureReadmeNoticeAppendsToExisting(t *testing.T) {
	root := t.TempDir()
	p := filepath.Join(root, "README.md")
	if err := os.WriteFile(p, []byte("# My Project\n\nExisting content.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ensureReadmeNotice(root); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(p)
	if !strings.Contains(string(data), "Existing content.") {
		t.Fatal("existing README content must be preserved")
	}
	if !strings.Contains(string(data), readmeStartMarker) {
		t.Fatal("DocsOrg block not appended")
	}
}

func TestEnsureReadmeNoticeIdempotent(t *testing.T) {
	root := t.TempDir()
	if _, err := ensureReadmeNotice(root); err != nil {
		t.Fatal(err)
	}
	changed, err := ensureReadmeNotice(root)
	if err != nil {
		t.Fatal(err)
	}
	if changed {
		t.Fatal("second call should not change the README")
	}
	data, _ := os.ReadFile(filepath.Join(root, "README.md"))
	if got := strings.Count(string(data), readmeStartMarker); got != 1 {
		t.Fatalf("start marker appears %d times, want 1", got)
	}
}

func TestReadmeNoticeMentionsLogs(t *testing.T) {
	if !strings.Contains(readmeNotice(), "logs") {
		t.Fatal("notice must tell the LLM to store logs in the database")
	}
}

func TestInitSeedsDocsAndReadmeThenLog(t *testing.T) {
	dir := t.TempDir()
	var out, errBuf bytes.Buffer
	if code := runInit([]string{"-dir", dir, "-name", "Demo"}, &out, &errBuf); code != 0 {
		t.Fatalf("init code = %d: %s", code, errBuf.String())
	}

	readme, err := os.ReadFile(filepath.Join(dir, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(readme), readmeStartMarker) || !strings.Contains(string(readme), "logs") {
		t.Fatal("README should inform about DocsOrg and logs")
	}

	logFile := filepath.Join(dir, "entry.md")
	if err := os.WriteFile(logFile, []byte("# Cambio\n\nSe hizo algo.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errBuf.Reset()
	if code := runLog([]string{"add", "-dir", dir, "-id", "first", "-from", logFile}, &out, &errBuf); code != 0 {
		t.Fatalf("log add code = %d: %s", code, errBuf.String())
	}

	_, cfg, err := locateProject(dir)
	if err != nil {
		t.Fatal(err)
	}
	db, err := openStore(dir, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	doc, ok, err := storage.NewStore(db).GetDocument("logs/first")
	if err != nil || !ok {
		t.Fatalf("log document not found: ok=%v err=%v", ok, err)
	}
	if doc.Kind != "logs" {
		t.Fatalf("kind = %q, want logs", doc.Kind)
	}
	if !strings.Contains(doc.Content, "Se hizo algo") {
		t.Fatalf("unexpected log content: %q", doc.Content)
	}
}
