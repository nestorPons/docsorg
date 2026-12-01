package cli

import (
	"flag"
	"fmt"
	"io"
	"strings"

	"docsorg/internal/embedding"
	"docsorg/internal/retriever"
	"docsorg/internal/storage"
)

func runSearch(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("search", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", ".", "project directory")
	limit := fs.Int("limit", 0, "maximum results (default: config limit)")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	query := strings.TrimSpace(strings.Join(fs.Args(), " "))
	if query == "" {
		fmt.Fprintln(stderr, "docsorg search: missing query")
		return 2
	}

	root, cfg, err := locateProject(*dir)
	if err != nil {
		fmt.Fprintf(stderr, "docsorg search: %v\n", err)
		return 1
	}
	db, err := openStore(root, cfg)
	if err != nil {
		fmt.Fprintf(stderr, "docsorg search: %v\n", err)
		return 1
	}
	defer db.Close()
	store := storage.NewStore(db)

	prov, err := embedding.New(cfg.Embedding)
	if err != nil {
		fmt.Fprintf(stderr, "docsorg search: %v\n", err)
		return 1
	}

	n := *limit
	if n <= 0 {
		n = cfg.Limits.MaxFragments
	}

	results, err := retriever.SearchHybrid(store, query, n, prov)
	if err != nil {
		fmt.Fprintf(stderr, "docsorg search: %v\n", err)
		return 1
	}
	if len(results) == 0 {
		fmt.Fprintln(stdout, "No results.")
		return 0
	}

	for i, r := range results {
		fmt.Fprintf(stdout, "%d. %s\n", i+1, r.Path)
		if r.Section != "" {
			fmt.Fprintf(stdout, "   %s\n", r.Section)
		}
		fmt.Fprintf(stdout, "   %s\n\n", r.Snippet)
	}
	return 0
}
