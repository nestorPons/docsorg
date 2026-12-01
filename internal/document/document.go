// Package document reads and normalizes source documents.
package document

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"strings"
)

// KindMarkdown is the content kind for Markdown documents.
const KindMarkdown = "markdown"

// Document is a source document ready to be indexed.
type Document struct {
	ID       string // relative path (slash-separated)
	Path     string // relative path
	Kind     string
	State    string
	Language string
	Title    string
	Content  string
	Hash     string
}

// Read reads and normalizes a document from path. The caller sets ID and
// Path relative to the project root.
func Read(path string) (Document, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Document{}, err
	}
	content := Normalize(string(data))
	return Document{
		Kind:    KindMarkdown,
		State:   "unknown",
		Title:   ExtractTitle(content),
		Content: content,
		Hash:    Hash(content),
	}, nil
}

// Hash returns the hex SHA-256 of content.
func Hash(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

// Normalize removes a BOM and normalizes line endings to LF.
func Normalize(s string) string {
	s = strings.TrimPrefix(s, "\ufeff") // remove BOM
	return strings.ReplaceAll(s, "\r\n", "\n")
}

// ExtractTitle returns the first level-1 heading of the content, or "".
func ExtractTitle(content string) string {
	for _, line := range strings.Split(content, "\n") {
		if strings.HasPrefix(line, "# ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "# "))
		}
	}
	return ""
}
