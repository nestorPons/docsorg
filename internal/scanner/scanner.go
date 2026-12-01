// Package scanner inventories the files of a repository.
package scanner

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"

	"docsorg/internal/config"
	"docsorg/internal/parser"
	"docsorg/internal/repository"
)

// File is a scanned source file.
type File struct {
	Path     string
	Size     int64
	Language string
	Hash     string
}

// Walk returns the inventory of files under root, excluding configured
// paths, sensitive files, binaries and oversized files.
func Walk(root string, cfg config.Config) ([]File, error) {
	matcher := repository.NewMatcher(append(cfg.Exclude, repository.SensitivePatterns()...))
	var files []File

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == root {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)

		if d.IsDir() {
			if matcher.Excluded(rel) {
				return fs.SkipDir
			}
			return nil
		}

		if matcher.Excluded(rel) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		if info.Size() > cfg.Limits.MaxFileSizeBytes {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		if isBinary(data) {
			return nil
		}
		files = append(files, File{
			Path:     rel,
			Size:     info.Size(),
			Language: parser.Language(path),
			Hash:     hashBytes(data),
		})
		return nil
	})
	return files, err
}

func isBinary(data []byte) bool {
	n := len(data)
	if n > 8000 {
		n = 8000
	}
	for _, b := range data[:n] {
		if b == 0 {
			return true
		}
	}
	return false
}

func hashBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
