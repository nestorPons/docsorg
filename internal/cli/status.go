package cli

import (
	"flag"
	"fmt"
	"io"
	"path/filepath"

	"docsorg/internal/config"
	"docsorg/internal/embedding"
	"docsorg/internal/storage"
)

func runStatus(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", ".", "project directory")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	root, cfg, err := locateProject(*dir)
	if err != nil {
		fmt.Fprintf(stderr, "docsorg status: %v\n", err)
		return 1
	}
	db, err := openStore(root, cfg)
	if err != nil {
		fmt.Fprintf(stderr, "docsorg status: %v\n", err)
		return 1
	}
	defer db.Close()

	store := storage.NewStore(db)
	docs, err := store.DocumentCount()
	if err != nil {
		fmt.Fprintf(stderr, "docsorg status: %v\n", err)
		return 1
	}
	chunks, err := store.ChunkCount()
	if err != nil {
		fmt.Fprintf(stderr, "docsorg status: %v\n", err)
		return 1
	}
	symbols, err := store.SymbolCount()
	if err != nil {
		fmt.Fprintf(stderr, "docsorg status: %v\n", err)
		return 1
	}
	last, err := store.LastIndexedAt()
	if err != nil {
		fmt.Fprintf(stderr, "docsorg status: %v\n", err)
		return 1
	}

	fmt.Fprintf(stdout, "Project:      %s\n", orNA(cfg.Project.Name))
	fmt.Fprintf(stdout, "Root:         %s\n", root)
	fmt.Fprintf(stdout, "Database:     %s\n", filepath.Join(root, config.DirName, cfg.Storage.Database))
	fmt.Fprintf(stdout, "Documents:    %d\n", docs)
	fmt.Fprintf(stdout, "Chunks:       %d\n", chunks)
	fmt.Fprintf(stdout, "Symbols:      %d\n", symbols)
	fmt.Fprintf(stdout, "Last indexed: %s\n", orNA(last))
	fmt.Fprintf(stdout, "Embeddings:   %s\n", embeddingStatus(cfg))
	return 0
}

func orNA(s string) string {
	if s == "" {
		return "n/a"
	}
	return s
}

func embeddingStatus(cfg config.Config) string {
	prov, err := embedding.New(cfg.Embedding)
	if err != nil {
		return fmt.Sprintf("invalid: %v", err)
	}
	if prov == nil {
		return "disabled"
	}
	return fmt.Sprintf("%s (%s), %d dims", prov.Name(), prov.Model(), prov.Dimension())
}
