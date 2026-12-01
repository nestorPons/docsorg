// Package manifest reads and writes the DocsOrg inventory file.
package manifest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// FileName is the manifest file name inside .docsorg.
const FileName = "manifest.json"

// Manifest is the inventory of indexed files for a project.
type Manifest struct {
	Version   int                  `json:"version"`
	CreatedAt string               `json:"created_at"`
	Project   string               `json:"project"`
	Files     map[string]FileEntry `json:"files"`
}

// FileEntry records the last indexed state of a file.
type FileEntry struct {
	Hash    string `json:"hash"`
	Indexed string `json:"indexed_at"`
}

// New returns an empty manifest for the given project.
func New(project string) Manifest {
	return Manifest{
		Version:   1,
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
		Project:   project,
		Files:     map[string]FileEntry{},
	}
}

// Save writes the manifest, creating parent directories as needed.
func Save(path string, m Manifest) error {
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	if dir := filepath.Dir(path); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

// Load reads a manifest file.
func Load(path string) (Manifest, error) {
	var m Manifest
	data, err := os.ReadFile(path)
	if err != nil {
		return Manifest{}, err
	}
	if err := json.Unmarshal(data, &m); err != nil {
		return Manifest{}, err
	}
	return m, nil
}
