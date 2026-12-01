package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"docsorg/internal/storage"
)

func initDemoProject(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	var out, errBuf bytes.Buffer
	if code := runInit([]string{"-dir", dir, "-name", "Demo"}, &out, &errBuf); code != 0 {
		t.Fatalf("init code = %d: %s", code, errBuf.String())
	}
	return dir
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func storedDoc(t *testing.T, dir, id string) (storage.StoredDocument, bool) {
	t.Helper()
	root, cfg, err := locateProject(dir)
	if err != nil {
		t.Fatal(err)
	}
	db, err := openStore(root, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	doc, ok, err := storage.NewStore(db).GetDocument(id)
	if err != nil {
		t.Fatal(err)
	}
	return doc, ok
}

func TestImportConsumesDocsAndLogs(t *testing.T) {
	dir := initDemoProject(t)
	writeFile(t, filepath.Join(dir, "docs", "architecture.md"), "# Arquitectura\n\nCapas y decisiones.\n")
	writeFile(t, filepath.Join(dir, "docs", "logs", "2026-01-01.md"), "# Cambio\n\nSe implementó algo.\n")
	writeFile(t, filepath.Join(dir, "docs", "logs", "2026", "02.md"), "# Otro cambio\n\nDetalle.\n")
	writeFile(t, filepath.Join(dir, "node_modules", "pkg", "README.md"), "# Dependencia\n")

	var out, errBuf bytes.Buffer
	if code := runImport([]string{"-dir", dir, "-consume", "docs"}, &out, &errBuf); code != 0 {
		t.Fatalf("import code = %d: %s", code, errBuf.String())
	}

	if _, err := os.Stat(filepath.Join(dir, "docs")); !os.IsNotExist(err) {
		t.Fatalf("docs directory should be pruned, stat err = %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "node_modules", "pkg", "README.md")); err != nil {
		t.Fatal("excluded dependency documentation must not be deleted")
	}

	doc, ok := storedDoc(t, dir, "docs/architecture")
	if !ok {
		t.Fatal("architecture document not imported")
	}
	if doc.Kind != "markdown" {
		t.Fatalf("kind = %q, want markdown", doc.Kind)
	}

	logDoc, ok := storedDoc(t, dir, "logs/2026-01-01")
	if !ok {
		t.Fatal("log not imported as logs/2026-01-01")
	}
	if logDoc.Kind != "logs" {
		t.Fatalf("kind = %q, want logs", logDoc.Kind)
	}
	if _, ok := storedDoc(t, dir, "logs/2026/02"); !ok {
		t.Fatal("nested log not imported")
	}
}

func TestImportKeepsSourcesWithoutConsume(t *testing.T) {
	dir := initDemoProject(t)
	src := filepath.Join(dir, "docs", "guide.md")
	writeFile(t, src, "# Guía\n\nContenido.\n")

	var out, errBuf bytes.Buffer
	if code := runImport([]string{"-dir", dir, "docs"}, &out, &errBuf); code != 0 {
		t.Fatalf("import code = %d: %s", code, errBuf.String())
	}
	if _, err := os.Stat(src); err != nil {
		t.Fatal("source must be kept without -consume")
	}
	if _, ok := storedDoc(t, dir, "docs/guide"); !ok {
		t.Fatal("document not imported")
	}
}

func TestImportProtectsRootDocsAndAgents(t *testing.T) {
	dir := initDemoProject(t)
	readme := filepath.Join(dir, "README.md")
	if _, err := os.Stat(readme); err != nil {
		t.Fatal("init should create README.md")
	}
	writeFile(t, filepath.Join(dir, "AGENTS.md"), "# Instrucciones\n")
	writeFile(t, filepath.Join(dir, "docs", "notes.md"), "# Notas\n")

	var out, errBuf bytes.Buffer
	if code := runImport([]string{"-dir", dir, "-consume", "."}, &out, &errBuf); code != 0 {
		t.Fatalf("import code = %d: %s", code, errBuf.String())
	}
	for _, p := range []string{readme, filepath.Join(dir, "AGENTS.md")} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("%s must be preserved", p)
		}
	}
	if _, ok := storedDoc(t, dir, "README"); ok {
		t.Fatal("root README must not be imported implicitly")
	}
	if _, ok := storedDoc(t, dir, "AGENTS"); ok {
		t.Fatal("AGENTS.md must not be imported implicitly")
	}
	if _, ok := storedDoc(t, dir, "docs/notes"); !ok {
		t.Fatal("regular documentation not imported")
	}
}

func TestImportDryRunWritesNothing(t *testing.T) {
	dir := initDemoProject(t)
	src := filepath.Join(dir, "docs", "guide.md")
	writeFile(t, src, "# Guía\n")

	var out, errBuf bytes.Buffer
	if code := runImport([]string{"-dir", dir, "-consume", "-dry-run", "docs"}, &out, &errBuf); code != 0 {
		t.Fatalf("import code = %d: %s", code, errBuf.String())
	}
	if _, err := os.Stat(src); err != nil {
		t.Fatal("dry-run must not delete sources")
	}
	if _, ok := storedDoc(t, dir, "docs/guide"); ok {
		t.Fatal("dry-run must not write to the database")
	}
}
