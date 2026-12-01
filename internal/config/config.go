// Package config loads, validates and persists DocsOrg configuration.
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	// DirName is the directory that holds all DocsOrg state for a project.
	DirName = ".docsorg"
	// DefaultFileName is the config file name inside DirName.
	DefaultFileName = "config.yaml"
	// DefaultDBPath is the SQLite database path relative to DirName.
	DefaultDBPath = "knowledge.db"
	// SchemaVersion is the current config schema version.
	SchemaVersion = 1
)

// Config is the root DocsOrg configuration.
type Config struct {
	Version    int       `yaml:"version"`
	Project    Project   `yaml:"project"`
	Repository Repo      `yaml:"repository"`
	Exclude    []string  `yaml:"exclude"`
	Storage    Storage   `yaml:"storage"`
	Embedding  Embedding `yaml:"embedding"`
	Limits     Limits    `yaml:"limits"`
	MCP        MCP       `yaml:"mcp"`
}

// Project describes the project being documented.
type Project struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
}

// Repo holds repository-level settings.
type Repo struct {
	Root string `yaml:"root"`
}

// Storage configures where derived data is persisted.
type Storage struct {
	Database string `yaml:"database"`
}

// Embedding configures the optional vector search provider.
type Embedding struct {
	Provider  string `yaml:"provider"`
	Model     string `yaml:"model"`
	Dimension int    `yaml:"dimension"`
}

// Limits bounds resource usage during indexing and retrieval.
type Limits struct {
	MaxFileSizeBytes int64 `yaml:"max_file_size_bytes"`
	MaxFragments     int   `yaml:"max_fragments"`
	MaxFragmentChars int   `yaml:"max_fragment_chars"`
}

// MCP configures the agent interface.
type MCP struct {
	Transport string `yaml:"transport"`
}

// Default returns a configuration with sensible defaults.
func Default() Config {
	return Config{
		Version:    SchemaVersion,
		Repository: Repo{Root: "."},
		Exclude:    DefaultExcludes(),
		Storage:    Storage{Database: DefaultDBPath},
		Limits: Limits{
			MaxFileSizeBytes: 1 << 20,
			MaxFragments:     20,
			MaxFragmentChars: 2000,
		},
		MCP: MCP{Transport: "stdio"},
	}
}

// DefaultExcludes returns the paths excluded by default (directories,
// build artifacts and caches). Sensitive files are added separately by
// repository.SensitivePatterns and always enforced.
func DefaultExcludes() []string {
	return []string{
		".git",
		DirName + "/index",
		DirName + "/generated",
		DirName + "/config.yaml",
		DirName + "/manifest.json",
		DirName + "/knowledge.db",
		"vendor",
		"node_modules",
		"dist",
		"build",
		"coverage",
		".cache",
		"*.log",
	}
}

// Validate reports configuration errors.
func (c Config) Validate() error {
	if c.Version != SchemaVersion {
		return fmt.Errorf("unsupported config version %d (want %d)", c.Version, SchemaVersion)
	}
	if strings.TrimSpace(c.Storage.Database) == "" {
		return errors.New("storage.database must not be empty")
	}
	if filepath.IsAbs(c.Storage.Database) {
		return errors.New("storage.database must be relative to .docsorg")
	}
	if clean := filepath.Clean(c.Storage.Database); clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return errors.New("storage.database must not escape the project")
	}
	if c.Limits.MaxFileSizeBytes <= 0 {
		return errors.New("limits.max_file_size_bytes must be positive")
	}
	if c.Limits.MaxFragments <= 0 {
		return errors.New("limits.max_fragments must be positive")
	}
	if c.Limits.MaxFragmentChars <= 0 {
		return errors.New("limits.max_fragment_chars must be positive")
	}
	switch c.MCP.Transport {
	case "", "stdio":
	default:
		return fmt.Errorf("unsupported mcp.transport %q", c.MCP.Transport)
	}
	return nil
}

// Load reads and validates a config file.
func Load(path string) (Config, error) {
	cfg := Default()
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse %s: %w", path, err)
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, fmt.Errorf("validate %s: %w", path, err)
	}
	return cfg, nil
}

// Save writes the config, creating parent directories as needed.
func Save(path string, cfg Config) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}
	if dir := filepath.Dir(path); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return os.WriteFile(path, data, 0o644)
}
