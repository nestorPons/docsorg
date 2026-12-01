package cli

import (
	"reflect"
	"testing"
)

func TestReorderArgs(t *testing.T) {
	const (
		dir     = "dir"
		section = "section"
	)
	values := map[string]bool{dir: true, section: true}
	cases := []struct {
		name string
		in   []string
		want []string
	}{
		{"flags first", []string{"--section", "x", "doc"}, []string{"--section", "x", "doc"}},
		{"flag after subject", []string{"doc", "--section", "x"}, []string{"--section", "x", "doc"}},
		{"bool flag after subject", []string{"path", "-consume"}, []string{"-consume", "path"}},
		{"equals form", []string{"doc", "--section=x"}, []string{"--section=x", "doc"}},
		{"value looks like flag", []string{"doc", "-dir", "-x"}, []string{"-dir", "-x", "doc"}},
		{"double dash", []string{"--", "-consume"}, []string{"-consume"}},
	}
	for _, tc := range cases {
		if got := reorderArgs(tc.in, values); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: reorderArgs(%q) = %q, want %q", tc.name, tc.in, got, tc.want)
		}
	}
}
