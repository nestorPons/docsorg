package cli

import (
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	"docsorg/internal/kbase"
	"docsorg/internal/storage"
)

func runLog(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "docsorg log: missing subcommand (add, list)")
		return 2
	}
	switch args[0] {
	case "add":
		return runLogAdd(args[1:], stdout, stderr)
	case "list":
		return runLogList(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "docsorg log: unknown subcommand %q\n", args[0])
		return 2
	}
}

func runLogAdd(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("log add", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", ".", "project directory")
	id := fs.String("id", "", "log id (default: timestamp)")
	title := fs.String("title", "", "log title")
	state := fs.String("state", "implemented", "document state")
	from := fs.String("from", "", "read content from this file (use - for stdin)")
	if err := fs.Parse(reorderArgs(args, map[string]bool{"dir": true, "id": true, "title": true, "state": true, "from": true})); err != nil {
		return 2
	}

	content, err := readContent(*from)
	if err != nil {
		fmt.Fprintf(stderr, "docsorg log add: %v\n", err)
		return 1
	}

	root, cfg, err := locateProject(*dir)
	if err != nil {
		fmt.Fprintf(stderr, "docsorg log add: %v\n", err)
		return 1
	}
	svc, db, err := openKB(root, cfg)
	if err != nil {
		fmt.Fprintf(stderr, "docsorg log add: %v\n", err)
		return 1
	}
	defer db.Close()

	idPart := strings.TrimSpace(*id)
	if idPart == "" {
		idPart = time.Now().UTC().Format("2006-01-02-150405")
	}
	idPart = strings.TrimPrefix(idPart, kbase.KindLogs+"/")
	idPart = strings.TrimPrefix(idPart, "/")
	fullID := kbase.KindLogs + "/" + idPart

	res, err := svc.Write(storage.StoredDocument{
		ID:      fullID,
		Title:   *title,
		Kind:    kbase.KindLogs,
		State:   *state,
		Content: content,
	})
	if err != nil {
		fmt.Fprintf(stderr, "docsorg log add: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "Saved log %q: %d chunks", fullID, res.Chunks)
	if res.Embedded > 0 {
		fmt.Fprintf(stdout, ", %d embedded", res.Embedded)
	}
	fmt.Fprintln(stdout)
	return 0
}

func runLogList(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("log list", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", ".", "project directory")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	root, cfg, err := locateProject(*dir)
	if err != nil {
		fmt.Fprintf(stderr, "docsorg log list: %v\n", err)
		return 1
	}
	svc, db, err := openKB(root, cfg)
	if err != nil {
		fmt.Fprintf(stderr, "docsorg log list: %v\n", err)
		return 1
	}
	defer db.Close()

	docs, err := svc.List()
	if err != nil {
		fmt.Fprintf(stderr, "docsorg log list: %v\n", err)
		return 1
	}
	count := 0
	for _, d := range docs {
		if d.Kind != kbase.KindLogs {
			continue
		}
		count++
		title := d.Title
		if title == "" {
			title = "(no title)"
		}
		fmt.Fprintf(stdout, "%-36s %6d chars  %s\n", d.ID, d.Size, title)
	}
	if count == 0 {
		fmt.Fprintln(stdout, "No logs.")
	}
	return 0
}
