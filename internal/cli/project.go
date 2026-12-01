package cli

import (
	"fmt"
	"path/filepath"

	"docsorg/internal/config"
	"docsorg/internal/repository"
	"docsorg/internal/storage"
)

// locateProject finds the project root and configuration by walking up
// from dir looking for a .docsorg directory.
func locateProject(dir string) (string, config.Config, error) {
	root, ok := repository.FindDocsOrg(dir)
	if !ok {
		return "", config.Config{}, fmt.Errorf("no %s directory found from %s; run `docsorg init` first", config.DirName, dir)
	}
	cfg, err := config.Load(filepath.Join(root, config.DirName, config.DefaultFileName))
	if err != nil {
		return "", config.Config{}, fmt.Errorf("load config: %w", err)
	}
	return root, cfg, nil
}

// openStore opens the project database.
func openStore(root string, cfg config.Config) (*storage.DB, error) {
	return storage.Open(filepath.Join(root, config.DirName, cfg.Storage.Database))
}
