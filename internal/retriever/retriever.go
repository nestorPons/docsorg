// Package retriever implements textual and hybrid search over indexed
// chunks.
package retriever

import (
	"database/sql"
	"errors"
	"math"
	"sort"
	"strings"
	"unicode"

	"docsorg/internal/embedding"
	"docsorg/internal/storage"
)

// Result is a single search hit with its source references.
type Result struct {
	Path    string
	Section string
	Snippet string
}

// Options configures a search.
type Options struct {
	Limit      int
	PathPrefix string             // optional document id prefix filter
	Kind       string             // optional document kind filter
	Provider   embedding.Provider // nil disables vector search
}

type filter struct {
	pathPrefix string
	kind       string
}

type hit struct {
	chunkID int64
	score   float64
	result  Result
}

// Search runs a textual or hybrid search depending on the provider.
func Search(store *storage.Store, query string, opts Options) ([]Result, error) {
	f := filter{pathPrefix: opts.PathPrefix, kind: opts.Kind}
	if opts.Provider == nil {
		hits, err := textHits(store, query, limitOf(opts.Limit), f)
		if err != nil {
			return nil, err
		}
		return results(hits), nil
	}
	return hybrid(store, query, limitOf(opts.Limit), opts.Provider, f)
}

// SearchText runs a free-text FTS5 query and returns ranked results.
func SearchText(store *storage.Store, query string, limit int) ([]Result, error) {
	hits, err := textHits(store, query, limitOf(limit), filter{})
	if err != nil {
		return nil, err
	}
	return results(hits), nil
}

// SearchVector returns the chunks most similar to vector by cosine
// similarity.
func SearchVector(store *storage.Store, vector []float32, limit int) ([]Result, error) {
	hits, err := vectorHits(store, vector, limitOf(limit), filter{})
	if err != nil {
		return nil, err
	}
	return results(hits), nil
}

// SearchHybrid combines FTS5 and vector results using reciprocal rank
// fusion. When prov is nil it falls back to textual search.
func SearchHybrid(store *storage.Store, query string, limit int, prov embedding.Provider) ([]Result, error) {
	if prov == nil {
		return SearchText(store, query, limit)
	}
	return hybrid(store, query, limitOf(limit), prov, filter{})
}

func hybrid(store *storage.Store, query string, limit int, prov embedding.Provider, f filter) ([]Result, error) {
	qv, err := prov.Embed(query)
	if err != nil {
		return nil, err
	}
	th, err := textHits(store, query, limit*3, f)
	if err != nil {
		return nil, err
	}
	vh, err := vectorHits(store, qv, limit*3, f)
	if err != nil {
		return nil, err
	}

	scores := map[int64]float64{}
	best := map[int64]Result{}
	var order []int64
	add := func(h hit, rank int) {
		scores[h.chunkID] += 1.0 / (60.0 + float64(rank))
		if _, ok := best[h.chunkID]; !ok {
			best[h.chunkID] = h.result
			order = append(order, h.chunkID)
		}
	}
	for i, h := range th {
		add(h, i+1)
	}
	for i, h := range vh {
		add(h, i+1)
	}
	sort.Slice(order, func(a, b int) bool { return scores[order[a]] > scores[order[b]] })

	if limit > len(order) {
		limit = len(order)
	}
	out := make([]Result, 0, limit)
	for _, id := range order[:limit] {
		out = append(out, best[id])
	}
	return out, nil
}

func textHits(store *storage.Store, query string, limit int, f filter) ([]hit, error) {
	fq, err := BuildQuery(query)
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 20
	}

	where := "WHERE chunks_fts MATCH ?"
	args := []any{fq}
	if f.pathPrefix != "" {
		where += " AND d.path LIKE ?"
		args = append(args, f.pathPrefix+"%")
	}
	if f.kind != "" {
		where += " AND d.kind = ?"
		args = append(args, f.kind)
	}
	args = append(args, limit)

	rows, err := store.DB().Query(`
		SELECT chunks_fts.rowid, -bm25(chunks_fts), d.path, c.section,
		       snippet(chunks_fts, 0, '**', '**', '…', 24)
		FROM chunks_fts
		JOIN chunks c ON c.id = chunks_fts.rowid
		JOIN documents d ON d.id = c.document_id
		`+where+`
		ORDER BY 2 DESC
		LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []hit
	for rows.Next() {
		var h hit
		var section sql.NullString
		if err := rows.Scan(&h.chunkID, &h.score, &h.result.Path, &section, &h.result.Snippet); err != nil {
			return nil, err
		}
		h.result.Section = section.String
		out = append(out, h)
	}
	return out, rows.Err()
}

func vectorHits(store *storage.Store, vector []float32, limit int, f filter) ([]hit, error) {
	if len(vector) == 0 {
		return nil, errors.New("empty query vector")
	}
	recs, err := store.AllEmbeddings()
	if err != nil {
		return nil, err
	}
	hits := make([]hit, 0, len(recs))
	for _, r := range recs {
		if f.pathPrefix != "" && !strings.HasPrefix(r.Path, f.pathPrefix) {
			continue
		}
		if f.kind != "" && r.Kind != f.kind {
			continue
		}
		hits = append(hits, hit{
			chunkID: r.ChunkID,
			score:   cosine(vector, r.Vector),
			result:  Result{Path: r.Path, Section: r.Section, Snippet: snippetOf(r.Text)},
		})
	}
	sort.Slice(hits, func(i, j int) bool { return hits[i].score > hits[j].score })
	if limit <= 0 {
		limit = 20
	}
	if limit > len(hits) {
		limit = len(hits)
	}
	return hits[:limit], nil
}

func results(hits []hit) []Result {
	out := make([]Result, len(hits))
	for i, h := range hits {
		out[i] = h.result
	}
	return out
}

func limitOf(limit int) int {
	if limit <= 0 {
		return 20
	}
	return limit
}

func cosine(a, b []float32) float64 {
	if len(a) != len(b) || len(a) == 0 {
		return 0
	}
	var dot, na, nb float64
	for i := range a {
		dot += float64(a[i]) * float64(b[i])
		na += float64(a[i]) * float64(a[i])
		nb += float64(b[i]) * float64(b[i])
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / (math.Sqrt(na) * math.Sqrt(nb))
}

func snippetOf(text string) string {
	runes := []rune(strings.TrimSpace(text))
	if len(runes) <= 200 {
		return string(runes)
	}
	return string(runes[:200]) + "…"
}

// BuildQuery converts a free-text query into a safe FTS5 query string.
// Each word is quoted as a literal phrase and joined with OR so any
// matching term is found; bm25 ranking orders the most relevant first.
func BuildQuery(q string) (string, error) {
	words := tokenize(q)
	if len(words) == 0 {
		return "", errors.New("empty search query")
	}
	quoted := make([]string, len(words))
	for i, w := range words {
		quoted[i] = `"` + strings.ReplaceAll(w, `"`, `""`) + `"`
	}
	return strings.Join(quoted, " OR "), nil
}

func tokenize(q string) []string {
	var words []string
	var cur strings.Builder
	for _, r := range q {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			cur.WriteRune(r)
			continue
		}
		if cur.Len() > 0 {
			words = append(words, cur.String())
			cur.Reset()
		}
	}
	if cur.Len() > 0 {
		words = append(words, cur.String())
	}
	return words
}
