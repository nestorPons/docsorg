// Package cli implements the DocsOrg command-line interface.
package cli

import (
	"fmt"
	"io"
)

// Version is the DocsOrg release version.
const Version = "0.7.0"

// Run executes the CLI with the given arguments and returns the process
// exit code. stdout and stderr allow tests and embedding.
func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printUsage(stderr)
		return 2
	}
	switch args[0] {
	case "init":
		return runInit(args[1:], stdout, stderr)
	case "scan":
		return runScan(args[1:], stdout, stderr)
	case "index":
		return runIndex(args[1:], stdout, stderr)
	case "update":
		return runUpdate(args[1:], stdout, stderr)
	case "doc":
		return runDoc(args[1:], stdout, stderr)
	case "log":
		return runLog(args[1:], stdout, stderr)
	case "import":
		return runImport(args[1:], stdout, stderr)
	case "search":
		return runSearch(args[1:], stdout, stderr)
	case "status":
		return runStatus(args[1:], stdout, stderr)
	case "doctor":
		return runDoctor(args[1:], stdout, stderr)
	case "rebuild":
		return runRebuild(args[1:], stdout, stderr)
	case "mcp":
		return runMCP(args[1:], stdout, stderr)
	case "version", "--version", "-v":
		fmt.Fprintf(stdout, "docsorg %s\n", Version)
		return 0
	case "help", "--help", "-h":
		printUsage(stdout)
		return 0
	default:
		fmt.Fprintf(stderr, "docsorg: unknown command %q\n\n", args[0])
		printUsage(stderr)
		return 2
	}
}

func printUsage(w io.Writer) {
	fmt.Fprintf(w, `DocsOrg — sistema agéntico para organizar la documentación.

Usage:
  docsorg <command> [flags]

Commands:
  init      Create the .docsorg structure and the knowledge database
  scan      Inventory files and detect changes (no indexing)
  index     Derive indexes from documents and code symbols
  update    Alias of index
  doc       Manage documents stored in the database (list|show|set|rm)
  log       Record work logs in the database (add|list)
  import    Import existing Markdown files into the database
  search    Search the indexed knowledge
  status    Show the state of the knowledge base
  doctor    Check configuration and dependencies (read-only)
  rebuild   Rebuild all indexes from the sources
  mcp       Start the read-only MCP server over stdio
  version   Print the version
  help      Show this help

Flags for init:
  -dir string         Project directory (default ".")
  -name string        Project name (default: directory name)
  -description string Project description
  -force              Reinitialize even if already initialized
  -no-readme          Do not add the DocsOrg notice to README.md
  -no-opencode        Do not register the docsorg MCP server in opencode.json

Flags for import:
  -consume            Delete each source file after a successful import
  -dry-run            Show what would be imported without writing/deleting

Flags for the other commands:
  -dir string         Project directory (default ".")
  -limit int          (search only) maximum results
`)
}
