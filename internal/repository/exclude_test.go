package repository

import "testing"

func TestMatcher(t *testing.T) {
	m := NewMatcher([]string{
		".git",
		"node_modules",
		"dist",
		"*.pem",
		".env",
		"src/generated",
	})

	cases := []struct {
		rel  string
		want bool
	}{
		{"README.md", false},
		{".git/config", true},
		{".git", true},
		{"node_modules", true},
		{"node_modules/foo/index.js", true},
		{"dist", true},
		{"dist/app.js", true},
		{"a/dist", true},
		{"certs/key.pem", true},
		{"key.pem", true},
		{".env", true},
		{"sub/.env", true},
		{"sub/.env.local", false}, // ".env" does not match ".env.local"
		{"src/generated", true},
		{"x/src/generated/code.json", true},
		{"src/notgenerated", false},
		{"src/main.go", false},
	}
	for _, c := range cases {
		if got := m.Excluded(c.rel); got != c.want {
			t.Errorf("Excluded(%q) = %v, want %v", c.rel, got, c.want)
		}
	}
}

func TestMatcherEmpty(t *testing.T) {
	m := NewMatcher(nil)
	if m.Excluded("anything") {
		t.Fatal("empty matcher should exclude nothing")
	}
}

func TestSensitivePatternsNotEmpty(t *testing.T) {
	if len(SensitivePatterns()) == 0 {
		t.Fatal("sensitive patterns should not be empty")
	}
}

func TestSensitivePatternsCatchSecrets(t *testing.T) {
	m := NewMatcher(SensitivePatterns())
	for _, rel := range []string{
		".env",
		"config/.env.production",
		"server/tls/key.pem",
		"home/id_rsa",
		"secrets/token",
	} {
		if !m.Excluded(rel) {
			t.Errorf("Excluded(%q) = false, want true", rel)
		}
	}
}
