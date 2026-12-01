package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultValid(t *testing.T) {
	if err := Default().Validate(); err != nil {
		t.Fatalf("default config should be valid: %v", err)
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	cfg := Default()
	cfg.Project.Name = "demo"
	cfg.Project.Description = "a demo project"

	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := Save(path, cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got.Project.Name != "demo" {
		t.Fatalf("name = %q, want %q", got.Project.Name, "demo")
	}
	if got.Storage.Database != DefaultDBPath {
		t.Fatalf("database = %q, want %q", got.Storage.Database, DefaultDBPath)
	}
}

func TestValidateRejectsBadVersion(t *testing.T) {
	cfg := Default()
	cfg.Version = 99
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error for unsupported version")
	}
}

func TestValidateRejectsEmptyDatabase(t *testing.T) {
	cfg := Default()
	cfg.Storage.Database = ""
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error for empty database")
	}
}

func TestValidateRejectsAbsoluteDatabase(t *testing.T) {
	cfg := Default()
	cfg.Storage.Database = "/tmp/knowledge.db"
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error for absolute database path")
	}
}

func TestValidateRejectsEscapingDatabase(t *testing.T) {
	cfg := Default()
	cfg.Storage.Database = "../outside.db"
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error for escaping database path")
	}
}

func TestLoadMissingFile(t *testing.T) {
	if _, err := Load(filepath.Join(t.TempDir(), "nope.yaml")); err == nil {
		t.Fatal("expected error for missing file")
	}
}

func TestSaveCreatesParentDirs(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a", "b", "config.yaml")
	if err := Save(path, Default()); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("config not written: %v", err)
	}
}
