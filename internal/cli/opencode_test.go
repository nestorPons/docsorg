package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnsureOpenCodeMCPCreates(t *testing.T) {
	root := t.TempDir()
	res, err := ensureOpenCodeMCP(root)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Changed {
		t.Fatalf("expected file creation, got %+v", res)
	}
	cfg := readConfig(t, res.Path)
	server := cfg["mcp"].(map[string]any)["servers"].(map[string]any)["docsorg"].(map[string]any)
	if server["type"] != "local" || server["protocol"] != "legacy" {
		t.Fatalf("unexpected server entry: %+v", server)
	}
	if got := server["command"].([]any); len(got) != 2 || got[0] != "docsorg" || got[1] != "mcp" {
		t.Fatalf("unexpected command: %+v", got)
	}
	if cfg["$schema"] != "https://opencode.ai/config.json" {
		t.Fatalf("missing $schema: %+v", cfg)
	}

	again, err := ensureOpenCodeMCP(root)
	if err != nil {
		t.Fatal(err)
	}
	if again.Changed {
		t.Fatal("second call must not rewrite the file")
	}
	if again.Note != "already registered" {
		t.Fatalf("unexpected note: %q", again.Note)
	}
}

func TestEnsureOpenCodeMCPPreservesSettings(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "opencode.json")
	orig := `{
  "model": "x/y",
  "mcp": {"servers": {"other": {"type": "remote", "url": "https://x"}}}
}`
	if err := os.WriteFile(path, []byte(orig), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ensureOpenCodeMCP(root); err != nil {
		t.Fatal(err)
	}
	cfg := readConfig(t, path)
	if cfg["model"] != "x/y" {
		t.Fatal("unrelated setting lost")
	}
	servers := cfg["mcp"].(map[string]any)["servers"].(map[string]any)
	if _, ok := servers["other"]; !ok {
		t.Fatal("existing server lost")
	}
	if _, ok := servers["docsorg"]; !ok {
		t.Fatal("docsorg not added")
	}
	if cfg["$schema"] != "https://opencode.ai/config.json" {
		t.Fatal("$schema not added")
	}
}

func TestEnsureOpenCodeMCPSkipsJSONC(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "opencode.jsonc")
	orig := "{\n  // comment\n  \"model\": \"x/y\"\n}\n"
	if err := os.WriteFile(path, []byte(orig), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := ensureOpenCodeMCP(root)
	if err != nil {
		t.Fatal(err)
	}
	if res.Changed {
		t.Fatal("JSONC must not be rewritten")
	}
	data, _ := os.ReadFile(path)
	if string(data) != orig {
		t.Fatal("JSONC file changed")
	}
}

func TestEnsureOpenCodeMCPSkipsConflicts(t *testing.T) {
	cases := map[string]string{
		"legacy entry":       `{"mcp":{"docsorg":{"type":"local"}}}`,
		"mcp not object":     `{"mcp":"nope"}`,
		"servers not object": `{"mcp":{"servers":[]}}`,
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, "opencode.json")
			if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
			res, err := ensureOpenCodeMCP(root)
			if err != nil {
				t.Fatal(err)
			}
			if res.Changed {
				t.Fatalf("unexpected rewrite: %+v", res)
			}
			data, _ := os.ReadFile(path)
			if string(data) != content {
				t.Fatal("file changed")
			}
			if !strings.Contains(res.Note, "not modified") {
				t.Fatalf("unexpected note: %q", res.Note)
			}
		})
	}
}

func readConfig(t *testing.T, path string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var cfg map[string]any
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return cfg
}
