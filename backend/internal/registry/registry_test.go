package registry

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestParseRef(t *testing.T) {
	cases := []struct{ in, registry, repo, tag string }{
		{"nginx", "docker.io", "library/nginx", "latest"},
		{"nginx:1.25", "docker.io", "library/nginx", "1.25"},
		{"ghcr.io/linuxserver/qbittorrent:5.2.4", "ghcr.io", "linuxserver/qbittorrent", "5.2.4"},
		{"docker.1ms.run/library/redis:7", "docker.1ms.run", "library/redis", "7"},
		{"localhost:5000/foo/bar:dev", "localhost:5000", "foo/bar", "dev"},
	}
	for _, c := range cases {
		r, err := ParseRef(c.in)
		if err != nil {
			t.Fatalf("%s: %v", c.in, err)
		}
		if r.Registry != c.registry || r.Repository != c.repo || r.Tag != c.tag {
			t.Fatalf("%s = %+v", c.in, r)
		}
	}
}

func TestSemverSelect(t *testing.T) {
	p := Policy{Kind: PolicySemver}
	tags := []string{"v5.2.1-libtorrentv1", "v5.2.4-libtorrentv1", "v5.3.0-libtorrentv1", "v6.0.0-libtorrentv1", "latest"}
	got, err := p.Select("v5.2.1-libtorrentv1", tags)
	if err != nil {
		t.Fatal(err)
	}
	if got != "v5.3.0-libtorrentv1" {
		t.Fatalf("got %q, want v5.3.0-libtorrentv1 (major guard)", got)
	}
	p.AllowMajor = true
	got, _ = p.Select("v5.2.1-libtorrentv1", tags)
	if got != "v6.0.0-libtorrentv1" {
		t.Fatalf("got %q, want v6.0.0-libtorrentv1", got)
	}
}

func TestDefaultPolicy(t *testing.T) {
	cases := map[string]string{
		"latest":                            PolicyChannel,
		"stable":                            PolicyChannel,
		"nightly":                           PolicyChannel,
		"latest-pg17":                       PolicyChannel,
		"16-alpine":                         PolicyChannel, // postgres:16-alpine moves within 16.x
		"16":                                PolicyChannel,
		"1.27-slim":                         PolicySemver,
		"240915":                            PolicyPinned, // dated snapshot
		"pg16":                              PolicyPinned,
		"81f735fafaa4":                      PolicyPinned,
		"1.2.3":                             PolicySemver,
		"16.6-alpine":                       PolicySemver,
		"v5.2.4-libtorrentv1":               PolicySemver,
		"RELEASE.2026-11-12T00-00-00Z":      PolicyDated,
		"RELEASE.2026-11-12T00-00-00Z.fips": PolicyDated,
	}
	for tag, want := range cases {
		if got := DefaultPolicy(tag).Kind; got != want {
			t.Errorf("DefaultPolicy(%q) = %q, want %q", tag, got, want)
		}
	}
}

func TestClientAgainstFakeRegistry(t *testing.T) {
	tags := []string{"1.0.0", "1.1.0", "1.2.0", "2.0.0"}
	mux := http.NewServeMux()
	mux.HandleFunc("/v2/", func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/tags/list"):
			json.NewEncoder(w).Encode(map[string]any{"tags": tags})
		case strings.Contains(r.URL.Path, "/manifests/"):
			w.Header().Set("Docker-Content-Digest", "sha256:abc123")
			w.Header().Set("Content-Type", manifestAccept)
			fmt.Fprint(w, `{"schemaVersion":2}`)
		default:
			http.NotFound(w, r)
		}
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	host := strings.TrimPrefix(srv.URL, "http://")

	ref, _ := ParseRef(host + "/library/app:1.0.0")
	c := NewClient(RegistryConfig{})
	res, err := c.Resolve(context.Background(), ref, Policy{Kind: PolicySemver})
	if err != nil {
		t.Fatal(err)
	}
	if res.Tag != "1.2.0" || res.Digest != "sha256:abc123" {
		t.Fatalf("resolution = %+v", res)
	}
}

func TestResolveDatedTag(t *testing.T) {
	tags := []string{"RELEASE.2026-11-12T00-00-00Z", "RELEASE.2026-11-20T00-00-00Z", "latest"}
	mux := http.NewServeMux()
	mux.HandleFunc("/v2/", func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/tags/list"):
			json.NewEncoder(w).Encode(map[string]any{"tags": tags})
		case strings.Contains(r.URL.Path, "/manifests/"):
			w.Header().Set("Docker-Content-Digest", "sha256:mc")
			w.Header().Set("Content-Type", manifestAccept)
			fmt.Fprint(w, `{"schemaVersion":2}`)
		default:
			http.NotFound(w, r)
		}
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	host := strings.TrimPrefix(srv.URL, "http://")
	ref, _ := ParseRef(host + "/pgsty/mc:RELEASE.2026-11-12T00-00-00Z")
	res, err := NewClient(RegistryConfig{}).Resolve(context.Background(), ref, DefaultPolicy(ref.Tag))
	if err != nil {
		t.Fatal(err)
	}
	if res.Tag != "RELEASE.2026-11-20T00-00-00Z" || res.Digest != "sha256:mc" {
		t.Fatalf("resolution = %+v", res)
	}
}

func TestDatedSelect(t *testing.T) {
	p := Policy{Kind: PolicyDated}
	tags := []string{
		"RELEASE.2026-11-12T00-00-00Z",
		"RELEASE.2026-11-20T00-00-00Z",
		"RELEASE.2026-11-13T00-00-00Z.fips",
		"latest",
		"RELEASE.2026-11-20T00-00-00Z.fips",
	}
	got, err := p.Select("RELEASE.2026-11-12T00-00-00Z", tags)
	if err != nil {
		t.Fatal(err)
	}
	if got != "RELEASE.2026-11-20T00-00-00Z" {
		t.Fatalf("got %q, want RELEASE.2026-11-20T00-00-00Z (suffix must match)", got)
	}
	got, err = p.Select("RELEASE.2026-11-20T00-00-00Z.fips", tags)
	if err != nil {
		t.Fatal(err)
	}
	if got != "" {
		t.Fatalf("already newest, got %q", got)
	}
	if _, err := p.Select("v1.2.3", tags); err == nil {
		t.Fatal("non-dated current tag should be an error")
	}
}

func TestIsVersionTag(t *testing.T) {
	for _, tag := range []string{"4.1.4", "v1.2.3", "4.1.4-r0", "1.2.3+build"} {
		if !IsVersionTag(tag) {
			t.Errorf("%q should be a version", tag)
		}
	}
	for _, tag := range []string{"81f735fafaa405a3", "latest", "stable", "240915"} {
		if IsVersionTag(tag) {
			t.Errorf("%q should not be a version", tag)
		}
	}
}

func TestRegexRejectsSameVersion(t *testing.T) {
	p := Policy{Kind: PolicyRegex, Regex: `^(?P<version>[vV]?\d+(?:\.\d+)*)`}
	tags := []string{"4.1.4-r0-ls370", "4.1.4-r0-ls371", "4.1.3-r0"}
	got, err := p.Select("4.1.4", tags)
	if err != nil {
		t.Fatal(err)
	}
	if got != "" {
		t.Fatalf("same version should not be an update, got %q", got)
	}
	tags = append(tags, "4.1.5-r0")
	got, err = p.Select("4.1.4", tags)
	if err != nil {
		t.Fatal(err)
	}
	if got != "4.1.5-r0" {
		t.Fatalf("got %q, want 4.1.5-r0", got)
	}
}

func TestTagsFollowRelativeNextLink(t *testing.T) {
	var srv *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/v2/demo/tags/list", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("last") == "" {
			w.Header().Set("Link", "</v2/demo/tags/list?last=2>; rel=\"next\"")
			json.NewEncoder(w).Encode(map[string]any{"tags": []string{"1", "2"}})
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"tags": []string{"3"}})
	})
	srv = httptest.NewServer(mux)
	defer srv.Close()
	host := strings.TrimPrefix(srv.URL, "http://")
	ref, _ := ParseRef(host + "/demo:1")
	tags, _, err := NewClient(RegistryConfig{}).Tags(context.Background(), ref)
	if err != nil {
		t.Fatal(err)
	}
	if len(tags) != 3 {
		t.Fatalf("tags = %v", tags)
	}
}

func TestChannelCandidates(t *testing.T) {
	cases := []struct {
		alias string
		tags  []string
		want  string
	}{
		{
			"latest-pg17",
			[]string{"0.26.0-pg17", "0.27.1-pg17", "0.27.0-pg17", "0.27.1-pg18", "latest-pg17"},
			"0.27.1-pg17",
		},
		{
			"16-alpine",
			[]string{"16.16-alpine", "16.15-alpine", "16.16-alpine3.23", "17.0-alpine", "16-alpine"},
			"16.16-alpine",
		},
		{
			"16",
			[]string{"16.16", "16.15", "17.0", "16"},
			"16.16",
		},
		{
			"latest",
			[]string{"2.0.0", "1.2.3", "latest", "1.2.3-rc1"},
			"2.0.0",
		},
	}
	for _, c := range cases {
		got := channelCandidates(c.alias, c.tags)
		if len(got) == 0 || got[0] != c.want {
			t.Fatalf("channelCandidates(%q) = %v, want first %q", c.alias, got, c.want)
		}
	}
}

func TestResolveChannelToConcreteTag(t *testing.T) {
	digests := map[string]string{
		"latest-pg17": "sha256:new",
		"0.27.1-pg17": "sha256:new",
		"0.27.0-pg17": "sha256:old",
	}
	tags := []string{"latest-pg17", "0.27.0-pg17", "0.27.1-pg17"}
	mux := http.NewServeMux()
	mux.HandleFunc("/v2/", func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/tags/list"):
			json.NewEncoder(w).Encode(map[string]any{"tags": tags})
		case strings.Contains(r.URL.Path, "/manifests/"):
			tag := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
			dg, ok := digests[tag]
			if !ok {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Docker-Content-Digest", dg)
			w.Header().Set("Content-Type", manifestAccept)
			fmt.Fprint(w, `{"schemaVersion":2}`)
		default:
			http.NotFound(w, r)
		}
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	host := strings.TrimPrefix(srv.URL, "http://")
	ref, _ := ParseRef(host + "/paradedb/paradedb:latest-pg17")
	res, err := NewClient(RegistryConfig{}).Resolve(context.Background(), ref, Policy{Kind: PolicyChannel})
	if err != nil {
		t.Fatal(err)
	}
	if res.Tag != "0.27.1-pg17" || res.Digest != "sha256:new" {
		t.Fatalf("resolution = %+v", res)
	}
}

func TestSemverSelectAcrossBuildHashes(t *testing.T) {
	p := Policy{Kind: PolicySemver}
	tags := []string{
		"2026.5.10-df1f24fb7", // current
		"2026.7.30-0be6f8780",
		"2026.11.30-ac80ddb03",
		"2026.11.30-ffffffffff",
		"2026.11.34-abcdef123",
		"latest",
		"2026.9.1",
	}
	got, err := p.Select("2026.5.10-df1f24fb7", tags)
	if err != nil {
		t.Fatal(err)
	}
	if got != "2026.11.34-abcdef123" {
		t.Fatalf("got %q, want 2026.11.34-abcdef123", got)
	}
	// Same core with a different hash is a rebuild, not a version bump.
	got, err = p.Select("2026.11.30-ac80ddb03", []string{"2026.11.30-ac80ddb03", "2026.11.30-ffffffffff"})
	if err != nil {
		t.Fatal(err)
	}
	if got != "" {
		t.Fatalf("same core = %q, want no update", got)
	}
	// A plain numeric tag still needs an identical suffix.
	got, err = p.Select("1.2.3", []string{"1.2.4-alpine", "1.2.4"})
	if err != nil {
		t.Fatal(err)
	}
	if got != "1.2.4" {
		t.Fatalf("plain = %q, want 1.2.4", got)
	}
}
