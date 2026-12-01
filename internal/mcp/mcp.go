// Package mcp exposes the DocsOrg knowledge base through a Model Context
// Protocol (MCP) server over stdio.
package mcp

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"docsorg/internal/config"
	"docsorg/internal/embedding"
	"docsorg/internal/kbase"
	"docsorg/internal/retriever"
	"docsorg/internal/storage"
)

const protocolVersion = "2024-11-05"

// Server is an MCP server backed by a project's knowledge base.
type Server struct {
	Root     string
	Config   config.Config
	Store    *storage.Store
	KB       *kbase.Service
	Provider embedding.Provider
	Version  string
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// Serve reads JSON-RPC requests from r and writes responses to w.
func (s *Server) Serve(r io.Reader, w io.Writer) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	enc := json.NewEncoder(w)
	for sc.Scan() {
		line := sc.Bytes()
		if len(strings.TrimSpace(string(line))) == 0 {
			continue
		}
		var req rpcRequest
		if err := json.Unmarshal(line, &req); err != nil {
			if err := enc.Encode(errorResponse(nil, -32700, "parse error")); err != nil {
				return err
			}
			continue
		}
		if len(req.ID) == 0 {
			continue // notification
		}
		if err := enc.Encode(s.handle(req)); err != nil {
			return err
		}
	}
	return sc.Err()
}

func (s *Server) handle(req rpcRequest) rpcResponse {
	switch req.Method {
	case "initialize":
		return s.initialize(req)
	case "ping":
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{}}
	case "tools/list":
		return s.toolsList(req)
	case "tools/call":
		return s.toolsCall(req)
	default:
		return errorResponse(req.ID, -32601, "method not found: "+req.Method)
	}
}

func (s *Server) initialize(req rpcRequest) rpcResponse {
	return rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{
		"protocolVersion": protocolVersion,
		"capabilities":    map[string]any{"tools": map[string]any{}},
		"serverInfo":      map[string]any{"name": "docsorg", "version": s.Version},
	}}
}

func (s *Server) toolsList(req rpcRequest) rpcResponse {
	tools := []map[string]any{
		toolDef("search_knowledge", "Search the knowledge base (textual, or hybrid when embeddings are enabled).",
			objSchema{
				"query": prop("string", "Free-text query"),
				"limit": prop("integer", "Maximum results"),
				"path":  prop("string", "Optional document id prefix filter"),
				"kind":  prop("string", "Optional document kind filter"),
			},
			[]string{"query"}),
		toolDef("list_documents", "List the documents with their sections and size. Use this before reading.",
			objSchema{}, nil),
		toolDef("get_document", "Return a document stored in the database by id, or a project file by path.",
			objSchema{"path": prop("string", "Document id or relative file path")},
			[]string{"path"}),
		toolDef("get_section", "Return only one section of a document.",
			objSchema{
				"path":    prop("string", "Document id"),
				"section": prop("string", "Section path, e.g. 'Arquitectura > Componentes'"),
			},
			[]string{"path", "section"}),
		toolDef("get_symbol", "Return indexed code symbols matching a name and optional path.",
			objSchema{"name": prop("string", "Symbol name, partial match"), "path": prop("string", "Optional file path filter")},
			[]string{"name"}),
		toolDef("get_project_overview", "Return a concise structural overview of the project.",
			objSchema{}, nil),
		toolDef("get_related_context", "Return context related to a file (its symbols or document sections).",
			objSchema{"path": prop("string", "Document id or relative file path")},
			[]string{"path"}),
		toolDef("write_document", "Create or update a document in the knowledge base.",
			objSchema{
				"path":    prop("string", "Document id"),
				"content": prop("string", "Markdown content"),
				"title":   prop("string", "Optional title"),
				"kind":    prop("string", "Optional kind"),
				"state":   prop("string", "Optional state"),
			},
			[]string{"path", "content"}),
		toolDef("write_log", "Record a work/change log in the knowledge base (kind 'logs').",
			objSchema{
				"content": prop("string", "Log content (Markdown)"),
				"title":   prop("string", "Optional title"),
				"id":      prop("string", "Optional id slug (default: timestamp)"),
				"state":   prop("string", "Optional state (default: implemented)"),
			},
			[]string{"content"}),
		toolDef("delete_document", "Delete a document from the knowledge base.",
			objSchema{"path": prop("string", "Document id")},
			[]string{"path"}),
	}
	return rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{"tools": tools}}
}

func (s *Server) toolsCall(req rpcRequest) rpcResponse {
	var params struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return errorResponse(req.ID, -32602, "invalid params")
	}
	text, err := s.callTool(params.Name, params.Arguments)
	if err != nil {
		return errorResponse(req.ID, -32000, err.Error())
	}
	return rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{
		"content": []map[string]any{{"type": "text", "text": text}},
		"isError": false,
	}}
}

func (s *Server) callTool(name string, args json.RawMessage) (string, error) {
	switch name {
	case "search_knowledge":
		var a struct {
			Query string `json:"query"`
			Limit int    `json:"limit"`
			Path  string `json:"path"`
			Kind  string `json:"kind"`
		}
		if err := json.Unmarshal(args, &a); err != nil {
			return "", err
		}
		if strings.TrimSpace(a.Query) == "" {
			return "", errors.New("query is required")
		}
		limit := a.Limit
		if limit <= 0 {
			limit = s.Config.Limits.MaxFragments
		}
		res, err := retriever.Search(s.Store, a.Query, retriever.Options{
			Limit:      limit,
			PathPrefix: a.Path,
			Kind:       a.Kind,
			Provider:   s.Provider,
		})
		if err != nil {
			return "", err
		}
		return formatResults(res), nil

	case "list_documents":
		docs, err := s.KB.List()
		if err != nil {
			return "", err
		}
		if len(docs) == 0 {
			return "No documents.", nil
		}
		var b strings.Builder
		for _, d := range docs {
			title := d.Title
			if title == "" {
				title = "(no title)"
			}
			fmt.Fprintf(&b, "%s  |  %s  |  %d chars, %d sections\n", d.ID, title, d.Size, len(d.Sections))
			for _, sec := range d.Sections {
				if sec == "" {
					continue
				}
				fmt.Fprintf(&b, "    - %s\n", sec)
			}
		}
		return b.String(), nil

	case "get_document":
		var a struct {
			Path string `json:"path"`
		}
		if err := json.Unmarshal(args, &a); err != nil {
			return "", err
		}
		if strings.TrimSpace(a.Path) == "" {
			return "", errors.New("path is required")
		}
		if doc, ok, err := s.KB.Get(a.Path); err != nil {
			return "", err
		} else if ok {
			return doc.Content, nil
		}
		return s.readFile(a.Path)

	case "get_section":
		var a struct {
			Path    string `json:"path"`
			Section string `json:"section"`
		}
		if err := json.Unmarshal(args, &a); err != nil {
			return "", err
		}
		return s.getSection(a.Path, a.Section)

	case "get_symbol":
		var a struct {
			Name string `json:"name"`
			Path string `json:"path"`
		}
		if err := json.Unmarshal(args, &a); err != nil {
			return "", err
		}
		return s.findSymbol(a.Name, a.Path)

	case "get_project_overview":
		return s.overview()

	case "get_related_context":
		var a struct {
			Path string `json:"path"`
		}
		if err := json.Unmarshal(args, &a); err != nil {
			return "", err
		}
		return s.relatedContext(a.Path)

	case "write_document":
		var a struct {
			Path    string `json:"path"`
			Content string `json:"content"`
			Title   string `json:"title"`
			Kind    string `json:"kind"`
			State   string `json:"state"`
		}
		if err := json.Unmarshal(args, &a); err != nil {
			return "", err
		}
		if strings.TrimSpace(a.Path) == "" {
			return "", errors.New("path is required")
		}
		res, err := s.KB.Write(storage.StoredDocument{
			ID:      a.Path,
			Title:   a.Title,
			Kind:    a.Kind,
			State:   a.State,
			Content: a.Content,
		})
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("Saved %q: %d chunks, %d embedded.", a.Path, res.Chunks, res.Embedded), nil

	case "write_log":
		var a struct {
			Content string `json:"content"`
			Title   string `json:"title"`
			ID      string `json:"id"`
			State   string `json:"state"`
		}
		if err := json.Unmarshal(args, &a); err != nil {
			return "", err
		}
		if strings.TrimSpace(a.Content) == "" {
			return "", errors.New("content is required")
		}
		idPart := strings.TrimSpace(a.ID)
		if idPart == "" {
			idPart = time.Now().UTC().Format("2006-01-02-150405")
		}
		idPart = strings.TrimPrefix(idPart, kbase.KindLogs+"/")
		idPart = strings.TrimPrefix(idPart, "/")
		fullID := kbase.KindLogs + "/" + idPart
		state := a.State
		if state == "" {
			state = "implemented"
		}
		res, err := s.KB.Write(storage.StoredDocument{
			ID:      fullID,
			Title:   a.Title,
			Kind:    kbase.KindLogs,
			State:   state,
			Content: a.Content,
		})
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("Saved log %q: %d chunks, %d embedded.", fullID, res.Chunks, res.Embedded), nil

	case "delete_document":
		var a struct {
			Path string `json:"path"`
		}
		if err := json.Unmarshal(args, &a); err != nil {
			return "", err
		}
		if strings.TrimSpace(a.Path) == "" {
			return "", errors.New("path is required")
		}
		if _, ok, err := s.KB.Get(a.Path); err != nil {
			return "", err
		} else if !ok {
			return "", fmt.Errorf("document %q not found", a.Path)
		}
		if err := s.KB.Delete(a.Path); err != nil {
			return "", err
		}
		return fmt.Sprintf("Deleted %q.", a.Path), nil

	default:
		return "", fmt.Errorf("unknown tool %q", name)
	}
}

func (s *Server) getSection(id, section string) (string, error) {
	if strings.TrimSpace(id) == "" || strings.TrimSpace(section) == "" {
		return "", errors.New("path and section are required")
	}
	chunks, err := s.KB.Section(id, section)
	if err != nil {
		return "", err
	}
	if len(chunks) == 0 {
		return fmt.Sprintf("Section %q not found in %q. Use list_documents to see available sections.", section, id), nil
	}
	var b strings.Builder
	for i, c := range chunks {
		if i > 0 {
			b.WriteString("\n")
		}
		b.WriteString(c.Text)
		b.WriteString("\n")
	}
	return b.String(), nil
}

func (s *Server) readFile(path string) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", errors.New("path is required")
	}
	full, err := s.resolvePath(path)
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(full)
	if err != nil {
		return "", err
	}
	if len(data) > 200*1024 {
		data = data[:200*1024]
	}
	return string(data), nil
}

func (s *Server) findSymbol(name, path string) (string, error) {
	if strings.TrimSpace(name) == "" && strings.TrimSpace(path) == "" {
		return "", errors.New("name or path is required")
	}
	recs, err := s.Store.FindSymbols(name, path, 50)
	if err != nil {
		return "", err
	}
	if len(recs) == 0 {
		return "No symbols found.", nil
	}
	var b strings.Builder
	for _, r := range recs {
		fmt.Fprintf(&b, "%s:%d  %s %s", r.Path, r.Line, r.Kind, r.Name)
		if r.Parent != "" {
			fmt.Fprintf(&b, " (method of %s)", r.Parent)
		}
		b.WriteString("\n")
		if r.Detail != "" {
			fmt.Fprintf(&b, "  %s\n", r.Detail)
		}
	}
	return b.String(), nil
}

func (s *Server) overview() (string, error) {
	docs, err := s.Store.DocumentCount()
	if err != nil {
		return "", err
	}
	chunks, err := s.Store.ChunkCount()
	if err != nil {
		return "", err
	}
	symbols, err := s.Store.SymbolCount()
	if err != nil {
		return "", err
	}
	langs, err := s.Store.LanguageCounts()
	if err != nil {
		return "", err
	}

	var b strings.Builder
	fmt.Fprintf(&b, "Project: %s\n", s.Config.Project.Name)
	fmt.Fprintf(&b, "Documents: %d\n", docs)
	fmt.Fprintf(&b, "Chunks: %d\n", chunks)
	fmt.Fprintf(&b, "Symbols: %d\n", symbols)
	if len(langs) > 0 {
		b.WriteString("Symbol languages:\n")
		for lang, n := range langs {
			fmt.Fprintf(&b, "  %s: %d\n", lang, n)
		}
	}
	return b.String(), nil
}

func (s *Server) relatedContext(path string) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", errors.New("path is required")
	}
	var b strings.Builder
	if chunks, err := s.Store.DocumentChunks(path); err == nil && len(chunks) > 0 {
		b.WriteString("Document sections:\n")
		for _, c := range chunks {
			label := c.Section
			if label == "" {
				label = "(top)"
			}
			fmt.Fprintf(&b, "  - %s\n", label)
		}
	}
	if syms, err := s.Store.FindSymbols("", path, 50); err == nil && len(syms) > 0 {
		b.WriteString("Symbols:\n")
		for _, r := range syms {
			fmt.Fprintf(&b, "  %d %s %s\n", r.Line, r.Kind, r.Name)
		}
	}
	if b.Len() == 0 {
		return "No related context found.", nil
	}
	return b.String(), nil
}

// resolvePath maps a relative path to an absolute path inside the root,
// rejecting paths that escape the project.
func (s *Server) resolvePath(path string) (string, error) {
	clean := filepath.Clean(filepath.FromSlash(path))
	if filepath.IsAbs(clean) {
		return "", errors.New("absolute paths are not allowed")
	}
	full := filepath.Join(s.Root, clean)
	rel, err := filepath.Rel(s.Root, full)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", errors.New("path is outside the project")
	}
	return full, nil
}

func formatResults(res []retriever.Result) string {
	if len(res) == 0 {
		return "No results."
	}
	var b strings.Builder
	for i, r := range res {
		fmt.Fprintf(&b, "%d. %s", i+1, r.Path)
		if r.Section != "" {
			fmt.Fprintf(&b, " — %s", r.Section)
		}
		fmt.Fprintf(&b, "\n   %s\n", r.Snippet)
	}
	return b.String()
}

type objSchema map[string]any

func prop(t, desc string) map[string]any {
	return map[string]any{"type": t, "description": desc}
}

func toolDef(name, desc string, schema objSchema, required []string) map[string]any {
	s := map[string]any{
		"type":       "object",
		"properties": schema,
	}
	if len(required) > 0 {
		s["required"] = required
	}
	return map[string]any{"name": name, "description": desc, "inputSchema": s}
}

func errorResponse(id json.RawMessage, code int, msg string) rpcResponse {
	if id == nil {
		id = json.RawMessage("null")
	}
	return rpcResponse{JSONRPC: "2.0", ID: id, Error: &rpcError{Code: code, Message: msg}}
}
