package engine

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/hexgu/lzc-watchtower/internal/model"
)

type demoSpec struct {
	pkgID    string
	version  string
	sub      string
	homepage string
	images   map[string]string // service -> ref; "app" means application.image
	extra    map[string]string // extra files
}

var demoSpecs = []demoSpec{
	{"cloud.lazycat.app.qbittorrent", "5.2.2", "qbit", "https://github.com/qbittorrent/qBittorrent",
		map[string]string{"web": "ghcr.io/linuxserver/qbittorrent:5.2.2"}, nil},
	{"cloud.lazycat.app.immich", "1.119.0", "photos", "https://github.com/immich-app/immich",
		map[string]string{
			"server":           "ghcr.io/immich-app/immich-server:v1.119.0",
			"machine-learning": "ghcr.io/immich-app/immich-machine-learning:v1.119.0",
		}, nil},
	{"cloud.lazycat.app.gitea", "1.22.3", "git", "https://github.com/go-gitea/gitea",
		map[string]string{"web": "docker.io/gitea/gitea:1.22.3"}, nil},
	{"cloud.lazycat.app.vaultwarden", "1.32.1", "vault", "https://github.com/dani-garcia/vaultwarden",
		map[string]string{"web": "docker.io/vaultwarden/server:1.32.1"}, nil},
	{"cloud.lazycat.app.jellyfin", "10.10.3", "media", "https://github.com/jellyfin/jellyfin",
		map[string]string{"web": "docker.io/jellyfin/jellyfin:10.10.3"}, nil},
	{"cloud.lazycat.app.watchtower", "0.3.5", "updater", "https://github.com/hexgu/lzc-watchtower",
		map[string]string{"app": "ghcr.io/hexgu/lzc-watchtower:0.3.5"}, nil},
	{"cloud.lazycat.app.kavita", "0.8.4", "read", "https://github.com/Kareadita/Kavita",
		map[string]string{"web": "ghcr.io/kareadita/kavita:{{ .KAVITA_VERSION }}"}, nil},
	{"cloud.lazycat.app.photoprism", "240915", "prism", "https://github.com/photoprism/photoprism",
		map[string]string{"web": "docker.io/photoprism/photoprism:240915"},
		map[string]string{"images.lock": "{}"}},
	{"cloud.lazycat.app.transmission", "4.1.4", "trans", "https://github.com/transmission/transmission",
		map[string]string{"transmission": "registry.lazycat.cloud/czyt/linuxserver/transmission:81f735fafaa405a3"}, nil},
}

// SeedDemo writes synthetic LPKs and sample updates so the UI is explorable
// without a real LazyCat box.
func (e *Engine) SeedDemo(ctx context.Context) error {
	if v, _ := e.st.GetSetting("demo_seeded"); v == "1" {
		return nil
	}
	if err := os.MkdirAll(e.cfg.LPKDir, 0o755); err != nil {
		return err
	}
	for _, sp := range demoSpecs {
		data, err := buildDemoLPK(sp)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(e.cfg.LPKDir, sp.pkgID+".lpk"), data, 0o644); err != nil {
			return err
		}
	}
	e.st.SetSetting(KeyAdminUID, "uid-admin")
	e.st.SetSetting(KeyDryRun, "1")
	e.st.SetSetting(KeyVersionPolicy, "follow_tag")
	if err := e.Refresh(ctx); err != nil {
		return err
	}
	for _, pkg := range []string{
		"cloud.lazycat.app.qbittorrent",
		"cloud.lazycat.app.immich",
		"cloud.lazycat.app.vaultwarden",
	} {
		if err := e.st.SetAllImagesEnabled(pkg, true); err != nil {
			return err
		}
	}
	e.seedCandidates()
	e.seedHistory()
	return e.st.SetSetting("demo_seeded", "1")
}

func (e *Engine) seedCandidates() {
	type cand struct {
		pkgID  string
		imgSvc string
		from   string
		to     string
		fromDg string
		toDg   string
		major  bool
		toVer  string
	}
	cands := []cand{
		{"cloud.lazycat.app.qbittorrent", "web", "ghcr.io/linuxserver/qbittorrent:5.2.2", "ghcr.nju.edu.cn/linuxserver/qbittorrent:5.2.5", "sha256:1a2b", "sha256:9f8e", false, "5.2.5"},
		{"cloud.lazycat.app.vaultwarden", "web", "docker.io/vaultwarden/server:1.32.1", "docker.1ms.run/vaultwarden/server:1.33.0", "sha256:aa11", "sha256:bb22", false, "1.33.0"},
		{"cloud.lazycat.app.gitea", "web", "docker.io/gitea/gitea:1.22.3", "docker.1ms.run/gitea/gitea:2.0.0", "sha256:cc33", "sha256:dd44", true, "2.0.0"},
	}
	for _, c := range cands {
		app, _ := e.st.GetApp(c.pkgID)
		if app == nil {
			continue
		}
		ch := model.Changes{
			Images: []model.ImageChange{{Service: c.imgSvc, Location: "manifest", FromRef: c.from, ToRef: c.to,
				FromDigest: c.fromDg, ToDigest: c.toDg, MajorJump: c.major}},
			FromVersion: app.Version, ToVersion: c.toVer,
		}
		raw, _ := json.Marshal(ch)
		u := model.Update{ID: newID("upd"), PkgID: c.pkgID, Title: app.Title, State: model.StateAvailable,
			FromVersion: app.Version, ToVersion: c.toVer, ChangesJSON: string(raw),
			CreatedAt: time.Now().Unix(), UpdatedAt: time.Now().Unix()}
		e.st.CreateUpdate(u)
	}
	// Immich has two images in one candidate.
	if app, _ := e.st.GetApp("cloud.lazycat.app.immich"); app != nil {
		ch := model.Changes{
			Images: []model.ImageChange{
				{Service: "server", Location: "manifest", FromRef: "ghcr.io/immich-app/immich-server:v1.119.0", ToRef: "ghcr.nju.edu.cn/immich-app/immich-server:v1.120.0", FromDigest: "sha256:s1", ToDigest: "sha256:s2"},
				{Service: "machine-learning", Location: "manifest", FromRef: "ghcr.io/immich-app/immich-machine-learning:v1.119.0", ToRef: "ghcr.nju.edu.cn/immich-app/immich-machine-learning:v1.120.0", FromDigest: "sha256:m1", ToDigest: "sha256:m2"},
			},
			FromVersion: app.Version, ToVersion: "1.120.0",
		}
		raw, _ := json.Marshal(ch)
		e.st.CreateUpdate(model.Update{ID: newID("upd"), PkgID: app.PkgID, Title: app.Title, State: model.StateAvailable,
			FromVersion: app.Version, ToVersion: "1.120.0", ChangesJSON: string(raw),
			CreatedAt: time.Now().Unix(), UpdatedAt: time.Now().Unix()})
	}
}

func (e *Engine) seedHistory() {
	past := time.Now().Add(-72 * time.Hour).Unix()
	ch := model.Changes{Images: []model.ImageChange{{Service: "web", Location: "manifest",
		FromRef: "docker.io/gitea/gitea:1.21.0", ToRef: "docker.io/gitea/gitea:1.22.3", FromDigest: "sha256:o1", ToDigest: "sha256:o2"}},
		FromVersion: "1.21.0", ToVersion: "1.22.3"}
	raw, _ := json.Marshal(ch)
	e.st.CreateUpdate(model.Update{ID: "upd-hist-1", PkgID: "cloud.lazycat.app.gitea", Title: "Gitea", State: model.StateDone,
		FromVersion: "1.21.0", ToVersion: "1.22.3", ChangesJSON: string(raw), CreatedAt: past, UpdatedAt: past + 900,
		ApprovedAt: past + 60, AppliedAt: past + 120, VerifiedAt: past + 600, ActorUID: "uid-admin", LPKSHA256: "e3b0c442..."})
	e.st.AddAudit(model.Audit{At: past + 600, ActorUID: "uid-admin", Action: "apply_ok", Target: "upd-hist-1"})
	e.st.AddAudit(model.Audit{At: past + 60, ActorUID: "uid-admin", Action: "approve", Target: "upd-hist-1"})
	past2 := time.Now().Add(-24 * time.Hour).Unix()
	ch2 := model.Changes{Images: []model.ImageChange{{Service: "web", Location: "manifest",
		FromRef: "docker.1ms.run/vaultwarden/server:1.31.0", ToRef: "docker.1ms.run/vaultwarden/server:1.32.0"}},
		FromVersion: "1.31.0", ToVersion: "1.32.0"}
	raw2, _ := json.Marshal(ch2)
	e.st.CreateUpdate(model.Update{ID: "upd-hist-2", PkgID: "cloud.lazycat.app.vaultwarden", Title: "Vaultwarden", State: model.StateDegraded,
		FromVersion: "1.31.0", ToVersion: "1.32.0", ChangesJSON: string(raw2), Error: "installed image digest differs from candidate",
		CreatedAt: past2, UpdatedAt: past2 + 300, ActorUID: "uid-admin"})
	e.st.AddAudit(model.Audit{At: past2 + 300, ActorUID: "uid-admin", Action: "apply_failed", Target: "upd-hist-2", DetailJSON: "digest mismatch"})
}

func buildDemoLPK(sp demoSpec) ([]byte, error) {
	pkg := fmt.Sprintf("package: %s\nversion: %q\nname: %s\n", sp.pkgID, sp.version, sp.pkgID)
	if sp.homepage != "" {
		pkg += "homepage: " + sp.homepage + "\n"
	}
	var b bytes.Buffer
	b.WriteString("application:\n  subdomain: " + sp.sub + "\n")
	if img, ok := sp.images["app"]; ok {
		b.WriteString("  image: " + img + "\n")
	}
	b.WriteString("services:\n")
	for svc, img := range sp.images {
		if svc == "app" {
			continue
		}
		fmt.Fprintf(&b, "  %s:\n    image: %s\n", svc, img)
	}
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	files := map[string]string{
		"package.yml":        pkg,
		"lzc-manifest.yml":   b.String(),
		"content/index.html": "<h1>" + sp.pkgID + "</h1>",
	}
	for k, v := range sp.extra {
		files[k] = v
	}
	for _, name := range []string{"package.yml", "lzc-manifest.yml", "content/index.html", "images.lock"} {
		body, ok := files[name]
		if !ok {
			continue
		}
		tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg})
		tw.Write([]byte(body))
	}
	tw.Close()
	return buf.Bytes(), nil
}
