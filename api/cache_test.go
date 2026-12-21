package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func get(t *testing.T, h http.Handler, path string, headers ...string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestDataAnswersCanBeKeptAndRevalidated(t *testing.T) {
	h := newServer(testState())

	first := get(t, h, "/api/situations/move")
	etag := first.Header().Get("ETag")
	if first.Code != 200 || etag == "" || !strings.Contains(first.Header().Get("Cache-Control"), "max-age=300") {
		t.Fatalf("status=%d etag=%q cache-control=%q", first.Code, etag, first.Header().Get("Cache-Control"))
	}

	again := get(t, h, "/api/situations/move", "If-None-Match", etag)
	if again.Code != http.StatusNotModified || again.Body.Len() != 0 {
		t.Fatalf("a caller that has the answer gets a 304 with no body, got %d (%d bytes)", again.Code, again.Body.Len())
	}
	if weak := get(t, h, "/api/situations/move", "If-None-Match", "W/"+etag+`, "other"`); weak.Code != http.StatusNotModified {
		t.Fatalf("a weak or listed validator must match too, got %d", weak.Code)
	}
	if stale := get(t, h, "/api/situations/move", "If-None-Match", `"old"`); stale.Code != 200 {
		t.Fatalf("a different ETag gets the full answer, got %d", stale.Code)
	}
}

func TestTheETagChangesWhenTheAnswerChanges(t *testing.T) {
	a := get(t, newServer(testState()), "/api/situations/move").Header().Get("ETag")
	b := get(t, newServer(testState()), "/api/status").Header().Get("ETag")
	if a == b {
		t.Fatal("different answers must have different ETags")
	}
}

func TestErrorsAndReceiptsAreNeverKept(t *testing.T) {
	h := newServer(testState())
	if rec := get(t, h, "/api/situations/none"); rec.Code != 404 || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("404: status=%d cache-control=%q", rec.Code, rec.Header().Get("Cache-Control"))
	}
	rec, _ := do(t, h, "POST", "/api/receipt", `{"items":["넷플릭스"]}`)
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("a receipt is made from what one person typed: %q", rec.Header().Get("Cache-Control"))
	}
	if rec := get(t, newServer(nil), "/api/status"); rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("\"not ready\" must not be kept: %q", rec.Header().Get("Cache-Control"))
	}
}

func TestAnIncompletePageIsKeptOnlyBriefly(t *testing.T) {
	complete := get(t, serverWith(&fakeLookup{}, nil), "/api/categories/x").Header().Get("Cache-Control")
	if !strings.Contains(complete, "max-age=300") {
		t.Fatalf("complete page: %q", complete)
	}
	partial := get(t, serverWith(&fakeLookup{incomplete: true}, nil), "/api/categories/x").Header().Get("Cache-Control")
	if !strings.Contains(partial, "max-age=30") || strings.Contains(partial, "max-age=300") {
		t.Fatalf("a page with only the top three may be complete soon, so it is kept briefly: %q", partial)
	}
}

// static files ------------------------------------------------------------

func webFS() fstest.MapFS {
	return fstest.MapFS{
		"index.html":                      {Data: []byte("<h1>home</h1>")},
		"category/index.html":             {Data: []byte("<h1>category</h1>")},
		"_next/static/chunks/app-ab12.js": {Data: []byte("console.log(1)")},
		"og.png":                          {Data: []byte("png")},
	}
}

func TestStaticPagesRevalidateEveryTimeButCostNothingWhenUnchanged(t *testing.T) {
	h := staticHandler(webFS())
	first := get(t, h, "/")
	etag := first.Header().Get("ETag")
	if first.Code != 200 || first.Body.String() != "<h1>home</h1>" || first.Header().Get("Cache-Control") != "no-cache" || etag == "" {
		t.Fatalf("status=%d body=%q cc=%q etag=%q", first.Code, first.Body, first.Header().Get("Cache-Control"), etag)
	}
	if first.Header().Get("Content-Type") != "text/html; charset=utf-8" {
		t.Fatalf("content type = %q", first.Header().Get("Content-Type"))
	}
	if again := get(t, h, "/", "If-None-Match", etag); again.Code != http.StatusNotModified || again.Body.Len() != 0 {
		t.Fatalf("revalidation must be a 304, got %d", again.Code)
	}
}

func TestHashedAssetsAreKeptForAYear(t *testing.T) {
	rec := get(t, staticHandler(webFS()), "/_next/static/chunks/app-ab12.js")
	if cc := rec.Header().Get("Cache-Control"); cc != "public, max-age=31536000, immutable" {
		t.Fatalf("cache-control = %q", cc)
	}
}

func TestDirectoriesServeTheirIndexAndRedirectToTheSlash(t *testing.T) {
	h := staticHandler(webFS())
	if rec := get(t, h, "/category/?key=a"); rec.Code != 200 || rec.Body.String() != "<h1>category</h1>" {
		t.Fatalf("with slash: %d %q", rec.Code, rec.Body)
	}
	rec := get(t, h, "/category?key=a")
	if rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != "/category/?key=a" {
		t.Fatalf("without slash: %d -> %q", rec.Code, rec.Header().Get("Location"))
	}
}

func TestStaticMissingAndUnsafePaths(t *testing.T) {
	h := staticHandler(webFS())
	for _, p := range []string{"/nope.html", "/../go.mod", "/_next/static/missing.js"} {
		if rec := get(t, h, p); rec.Code != http.StatusNotFound && rec.Code != http.StatusMovedPermanently {
			t.Errorf("%s: status = %d", p, rec.Code)
		}
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST to a static file = %d", rec.Code)
	}
}
