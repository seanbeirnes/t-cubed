package middleware

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"
)

// newStaticTestServer serves <tmp>/static and puts secret.txt next to it,
// outside the served root.
func newStaticTestServer(t *testing.T) *gin.Engine {
	t.Helper()
	dir := t.TempDir()
	root := filepath.Join(dir, "static")
	if err := os.MkdirAll(filepath.Join(root, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		filepath.Join(root, "assets", "app.js"): "APP",
		filepath.Join(dir, "secret.txt"):        "SECRET",
	}
	for name, content := range files {
		if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(newStatic(root))
	return engine
}

func get(engine *gin.Engine, rawPath string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.URL.Path = rawPath // bypass client-side cleaning, like curl --path-as-is
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	return rec
}

func TestStaticServesFilesInsideRoot(t *testing.T) {
	engine := newStaticTestServer(t)
	rec := get(engine, "/assets/app.js")
	if rec.Code != http.StatusOK || rec.Body.String() != "APP" {
		t.Fatalf("got %d %q, want 200 \"APP\"", rec.Code, rec.Body.String())
	}
}

func TestStaticDoesNotRevealFilesOutsideRoot(t *testing.T) {
	engine := newStaticTestServer(t)

	tests := []struct {
		name     string
		existing string
		missing  string
	}{
		{name: "parent dir", existing: "/../secret.txt", missing: "/../missing.txt"},
		{name: "through subdir", existing: "/assets/../../secret.txt", missing: "/assets/../../missing.txt"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			existing := get(engine, tt.existing)
			missing := get(engine, tt.missing)

			if existing.Code != http.StatusNotFound {
				t.Fatalf("existing outside file: status %d, want 404", existing.Code)
			}
			if existing.Body.String() != missing.Body.String() ||
				existing.Header().Get("Content-Type") != missing.Header().Get("Content-Type") {
				t.Fatalf("responses differ: existing=%q %q, missing=%q %q",
					existing.Header().Get("Content-Type"), existing.Body.String(),
					missing.Header().Get("Content-Type"), missing.Body.String())
			}
		})
	}
}
