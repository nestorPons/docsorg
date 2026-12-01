package repository

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFindGitRootFromNestedDir(t *testing.T) {
	base := t.TempDir()
	gitRoot := filepath.Join(base, "project")
	sub := filepath.Join(gitRoot, "src", "pkg")

	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.Mkdir(filepath.Join(gitRoot, ".git"), 0o755); err != nil {
		t.Fatalf("mkdir .git: %v", err)
	}

	root, found := FindGitRoot(sub)
	if !found {
		t.Fatal("expected to find git root")
	}
	if root != gitRoot {
		t.Fatalf("root = %q, want %q", root, gitRoot)
	}
}

func TestFindGitRootReturnsStartWhenNoGit(t *testing.T) {
	dir := t.TempDir()
	root, found := FindGitRoot(dir)
	if found {
		t.Fatal("expected no git root")
	}
	abs, _ := filepath.Abs(dir)
	if root != abs {
		t.Fatalf("root = %q, want %q", root, abs)
	}
}

func TestIsGitRepo(t *testing.T) {
	dir := t.TempDir()
	if IsGitRepo(dir) {
		t.Fatal("expected false without .git")
	}
	if err := os.Mkdir(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatalf("mkdir .git: %v", err)
	}
	if !IsGitRepo(dir) {
		t.Fatal("expected true with .git")
	}
}
