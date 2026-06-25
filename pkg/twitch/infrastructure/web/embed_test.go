//go:build embed

package web

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestEmbeddedSPAServed runs only under `-tags embed` (after the frontend has
// been built into dist/) and verifies the embedded SPA is served with an
// index.html fallback for client-side overlay routes.
func TestEmbeddedSPAServed(t *testing.T) {
	mux := http.NewServeMux()
	registerStatic(mux)
	ts := httptest.NewServer(mux)
	defer ts.Close()

	res, err := http.Get(ts.URL + "/overlay/deaths")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET /overlay/deaths status = %d, want 200", res.StatusCode)
	}
	body, _ := io.ReadAll(res.Body)
	if !strings.Contains(string(body), `id="root"`) {
		t.Fatalf("expected index.html (with #root) for SPA fallback")
	}
}
