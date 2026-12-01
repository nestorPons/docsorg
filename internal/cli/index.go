package cli

import (
	"flag"
	"fmt"
	"io"

	"docsorg/internal/indexer"
)

func runIndex(args []string, stdout, stderr io.Writer) int {
	return runIndexOp(args, stdout, stderr, false)
}

func runUpdate(args []string, stdout, stderr io.Writer) int {
	return runIndexOp(args, stdout, stderr, false)
}

func runRebuild(args []string, stdout, stderr io.Writer) int {
	return runIndexOp(args, stdout, stderr, true)
}

func runIndexOp(args []string, stdout, stderr io.Writer, clear bool) int {
	name := "index"
	if clear {
		name = "rebuild"
	}
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", ".", "project directory")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	root, _, err := locateProject(*dir)
	if err != nil {
		fmt.Fprintf(stderr, "docsorg %s: %v\n", name, err)
		return 1
	}

	stats, err := indexer.Index(root, clear)
	if err != nil {
		fmt.Fprintf(stderr, "docsorg %s: %v\n", name, err)
		return 1
	}

	fmt.Fprintf(stdout, "%d scanned, %d docs reindexed, %d code indexed, %d unchanged, %d deleted, %d chunks, %d symbols",
		stats.Scanned, stats.Reindexed, stats.Indexed, stats.Unchanged, stats.Deleted, stats.Chunks, stats.Symbols)
	if stats.Embedded > 0 {
		fmt.Fprintf(stdout, ", %d embedded", stats.Embedded)
	}
	fmt.Fprintln(stdout)
	return 0
}
