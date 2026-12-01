package cli

import (
	"flag"
	"fmt"
	"io"

	"docsorg/internal/config"
	"docsorg/internal/doctor"
	"docsorg/internal/repository"
)

func runDoctor(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", ".", "project directory")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	root, ok := repository.FindDocsOrg(*dir)
	if !ok {
		fmt.Fprintf(stderr, "docsorg doctor: no %s directory found from %s\n", config.DirName, *dir)
		return 1
	}

	checks := doctor.Run(root)
	failed := false
	for _, c := range checks {
		status := "OK  "
		switch c.Status {
		case doctor.Warn:
			status = "WARN"
		case doctor.Fail:
			status = "FAIL"
			failed = true
		}
		fmt.Fprintf(stdout, "[%s] %-12s %s\n", status, c.Name, c.Detail)
	}
	if failed {
		return 1
	}
	return 0
}
