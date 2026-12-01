package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// openCodeResult describes the outcome of registering DocsOrg in the
// project's OpenCode configuration.
type openCodeResult struct {
	Path    string // file inspected or created
	Changed bool   // file written
	Note    string // human-readable status
}

// ensureOpenCodeMCP registers the docsorg MCP server in the project's
// OpenCode config. It never rewrites JSONC (comments would be lost) and
// never overwrites an existing docsorg entry or unrelated settings.
func ensureOpenCodeMCP(root string) (openCodeResult, error) {
	jsonc := filepath.Join(root, "opencode.jsonc")
	jsonPath := filepath.Join(root, "opencode.json")

	path := ""
	for _, p := range []string{jsonc, jsonPath} {
		if _, err := os.Stat(p); err == nil {
			path = p
			break
		}
	}

	if path == "" {
		path = jsonPath
		cfg := map[string]any{
			"$schema": "https://opencode.ai/config.json",
			"mcp": map[string]any{
				"servers": map[string]any{
					"docsorg": openCodeServer(),
				},
			},
		}
		if err := writeJSON(path, cfg); err != nil {
			return openCodeResult{Path: path}, err
		}
		return openCodeResult{Path: path, Changed: true, Note: "created"}, nil
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return openCodeResult{Path: path}, err
	}
	var cfg map[string]any
	if err := json.Unmarshal(data, &cfg); err != nil {
		// JSONC (comments, trailing commas) or malformed: leave it alone.
		return openCodeResult{
			Path: path,
			Note: "not modified (JSONC or invalid); add the docsorg server by hand",
		}, nil
	}
	if cfg == nil {
		cfg = map[string]any{}
	}

	mcp, ok := cfg["mcp"].(map[string]any)
	if !ok && cfg["mcp"] != nil {
		return openCodeResult{Path: path, Note: "not modified: \"mcp\" is not an object"}, nil
	}
	if mcp == nil {
		mcp = map[string]any{}
		cfg["mcp"] = mcp
	}
	servers, ok := mcp["servers"].(map[string]any)
	if !ok && mcp["servers"] != nil {
		return openCodeResult{Path: path, Note: "not modified: \"mcp.servers\" is not an object"}, nil
	}
	if servers == nil {
		servers = map[string]any{}
		mcp["servers"] = servers
	}
	if _, exists := servers["docsorg"]; exists {
		return openCodeResult{Path: path, Note: "already registered"}, nil
	}
	if _, legacy := mcp["docsorg"]; legacy {
		return openCodeResult{Path: path, Note: "not modified: legacy \"mcp.docsorg\" entry present"}, nil
	}

	servers["docsorg"] = openCodeServer()
	if _, ok := cfg["$schema"]; !ok {
		cfg["$schema"] = "https://opencode.ai/config.json"
	}
	if err := writeJSON(path, cfg); err != nil {
		return openCodeResult{Path: path}, err
	}
	return openCodeResult{Path: path, Changed: true, Note: "added"}, nil
}

// openCodeServer is the local MCP entry. cwd is omitted so OpenCode runs
// it in each workspace; legacy protocol skips the 2026-07-28 probe.
func openCodeServer() map[string]any {
	return map[string]any{
		"type":     "local",
		"command":  []string{"docsorg", "mcp"},
		"protocol": "legacy",
	}
}

func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// docsorgInPath reports whether the docsorg binary is reachable; the MCP
// command depends on it.
func docsorgInPath() bool {
	_, err := exec.LookPath("docsorg")
	return err == nil
}

func openCodeNote(res openCodeResult) string {
	note := res.Note
	if note == "" {
		note = "unchanged"
	}
	return fmt.Sprintf("%s (%s)", res.Path, note)
}
