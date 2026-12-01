package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hexgu/lzc-watchtower/internal/config"
	"github.com/hexgu/lzc-watchtower/internal/engine"
	"github.com/hexgu/lzc-watchtower/internal/model"
	"github.com/hexgu/lzc-watchtower/internal/pkgserve"
	"github.com/hexgu/lzc-watchtower/internal/platform"
	"github.com/hexgu/lzc-watchtower/internal/registry"
	"github.com/hexgu/lzc-watchtower/internal/store"
)

func testServer(t *testing.T, demo bool) *httptest.Server {
	t.Helper()
	return testServerGitHub(t, demo, "")
}

func testServerGitHub(t *testing.T, demo bool, githubAPI string) *httptest.Server {
	t.Helper()
	ts, _ := testServerStore(t, demo, githubAPI)
	return ts
}

func testServerStore(t *testing.T, demo bool, githubAPI string) (*httptest.Server, *store.Store) {
	t.Helper()
	dir := t.TempDir()
	cfg := &config.Config{StateDir: dir, LPKDir: filepath.Join(dir, "lpks"), CheckInterval: time.Hour,
		DryRun: true, Demo: demo, GitHubAPI: githubAPI}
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
	return ts, st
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

func TestHasExplicitTag(t *testing.T) {
	cases := map[string]bool{
		"nginx":                                    false,
		"docker.io/library/postgres":               false,
		"localhost:5000/foo":                       false,
		"docker.io/library/postgres:16":            true,
		"localhost:5000/foo:16-alpine":             true,
		"docker.io/library/postgres:16@sha256:abc": true,
	}
	for ref, want := range cases {
		if got := hasExplicitTag(ref); got != want {
			t.Errorf("hasExplicitTag(%q) = %v, want %v", ref, got, want)
		}
	}
}

func TestExplicitUpstreamTagWins(t *testing.T) {
	ts := testServer(t, true)
	const pkg = "cloud.lazycat.app.transmission"
	img := appImage(t, ts, pkg)
	put := func(upstream string) {
		body := fmt.Sprintf(`{"upstreamRef":%q}`, upstream)
		req, _ := http.NewRequest(http.MethodPut, fmt.Sprintf("%s/api/apps/%s/images/%d", ts.URL, pkg, img.ID), strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			var buf strings.Builder
			io.Copy(&buf, resp.Body)
			t.Fatalf("save %s: %d %s", upstream, resp.StatusCode, buf.String())
		}
	}
	// A bare repository borrows the app version (store cache refs), but the
	// installed LPK tag stays current until an update applies.
	put("docker.io/linuxserver/transmission")
	img = appImage(t, ts, pkg)
	if img.CheckTag != "4.1.4" || img.Policy != registry.PolicyRegex {
		t.Fatalf("bare repo = check tag %q policy %q", img.CheckTag, img.Policy)
	}
	if img.CurrentTag != "81f735fafaa405a3" {
		t.Fatalf("installed tag changed to %q", img.CurrentTag)
	}
	// An explicit floating tag is used verbatim and tracks as a channel.
	put("docker.io/library/postgres:16-alpine")
	img = appImage(t, ts, pkg)
	if img.CheckTag != "16-alpine" {
		t.Fatalf("check tag = %q, want 16-alpine", img.CheckTag)
	}
	if img.Policy != registry.PolicyChannel {
		t.Fatalf("policy = %q, want channel", img.Policy)
	}
	if want := "docker.1ms.run/library/postgres:16-alpine"; img.PullRef != want {
		t.Fatalf("pull ref = %q, want %q", img.PullRef, want)
	}
	// latest-style aliases are channels too.
	put("docker.io/paradedb/paradedb:latest-pg17")
	img = appImage(t, ts, pkg)
	if img.CheckTag != "latest-pg17" || img.Policy != registry.PolicyChannel {
		t.Fatalf("latest alias = check tag %q policy %q", img.CheckTag, img.Policy)
	}
	// Re-saving a bare repository keeps the configured alias instead of
	// replacing it with the app version.
	put("docker.io/paradedb/paradedb")
	img = appImage(t, ts, pkg)
	if img.CheckTag != "latest-pg17" {
		t.Fatalf("bare re-save changed check tag to %q", img.CheckTag)
	}
}

func appImage(t *testing.T, ts *httptest.Server, pkg string) model.Image {
	t.Helper()
	resp := get(t, ts, "/api/apps/"+pkg, nil)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get app: %d", resp.StatusCode)
	}
	var detail struct {
		Images []model.Image `json:"images"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&detail); err != nil {
		t.Fatal(err)
	}
	if len(detail.Images) != 1 {
		t.Fatalf("images = %d, want 1", len(detail.Images))
	}
	return detail.Images[0]
}

func putImage(t *testing.T, ts *httptest.Server, pkg string, id int64, body string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPut,
		fmt.Sprintf("%s/api/apps/%s/images/%d", ts.URL, pkg, id), strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(out)
}

func TestUpstreamRepoSwitchDropsOldTag(t *testing.T) {
	ts := testServer(t, true)
	const pkg = "cloud.lazycat.app.transmission"
	img := appImage(t, ts, pkg)
	if code, body := putImage(t, ts, pkg, img.ID,
		`{"upstreamRef":"docker.io/pgsty/mc:RELEASE.2026-11-12T00-00-00Z"}`); code != http.StatusOK {
		t.Fatalf("set dated upstream: %d %s", code, body)
	}
	if img = appImage(t, ts, pkg); img.Policy != registry.PolicyDated || img.CheckTag != "RELEASE.2026-11-12T00-00-00Z" {
		t.Fatalf("dated setup = policy %q tag %q", img.Policy, img.CheckTag)
	}
	// Switching to another repository must not carry the RELEASE tag over:
	// that repo only publishes v0.1.x, so such a row fails every check.
	if code, body := putImage(t, ts, pkg, img.ID, `{"upstreamRef":"docker.io/rustfs/rc"}`); code != http.StatusOK {
		t.Fatalf("switch repo: %d %s", code, body)
	}
	img = appImage(t, ts, pkg)
	if img.CheckTag != "4.1.4" || img.Policy != registry.PolicyRegex {
		t.Fatalf("after switch = tag %q policy %q, want 4.1.4/regex", img.CheckTag, img.Policy)
	}
	if want := "docker.1ms.run/rustfs/rc:4.1.4"; img.PullRef != want {
		t.Fatalf("pull ref = %q, want %q", img.PullRef, want)
	}
}

func TestPolicyTagMismatchRejected(t *testing.T) {
	ts := testServer(t, true)
	const pkg = "cloud.lazycat.app.transmission"
	img := appImage(t, ts, pkg)
	if code, body := putImage(t, ts, pkg, img.ID,
		`{"upstreamRef":"docker.io/pgsty/mc:RELEASE.2026-11-12T00-00-00Z"}`); code != http.StatusOK {
		t.Fatalf("set dated upstream: %d %s", code, body)
	}
	img = appImage(t, ts, pkg)
	if code, _ := putImage(t, ts, pkg, img.ID, `{"policy":"semver"}`); code != http.StatusBadRequest {
		t.Fatalf("semver on a RELEASE tag = %d, want 400", code)
	}
	if got := appImage(t, ts, pkg); got.Policy != registry.PolicyDated {
		t.Fatalf("policy = %q, want dated to be kept", got.Policy)
	}
}

func TestResaveRepairsUnusableTag(t *testing.T) {
	ts, st := testServerStore(t, true, "")
	const pkg = "cloud.lazycat.app.transmission"
	img := appImage(t, ts, pkg)
	// A row left behind by a repository switch: the stored strategy cannot
	// parse the stored tag, so every check fails with invalid_ref.
	img.Policy = registry.PolicySemver
	img.CheckTag = "RELEASE.2026-11-12T00-00-00Z"
	if err := st.SaveImage(img); err != nil {
		t.Fatal(err)
	}
	if code, body := putImage(t, ts, pkg, img.ID, `{"upstreamRef":"docker.io/rustfs/rc"}`); code != http.StatusOK {
		t.Fatalf("re-save: %d %s", code, body)
	}
	got := appImage(t, ts, pkg)
	if got.CheckTag != "4.1.4" || got.Policy != registry.PolicyRegex {
		t.Fatalf("repaired = tag %q policy %q, want 4.1.4/regex", got.CheckTag, got.Policy)
	}
	if want := "docker.1ms.run/rustfs/rc:4.1.4"; got.PullRef != want {
		t.Fatalf("pull ref = %q, want %q", got.PullRef, want)
	}
}
