// Package repository detects the project root and protects sensitive
// files during scanning.
package repository

import (
	"os"
	"path/filepath"

	"docsorg/internal/config"
)

// FindGitRoot walks up from start and returns the first directory that
// contains a ".git" entry. If none is found it returns the absolute form
// of start with found set to false.
func FindGitRoot(start string) (root string, found bool) {
	abs, err := filepath.Abs(start)
	if err != nil {
		abs = start
	}
	abs = filepath.Clean(abs)
	dir := abs
	for {
		if info, err := os.Stat(filepath.Join(dir, ".git")); err == nil && info.IsDir() {
			return dir, true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return abs, false
		}
		dir = parent
	}
}

// IsGitRepo reports whether dir is inside a Git repository.
func IsGitRepo(dir string) bool {
	_, found := FindGitRoot(dir)
	return found
}

// FindDocsOrg walks up from start and returns the directory that contains
// a ".docsorg" entry, or ok == false if none is found.
func FindDocsOrg(start string) (root string, ok bool) {
	abs, err := filepath.Abs(start)
	if err != nil {
		abs = start
	}
	dir := filepath.Clean(abs)
	for {
		if info, err := os.Stat(filepath.Join(dir, config.DirName)); err == nil && info.IsDir() {
			return dir, true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}
