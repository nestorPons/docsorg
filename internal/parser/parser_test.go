package parser

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseGo(t *testing.T) {
	src := `package demo

// Foo does something.
func Foo(a int) string { return "" }

type Server struct{}

func (s *Server) String() string { return "" }

const MaxRetries = 3

var DefaultName = "x"
`
	path := filepath.Join(t.TempDir(), "demo.go")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	syms, err := Parse(path, "Go")
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]Symbol{}
	for _, s := range syms {
		byName[s.Name] = s
	}

	if s, ok := byName["Foo"]; !ok || s.Kind != "func" {
		t.Errorf("Foo = %+v", s)
	}
	if s, ok := byName["Server"]; !ok || s.Kind != "struct" {
		t.Errorf("Server = %+v", s)
	}
	if s, ok := byName["String"]; !ok || s.Kind != "method" || s.Parent != "Server" {
		t.Errorf("String = %+v", s)
	}
	if s, ok := byName["MaxRetries"]; !ok || s.Kind != "const" {
		t.Errorf("MaxRetries = %+v", s)
	}
	if s, ok := byName["DefaultName"]; !ok || s.Kind != "var" {
		t.Errorf("DefaultName = %+v", s)
	}
}

func TestLanguage(t *testing.T) {
	cases := map[string]string{
		"a.go": "Go", "b.md": "Markdown", "c.py": "Python", "d.unknown": "",
	}
	for in, want := range cases {
		if got := Language(in); got != want {
			t.Errorf("Language(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSupported(t *testing.T) {
	if !Supported("Go") {
		t.Fatal("Go should be supported")
	}
	if Supported("Python") {
		t.Fatal("Python should not be supported yet")
	}
}
