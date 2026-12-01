// Package chunker splits document content into recoverable fragments.
package chunker

import (
	"strings"
	"unicode/utf8"
)

// Chunk is a recoverable fragment of a document.
type Chunk struct {
	Section string
	Seq     int
	Text    string
}

type heading struct {
	level int
	title string
}

// Split divides Markdown content into chunks grouped by heading and
// bounded by maxChars (counted in runes). Each heading starts a new
// section; oversized sections are split further by paragraphs and then by
// hard size limits.
func Split(md string, maxChars int) []Chunk {
	if maxChars <= 0 {
		maxChars = 2000
	}
	md = strings.ReplaceAll(md, "\r\n", "\n")
	lines := strings.Split(md, "\n")

	var chunks []Chunk
	var stack []heading
	var buf strings.Builder
	seq := 0

	flush := func() {
		text := strings.TrimSpace(buf.String())
		buf.Reset()
		if text == "" {
			return
		}
		section := ""
		for i, h := range stack {
			if i > 0 {
				section += " > "
			}
			section += h.title
		}
		for _, part := range splitBySize(text, maxChars) {
			chunks = append(chunks, Chunk{Section: section, Seq: seq, Text: part})
			seq++
		}
	}

	for _, line := range lines {
		if lvl, title, ok := parseHeading(line); ok {
			flush()
			for len(stack) > 0 && stack[len(stack)-1].level >= lvl {
				stack = stack[:len(stack)-1]
			}
			stack = append(stack, heading{level: lvl, title: title})
			continue
		}
		buf.WriteString(line)
		buf.WriteByte('\n')
	}
	flush()
	return chunks
}

func parseHeading(line string) (int, string, bool) {
	trimmed := strings.TrimLeft(line, " \t")
	level := 0
	for level < 6 && level < len(trimmed) && trimmed[level] == '#' {
		level++
	}
	if level == 0 {
		return 0, "", false
	}
	if level < len(trimmed) && trimmed[level] != ' ' && trimmed[level] != '\t' {
		return 0, "", false
	}
	title := strings.TrimSpace(trimmed[level:])
	if title == "" {
		return 0, "", false
	}
	return level, title, true
}

func splitBySize(text string, maxChars int) []string {
	if utf8.RuneCountInString(text) <= maxChars {
		return []string{text}
	}
	var parts []string
	var cur []string
	curLen := 0
	flush := func() {
		if len(cur) > 0 {
			parts = append(parts, strings.Join(cur, "\n\n"))
			cur = nil
			curLen = 0
		}
	}
	for _, p := range strings.Split(text, "\n\n") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		plen := utf8.RuneCountInString(p)
		if plen > maxChars {
			flush()
			parts = append(parts, hardSplit(p, maxChars)...)
			continue
		}
		if curLen+plen+2 > maxChars {
			flush()
		}
		cur = append(cur, p)
		curLen += plen + 2
	}
	flush()
	return parts
}

func hardSplit(text string, maxChars int) []string {
	runes := []rune(text)
	var parts []string
	for len(runes) > 0 {
		end := maxChars
		if end > len(runes) {
			end = len(runes)
		}
		if end < len(runes) {
			for end > 0 && runes[end] != ' ' && runes[end] != '\t' && runes[end] != '\n' {
				end--
			}
			if end == 0 {
				end = maxChars
			}
		}
		part := strings.TrimSpace(string(runes[:end]))
		if part != "" {
			parts = append(parts, part)
		}
		runes = runes[end:]
	}
	return parts
}
