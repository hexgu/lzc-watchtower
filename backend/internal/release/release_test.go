package release

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestParseGitHubRepo(t *testing.T) {
	cases := map[string]string{
		"https://github.com/qbittorrent/qBittorrent":                     "qbittorrent/qBittorrent",
		"https://github.com/qbittorrent/qBittorrent/":                    "qbittorrent/qBittorrent",
		"https://github.com/qbittorrent/qBittorrent.git":                 "qbittorrent/qBittorrent",
		"https://github.com/qbittorrent/qBittorrent/releases/tag/v5.2.2": "qbittorrent/qBittorrent",
		"https://github.com/qbittorrent/qBittorrent#readme":              "qbittorrent/qBittorrent",
		"http://www.github.com/foo/bar":                                  "foo/bar",
		"git@github.com:foo/bar.git":                                     "foo/bar",
		"foo/bar":                                                        "foo/bar",
		"github.com/foo/bar/":                                            "foo/bar",
		"https://beszel.dev":                                             "",
		"https://gitlab.com/foo/bar":                                     "",
		"https://github.com/onlyowner":                                   "",
		"":                                                               "",
		"https://github.com/some/org/repo":                               "some/org",
		"https://github.com/foo bar/baz":                                 "",
	}
	for input, want := range cases {
		got, ok := ParseGitHubRepo(input)
		if want == "" {
			if ok {
				t.Errorf("%q: want no repo, got %q", input, got)
			}
			continue
		}
		if !ok || got != want {
			t.Errorf("%q: got %q,%v want %q", input, got, ok, want)
		}
	}
}

func fixtureGitHub(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)
	return ts
}

func TestClientCachesAndRevalidates(t *testing.T) {
	var calls atomic.Int32
	srv := fixtureGitHub(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("X-RateLimit-Limit", "60")
		w.Header().Set("X-RateLimit-Remaining", "59")
		if r.Header.Get("If-None-Match") == `"etag-1"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"etag-1"`)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `[{"tag_name":"v1.2.0","name":"1.2.0","body":"notes","html_url":"https://github.com/o/r/releases/tag/v1.2.0","published_at":"2026-01-02T03:04:05Z"}]`)
	})
	c := NewClient(srv.URL)
	c.Get(context.Background(), "o/r")
	if calls.Load() != 1 {
		t.Fatalf("want 1 call, got %d", calls.Load())
	}
	snap, err := c.Get(context.Background(), "o/r")
	if err != nil || snap == nil || len(snap.Releases) != 1 {
		t.Fatalf("cache read: snap=%+v err=%v", snap, err)
	}
	if calls.Load() != 1 {
		t.Fatalf("cache hit should not call GitHub, calls=%d", calls.Load())
	}
	if snap.Rate.Remaining != 59 || snap.Rate.Limit != 60 {
		t.Fatalf("rate = %+v", snap.Rate)
	}

	c.ttl = 0
	snap, err = c.Get(context.Background(), "o/r")
	if err != nil || snap == nil || !snap.NotModified {
		t.Fatalf("304: snap=%+v err=%v", snap, err)
	}
	if snap.Releases[0].Tag != "v1.2.0" || snap.Releases[0].PublishedAt == 0 {
		t.Fatalf("304 lost cached releases: %+v", snap.Releases)
	}
	if calls.Load() != 2 {
		t.Fatalf("want 2 calls, got %d", calls.Load())
	}
}

func TestClientRateLimitAndToken(t *testing.T) {
	var calls atomic.Int32
	var auth atomic.Value
	auth.Store("")
	srv := fixtureGitHub(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		auth.Store(r.Header.Get("Authorization"))
		if r.Header.Get("Authorization") != "Bearer good-token" {
			w.Header().Set("X-RateLimit-Limit", "60")
			w.Header().Set("X-RateLimit-Remaining", "0")
			w.Header().Set("X-RateLimit-Reset", fmt.Sprint(time.Now().Add(time.Hour).Unix()))
			w.WriteHeader(http.StatusForbidden)
			fmt.Fprint(w, `{"message":"API rate limit exceeded"}`)
			return
		}
		w.Header().Set("X-RateLimit-Limit", "5000")
		w.Header().Set("X-RateLimit-Remaining", "4999")
		fmt.Fprint(w, `[{"tag_name":"v2.0.0","name":"2.0.0","body":"with token"}]`)
	})
	c := NewClient(srv.URL)

	_, err := c.Get(context.Background(), "o/r")
	var re *Error
	if !errors.As(err, &re) || re.Kind != KindRateLimited || re.ResetAt <= time.Now().Unix() {
		t.Fatalf("want rate limited with reset, got %v", err)
	}
	if _, err := c.Get(context.Background(), "o/r"); err == nil {
		t.Fatal("blocked repo should keep failing without a request")
	}
	if calls.Load() != 1 {
		t.Fatalf("rate-limited cache should not retry, calls=%d", calls.Load())
	}

	c.SetToken("good-token")
	snap, err := c.Get(context.Background(), "o/r")
	if err != nil || snap == nil || len(snap.Releases) != 1 {
		t.Fatalf("token fetch: snap=%+v err=%v", snap, err)
	}
	if got := auth.Load().(string); got != "Bearer good-token" {
		t.Fatalf("authorization header = %q", got)
	}
	if snap.Rate.Remaining != 4999 || !snap.Rate.Authenticated {
		t.Fatalf("rate = %+v", snap.Rate)
	}
}

func TestClientStaleCacheOnServerError(t *testing.T) {
	var calls atomic.Int32
	srv := fixtureGitHub(t, func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			fmt.Fprint(w, `[{"tag_name":"v1.0.0","name":"1.0.0","body":"ok"}]`)
			return
		}
		w.WriteHeader(http.StatusBadGateway)
	})
	c := NewClient(srv.URL)
	if _, err := c.Get(context.Background(), "o/r"); err != nil {
		t.Fatal(err)
	}
	c.ttl = 0
	snap, err := c.Get(context.Background(), "o/r")
	if err == nil || snap == nil || !snap.Stale || len(snap.Releases) != 1 {
		t.Fatalf("stale fallback: snap=%+v err=%v", snap, err)
	}
}

func TestNotesFor(t *testing.T) {
	srv := fixtureGitHub(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `[{"tag_name":"v2.1.0","name":"2.1.0","body":"latest"},{"tag_name":"v2.0.0","name":"2.0.0","body":"older"}]`)
	})
	c := NewClient(srv.URL)

	none := NotesFor(context.Background(), c, "", "none", "https://beszel.dev", "2.0.0")
	if none.Status != StatusNoRepo {
		t.Fatalf("no repo status = %s", none.Status)
	}

	notes := NotesFor(context.Background(), c, "o/r", "homepage", "https://github.com/o/r", "2.0.0")
	if notes.Status != StatusOK || !notes.Matched || notes.Release.Tag != "v2.0.0" {
		t.Fatalf("exact match: %+v", notes)
	}

	fallback := NotesFor(context.Background(), c, "o/r", "manual", "", "9.9.9")
	if fallback.Status != StatusOK || fallback.Matched || fallback.Release.Tag != "v2.1.0" {
		t.Fatalf("fallback: %+v", fallback)
	}
}

func TestMatchIgnoresPrerelease(t *testing.T) {
	rels := []Release{
		{Tag: "v2.0.0-rc.1", Prerelease: true},
		{Tag: "v1.9.0"},
	}
	got, exact := Match(rels, "1.9.0")
	if !exact || got.Tag != "v1.9.0" {
		t.Fatalf("match = %+v exact=%v", got, exact)
	}
	got, exact = Match(rels, "2.0.0")
	if exact || got.Tag != "v1.9.0" {
		t.Fatalf("fallback should skip prerelease: %+v exact=%v", got, exact)
	}
	if want := normalizeVersion("V1.2.3+upd.9"); want != "1.2.3" {
		t.Fatalf("normalize = %q", want)
	}
	if !strings.Contains(StatusRateLimited, "rate") {
		t.Fatal("status constant")
	}
}
