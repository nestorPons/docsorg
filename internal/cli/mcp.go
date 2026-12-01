package cli

import (
	"flag"
	"fmt"
	"io"
	"os"

	"docsorg/internal/mcp"
)

func runMCP(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("mcp", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", ".", "project directory")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	root, cfg, err := locateProject(*dir)
	if err != nil {
		fmt.Fprintf(stderr, "docsorg mcp: %v\n", err)
		return 1
	}
	svc, db, err := openKB(root, cfg)
	if err != nil {
		fmt.Fprintf(stderr, "docsorg mcp: %v\n", err)
		return 1
	}
	defer db.Close()

	srv := &mcp.Server{
		Root:     root,
		Config:   cfg,
		Store:    svc.Store,
		KB:       svc,
		Provider: svc.Provider,
		Version:  Version,
	}
	if err := srv.Serve(os.Stdin, stdout); err != nil {
		fmt.Fprintf(stderr, "docsorg mcp: %v\n", err)
		return 1
	}
	return 0
}
