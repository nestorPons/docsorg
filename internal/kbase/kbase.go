// Package kbase is the DB-first knowledge base service: it stores document
// content and derives searchable chunks and (optional) embeddings.
package kbase

import (
	"fmt"

	"docsorg/internal/chunker"
	"docsorg/internal/document"
	"docsorg/internal/embedding"
	"docsorg/internal/storage"
)

// KindLogs is the document kind used for work/change logs.
const KindLogs = "logs"

// Service writes and reads documentation stored in SQLite.
type Service struct {
	Store            *storage.Store
	Provider         embedding.Provider
	MaxFragmentChars int
}

// Result summarizes a write operation.
type Result struct {
	Chunks   int
	Embedded int
}

// Write upserts a document's content and re-derives its chunks and vectors.
func (s *Service) Write(doc storage.StoredDocument) (Result, error) {
	content := document.Normalize(doc.Content)
	doc.Content = content
	if doc.Hash == "" {
		doc.Hash = document.Hash(content)
	}
	if doc.Kind == "" {
		doc.Kind = document.KindMarkdown
	}
	if doc.State == "" {
		doc.State = "unknown"
	}
	if doc.Language == "" {
		doc.Language = "Markdown"
	}
	if doc.Title == "" {
		doc.Title = document.ExtractTitle(content)
	}

	max := s.MaxFragmentChars
	if max <= 0 {
		max = 2000
	}
	chunks := chunker.Split(content, max)
	recs := make([]storage.Chunk, 0, len(chunks))
	for _, c := range chunks {
		recs = append(recs, storage.Chunk{
			Section: c.Section,
			Seq:     c.Seq,
			Text:    c.Text,
			Hash:    document.Hash(c.Text),
		})
	}

	ids, err := s.Store.WriteDocument(doc, recs)
	if err != nil {
		return Result{}, err
	}
	res := Result{Chunks: len(recs)}

	if s.Provider != nil {
		meta := s.Meta()
		embRecs := make([]storage.Embedding, 0, len(chunks))
		for i, c := range chunks {
			v, err := s.Provider.Embed(c.Text)
			if err != nil {
				return Result{}, err
			}
			embRecs = append(embRecs, storage.Embedding{ChunkID: ids[i], Vector: v})
		}
		if err := s.Store.ReplaceEmbeddings(meta, embRecs); err != nil {
			return Result{}, err
		}
		if err := s.Store.SetMeta("embedding.signature", s.Signature()); err != nil {
			return Result{}, err
		}
		res.Embedded = len(embRecs)
	}
	return res, nil
}

// Meta returns the embedding metadata for the configured provider.
func (s *Service) Meta() storage.EmbeddingMeta {
	if s.Provider == nil {
		return storage.EmbeddingMeta{}
	}
	return storage.EmbeddingMeta{
		Provider: s.Provider.Name(),
		Model:    s.Provider.Model(),
		Version:  s.Provider.Version(),
		Dim:      s.Provider.Dimension(),
	}
}

// Signature returns a stable identifier of the current embedding model.
func (s *Service) Signature() string {
	if s.Provider == nil {
		return ""
	}
	return fmt.Sprintf("%s|%s|%s|%d", s.Provider.Name(), s.Provider.Model(), s.Provider.Version(), s.Provider.Dimension())
}

// Get returns a stored document by id.
func (s *Service) Get(id string) (storage.StoredDocument, bool, error) {
	return s.Store.GetDocument(id)
}

// List returns the document catalog.
func (s *Service) List() ([]storage.DocumentSummary, error) {
	return s.Store.ListDocuments()
}

// Sections returns the distinct sections of a document.
func (s *Service) Sections(id string) ([]string, error) {
	return s.Store.DocumentSections(id)
}

// Section returns the chunks of a section.
func (s *Service) Section(id, section string) ([]storage.Chunk, error) {
	return s.Store.SectionChunks(id, section)
}

// Delete removes a document and its derived data.
func (s *Service) Delete(id string) error {
	return s.Store.DeleteDocument(id)
}
