package doctor

import (
	"os"
	"path/filepath"
	"testing"

	"docsorg/internal/config"
)

func setupProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	cfg := config.Default()
	cfg.Project.Name = "demo"
	if err := config.Save(filepath.Join(root, config.DirName, config.DefaultFileName), cfg); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{"knowledge", "generated", "index"} {
		if err := os.MkdirAll(filepath.Join(root, config.DirName, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestRunAllOK(t *testing.T) {
	root := setupProject(t)
	checks := Run(root)
	for _, c := range checks {
		if c.Status == Fail {
			t.Errorf("%s failed: %s", c.Name, c.Detail)
		}
	}
	// every expected check must be present
	names := map[string]bool{}
	for _, c := range checks {
		names[c.Name] = true
	}
	for _, want := range []string{"config", "structure", "embedding", "database", "consistency"} {
		if !names[want] {
			t.Errorf("missing check %q", want)
		}
	}
}

func TestRunMissingConfig(t *testing.T) {
	root := t.TempDir()
	checks := Run(root)
	if len(checks) == 0 {
		t.Fatal("expected checks")
	}
	if checks[0].Name != "config" || checks[0].Status != Fail {
		t.Fatalf("expected config fail, got %+v", checks[0])
	}
}

func TestRunMissingStructure(t *testing.T) {
	root := t.TempDir()
	cfg := config.Default()
	if err := config.Save(filepath.Join(root, config.DirName, config.DefaultFileName), cfg); err != nil {
		t.Fatal(err)
	}
	checks := Run(root)
	found := false
	for _, c := range checks {
		if c.Name == "structure" {
			found = true
			if c.Status != Warn {
				t.Errorf("structure status = %s, want warn", c.Status)
			}
		}
	}
	if !found {
		t.Fatal("missing structure check")
	}
}

func TestRunInvalidEmbeddingProvider(t *testing.T) {
	root := setupProject(t)
	cfg := config.Default()
	cfg.Embedding.Provider = "bogus"
	if err := config.Save(filepath.Join(root, config.DirName, config.DefaultFileName), cfg); err != nil {
		t.Fatal(err)
	}
	checks := Run(root)
	for _, c := range checks {
		if c.Name == "embedding" && c.Status != Fail {
			t.Errorf("embedding status = %s, want fail", c.Status)
		}
	}
}
