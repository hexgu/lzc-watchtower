package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
)

// fakeGitHub serves release listings for the repos used by the demo seed. The
// go-gitea repo only answers when a token is present, immich always looks rate
// limited, and every other repo gets a matching release.
func fakeGitHub(t *testing.T) (*httptest.Server, *sync.Map) {
	t.Helper()
	var seen sync.Map
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/repos/")
		repo, _, _ := strings.Cut(path, "/releases")
		seen.Store(repo, r.Header.Get("Authorization"))
		switch repo {
		case "immich-app/immich":
			w.Header().Set("X-RateLimit-Limit", "60")
			w.Header().Set("X-RateLimit-Remaining", "0")
			w.Header().Set("X-RateLimit-Reset", "4102444800")
			w.WriteHeader(http.StatusForbidden)
			fmt.Fprint(w, `{"message":"API rate limit exceeded"}`)
			return
		case "go-gitea/gitea":
			if r.Header.Get("Authorization") == "" {
				w.Header().Set("X-RateLimit-Remaining", "0")
				w.Header().Set("X-RateLimit-Reset", "4102444800")
				w.WriteHeader(http.StatusForbidden)
				return
			}
			fmt.Fprint(w, `[{"tag_name":"v2.0.0","name":"2.0.0 需要 token","body":"gitea with token"}]`)
			return
		case "hexgu/lzc-watchtower":
			fmt.Fprint(w, `[{"tag_name":"v0.3.4","name":"0.3.4","body":"manual repo picked"}]`)
			return
		default:
			fmt.Fprint(w, `[{"tag_name":"v5.2.5","name":"5.2.5","body":"qbittorrent release notes"},{"tag_name":"v5.2.2","name":"5.2.2","body":"older"}]`)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &seen
}

func decode(t *testing.T, resp *http.Response) map[string]any {
	t.Helper()
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestReleaseNotesFromHomepage(t *testing.T) {
	gh, _ := fakeGitHub(t)
	ts := testServerGitHub(t, true, gh.URL)

	resp := get(t, ts, "/api/apps/cloud.lazycat.app.qbittorrent/release-notes?version=5.2.5", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	body := decode(t, resp)
	if body["status"] != "ok" || body["matched"] != true {
		t.Fatalf("body = %+v", body)
	}
	if body["repo"] != "qbittorrent/qBittorrent" || body["source"] != "homepage" {
		t.Fatalf("repo/source = %v/%v", body["repo"], body["source"])
	}
	rel, _ := body["release"].(map[string]any)
	if rel["tag"] != "v5.2.5" || !strings.Contains(rel["body"].(string), "release notes") {
		t.Fatalf("release = %+v", rel)
	}
}

func TestReleaseNotesFallbackVersion(t *testing.T) {
	gh, _ := fakeGitHub(t)
	ts := testServerGitHub(t, true, gh.URL)
	body := decode(t, get(t, ts, "/api/apps/cloud.lazycat.app.qbittorrent/release-notes?version=9.9.9", nil))
	if body["matched"] != false || body["status"] != "ok" {
		t.Fatalf("fallback = %+v", body)
	}
	rel, _ := body["release"].(map[string]any)
	if rel["tag"] != "v5.2.5" {
		t.Fatalf("want latest release, got %+v", rel)
	}
}

func TestReleaseSourceOverride(t *testing.T) {
	gh, _ := fakeGitHub(t)
	ts := testServerGitHub(t, true, gh.URL)
	pkg := "cloud.lazycat.app.qbittorrent"

	resp := do(t, ts, http.MethodPut, "/api/apps/"+pkg+"/release-source",
		`{"repo":"https://github.com/hexgu/lzc-watchtower/tree/main"}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	if body := decode(t, resp); body["repo"] != "hexgu/lzc-watchtower" {
		t.Fatalf("normalized repo = %v", body["repo"])
	}

	appBody := decode(t, get(t, ts, "/api/apps/"+pkg, nil))
	release, _ := appBody["release"].(map[string]any)
	if release["repo"] != "hexgu/lzc-watchtower" || release["source"] != "manual" {
		t.Fatalf("release = %+v", release)
	}
	notes := decode(t, get(t, ts, "/api/apps/"+pkg+"/release-notes?version=0.3.4", nil))
	if notes["source"] != "manual" || notes["status"] != "ok" {
		t.Fatalf("notes = %+v", notes)
	}

	// Not a GitHub repo: reject instead of silently clearing.
	if resp := do(t, ts, http.MethodPut, "/api/apps/"+pkg+"/release-source", `{"repo":"https://gitlab.com/a/b"}`); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid repo status = %d", resp.StatusCode)
	}
	// Empty clears the override and falls back to package.yml homepage.
	if resp := do(t, ts, http.MethodPut, "/api/apps/"+pkg+"/release-source", `{"repo":""}`); resp.StatusCode != http.StatusOK {
		t.Fatalf("clear status = %d", resp.StatusCode)
	}
	notes = decode(t, get(t, ts, "/api/apps/"+pkg+"/release-notes?version=5.2.5", nil))
	if notes["source"] != "homepage" || notes["repo"] != "qbittorrent/qBittorrent" {
		t.Fatalf("after clear: %+v", notes)
	}
}

func TestReleaseNotesRateLimited(t *testing.T) {
	gh, _ := fakeGitHub(t)
	ts := testServerGitHub(t, true, gh.URL)
	body := decode(t, get(t, ts, "/api/apps/cloud.lazycat.app.immich/release-notes?version=1.120.0", nil))
	if body["status"] != "rate_limited" {
		t.Fatalf("status = %v", body["status"])
	}
	if body["resetAt"] == nil || body["resetAt"].(float64) <= 0 {
		t.Fatalf("resetAt = %v", body["resetAt"])
	}
	if body["release"] != nil {
		t.Fatalf("rate limited without cache should have no release: %+v", body["release"])
	}
}

func TestGitHubTokenSetting(t *testing.T) {
	gh, seen := fakeGitHub(t)
	ts := testServerGitHub(t, true, gh.URL)

	before := decode(t, get(t, ts, "/api/settings", nil))
	if before["githubTokenSet"] != false {
		t.Fatalf("token set before = %v", before["githubTokenSet"])
	}

	resp := do(t, ts, http.MethodPut, "/api/settings", `{"githubToken":"good-token"}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("save token status = %d", resp.StatusCode)
	}
	after := decode(t, get(t, ts, "/api/settings", nil))
	if after["githubTokenSet"] != true {
		t.Fatalf("token set after = %v", after["githubTokenSet"])
	}
	if _, ok := after["githubToken"]; ok {
		t.Fatal("settings must never return the token")
	}

	body := decode(t, get(t, ts, "/api/apps/cloud.lazycat.app.gitea/release-notes?version=2.0.0", nil))
	if body["status"] != "ok" {
		t.Fatalf("gitea needs token: %+v", body)
	}
	got, _ := seen.Load("go-gitea/gitea")
	if got != "Bearer good-token" {
		t.Fatalf("authorization = %v", got)
	}
}

func TestReleaseNotesUnknownApp(t *testing.T) {
	ts := testServerGitHub(t, true, "")
	resp := get(t, ts, "/api/apps/cloud.lazycat.app.missing/release-notes?version=1.0.0", nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d", resp.StatusCode)
	}
}

func do(t *testing.T, ts *httptest.Server, method, path, body string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(method, ts.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Updater-Request", "1")
	req.Header.Set("Origin", ts.URL)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func TestReleaseSourceEscaping(t *testing.T) {
	gh, _ := fakeGitHub(t)
	ts := testServerGitHub(t, true, gh.URL)
	pkg := url.PathEscape("cloud.lazycat.app.qbittorrent")
	resp := get(t, ts, "/api/apps/"+pkg+"/release-notes?version=5.2.5", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
}
