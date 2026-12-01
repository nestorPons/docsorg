package storage

import (
	"database/sql"
	"encoding/binary"
	"fmt"
	"math"
	"time"
)

// Store provides typed data access for documents, chunks, symbols and
// embeddings, keeping the FTS5 index in sync with the content tables.
type Store struct {
	db *sql.DB
}

// NewStore wraps an open database.
func NewStore(db *DB) *Store { return &Store{db: db.DB} }

// DB exposes the underlying *sql.DB for custom queries.
func (s *Store) DB() *sql.DB { return s.db }

// Chunk is a recoverable fragment to persist.
type Chunk struct {
	Section string
	Seq     int
	Text    string
	Hash    string
}

// Symbol is a structural element detected in a source file.
type Symbol struct {
	Path     string
	Name     string
	Kind     string
	Language string
	Parent   string
	Detail   string
	Line     int
}

// SymbolRecord is a symbol read from the database.
type SymbolRecord struct {
	Path     string
	Name     string
	Kind     string
	Language string
	Parent   string
	Detail   string
	Line     int
}

// EmbeddingMeta identifies the model that produced a vector.
type EmbeddingMeta struct {
	Provider string
	Model    string
	Version  string
	Dim      int
}

// Embedding is a vector for a single chunk.
type Embedding struct {
	ChunkID int64
	Vector  []float32
}

// EmbeddingRecord is an embedding joined with its chunk references.
type EmbeddingRecord struct {
	ChunkID int64
	Path    string
	Kind    string
	Section string
	Text    string
	Vector  []float32
}

// ChunkRef is a minimal chunk reference used for re-embedding.
type ChunkRef struct {
	ID   int64
	Text string
}

// StoredDocument is a documentation unit whose content lives in the
// database (DB-first model).
type StoredDocument struct {
	ID       string
	Title    string
	Kind     string
	State    string
	Language string
	Content  string
	Hash     string
}

// DocumentSummary is a lightweight catalog entry for a document.
type DocumentSummary struct {
	ID       string
	Title    string
	Kind     string
	State    string
	Language string
	Size     int
	Sections []string
}

func nowUTC() string { return time.Now().UTC().Format(time.RFC3339) }

// DocumentHashes returns the content hash of every indexed document,
// keyed by document id (the relative path).
func (s *Store) DocumentHashes() (map[string]string, error) {
	rows, err := s.db.Query(`SELECT id, content_hash FROM documents`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var id, h string
		if err := rows.Scan(&id, &h); err != nil {
			return nil, err
		}
		out[id] = h
	}
	return out, rows.Err()
}

// UpsertDocument inserts or updates a document row. id doubles as the
// relative path.
func (s *Store) UpsertDocument(id, kind, state, language, hash string) error {
	_, err := s.db.Exec(`
		INSERT INTO documents (id, path, kind, state, language, content_hash, indexed_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			path = excluded.path,
			kind = excluded.kind,
			state = excluded.state,
			language = excluded.language,
			content_hash = excluded.content_hash,
			indexed_at = excluded.indexed_at`,
		id, id, kind, state, language, hash, nowUTC())
	return err
}

// ReplaceChunks deletes the existing chunks of a document and inserts the
// given ones, keeping the FTS index in sync. It returns the new chunk ids.
func (s *Store) ReplaceChunks(docID string, chunks []Chunk) ([]int64, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	ids, err := replaceChunksTx(tx, docID, chunks)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return ids, nil
}

// WriteDocument upserts a document's content and replaces its chunks in a
// single transaction. It returns the new chunk ids.
func (s *Store) WriteDocument(doc StoredDocument, chunks []Chunk) ([]int64, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`
		INSERT INTO documents (id, path, kind, state, language, title, content, content_hash, indexed_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			path = excluded.path,
			kind = excluded.kind,
			state = excluded.state,
			language = excluded.language,
			title = excluded.title,
			content = excluded.content,
			content_hash = excluded.content_hash,
			indexed_at = excluded.indexed_at`,
		doc.ID, doc.ID, doc.Kind, doc.State, doc.Language, doc.Title, doc.Content, doc.Hash, nowUTC()); err != nil {
		return nil, err
	}

	ids, err := replaceChunksTx(tx, doc.ID, chunks)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return ids, nil
}

func replaceChunksTx(tx *sql.Tx, docID string, chunks []Chunk) ([]int64, error) {
	ids, err := chunkIDs(tx, docID)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		if _, err := tx.Exec(`DELETE FROM chunks_fts WHERE rowid = ?`, id); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(`DELETE FROM embeddings WHERE chunk_id = ?`, id); err != nil {
			return nil, err
		}
	}
	if _, err := tx.Exec(`DELETE FROM chunks WHERE document_id = ?`, docID); err != nil {
		return nil, err
	}

	newIDs := make([]int64, 0, len(chunks))
	for _, c := range chunks {
		res, err := tx.Exec(`
			INSERT INTO chunks (document_id, section, seq, text, hash, indexed_at)
			VALUES (?, ?, ?, ?, ?, ?)`,
			docID, c.Section, c.Seq, c.Text, c.Hash, nowUTC())
		if err != nil {
			return nil, err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return nil, err
		}
		if _, err := tx.Exec(`INSERT INTO chunks_fts (rowid, text) VALUES (?, ?)`, id, c.Text); err != nil {
			return nil, err
		}
		newIDs = append(newIDs, id)
	}
	return newIDs, nil
}

// DeleteDocument removes a document and its chunks and FTS entries.
// Embeddings are removed by the foreign key cascade.
func (s *Store) DeleteDocument(id string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	ids, err := chunkIDs(tx, id)
	if err != nil {
		return err
	}
	for _, cid := range ids {
		if _, err := tx.Exec(`DELETE FROM chunks_fts WHERE rowid = ?`, cid); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM embeddings WHERE chunk_id = ?`, cid); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`DELETE FROM chunks WHERE document_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM documents WHERE id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// ClearAll removes all indexed content.
func (s *Store) ClearAll() error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, stmt := range []string{
		`DELETE FROM chunks_fts`,
		`DELETE FROM chunks`,
		`DELETE FROM documents`,
		`DELETE FROM embeddings`,
		`DELETE FROM symbols`,
	} {
		if _, err := tx.Exec(stmt); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ClearDerived removes derived data (chunks, FTS, embeddings and symbols)
// while keeping the stored documents and their content. It is used to
// rebuild the indexes from the sources.
func (s *Store) ClearDerived() error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, stmt := range []string{
		`DELETE FROM chunks_fts`,
		`DELETE FROM chunks`,
		`DELETE FROM embeddings`,
		`DELETE FROM symbols`,
	} {
		if _, err := tx.Exec(stmt); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ClearSymbols removes all indexed code symbols.
func (s *Store) ClearSymbols() error {
	_, err := s.db.Exec(`DELETE FROM symbols`)
	return err
}

// DocumentCount returns the number of indexed documents.
func (s *Store) DocumentCount() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM documents`).Scan(&n)
	return n, err
}

// ChunkCount returns the number of indexed chunks.
func (s *Store) ChunkCount() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM chunks`).Scan(&n)
	return n, err
}

// SymbolCount returns the number of indexed symbols.
func (s *Store) SymbolCount() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM symbols`).Scan(&n)
	return n, err
}

// LanguageCounts returns the number of symbols per language.
func (s *Store) LanguageCounts() (map[string]int, error) {
	rows, err := s.db.Query(`SELECT COALESCE(language, ''), COUNT(*) FROM symbols GROUP BY language`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var lang string
		var n int
		if err := rows.Scan(&lang, &n); err != nil {
			return nil, err
		}
		if lang != "" {
			out[lang] = n
		}
	}
	return out, rows.Err()
}

// GetDocument returns a stored document by id.
func (s *Store) GetDocument(id string) (StoredDocument, bool, error) {
	var d StoredDocument
	var title, kind, state, language, content, hash sql.NullString
	err := s.db.QueryRow(`
		SELECT id, COALESCE(title,''), COALESCE(kind,''), COALESCE(state,''),
		       COALESCE(language,''), COALESCE(content,''), COALESCE(content_hash,'')
		FROM documents WHERE id = ?`, id).
		Scan(&d.ID, &title, &kind, &state, &language, &content, &hash)
	if err == sql.ErrNoRows {
		return StoredDocument{}, false, nil
	}
	if err != nil {
		return StoredDocument{}, false, err
	}
	d.Title = title.String
	d.Kind = kind.String
	d.State = state.String
	d.Language = language.String
	d.Content = content.String
	d.Hash = hash.String
	return d, true, nil
}

// AllStoredDocuments returns every document with its content, ordered by
// id. Used to rebuild the derived indexes.
func (s *Store) AllStoredDocuments() ([]StoredDocument, error) {
	rows, err := s.db.Query(`
		SELECT id, COALESCE(title,''), COALESCE(kind,''), COALESCE(state,''),
		       COALESCE(language,''), COALESCE(content,''), COALESCE(content_hash,'')
		FROM documents ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredDocument
	for rows.Next() {
		var d StoredDocument
		if err := rows.Scan(&d.ID, &d.Title, &d.Kind, &d.State, &d.Language, &d.Content, &d.Hash); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// ListDocuments returns a lightweight catalog with the sections of each
// document.
func (s *Store) ListDocuments() ([]DocumentSummary, error) {
	rows, err := s.db.Query(`
		SELECT id, COALESCE(title,''), COALESCE(kind,''), COALESCE(state,''),
		       COALESCE(language,''), COALESCE(LENGTH(content), 0)
		FROM documents ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	docs := []DocumentSummary{}
	index := map[string]int{}
	for rows.Next() {
		var d DocumentSummary
		if err := rows.Scan(&d.ID, &d.Title, &d.Kind, &d.State, &d.Language, &d.Size); err != nil {
			return nil, err
		}
		index[d.ID] = len(docs)
		docs = append(docs, d)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	srows, err := s.db.Query(`
		SELECT document_id, COALESCE(section, ''), MIN(seq)
		FROM chunks GROUP BY document_id, section
		ORDER BY document_id, MIN(seq)`)
	if err != nil {
		return nil, err
	}
	defer srows.Close()
	for srows.Next() {
		var docID, section string
		var seq int
		if err := srows.Scan(&docID, &section, &seq); err != nil {
			return nil, err
		}
		if i, ok := index[docID]; ok {
			docs[i].Sections = append(docs[i].Sections, section)
		}
	}
	return docs, srows.Err()
}

// DocumentSections returns the distinct sections of a document in order.
func (s *Store) DocumentSections(docID string) ([]string, error) {
	rows, err := s.db.Query(`
		SELECT COALESCE(section, '') FROM chunks
		WHERE document_id = ?
		GROUP BY section ORDER BY MIN(seq)`, docID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var section string
		if err := rows.Scan(&section); err != nil {
			return nil, err
		}
		out = append(out, section)
	}
	return out, rows.Err()
}

// SectionChunks returns the chunks of a specific section of a document.
func (s *Store) SectionChunks(docID, section string) ([]Chunk, error) {
	rows, err := s.db.Query(`
		SELECT section, seq, text, hash FROM chunks
		WHERE document_id = ? AND COALESCE(section, '') = ?
		ORDER BY seq`, docID, section)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Chunk
	for rows.Next() {
		var c Chunk
		if err := rows.Scan(&c.Section, &c.Seq, &c.Text, &c.Hash); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// LastIndexedAt returns the most recent index timestamp, or "".
func (s *Store) LastIndexedAt() (string, error) {
	var ts sql.NullString
	err := s.db.QueryRow(`SELECT MAX(indexed_at) FROM documents`).Scan(&ts)
	return ts.String, err
}

// ReplaceSymbols deletes the symbols of a path and inserts the given ones.
func (s *Store) ReplaceSymbols(path, language string, syms []Symbol) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM symbols WHERE path = ?`, path); err != nil {
		return err
	}
	for _, sym := range syms {
		id := fmt.Sprintf("%s::%s::%d", path, sym.Name, sym.Line)
		if _, err := tx.Exec(`
			INSERT INTO symbols (id, path, name, kind, language, parent, detail, line)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			id, sym.Path, sym.Name, sym.Kind, language, sym.Parent, sym.Detail, sym.Line); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// DeleteSymbols removes the symbols of a path.
func (s *Store) DeleteSymbols(path string) error {
	_, err := s.db.Exec(`DELETE FROM symbols WHERE path = ?`, path)
	return err
}

// AllSymbols returns every indexed symbol ordered by path and line.
func (s *Store) AllSymbols() ([]SymbolRecord, error) {
	rows, err := s.db.Query(`SELECT path, name, kind, language, parent, detail, line FROM symbols ORDER BY path, line, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SymbolRecord
	for rows.Next() {
		var r SymbolRecord
		var parent, detail sql.NullString
		var line sql.NullInt64
		if err := rows.Scan(&r.Path, &r.Name, &r.Kind, &r.Language, &parent, &detail, &line); err != nil {
			return nil, err
		}
		r.Parent = parent.String
		r.Detail = detail.String
		r.Line = int(line.Int64)
		out = append(out, r)
	}
	return out, rows.Err()
}

// ReplaceEmbeddings upserts the given chunk vectors under a model.
func (s *Store) ReplaceEmbeddings(meta EmbeddingMeta, recs []Embedding) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, r := range recs {
		if _, err := tx.Exec(`DELETE FROM embeddings WHERE chunk_id = ?`, r.ChunkID); err != nil {
			return err
		}
		if _, err := tx.Exec(`
			INSERT INTO embeddings (chunk_id, provider, model, version, dim, vector)
			VALUES (?, ?, ?, ?, ?, ?)`,
			r.ChunkID, meta.Provider, meta.Model, meta.Version, meta.Dim, floatsToBytes(r.Vector)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ClearEmbeddings removes all stored vectors.
func (s *Store) ClearEmbeddings() error {
	_, err := s.db.Exec(`DELETE FROM embeddings`)
	return err
}

// AllEmbeddings returns every stored vector joined with its references.
func (s *Store) AllEmbeddings() ([]EmbeddingRecord, error) {
	rows, err := s.db.Query(`
		SELECT e.chunk_id, d.path, COALESCE(d.kind, ''), c.section, c.text, e.vector
		FROM embeddings e
		JOIN chunks c ON c.id = e.chunk_id
		JOIN documents d ON d.id = c.document_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []EmbeddingRecord
	for rows.Next() {
		var r EmbeddingRecord
		var section sql.NullString
		var blob []byte
		if err := rows.Scan(&r.ChunkID, &r.Path, &r.Kind, &section, &r.Text, &blob); err != nil {
			return nil, err
		}
		r.Section = section.String
		r.Vector = bytesToFloats(blob)
		out = append(out, r)
	}
	return out, rows.Err()
}

// AllChunks returns the id and text of every chunk.
func (s *Store) AllChunks() ([]ChunkRef, error) {
	rows, err := s.db.Query(`SELECT id, text FROM chunks`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ChunkRef
	for rows.Next() {
		var r ChunkRef
		if err := rows.Scan(&r.ID, &r.Text); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// GetMeta returns a stored metadata value, or "".
func (s *Store) GetMeta(key string) (string, error) {
	var v sql.NullString
	err := s.db.QueryRow(`SELECT value FROM meta WHERE key = ?`, key).Scan(&v)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return v.String, nil
}

// FindSymbols returns symbols matching name and path (LIKE, optional).
func (s *Store) FindSymbols(name, path string, limit int) ([]SymbolRecord, error) {
	if limit <= 0 {
		limit = 50
	}
	q := `SELECT path, name, kind, language, parent, detail, line FROM symbols WHERE 1=1`
	var args []any
	if name != "" {
		q += ` AND name LIKE ?`
		args = append(args, "%"+name+"%")
	}
	if path != "" {
		q += ` AND path LIKE ?`
		args = append(args, "%"+path+"%")
	}
	q += ` ORDER BY path, line, name LIMIT ?`
	args = append(args, limit)

	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SymbolRecord
	for rows.Next() {
		var r SymbolRecord
		var parent, detail sql.NullString
		var line sql.NullInt64
		if err := rows.Scan(&r.Path, &r.Name, &r.Kind, &r.Language, &parent, &detail, &line); err != nil {
			return nil, err
		}
		r.Parent = parent.String
		r.Detail = detail.String
		r.Line = int(line.Int64)
		out = append(out, r)
	}
	return out, rows.Err()
}

// DocumentChunks returns the chunks of a document ordered by sequence.
func (s *Store) DocumentChunks(docID string) ([]Chunk, error) {
	rows, err := s.db.Query(`SELECT section, seq, text, hash FROM chunks WHERE document_id = ? ORDER BY seq`, docID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Chunk
	for rows.Next() {
		var c Chunk
		if err := rows.Scan(&c.Section, &c.Seq, &c.Text, &c.Hash); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// SchemaVersion returns the highest applied migration version, or 0.
func (s *Store) SchemaVersion() (int, error) {
	var v sql.NullInt64
	err := s.db.QueryRow(`SELECT MAX(version) FROM schema_migrations`).Scan(&v)
	return int(v.Int64), err
}

// OrphanChunks returns the number of chunks whose document is missing.
func (s *Store) OrphanChunks() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM chunks c WHERE NOT EXISTS (SELECT 1 FROM documents d WHERE d.id = c.document_id)`).Scan(&n)
	return n, err
}

// OrphanEmbeddings returns the number of embeddings whose chunk is missing.
func (s *Store) OrphanEmbeddings() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM embeddings e WHERE NOT EXISTS (SELECT 1 FROM chunks c WHERE c.id = e.chunk_id)`).Scan(&n)
	return n, err
}

// SetMeta stores a metadata value.
func (s *Store) SetMeta(key, value string) error {
	_, err := s.db.Exec(`
		INSERT INTO meta (key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

func chunkIDs(tx *sql.Tx, docID string) ([]int64, error) {
	rows, err := tx.Query(`SELECT id FROM chunks WHERE document_id = ?`, docID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func floatsToBytes(v []float32) []byte {
	b := make([]byte, len(v)*4)
	for i, f := range v {
		binary.LittleEndian.PutUint32(b[i*4:], math.Float32bits(f))
	}
	return b
}

func bytesToFloats(b []byte) []float32 {
	v := make([]float32, len(b)/4)
	for i := range v {
		v[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[i*4:]))
	}
	return v
}
