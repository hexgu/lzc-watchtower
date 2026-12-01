package store

import (
	"testing"

	"github.com/hexgu/lzc-watchtower/internal/model"
	"github.com/hexgu/lzc-watchtower/internal/registry"
)

func TestStoreRoundTrip(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	if err := s.SetSetting("admin_uid", "u1"); err != nil {
		t.Fatal(err)
	}
	if v, _ := s.GetSetting("admin_uid"); v != "u1" {
		t.Fatalf("setting = %q", v)
	}

	app := model.App{PkgID: "cloud.lazycat.app.demo", Version: "1.0.0", Title: "Demo", Supported: true}
	if err := s.UpsertApp(app); err != nil {
		t.Fatal(err)
	}
	apps, err := s.ListApps()
	if err != nil || len(apps) != 1 {
		t.Fatalf("apps=%v err=%v", apps, err)
	}

	if err := s.ReplaceImages(app.PkgID, []model.Image{{Service: "web", Location: "manifest", CurrentRef: "nginx:1", Policy: "semver", Enabled: true}}); err != nil {
		t.Fatal(err)
	}
	imgs, err := s.ListImages(app.PkgID)
	if err != nil || len(imgs) != 1 || imgs[0].Service != "web" {
		t.Fatalf("images=%v err=%v", imgs, err)
	}

	u := model.Update{ID: "upd1", PkgID: app.PkgID, State: "AVAILABLE", FromVersion: "1.0.0", ToVersion: "1.0.1"}
	if err := s.CreateUpdate(u); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateState("upd1", "APPROVED", func(u *model.Update) { u.ApprovedAt = 42 }); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetUpdate("upd1")
	if err != nil || got.State != "APPROVED" || got.ApprovedAt != 42 {
		t.Fatalf("update=%+v err=%v", got, err)
	}
}

func TestSourceOverrideSurvivesRescan(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	pkg := "cloud.lazycat.app.demo"
	if err := s.UpsertApp(model.App{PkgID: pkg, Version: "4.1.4", Supported: false, UnsupportedReason: "no_upstream"}); err != nil {
		t.Fatal(err)
	}
	base := model.Image{Service: "web", Location: "manifest",
		OriginRef: "registry.lazycat.cloud/x/web:abc123", CurrentRef: "registry.lazycat.cloud/x/web:abc123",
		CurrentTag: "abc123", PullRef: "registry.lazycat.cloud/x/web:abc123", Policy: "semver"}
	if err := s.ReplaceImages(pkg, []model.Image{base}); err != nil {
		t.Fatal(err)
	}
	imgs, err := s.ListImages(pkg)
	if err != nil || len(imgs) != 1 {
		t.Fatalf("images=%v err=%v", imgs, err)
	}
	id := imgs[0].ID
	if err := s.SetImageSource(pkg, id, base.OriginRef, "docker.1ms.run/x/web", "4.1.4", "docker.1ms.run/x/web:4.1.4", "regex", `{"kind":"regex","regex":"x"}`); err != nil {
		t.Fatal(err)
	}
	// A rescan must not wipe the user's source or upstream tag.
	rescan := base
	rescan.OriginRef = "registry.lazycat.cloud/x/web:def456"
	rescan.CurrentRef = "registry.lazycat.cloud/x/web:def456"
	rescan.CurrentTag = "def456"
	rescan.PullRef = "registry.lazycat.cloud/x/web:def456"
	if err := s.ReplaceImages(pkg, []model.Image{rescan}); err != nil {
		t.Fatal(err)
	}
	imgs, _ = s.ListImages(pkg)
	im := imgs[0]
	if im.CheckRepo != "docker.1ms.run/x/web" || im.CheckTag != "4.1.4" ||
		im.PullRef != "docker.1ms.run/x/web:4.1.4" || im.Policy != "regex" || !im.SourceOverride {
		t.Fatalf("source override lost: %+v", im)
	}
	if im.OriginRef != "registry.lazycat.cloud/x/web:def456" || im.CurrentTag != "def456" {
		t.Fatalf("installed ref not refreshed: %+v", im)
	}
}

func TestImageTrackingToggle(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	pkg := "cloud.lazycat.app.demo"
	if err := s.ReplaceImages(pkg, []model.Image{{Service: "web", Location: "manifest"}}); err != nil {
		t.Fatal(err)
	}
	if ok, _ := s.AnyImagesEnabled(pkg); ok {
		t.Fatal("new images should be opt-in")
	}
	if err := s.SetAllImagesEnabled(pkg, true); err != nil {
		t.Fatal(err)
	}
	if ok, _ := s.AnyImagesEnabled(pkg); !ok {
		t.Fatal("tracking toggle did not enable images")
	}
}

func TestVersionSourcePreservedAcrossRescan(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	pkg := "cloud.lazycat.app.demo"
	if err := s.ReplaceImages(pkg, []model.Image{
		{Service: "curl", Location: "manifest", CurrentTag: "8.10.1", VersionSource: true},
		{Service: "app", Location: "manifest", CurrentTag: "1.2.3"},
	}); err != nil {
		t.Fatal(err)
	}
	imgs, _ := s.ListImages(pkg)
	var appID int64
	for _, im := range imgs {
		if im.Service == "app" {
			appID = im.ID
		}
	}
	if err := s.SetVersionSource(pkg, appID); err != nil {
		t.Fatal(err)
	}
	// Inventory now prefers the "curl" image; the user's choice must win.
	if err := s.ReplaceImages(pkg, []model.Image{
		{Service: "curl", Location: "manifest", CurrentTag: "8.10.1", VersionSource: true},
		{Service: "app", Location: "manifest", CurrentTag: "1.2.3"},
	}); err != nil {
		t.Fatal(err)
	}
	imgs, _ = s.ListImages(pkg)
	var sources []string
	for _, im := range imgs {
		if im.VersionSource {
			sources = append(sources, im.Service)
		}
	}
	if len(sources) != 1 || sources[0] != "app" {
		t.Fatalf("version sources = %v, want [app]", sources)
	}
}

func TestEmptyListsAreArrays(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ups, err := s.ListUpdates("AVAILABLE")
	if err != nil || ups == nil || len(ups) != 0 {
		t.Fatalf("updates=%#v err=%v (nil slice marshals to null)", ups, err)
	}
	aud, err := s.ListAudit(10)
	if err != nil || aud == nil || len(aud) != 0 {
		t.Fatalf("audit=%#v err=%v (nil slice marshals to null)", aud, err)
	}
}

func TestEnsureVersionSourceSkipsFloatingTags(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	pkg := "cloud.lazycat.app.demo"
	if err := s.ReplaceImages(pkg, []model.Image{
		{Service: "db", Location: "manifest", CurrentTag: "16-alpine"},
		{Service: "app", Location: "manifest", CurrentTag: "0.0.1"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.EnsureVersionSource(pkg); err != nil {
		t.Fatal(err)
	}
	imgs, _ := s.ListImages(pkg)
	for _, im := range imgs {
		if im.VersionSource != (im.Service == "app") {
			t.Fatalf("%s version source = %v", im.Service, im.VersionSource)
		}
	}

	onlyFloating := "cloud.lazycat.app.float"
	if err := s.ReplaceImages(onlyFloating, []model.Image{
		{Service: "db", Location: "manifest", CurrentTag: "16-alpine"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.EnsureVersionSource(onlyFloating); err != nil {
		t.Fatal(err)
	}
	imgs, _ = s.ListImages(onlyFloating)
	if imgs[0].VersionSource {
		t.Fatal("floating tag must not become the version source")
	}
}

func TestMigrateCheckTagAndChannelPolicy(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	pkg := "cloud.lazycat.app.demo"
	if err := s.ReplaceImages(pkg, []model.Image{{
		Service: "db", Location: "manifest",
		OriginRef: "registry.lazycat.cloud/x/db:abc123", CurrentRef: "registry.lazycat.cloud/x/db:abc123",
		CurrentTag: "latest-pg17", CheckRepo: "docker.io/paradedb/paradedb",
		PullRef: "docker.1ms.run/paradedb/paradedb:latest-pg17",
		Policy:  "pinned", SourceOverride: true,
	}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`DELETE FROM settings WHERE key IN ('check_tag_v1','channel_policy_v1')`); err != nil {
		t.Fatal(err)
	}
	s.Close()

	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	imgs, err := s.ListImages(pkg)
	if err != nil {
		t.Fatal(err)
	}
	if imgs[0].CheckTag != "latest-pg17" {
		t.Fatalf("check tag = %q, want latest-pg17", imgs[0].CheckTag)
	}
	if imgs[0].Policy != registry.PolicyChannel {
		t.Fatalf("policy = %q, want channel", imgs[0].Policy)
	}
}

func TestMigrateDatedPolicy(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	pkg := "cloud.lazycat.app.lobehub"
	if err := s.ReplaceImages(pkg, []model.Image{{
		Service: "minio", Location: "manifest",
		OriginRef: "registry.lazycat.cloud/x/mc:t", CurrentRef: "registry.lazycat.cloud/x/mc:t",
		CurrentTag: "RELEASE.2026-11-12T00-00-00Z", CheckRepo: "docker.io/pgsty/mc",
		Policy: "pinned",
	}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`DELETE FROM settings WHERE key = 'dated_policy_v1'`); err != nil {
		t.Fatal(err)
	}
	s.Close()

	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	imgs, err := s.ListImages(pkg)
	if err != nil {
		t.Fatal(err)
	}
	if imgs[0].Policy != registry.PolicyDated {
		t.Fatalf("policy = %q, want dated", imgs[0].Policy)
	}
}

func TestRescanKeepsDigestForSameRef(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	pkg := "cloud.lazycat.app.demo"
	base := model.Image{Service: "db", Location: "manifest",
		OriginRef: "docker.1ms.run/x/db:0.27.1-pg17", CurrentRef: "docker.1ms.run/x/db:0.27.1-pg17",
		CurrentTag: "0.27.1-pg17", CurrentDigest: "sha256:aaa"}
	if err := s.ReplaceImages(pkg, []model.Image{base}); err != nil {
		t.Fatal(err)
	}
	rescan := base
	rescan.CurrentDigest = ""
	if err := s.ReplaceImages(pkg, []model.Image{rescan}); err != nil {
		t.Fatal(err)
	}
	imgs, _ := s.ListImages(pkg)
	if imgs[0].CurrentDigest != "sha256:aaa" {
		t.Fatalf("digest not kept for same ref: %q", imgs[0].CurrentDigest)
	}
	rescan.CurrentRef = "docker.1ms.run/x/db:0.28.0-pg17"
	rescan.CurrentTag = "0.28.0-pg17"
	if err := s.ReplaceImages(pkg, []model.Image{rescan}); err != nil {
		t.Fatal(err)
	}
	imgs, _ = s.ListImages(pkg)
	if imgs[0].CurrentDigest != "" {
		t.Fatalf("digest kept for a new ref: %q", imgs[0].CurrentDigest)
	}
}

func TestHomepageAndReleaseRepo(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	pkg := "cloud.lazycat.app.demo"
	if err := s.UpsertApp(model.App{PkgID: pkg, Version: "1.0.0", Homepage: "https://github.com/o/r"}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetAppReleaseRepo(pkg, "other/repo"); err != nil {
		t.Fatal(err)
	}
	// A rescan carries the homepage but must not clear the manual override.
	if err := s.UpsertApp(model.App{PkgID: pkg, Version: "1.0.1", Homepage: "https://github.com/o/r"}); err != nil {
		t.Fatal(err)
	}
	app, err := s.GetApp(pkg)
	if err != nil || app == nil {
		t.Fatalf("app=%v err=%v", app, err)
	}
	if app.Homepage != "https://github.com/o/r" || app.ReleaseRepo != "other/repo" || app.Version != "1.0.1" {
		t.Fatalf("app = %+v", app)
	}
	if err := s.SetAppReleaseRepo(pkg, ""); err != nil {
		t.Fatal(err)
	}
	app, _ = s.GetApp(pkg)
	if app.ReleaseRepo != "" {
		t.Fatalf("release repo not cleared: %+v", app)
	}
}
