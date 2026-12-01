package retriever

import "testing"

func TestBuildQuery(t *testing.T) {
	q, err := BuildQuery("auth flow")
	if err != nil {
		t.Fatal(err)
	}
	if q != `"auth" OR "flow"` {
		t.Fatalf("query = %q", q)
	}
}

func TestBuildQueryEmpty(t *testing.T) {
	for _, in := range []string{"", "   ", "!!!", "---"} {
		if _, err := BuildQuery(in); err == nil {
			t.Errorf("BuildQuery(%q) expected error", in)
		}
	}
}

func TestBuildQueryQuotesAndUnicode(t *testing.T) {
	q, err := BuildQuery(`"café" contraseña`)
	if err != nil {
		t.Fatal(err)
	}
	if q != `"café" OR "contraseña"` {
		t.Fatalf("query = %q", q)
	}
}
