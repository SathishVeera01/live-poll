package main

import (
	"context"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSingleOrigin(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "assets"), 0755); err != nil {
		t.Fatal(err)
	}
	for file, body := range map[string]string{"index.html": "<html>test</html>", "assets/test.js": "const x=1"} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	r := router(func(context.Context) health { return health{Mongo: true, Redis: true, Indexes: true} })
	if err := mountWeb(r, dir); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		path     string
		code     int
		contains string
	}{
		{"/", 200, "<html>"}, {"/create", 200, "<html>"}, {"/my-polls", 200, "<html>"}, {"/p/id", 200, "<html>"}, {"/p/id/share", 200, "<html>"},
		{"/assets/test.js", 200, "const x"}, {"/assets/missing.js", 404, ""}, {"/api/unknown", 404, "NOT_FOUND"}, {"/api/health", 200, "poll-api"}, {"/.env.preview", 404, "NOT_FOUND"},
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", test.path, nil))
		if w.Code != test.code || !strings.Contains(w.Body.String(), test.contains) {
			t.Errorf("%s: %d %s", test.path, w.Code, w.Body.String())
		}
	}
}
func TestSettings(t *testing.T) {
	for _, k := range []string{"PORT", "POLL_API_PORT", "APP_ORIGIN", "RENDER", "RENDER_EXTERNAL_URL", "TRUSTED_PROXY_CIDRS", "REDIS_URL", "WEB_DIR", "MONGODB_URI"} {
		t.Setenv(k, "")
	}
	cfg, err := settings()
	if err != nil || cfg.addr != "127.0.0.1:9090" || cfg.origin != "http://127.0.0.1:5173" {
		t.Fatal(cfg, err)
	}
	t.Setenv("RENDER", "true")
	t.Setenv("PORT", "12000")
	t.Setenv("RENDER_EXTERNAL_URL", "https://example.onrender.com")
	if _, err := settings(); err == nil {
		t.Fatal("missing deployment settings")
	}
	t.Setenv("MONGODB_URI", "mongodb+srv://example.invalid")
	t.Setenv("REDIS_URL", "rediss://example.invalid")
	t.Setenv("WEB_DIR", "/app/web")
	cfg, err = settings()
	if err != nil || cfg.addr != "0.0.0.0:12000" || cfg.origin != "https://example.onrender.com" {
		t.Fatal(cfg, err)
	}
	for _, origin := range []string{"http://localhost:9090", "https://example.org/", "https://example.org/path", "https://example.org?x=2"} {
		t.Setenv("APP_ORIGIN", origin)
		if _, err := settings(); err == nil {
			t.Error("invalid origin", origin)
		}
	}
	t.Setenv("APP_ORIGIN", "")
	t.Setenv("TRUSTED_PROXY_CIDRS", "0.0.0.0/0")
	if _, err := settings(); err == nil {
		t.Fatal("accepted all proxies")
	}
}
