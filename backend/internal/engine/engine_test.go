package engine

import (
	"context"
	"path/filepath"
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
	ch := []model.ImageChange{{ToRef: "ghcr.io/x/y:2.5.1"}}
	if got, _ := e.computeVersion(app, ch); got != "2.5.1" {
		t.Fatalf("follow_tag version = %q", got)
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
