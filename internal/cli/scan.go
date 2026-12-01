package cli

import (
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"sort"

	"docsorg/internal/config"
	"docsorg/internal/manifest"
	"docsorg/internal/scanner"
)

func runScan(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("scan", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", ".", "project directory")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	root, cfg, err := locateProject(*dir)
	if err != nil {
		fmt.Fprintf(stderr, "docsorg scan: %v\n", err)
		return 1
	}

	files, err := scanner.Walk(root, cfg)
	if err != nil {
		fmt.Fprintf(stderr, "docsorg scan: %v\n", err)
		return 1
	}

	man, err := manifest.Load(filepath.Join(root, config.DirName, manifest.FileName))
	if err != nil {
		man = manifest.New("")
	}

	added, modified, removed := 0, 0, 0
	seen := map[string]bool{}
	langs := map[string]int{}
	for _, f := range files {
		seen[f.Path] = true
		if f.Language != "" {
			langs[f.Language]++
		}
		prev, ok := man.Files[f.Path]
		switch {
		case !ok:
			added++
		case prev.Hash != f.Hash:
			modified++
		}
	}
	for p := range man.Files {
		if !seen[p] {
			removed++
		}
	}

	fmt.Fprintf(stdout, "Files:     %d\n", len(files))
	fmt.Fprintf(stdout, "Languages: %s\n", formatLanguages(langs))
	fmt.Fprintf(stdout, "Changes:   %d added, %d modified, %d removed\n", added, modified, removed)
	return 0
}

func formatLanguages(langs map[string]int) string {
	keys := make([]string, 0, len(langs))
	for k := range langs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := ""
	for i, k := range keys {
		if i > 0 {
			out += ", "
		}
		out += fmt.Sprintf("%s=%d", k, langs[k])
	}
	if out == "" {
		return "none"
	}
	return out
}
