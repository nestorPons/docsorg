package repository

import (
	"path"
	"path/filepath"
	"strings"
)

// SensitivePatterns returns file patterns that are always excluded,
// regardless of user configuration. They protect secrets and keys.
func SensitivePatterns() []string {
	return []string{
		".env",
		".env.*",
		"*.pem",
		"*.key",
		"*.p12",
		"*.pfx",
		"id_rsa",
		"id_rsa.pub",
		"id_ed25519",
		"id_ed25519.pub",
		"secrets",
		"credentials",
		"*.secret",
	}
}

// Matcher decides whether a relative path is excluded by a set of glob
// patterns.
type Matcher struct {
	patterns []string
}

// NewMatcher builds a Matcher from the given patterns.
func NewMatcher(patterns []string) *Matcher {
	return &Matcher{patterns: append([]string(nil), patterns...)}
}

// Excluded reports whether rel matches any configured pattern.
func (m *Matcher) Excluded(rel string) bool {
	rel = filepath.ToSlash(filepath.Clean(rel))
	for _, p := range m.patterns {
		if matchPattern(p, rel) {
			return true
		}
	}
	return false
}

// matchPattern reports whether pattern matches rel. Patterns without a
// slash match any path component; patterns with a slash match at any
// depth and also cover directory prefixes.
func matchPattern(pattern, rel string) bool {
	pattern = strings.TrimPrefix(filepath.ToSlash(pattern), "./")
	pattern = strings.TrimSuffix(pattern, "/")
	if pattern == "" {
		return false
	}
	for {
		if ok, _ := path.Match(pattern, rel); ok {
			return true
		}
		if strings.HasPrefix(rel, pattern+"/") {
			return true
		}
		i := strings.Index(rel, "/")
		if i < 0 {
			return false
		}
		rel = rel[i+1:]
	}
}
