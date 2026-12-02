package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hexgu/lzc-watchtower/internal/config"
	"github.com/hexgu/lzc-watchtower/internal/model"
	"github.com/hexgu/lzc-watchtower/internal/pkgserve"
	"github.com/hexgu/lzc-watchtower/internal/platform"
	"github.com/hexgu/lzc-watchtower/internal/registry"
	"github.com/hexgu/lzc-watchtower/internal/store"
)

func newTestEngine(t *testing.T) *Engine {
	t.Helper()
	dir := t.TempDir()
	cfg := &config.Config{StateDir: dir, LPKDir: filepath.Join(dir, "lpks"), CheckInterval: time.Hour, DryRun: true}
	if err := cfg.EnsureDirs(); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(cfg.DBDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	e, err := New(cfg, st, platform.NewMock(), NewHub(), pkgserve.New())
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestSeedDemoInventory(t *testing.T) {
	e := newTestEngine(t)
	if err := e.SeedDemo(context.Background()); err != nil {
		t.Fatal(err)
	}
	apps, err := e.st.ListApps()
	if err != nil {
		t.Fatal(err)
	}
	if len(apps) != 9 {
		t.Fatalf("want 9 apps, got %d", len(apps))
	}
	reasons := map[string]string{}
	for _, a := range apps {
		reasons[a.PkgID] = a.UnsupportedReason
	}
	cases := map[string]string{
		"cloud.lazycat.app.jellyfin":   "multi_instance",
		"cloud.lazycat.app.kavita":     "templated",
		"cloud.lazycat.app.photoprism": "embedded_image",
		"cloud.lazycat.app.watchtower": "self",
	}
	for pkg, want := range cases {
		if reasons[pkg] != want {
			t.Errorf("%s reason = %q, want %q", pkg, reasons[pkg], want)
		}
	}
	// Supported apps must have parsed image rows.
	imgs, err := e.st.ListImages("cloud.lazycat.app.immich")
	if err != nil {
		t.Fatal(err)
	}
	if len(imgs) != 2 {
		t.Fatalf("immich images = %d, want 2", len(imgs))
	}
}

func TestSameImage(t *testing.T) {
	im := model.Image{CurrentTag: "1.2.3", CurrentDigest: "sha256:a"}
	if !sameImage(im, &registry.Resolution{Tag: "1.2.3", Digest: "sha256:a"}) {
		t.Fatal("same digest should be up to date")
	}
	if sameImage(im, &registry.Resolution{Tag: "1.2.4", Digest: "sha256:b"}) {
		t.Fatal("newer tag should be a candidate")
	}
	if sameImage(im, &registry.Resolution{Tag: "1.2.3", Digest: "sha256:b"}) {
		t.Fatal("changed digest should be a candidate")
	}
}

func TestMajorJump(t *testing.T) {
	if !majorJump("1.2.3", "2.0.0") {
		t.Fatal("1.x -> 2.x is a major jump")
	}
	if majorJump("1.2.3", "1.3.0") {
		t.Fatal("minor bump is not a major jump")
	}
}

func TestComputeVersion(t *testing.T) {
	e := newTestEngine(t)
	e.st.SetSetting(KeyVersionPolicy, "build_suffix")
	app := &model.App{Version: "1.2.3"}
	got, _ := e.computeVersion(app, nil)
	if got == "1.2.3" || got[:len("1.2.3")] != "1.2.3" {
		t.Fatalf("build_suffix version = %q", got)
	}
	e.st.SetSetting(KeyVersionPolicy, "keep")
	if got, _ := e.computeVersion(app, nil); got != "1.2.3" {
		t.Fatalf("keep version = %q", got)
	}
	e.st.SetSetting(KeyVersionPolicy, "follow_tag")
	// Without a version source no image may rename the app version.
	ch := []model.ImageChange{{ToRef: "ghcr.io/x/y:2.5.1"}}
	if got, _ := e.computeVersion(app, ch); got != "1.2.3" {
		t.Fatalf("follow_tag without source version = %q", got)
	}
}

func TestFollowTagUsesVersionSource(t *testing.T) {
	e := newTestEngine(t)
	if err := e.SeedDemo(context.Background()); err != nil {
		t.Fatal(err)
	}
	app, err := e.st.GetApp("cloud.lazycat.app.qbittorrent")
	if err != nil || app == nil {
		t.Fatal(err)
	}
	changes := []model.ImageChange{{
		Service: "web", Location: "manifest",
		ToRef: "ghcr.nju.edu.cn/linuxserver/qbittorrent:5.2.5",
	}}
	got, note := e.computeVersion(app, changes)
	if got != "5.2.5" {
		t.Fatalf("version = %q, want 5.2.5 (%s)", got, note)
	}
}

func TestSidecarTagDoesNotRenameVersion(t *testing.T) {
	e := newTestEngine(t)
	if err := e.SeedDemo(context.Background()); err != nil {
		t.Fatal(err)
	}
	app, err := e.st.GetApp("cloud.lazycat.app.qbittorrent")
	if err != nil || app == nil {
		t.Fatal(err)
	}
	// Only the postgres sidecar moves; the version-source web image did not.
	changes := []model.ImageChange{{
		Service: "db", Location: "manifest",
		ToRef: "docker.1ms.run/library/postgres:16.6-alpine",
	}}
	got, note := e.computeVersion(app, changes)
	if got != app.Version {
		t.Fatalf("version = %q, want %q (%s)", got, app.Version, note)
	}
}

func TestCheckDigestPolicyKeepsPullRef(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/v2/library/postgres/manifests/16-alpine", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Docker-Content-Digest", "sha256:aaa")
		fmt.Fprint(w, `{"schemaVersion":2}`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	host := strings.TrimPrefix(srv.URL, "http://")

	e := newTestEngine(t)
	pkg := "cloud.lazycat.app.demo"
	if err := e.st.UpsertApp(model.App{PkgID: pkg, Version: "1.0.0", Supported: true}); err != nil {
		t.Fatal(err)
	}
	pull := "docker.1ms.run/library/postgres:16-alpine"
	if err := e.st.ReplaceImages(pkg, []model.Image{{
		Service: "db", Location: "manifest",
		OriginRef: "registry.lazycat.cloud/x/postgres:81f735", CurrentRef: "registry.lazycat.cloud/x/postgres:81f735",
		CurrentTag: "16-alpine", CheckRepo: host + "/library/postgres", PullRef: pull,
		Policy: registry.PolicyDigest, SourceOverride: true, Enabled: true,
	}}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.CheckApp(context.Background(), pkg); err != nil {
		t.Fatal(err)
	}
	imgs, err := e.st.ListImages(pkg)
	if err != nil {
		t.Fatal(err)
	}
	if imgs[0].PullRef != pull {
		t.Fatalf("pull ref = %q, want %q", imgs[0].PullRef, pull)
	}
	if imgs[0].CurrentDigest != "sha256:aaa" {
		t.Fatalf("baseline digest = %q", imgs[0].CurrentDigest)
	}
}

func TestChannelMovesToConcreteTag(t *testing.T) {
	digests := map[string]string{
		"latest-pg17": "sha256:d1",
		"0.27.1-pg17": "sha256:d1",
		"0.28.0-pg17": "sha256:d2",
	}
	tags := []string{"latest-pg17", "0.27.1-pg17", "0.28.0-pg17"}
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
			fmt.Fprint(w, `{"schemaVersion":2}`)
		default:
			http.NotFound(w, r)
		}
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	host := strings.TrimPrefix(srv.URL, "http://")

	e := newTestEngine(t)
	pkg := "cloud.lazycat.app.demo"
	if err := e.st.UpsertApp(model.App{PkgID: pkg, Version: "0.0.0", Supported: true}); err != nil {
		t.Fatal(err)
	}
	repo := host + "/paradedb/paradedb"
	if err := e.st.ReplaceImages(pkg, []model.Image{{
		Service: "db", Location: "manifest",
		OriginRef: repo + ":0.27.1-pg17", CurrentRef: repo + ":0.27.1-pg17", CurrentTag: "0.27.1-pg17",
		CheckRepo: repo, CheckTag: "latest-pg17", PullRef: repo + ":latest-pg17",
		Policy: registry.PolicyChannel, SourceOverride: true, Enabled: true,
	}}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.CheckApp(context.Background(), pkg); err != nil {
		t.Fatal(err)
	}
	imgs, _ := e.st.ListImages(pkg)
	if imgs[0].CurrentDigest != "sha256:d1" || imgs[0].CheckTag != "latest-pg17" {
		t.Fatalf("after baseline: %+v", imgs[0])
	}
	if ups, _ := e.st.ListUpdates("AVAILABLE"); len(ups) != 0 {
		t.Fatalf("up to date produced %d updates", len(ups))
	}

	// The alias moves; the update must change the tag, not just the digest.
	digests["latest-pg17"] = "sha256:d2"
	e.reg = registry.NewClient(registry.RegistryConfig{})
	if _, err := e.CheckApp(context.Background(), pkg); err != nil {
		t.Fatal(err)
	}
	ups, _ := e.st.ListUpdates("AVAILABLE")
	if len(ups) != 1 {
		t.Fatalf("updates = %d, want 1", len(ups))
	}
	var ch model.Changes
	if err := json.Unmarshal([]byte(ups[0].ChangesJSON), &ch); err != nil {
		t.Fatal(err)
	}
	if got, want := ch.Images[0].ToRef, repo+":0.28.0-pg17"; got != want {
		t.Fatalf("to ref = %q, want %q", got, want)
	}
	if ch.FromVersion != ch.ToVersion {
		t.Fatalf("sidecar channel changed version %q -> %q", ch.FromVersion, ch.ToVersion)
	}
}

func TestReleaseSourceDerivation(t *testing.T) {
	cases := []struct {
		homepage string
		manual   string
		repo     string
		source   string
	}{
		{"https://github.com/qbittorrent/qBittorrent", "", "qbittorrent/qBittorrent", "homepage"},
		{"https://beszel.dev", "", "", "none"},
		{"https://beszel.dev", "foo/bar", "foo/bar", "manual"},
		{"https://github.com/a/b", "foo/bar", "foo/bar", "manual"},
	}
	for _, c := range cases {
		repo, source := ReleaseSource(&model.App{Homepage: c.homepage, ReleaseRepo: c.manual})
		if repo != c.repo || source != c.source {
			t.Fatalf("%q/%q: got %q/%q", c.homepage, c.manual, repo, source)
		}
	}
	if repo, source := ReleaseSource(nil); repo != "" || source != "none" {
		t.Fatalf("nil app: %q/%q", repo, source)
	}
}

func TestDemoHomepagesSeeded(t *testing.T) {
	e := newTestEngine(t)
	if err := e.SeedDemo(context.Background()); err != nil {
		t.Fatal(err)
	}
	app, err := e.st.GetApp("cloud.lazycat.app.qbittorrent")
	if err != nil || app == nil {
		t.Fatalf("app=%v err=%v", app, err)
	}
	if app.Homepage != "https://github.com/qbittorrent/qBittorrent" {
		t.Fatalf("homepage = %q", app.Homepage)
	}
	if repo, source := ReleaseSource(app); repo != "qbittorrent/qBittorrent" || source != "homepage" {
		t.Fatalf("release source = %q/%q", repo, source)
	}
}

func TestCheckClearsStaleErrorWhenNothingNewer(t *testing.T) {
	tags := []string{"RELEASE.2026-11-12T00-00-00Z", "RELEASE.2026-08-06T00-00-00Z"}
	mux := http.NewServeMux()
	mux.HandleFunc("/v2/pgsty/mc/tags/list", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"tags": tags})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	host := strings.TrimPrefix(srv.URL, "http://")

	e := newTestEngine(t)
	pkg := "cloud.lazycat.app.demo"
	if err := e.st.UpsertApp(model.App{PkgID: pkg, Version: "1.0.0", Supported: true}); err != nil {
		t.Fatal(err)
	}
	if err := e.st.ReplaceImages(pkg, []model.Image{{
		Service: "init", Location: "manifest",
		OriginRef: "docker.1ms.run/rustfs/rc:v0.1.38", CurrentRef: "docker.1ms.run/rustfs/rc:v0.1.38",
		CurrentTag: "v0.1.38", CheckRepo: host + "/pgsty/mc", CheckTag: "RELEASE.2026-11-12T00-00-00Z",
		PullRef: "docker.1ms.run/pgsty/mc:RELEASE.2026-11-12T00-00-00Z",
		Policy:  registry.PolicyDated, SourceOverride: true, Enabled: true,
	}}); err != nil {
		t.Fatal(err)
	}
	imgs, _ := e.st.ListImages(pkg)
	if err := e.st.SetImageCheck(imgs[0].ID, "", "", "ERROR", "network", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := e.CheckApp(context.Background(), pkg); err != nil {
		t.Fatal(err)
	}
	imgs, err := e.st.ListImages(pkg)
	if err != nil {
		t.Fatal(err)
	}
	if imgs[0].Status != "OK" || imgs[0].Error != "" {
		t.Fatalf("status = %q/%q, want OK with no error", imgs[0].Status, imgs[0].Error)
	}
	if imgs[0].CheckTag != "RELEASE.2026-11-12T00-00-00Z" {
		t.Fatalf("check tag = %q", imgs[0].CheckTag)
	}
}

func TestRefreshPrunesUninstalledApps(t *testing.T) {
	e := newTestEngine(t)
	gone := "cloud.lazycat.app.gone"
	if err := e.st.UpsertApp(model.App{PkgID: gone, Title: "Gone", Version: "1.0.0", LastSeenAt: 1}); err != nil {
		t.Fatal(err)
	}
	if err := e.st.ReplaceImages(gone, []model.Image{{
		Service: "web", Location: "manifest",
		OriginRef: "ghcr.io/x/y:1.0.0", CurrentRef: "ghcr.io/x/y:1.0.0", CurrentTag: "1.0.0",
	}}); err != nil {
		t.Fatal(err)
	}
	if err := e.st.CreateUpdate(model.Update{ID: "upd-gone-open", PkgID: gone, State: model.StateAvailable, CreatedAt: 1, UpdatedAt: 1}); err != nil {
		t.Fatal(err)
	}
	if err := e.st.CreateUpdate(model.Update{ID: "upd-gone-done", PkgID: gone, State: model.StateDone, CreatedAt: 1, UpdatedAt: 1}); err != nil {
		t.Fatal(err)
	}

	// The mock platform does not report "gone", so a rescan must remove it.
	if err := e.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}

	if app, err := e.st.GetApp(gone); err != nil {
		t.Fatal(err)
	} else if app != nil {
		t.Fatal("uninstalled app still present in the store")
	}
	if imgs, err := e.st.ListImages(gone); err != nil {
		t.Fatal(err)
	} else if len(imgs) != 0 {
		t.Fatalf("uninstalled app left %d image rows", len(imgs))
	}
	if u, err := e.st.GetUpdate("upd-gone-open"); err != nil {
		t.Fatal(err)
	} else if u != nil {
		t.Fatal("open candidate of an uninstalled app should be removed")
	}
	if u, err := e.st.GetUpdate("upd-gone-done"); err != nil {
		t.Fatal(err)
	} else if u == nil {
		t.Fatal("finished history of an uninstalled app should be kept")
	}
	apps, err := e.st.ListApps()
	if err != nil {
		t.Fatal(err)
	}
	if len(apps) != 9 {
		t.Fatalf("want the 9 platform apps, got %d", len(apps))
	}
}
