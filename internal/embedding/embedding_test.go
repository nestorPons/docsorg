package embedding

import (
	"testing"

	"docsorg/internal/config"
)

func TestNewDisabled(t *testing.T) {
	p, err := New(config.Embedding{})
	if err != nil || p != nil {
		t.Fatalf("expected nil provider, got %v, %v", p, err)
	}
}

func TestNewHashProvider(t *testing.T) {
	p, err := New(config.Embedding{Provider: "hashing", Dimension: 128})
	if err != nil {
		t.Fatal(err)
	}
	if p.Dimension() != 128 {
		t.Fatalf("dim = %d, want 128", p.Dimension())
	}
	v, err := p.Embed("hello world")
	if err != nil {
		t.Fatal(err)
	}
	if len(v) != 128 {
		t.Fatalf("len = %d, want 128", len(v))
	}
	var sum float64
	for _, x := range v {
		sum += float64(x) * float64(x)
	}
	if sum < 0.99 || sum > 1.01 {
		t.Fatalf("vector not normalized: norm^2 = %f", sum)
	}
}

func TestNewUnknownProvider(t *testing.T) {
	if _, err := New(config.Embedding{Provider: "bogus"}); err == nil {
		t.Fatal("expected error for unknown provider")
	}
}

func TestEmbedSimilarity(t *testing.T) {
	p := NewHashProvider(256)
	a, _ := p.Embed("login with tokens and sessions")
	b, _ := p.Embed("login with tokens and sessions")
	c, _ := p.Embed("completely different topic about cooking")

	ab := cosine(a, b)
	ac := cosine(a, c)
	if ab <= ac {
		t.Fatalf("identical texts should be closer: ab=%f ac=%f", ab, ac)
	}
}

func cosine(a, b []float32) float64 {
	var dot, na, nb float64
	for i := range a {
		dot += float64(a[i]) * float64(b[i])
		na += float64(a[i]) * float64(a[i])
		nb += float64(b[i]) * float64(b[i])
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / (sqrt(na) * sqrt(nb))
}

func sqrt(x float64) float64 {
	// simple Newton step wrapper to avoid importing math here
	z := x / 2
	for i := 0; i < 20; i++ {
		z = z - (z*z-x)/(2*z)
	}
	return z
}
