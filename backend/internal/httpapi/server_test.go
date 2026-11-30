package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/hexgu/lzc-watchtower/internal/config"
	"github.com/hexgu/lzc-watchtower/internal/engine"
	"github.com/hexgu/lzc-watchtower/internal/pkgserve"
	"github.com/hexgu/lzc-watchtower/internal/platform"
	"github.com/hexgu/lzc-watchtower/internal/store"
)

func testServer(t *testing.T, demo bool) *httptest.Server {
	t.Helper()
	dir := t.TempDir()
	cfg := &config.Config{StateDir: dir, LPKDir: filepath.Join(dir, "lpks"), CheckInterval: time.Hour, DryRun: true, Demo: demo}
	if err := cfg.EnsureDirs(); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(cfg.DBDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	prov := platform.NewMock()
	pkgs := pkgserve.New()
	eng, err := engine.New(cfg, st, prov, engine.NewHub(), pkgs)
	if err != nil {
		t.Fatal(err)
	}
	if demo {
		if err := eng.SeedDemo(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	ts := httptest.NewServer(New(cfg, st, eng, engine.NewHub(), pkgs, prov).Handler())
	t.Cleanup(ts.Close)
	return ts
}

func get(t *testing.T, ts *httptest.Server, path string, headers map[string]string) *http.Response {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, ts.URL+path, nil)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func TestAdminAuthRequired(t *testing.T) {
	ts := testServer(t, false)

	resp := get(t, ts, "/api/apps", nil)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("no header: %d, want 403", resp.StatusCode)
	}
	resp = get(t, ts, "/api/apps", map[string]string{"X-HC-User-ID": "u1", "X-HC-User-Role": "NORMAL"})
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("normal role: %d, want 403", resp.StatusCode)
	}
	resp = get(t, ts, "/api/apps", map[string]string{"X-HC-User-ID": "u1", "X-HC-User-Role": "ADMIN"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("admin: %d, want 200", resp.StatusCode)
	}
}

func TestCSRFHeaderRequired(t *testing.T) {
	ts := testServer(t, false)
	admin := map[string]string{"X-HC-User-ID": "u1", "X-HC-User-Role": "ADMIN"}

	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/apps/refresh", nil)
	for k, v := range admin {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("no updater header: %d, want 403", resp.StatusCode)
	}

	req, _ = http.NewRequest(http.MethodPost, ts.URL+"/api/apps/refresh", nil)
	for k, v := range admin {
		req.Header.Set(k, v)
	}
	req.Header.Set("X-Updater-Request", "1")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("valid write: %d, want 200", resp.StatusCode)
	}
}

func TestPackageTokenIsUnauthenticated(t *testing.T) {
	ts := testServer(t, true)
	resp := get(t, ts, "/pkg/nope/x.lpk", nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("bad token: %d, want 404", resp.StatusCode)
	}
}

func TestDemoServesApps(t *testing.T) {
	ts := testServer(t, true)
	resp := get(t, ts, "/api/apps", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("demo apps: %d", resp.StatusCode)
	}
}
