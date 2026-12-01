package scanner

import (
	"os"
	"path/filepath"
	"testing"

	"docsorg/internal/config"
)

func TestWalk(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "src"), 0o755)
	os.MkdirAll(filepath.Join(root, "node_modules", "x"), 0o755)
	os.MkdirAll(filepath.Join(root, ".git"), 0o755)
	os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n"), 0o644)
	os.WriteFile(filepath.Join(root, "README.md"), []byte("# hi\n"), 0o644)
	os.WriteFile(filepath.Join(root, "node_modules", "x", "index.js"), []byte("// js\n"), 0o644)
	os.WriteFile(filepath.Join(root, ".git", "config"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(root, ".env"), []byte("SECRET=1"), 0o644)
	os.WriteFile(filepath.Join(root, "bin.dat"), []byte{0, 1, 2, 3}, 0o644)

	files, err := Walk(root, config.Default())
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, f := range files {
		got[f.Path] = true
	}

	if !got["main.go"] || !got["README.md"] {
		t.Errorf("missing expected files: %v", got)
	}
	for _, excluded := range []string{
		"node_modules/x/index.js",
		".git/config",
		".env",
		"bin.dat",
	} {
		if got[excluded] {
			t.Errorf("%q should be excluded", excluded)
		}
	}
}

func TestWalkDetectsLanguage(t *testing.T) {
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n"), 0o644)
	os.WriteFile(filepath.Join(root, "readme.md"), []byte("# hi\n"), 0o644)

	files, err := Walk(root, config.Default())
	if err != nil {
		t.Fatal(err)
	}
	langs := map[string]string{}
	for _, f := range files {
		langs[f.Path] = f.Language
	}
	if langs["main.go"] != "Go" {
		t.Errorf("main.go language = %q", langs["main.go"])
	}
	if langs["readme.md"] != "Markdown" {
		t.Errorf("readme.md language = %q", langs["readme.md"])
	}
}
