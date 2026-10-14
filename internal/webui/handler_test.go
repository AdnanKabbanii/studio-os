package webui_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"studioos/platform/internal/webui"
)

func TestHandler(t *testing.T) {
	files := fstest.MapFS{
		"index.html":       {Data: []byte("<html>app</html>")},
		"assets/app-1a.js": {Data: []byte("console.log(1)")},
	}
	h := webui.Handler(files)
	tests := []struct {
		path, body, cache string
		status            int
	}{
		{"/", "<html>app</html>", "no-cache", http.StatusOK},
		{"/projects/PRJ-2026-001", "<html>app</html>", "no-cache", http.StatusOK},
		{"/assets/app-1a.js", "console.log(1)", "public, max-age=31536000, immutable", http.StatusOK},
		{"/api/unknown", "404 page not found\n", "", http.StatusNotFound},
	}
	for _, tt := range tests {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.path, nil))
		if rec.Code != tt.status || rec.Body.String() != tt.body || rec.Header().Get("Cache-Control") != tt.cache {
			t.Errorf("%s: got %d %q cache %q", tt.path, rec.Code, rec.Body.String(), rec.Header().Get("Cache-Control"))
		}
	}
}
