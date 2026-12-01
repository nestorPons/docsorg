package chunker

import (
	"strings"
	"testing"
)

func TestSplitByHeadings(t *testing.T) {
	md := "# Title\nintro\n\n## Section A\nbody a\n\n## Section B\nbody b\n"
	chunks := Split(md, 2000)

	if len(chunks) != 3 {
		t.Fatalf("len = %d, want 3", len(chunks))
	}
	wantSections := []string{"Title", "Title > Section A", "Title > Section B"}
	for i, c := range chunks {
		if c.Section != wantSections[i] {
			t.Errorf("chunk %d section = %q, want %q", i, c.Section, wantSections[i])
		}
		if c.Seq != i {
			t.Errorf("chunk %d seq = %d, want %d", i, c.Seq, i)
		}
	}
}

func TestSplitBySize(t *testing.T) {
	md := "# T\n" + strings.Repeat("a", 3000) + "\n"
	chunks := Split(md, 1000)
	if len(chunks) < 3 {
		t.Fatalf("len = %d, want >= 3", len(chunks))
	}
	for i, c := range chunks {
		if c.Section != "T" {
			t.Errorf("chunk %d section = %q, want %q", i, c.Section, "T")
		}
		if len([]rune(c.Text)) > 1000 {
			t.Errorf("chunk %d exceeds max size: %d runes", i, len([]rune(c.Text)))
		}
	}
}

func TestSplitEmpty(t *testing.T) {
	if got := Split("", 100); len(got) != 0 {
		t.Fatalf("empty content: len = %d, want 0", len(got))
	}
	if got := Split("# Only heading\n", 100); len(got) != 0 {
		t.Fatalf("heading only: len = %d, want 0", len(got))
	}
}

func TestSplitNoHeadings(t *testing.T) {
	chunks := Split("just text\n", 100)
	if len(chunks) != 1 {
		t.Fatalf("len = %d, want 1", len(chunks))
	}
	if chunks[0].Section != "" {
		t.Fatalf("section = %q, want empty", chunks[0].Section)
	}
	if chunks[0].Text != "just text" {
		t.Fatalf("text = %q", chunks[0].Text)
	}
}

func TestSplitDoesNotTreatHashtagsAsHeadings(t *testing.T) {
	chunks := Split("un #tag en el texto\n", 100)
	if len(chunks) != 1 {
		t.Fatalf("len = %d, want 1", len(chunks))
	}
	if chunks[0].Section != "" {
		t.Fatalf("section = %q, want empty", chunks[0].Section)
	}
}

func TestSplitNestedHeadings(t *testing.T) {
	md := "# A\n\n## B\n\n### C\nleaf\n"
	chunks := Split(md, 2000)
	if len(chunks) != 1 {
		t.Fatalf("len = %d, want 1", len(chunks))
	}
	if chunks[0].Section != "A > B > C" {
		t.Fatalf("section = %q, want %q", chunks[0].Section, "A > B > C")
	}
}

func BenchmarkSplit(b *testing.B) {
	var sb strings.Builder
	for i := 0; i < 200; i++ {
		sb.WriteString("## Section ")
		sb.WriteString(string(rune('A' + i%26)))
		sb.WriteString("\n\nSome paragraph text with words to split. It repeats a few times.\n\n")
	}
	md := sb.String()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		Split(md, 2000)
	}
}
