package mcp

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"docsorg/internal/config"
	"docsorg/internal/kbase"
	"docsorg/internal/storage"
)

func newTestServer(t *testing.T) *Server {
	t.Helper()
	db, err := storage.Open(filepath.Join(t.TempDir(), "kb.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	store := storage.NewStore(db)
	return &Server{
		Config:  config.Default(),
		Store:   store,
		KB:      &kbase.Service{Store: store, MaxFragmentChars: 2000},
		Version: "test",
	}
}

func TestServeInitializeAndListTools(t *testing.T) {
	srv := newTestServer(t)
	input := "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"initialize\",\"params\":{}}\n" +
		"{\"jsonrpc\":\"2.0\",\"id\":2,\"method\":\"tools/list\"}\n"

	var out bytes.Buffer
	if err := srv.Serve(strings.NewReader(input), &out); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 responses, got %d: %q", len(lines), out.String())
	}

	var initResp map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &initResp); err != nil {
		t.Fatal(err)
	}
	initResult := initResp["result"].(map[string]any)
	if initResult["protocolVersion"] != protocolVersion {
		t.Errorf("protocolVersion = %v", initResult["protocolVersion"])
	}

	var toolsResp map[string]any
	if err := json.Unmarshal([]byte(lines[1]), &toolsResp); err != nil {
		t.Fatal(err)
	}
	tools := toolsResp["result"].(map[string]any)["tools"].([]any)
	if len(tools) != 10 {
		t.Fatalf("expected 10 tools, got %d", len(tools))
	}
}

func TestServeToolCallSearchEmpty(t *testing.T) {
	srv := newTestServer(t)
	input := "{\"jsonrpc\":\"2.0\",\"id\":3,\"method\":\"tools/call\",\"params\":{\"name\":\"search_knowledge\",\"arguments\":{\"query\":\"tokens\"}}}\n"

	var out bytes.Buffer
	if err := srv.Serve(strings.NewReader(input), &out); err != nil {
		t.Fatal(err)
	}
	var resp map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(out.String())), &resp); err != nil {
		t.Fatal(err)
	}
	content := resp["result"].(map[string]any)["content"].([]any)
	text := content[0].(map[string]any)["text"].(string)
	if text != "No results." {
		t.Fatalf("unexpected search result: %q", text)
	}
}

func TestServeIgnoresNotifications(t *testing.T) {
	srv := newTestServer(t)
	input := "{\"jsonrpc\":\"2.0\",\"method\":\"notifications/initialized\"}\n" +
		"{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"ping\"}\n"

	var out bytes.Buffer
	if err := srv.Serve(strings.NewReader(input), &out); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 1 {
		t.Fatalf("expected only the ping response, got %d lines: %q", len(lines), out.String())
	}
}

func TestResolvePathRejectsEscape(t *testing.T) {
	srv := &Server{Root: "/tmp/root"}
	if _, err := srv.resolvePath("../../etc/passwd"); err == nil {
		t.Fatal("expected error for escaping path")
	}
	if _, err := srv.resolvePath("/etc/passwd"); err == nil {
		t.Fatal("expected error for absolute path")
	}
	if _, err := srv.resolvePath("README.md"); err != nil {
		t.Fatalf("valid relative path rejected: %v", err)
	}
}
