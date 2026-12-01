// Package embedding defines the embedding provider interface and the
// built-in local providers.
package embedding

import (
	"fmt"
	"math"
	"strings"

	"docsorg/internal/config"
)

// Provider computes fixed-size vectors for text.
type Provider interface {
	Name() string
	Model() string
	Version() string
	Dimension() int
	Embed(text string) ([]float32, error)
}

// New returns the configured provider, or nil when embeddings are
// disabled (no provider set). No model is downloaded: the built-in
// provider is deterministic and local.
func New(cfg config.Embedding) (Provider, error) {
	name := strings.TrimSpace(strings.ToLower(cfg.Provider))
	if name == "" {
		return nil, nil
	}
	switch name {
	case "hashing":
		dim := cfg.Dimension
		if dim <= 0 {
			dim = 256
		}
		return NewHashProvider(dim), nil
	default:
		return nil, fmt.Errorf("unknown embedding provider %q", cfg.Provider)
	}
}

// HashProvider is a deterministic local embedding based on feature
// hashing of tokens and bigrams. It requires no model download and is
// useful as an offline baseline for vector search.
type HashProvider struct {
	dim     int
	name    string
	model   string
	version string
}

// NewHashProvider returns a hashing provider with the given dimension.
func NewHashProvider(dim int) *HashProvider {
	return &HashProvider{dim: dim, name: "hashing", model: "feature-hashing", version: "1"}
}

func (p *HashProvider) Name() string    { return p.name }
func (p *HashProvider) Model() string   { return p.model }
func (p *HashProvider) Version() string { return p.version }
func (p *HashProvider) Dimension() int  { return p.dim }

// Embed hashes the text tokens and bigrams into a normalized vector.
func (p *HashProvider) Embed(text string) ([]float32, error) {
	vec := make([]float32, p.dim)
	tokens := strings.Fields(strings.ToLower(text))
	for _, t := range tokens {
		add(vec, t)
	}
	for i := 0; i+1 < len(tokens); i++ {
		add(vec, tokens[i]+"_"+tokens[i+1])
	}
	normalize(vec)
	return vec, nil
}

func add(vec []float32, s string) {
	h := fnv1a(s)
	idx := int(h % uint64(len(vec)))
	sign := float32(1)
	if (h>>32)&1 == 1 {
		sign = -1
	}
	vec[idx] += sign
}

func normalize(v []float32) {
	var sum float64
	for _, x := range v {
		sum += float64(x) * float64(x)
	}
	norm := math.Sqrt(sum)
	if norm == 0 {
		return
	}
	for i := range v {
		v[i] = float32(float64(v[i]) / norm)
	}
}

func fnv1a(s string) uint64 {
	const (
		offset64 = 14695981039346656037
		prime64  = 1099511628211
	)
	h := uint64(offset64)
	for i := 0; i < len(s); i++ {
		h ^= uint64(s[i])
		h *= prime64
	}
	return h
}
