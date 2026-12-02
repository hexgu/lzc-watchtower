// Package engine schedules checks, builds LPKs and drives platform installs.
package engine

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/hexgu/lzc-watchtower/internal/config"
	"github.com/hexgu/lzc-watchtower/internal/inventory"
	"github.com/hexgu/lzc-watchtower/internal/lpk"
	"github.com/hexgu/lzc-watchtower/internal/model"
	"github.com/hexgu/lzc-watchtower/internal/pkgserve"
	"github.com/hexgu/lzc-watchtower/internal/platform"
	"github.com/hexgu/lzc-watchtower/internal/registry"
	"github.com/hexgu/lzc-watchtower/internal/release"
	"github.com/hexgu/lzc-watchtower/internal/secret"
	"github.com/hexgu/lzc-watchtower/internal/store"
)

// selfPkgID is excluded from tracking.
const selfPkgID = "cloud.lazycat.app.watchtower"

// Setting keys.
const (
	KeyAdminUID      = "admin_uid"
	KeyDryRun        = "dry_run"
	KeyAutoApply     = "auto_apply"
	KeyVersionPolicy = "version_policy"
	KeyRegistryCfg   = "registry_config"
	KeyGitHubToken   = "github_token"
)

// Engine coordinates inventory, checks and installs.
type Engine struct {
	cfg      *config.Config
	st       *store.Store
	prov     platform.Provider
	hub      *Hub
	pkgs     *pkgserve.Registry
	reg      *registry.Client
	releases *release.Client

	regCfg   registry.RegistryConfig
	regCfgMu sync.RWMutex
	box      *secret.Box

	installSem chan struct{}
	running    sync.Map // pkgID -> struct{} to single-flight checks/applies
}

// New builds an engine and opens the settings encryption key.
func New(cfg *config.Config, st *store.Store, prov platform.Provider, hub *Hub, pkgs *pkgserve.Registry) (*Engine, error) {
	box, err := secret.Open(filepath.Join(cfg.StateDir, "secret.key"))
	if err != nil {
		return nil, fmt.Errorf("open secret key: %w", err)
	}
	e := &Engine{cfg: cfg, st: st, prov: prov, hub: hub, pkgs: pkgs, box: box, installSem: make(chan struct{}, 1),
		releases: release.NewClient(cfg.GitHubAPI)}
	e.reloadRegistry()
	e.releases.SetToken(e.githubToken())
	return e, nil
}

func (e *Engine) githubToken() string {
	raw, _ := e.st.GetSetting(KeyGitHubToken)
	if raw == "" {
		return ""
	}
	if plain, err := e.box.Decrypt(raw); err == nil {
		return strings.TrimSpace(string(plain))
	}
	return strings.TrimSpace(raw)
}

// SetGitHubToken persists the GitHub API token encrypted; "" removes it.
func (e *Engine) SetGitHubToken(token string) error {
	token = strings.TrimSpace(token)
	if token == "" {
		if err := e.st.SetSetting(KeyGitHubToken, ""); err != nil {
			return err
		}
		e.releases.SetToken("")
		return nil
	}
	enc, err := e.box.Encrypt([]byte(token))
	if err != nil {
		return err
	}
	if err := e.st.SetSetting(KeyGitHubToken, enc); err != nil {
		return err
	}
	e.releases.SetToken(token)
	return nil
}

// GitHubTokenSet reports whether a token is configured, never the token.
func (e *Engine) GitHubTokenSet() bool { return e.releases.HasToken() }

// SetReleaseRepo stores the operator-chosen GitHub repo for an app.
func (e *Engine) SetReleaseRepo(pkgID, repo string) error {
	return e.st.SetAppReleaseRepo(pkgID, repo)
}

// ReleaseSource resolves which repo supplies an app's release notes.
func ReleaseSource(app *model.App) (repo, source string) {
	if app == nil {
		return "", "none"
	}
	if app.ReleaseRepo != "" {
		return app.ReleaseRepo, "manual"
	}
	if repo, ok := release.ParseGitHubRepo(app.Homepage); ok {
		return repo, "homepage"
	}
	return "", "none"
}

// ReleaseNotes returns the GitHub release notes for one app version.
func (e *Engine) ReleaseNotes(ctx context.Context, pkgID, version string) (*release.Notes, error) {
	app, err := e.st.GetApp(pkgID)
	if err != nil {
		return nil, err
	}
	if app == nil {
		return nil, fmt.Errorf("unknown app %s", pkgID)
	}
	repo, source := ReleaseSource(app)
	return release.NotesFor(ctx, e.releases, repo, source, app.Homepage, version), nil
}

func (e *Engine) reloadRegistry() {
	raw, _ := e.st.GetSetting(KeyRegistryCfg)
	cfg := registry.RegistryConfig{}
	if raw != "" {
		data := []byte(raw)
		if plain, err := e.box.Decrypt(raw); err == nil {
			data = plain
		}
		json.Unmarshal(data, &cfg)
	}
	if len(cfg.Mirrors) == 0 {
		cfg.Mirrors = []registry.Mirror{
			{From: "docker.io", To: "docker.1ms.run", Enabled: true},
			{From: "ghcr.io", To: "ghcr.nju.edu.cn", Enabled: true},
		}
	}
	e.regCfgMu.Lock()
	e.regCfg = cfg
	e.reg = registry.NewClient(cfg)
	e.regCfgMu.Unlock()
}

func (e *Engine) registryCfg() registry.RegistryConfig {
	e.regCfgMu.RLock()
	defer e.regCfgMu.RUnlock()
	return e.regCfg
}

// SetRegistryConfig persists mirror/credential configuration, encrypting it
// with the state key so credentials are never stored in plaintext.
func (e *Engine) SetRegistryConfig(cfg registry.RegistryConfig) error {
	b, _ := json.Marshal(cfg)
	enc, err := e.box.Encrypt(b)
	if err != nil {
		return err
	}
	if err := e.st.SetSetting(KeyRegistryCfg, enc); err != nil {
		return err
	}
	e.reloadRegistry()
	return nil
}

// PublicRegistryConfig returns the active configuration with passwords removed.
func (e *Engine) PublicRegistryConfig() registry.RegistryConfig {
	cfg := e.registryCfg()
	for host, cred := range cfg.Credentials {
		cred.Password = ""
		cfg.Credentials[host] = cred
	}
	return cfg
}

// OperatorUID returns the saved admin uid.
func (e *Engine) OperatorUID() string {
	v, _ := e.st.GetSetting(KeyAdminUID)
	if v == "" {
		return e.cfg.AdminUID
	}
	return v
}

// EnsureOperator persists the operator uid the first time it is seen.
func (e *Engine) EnsureOperator(uid string) {
	if uid == "" {
		return
	}
	if cur, _ := e.st.GetSetting(KeyAdminUID); cur == "" {
		e.st.SetSetting(KeyAdminUID, uid)
	}
}

func (e *Engine) dryRun() bool {
	if v, _ := e.st.GetSetting(KeyDryRun); v != "" {
		return v == "1"
	}
	return e.cfg.DryRun
}

// DryRun reports the effective dry-run flag.
func (e *Engine) DryRun() bool { return e.dryRun() }

// SetDryRun toggles dry-run.
func (e *Engine) SetDryRun(v bool) error { return e.st.SetSetting(KeyDryRun, boolStr(v)) }

func (e *Engine) versionPolicy() string {
	if v, _ := e.st.GetSetting(KeyVersionPolicy); v != "" {
		return v
	}
	return "follow_tag"
}

// Refresh rescans apps and images.
func (e *Engine) Refresh(ctx context.Context) error {
	uid := e.OperatorUID()
	res, err := inventory.Scan(ctx, e.prov, uid, inventory.Options{
		LPKDir:      e.cfg.LPKDir,
		PkgmRun:     e.cfg.PkgmRun,
		Registry:    e.registryCfg(),
		OperatorUID: uid,
		SelfPkgID:   selfPkgID,
	})
	if err != nil {
		return err
	}
	for _, app := range res.Apps {
		if err := e.st.UpsertApp(app); err != nil {
			return err
		}
		if imgs, ok := res.Images[app.PkgID]; ok {
			if err := e.st.ReplaceImages(app.PkgID, imgs); err != nil {
				return err
			}
			if err := e.st.EnsureVersionSource(app.PkgID); err != nil {
				return err
			}
			if err := e.RecomputeSupport(app.PkgID); err != nil {
				return err
			}
		}
	}
	// Drop apps the platform no longer reports so an uninstalled LPK stops
	// appearing in the app list.
	if err := e.st.PruneApps(res.Present); err != nil {
		return err
	}
	e.hub.Publish("apps", map[string]any{"count": len(res.Apps)})
	return nil
}

// CheckApp resolves the newest image for one app and stores a candidate update.
func (e *Engine) CheckApp(ctx context.Context, pkgID string) (*model.Update, error) {
	if _, busy := e.running.LoadOrStore("check:"+pkgID, struct{}{}); busy {
		return nil, errors.New("check already running")
	}
	defer e.running.Delete("check:" + pkgID)

	app, err := e.st.GetApp(pkgID)
	if err != nil {
		return nil, err
	}
	if app == nil {
		return nil, fmt.Errorf("unknown app %s", pkgID)
	}
	if !app.Supported {
		return nil, fmt.Errorf("unsupported: %s", app.UnsupportedReason)
	}
	imgs, err := e.st.ListImages(pkgID)
	if err != nil {
		return nil, err
	}
	tracked := false
	for _, im := range imgs {
		if im.Enabled {
			tracked = true
			break
		}
	}
	if !tracked {
		return nil, errors.New("app is not tracked")
	}
	var changes []model.ImageChange
	now := time.Now().Unix()
	for _, im := range imgs {
		if !im.Enabled {
			continue
		}
		var checkRef registry.Ref
		if im.SourceOverride && im.CheckRepo != "" {
			cr, err := registry.ParseRef(im.CheckRepo)
			if err != nil {
				e.st.SetImageCheck(im.ID, "", "", "ERROR", "invalid_ref", now)
				continue
			}
			local, _, _ := e.registryCfg().MapRef(cr)
			tag := im.CheckTag
			if tag == "" {
				tag = im.CurrentTag
			}
			if tag == "" {
				tag = "latest"
			}
			checkRef = local.WithTag(tag)
		} else {
			cur, err := registry.ParseRef(im.CurrentRef)
			if err != nil {
				e.st.SetImageCheck(im.ID, "", "", "ERROR", "invalid_ref", now)
				continue
			}
			local, _, _ := e.registryCfg().MapRef(cur)
			checkRef = local
		}
		policy := imagePolicy(im)
		res, err := e.reg.Resolve(ctx, checkRef, policy)
		if err != nil {
			e.st.SetImageCheck(im.ID, "", "", "ERROR", registry.Classify(err), now)
			e.hub.Publish("check", map[string]any{"pkgId": pkgID, "service": im.Service, "error": registry.Classify(err)})
			continue
		}
		latestRef := ""
		if res != nil {
			latestRef = res.Ref.String()
			e.st.SetImageCheck(im.ID, latestRef, res.Digest, "OK", "", now)
		} else if policy.Kind != registry.PolicyPinned {
			// Nothing newer than the checked tag: record the check as successful
			// so an error from an earlier attempt does not stick.
			e.st.SetImageCheck(im.ID, "", "", "OK", "", now)
		}
		if res != nil && policy.Kind == registry.PolicyChannel {
			// Resolve the installed reference every time: a digest recorded by
			// an older version may describe the upstream alias, not the LPK.
			curDg, ok := e.installedDigest(ctx, im)
			if ok {
				if im.CurrentDigest != curDg {
					e.st.SetImageDigest(pkgID, im.Service, im.Location, im.CurrentTag, curDg)
				}
				im.CurrentDigest = curDg
				if curDg == res.Digest {
					continue
				}
			} else {
				// A cache-hash tag cannot be verified; drop a stale digest so
				// the diff does not claim the installed content already matches.
				if im.CurrentDigest != "" && !registry.IsVersionTag(im.CurrentTag) {
					e.st.SetImageDigest(pkgID, im.Service, im.Location, im.CurrentTag, "")
				}
				im.CurrentDigest = ""
			}
			if res.Tag == checkRef.Tag {
				// The alias has no concrete tag; rewriting the same tag would
				// not make the platform pull it again.
				if ok {
					e.st.SetImageCheck(im.ID, latestRef, res.Digest, "NO_CONCRETE_TAG", "", now)
				}
				continue
			}
			if ok && res.Tag == im.CurrentTag {
				e.st.SetImageCheck(im.ID, latestRef, res.Digest, "TAG_UNCHANGED", "", now)
				continue
			}
		} else if res != nil && im.CurrentDigest == "" && res.Tag == im.CurrentTag {
			// First observation of a fixed tag: record its digest as the baseline,
			// without discarding the configured pull reference.
			e.st.SetImageDigest(pkgID, im.Service, im.Location, im.CurrentTag, res.Digest)
			continue
		} else if res == nil || sameImage(im, res) {
			continue
		}
		toRef := pullRefFor(im, res)
		changes = append(changes, model.ImageChange{
			Service:    im.Service,
			Location:   im.Location,
			FromRef:    im.CurrentRef,
			ToRef:      toRef,
			FromDigest: im.CurrentDigest,
			ToDigest:   res.Digest,
			MajorJump:  majorJump(im.CurrentTag, res.Tag),
		})
	}
	e.st.UpsertApp(model.App{PkgID: app.PkgID, Version: app.Version, OwnerUID: app.OwnerUID, Title: app.Title,
		Icon: app.Icon, DeployID: app.DeployID, MultiInstance: app.MultiInstance, Subdomain: app.Subdomain,
		Domain: app.Domain, Homepage: app.Homepage, ReleaseRepo: app.ReleaseRepo, LPKPath: app.LPKPath,
		LPKSHA256: app.LPKSHA256, Format: app.Format, Signed: app.Signed,
		Supported: app.Supported, UnsupportedReason: app.UnsupportedReason, LastSeenAt: app.LastSeenAt,
		LastCheckAt: now, NextCheckAt: now + int64(e.cfg.CheckInterval.Seconds())})

	if len(changes) == 0 {
		e.hub.Publish("check", map[string]any{"pkgId": pkgID, "state": "UP_TO_DATE"})
		return nil, nil
	}
	return e.upsertCandidate(app, changes)
}

func (e *Engine) upsertCandidate(app *model.App, changes []model.ImageChange) (*model.Update, error) {
	toVersion, note := e.computeVersion(app, changes)
	payload := model.Changes{Images: changes, FromVersion: app.Version, ToVersion: toVersion, VersionNote: note}
	raw, _ := json.Marshal(payload)

	existing, _ := e.st.ListUpdates("AVAILABLE")
	for i := range existing {
		if existing[i].PkgID != app.PkgID {
			continue
		}
		u := existing[i]
		e.st.UpdateState(u.ID, model.StateAvailable, func(x *model.Update) {
			x.ChangesJSON = string(raw)
			x.ToVersion = toVersion
		})
		e.hub.Publish("update", map[string]any{"updateId": u.ID, "state": model.StateAvailable})
		got, _ := e.st.GetUpdate(u.ID)
		return got, nil
	}
	u := model.Update{
		ID: newID("upd"), PkgID: app.PkgID, Title: app.Title, State: model.StateAvailable,
		FromVersion: app.Version, ToVersion: toVersion, ChangesJSON: string(raw),
		CreatedAt: time.Now().Unix(), UpdatedAt: time.Now().Unix(),
	}
	if err := e.st.CreateUpdate(u); err != nil {
		return nil, err
	}
	e.hub.Publish("update", map[string]any{"updateId": u.ID, "state": model.StateAvailable})
	return &u, nil
}

func (e *Engine) computeVersion(app *model.App, changes []model.ImageChange) (string, string) {
	switch e.versionPolicy() {
	case "keep":
		return app.Version, "keep: platform must accept same-version overwrite"
	case "follow_tag":
		tag, service := e.versionTag(app.PkgID, changes)
		if tag != "" && versionTagRe.MatchString(tag) {
			return normalizeVersion(tag), "version follows Docker tag " + service + ":" + tag
		}
		return app.Version, "no version-like Docker tag; keeping current version"
	default: // build_suffix
		n := int(time.Now().Unix() % 100000)
		return fmt.Sprintf("%s+upd.%d", app.Version, n), "build metadata suffix; same semver precedence"
	}
}

var versionTagRe = regexp.MustCompile(`^[vV]?\d+(\.\d+)+`)

func normalizeVersion(tag string) string {
	if len(tag) > 0 && (tag[0] == 'v' || tag[0] == 'V') {
		return tag[1:]
	}
	return tag
}

// versionTag returns the Docker tag of the image marked as the version source.
func (e *Engine) versionTag(pkgID string, changes []model.ImageChange) (string, string) {
	imgs, err := e.st.ListImages(pkgID)
	if err == nil {
		for i := range imgs {
			src := imgs[i]
			if !src.VersionSource {
				continue
			}
			for _, ch := range changes {
				if ch.Service == src.Service && ch.Location == src.Location {
					ref, perr := registry.ParseRef(ch.ToRef)
					if perr == nil {
						return ref.Tag, src.Service
					}
				}
			}
			return "", src.Service
		}
	}
	// No version source: never borrow a sidecar tag (a postgres bump must not
	// rename the app); keep the current version instead.
	return "", ""
}

// CheckAll runs CheckApp for every supported app.
func (e *Engine) CheckAll(ctx context.Context) (int, error) {
	apps, err := e.st.ListApps()
	if err != nil {
		return 0, err
	}
	n := 0
	for _, a := range apps {
		if !a.Supported {
			continue
		}
		if ok, _ := e.st.AnyImagesEnabled(a.PkgID); !ok {
			continue
		}
		if _, err := e.CheckApp(ctx, a.PkgID); err == nil {
			n++
		}
	}
	return n, nil
}

// StartScheduler runs periodic checks until the context ends.
func (e *Engine) StartScheduler(ctx context.Context) {
	go func() {
		t := time.NewTicker(e.cfg.CheckInterval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				c, cancel := context.WithTimeout(ctx, 10*time.Minute)
				e.CheckAll(c)
				cancel()
			}
		}
	}()
}

// Approve moves an update to APPROVED.
func (e *Engine) Approve(updateID, actor string) error {
	u, err := e.st.GetUpdate(updateID)
	if err != nil || u == nil {
		return fmt.Errorf("unknown update")
	}
	if u.State != model.StateAvailable && u.State != model.StateFailed && u.State != model.StateDegraded {
		return fmt.Errorf("cannot approve from %s", u.State)
	}
	if err := e.st.UpdateState(updateID, model.StateApproved, func(x *model.Update) {
		x.ApprovedAt = time.Now().Unix()
		x.ActorUID = actor
	}); err != nil {
		return err
	}
	e.st.AddAudit(model.Audit{ActorUID: actor, Action: "approve", Target: updateID})
	e.hub.Publish("update", map[string]any{"updateId": updateID, "state": model.StateApproved})
	return nil
}

// Apply starts building and installing an update in the background.
func (e *Engine) Apply(updateID, actor string) error {
	u, err := e.st.GetUpdate(updateID)
	if err != nil || u == nil {
		return fmt.Errorf("unknown update")
	}
	if u.State != model.StateApproved && u.State != model.StateAvailable && u.State != model.StateBuilt {
		return fmt.Errorf("cannot apply from %s", u.State)
	}
	if e.dryRun() {
		return errors.New("dry-run is on; approve and disable dry-run to install")
	}
	go e.apply(context.Background(), updateID, actor)
	return nil
}

// built is the result of repacking an update without installing it.
type built struct {
	res     *lpk.BuildResult
	path    string
	app     *model.App
	changes model.Changes
}

// buildUpdate repacks the candidate and records the BUILT state.
func (e *Engine) buildUpdate(updateID, actor string) (*built, error) {
	u, _ := e.st.GetUpdate(updateID)
	if u == nil {
		return nil, errors.New("unknown update")
	}
	fail := func(msg string) (*built, error) {
		e.st.UpdateState(updateID, model.StateFailed, func(x *model.Update) { x.Error = msg })
		e.st.AddAudit(model.Audit{ActorUID: actor, Action: "build_failed", Target: updateID, DetailJSON: msg})
		e.hub.Publish("update", map[string]any{"updateId": updateID, "state": model.StateFailed, "error": msg})
		return nil, errors.New(msg)
	}
	e.st.UpdateState(updateID, model.StateBuilding, nil)
	e.hub.Publish("update", map[string]any{"updateId": updateID, "state": model.StateBuilding})

	app, _ := e.st.GetApp(u.PkgID)
	if app == nil || app.LPKPath == "" {
		return fail("baseline lpk missing")
	}
	pkg, err := lpk.Open(app.LPKPath)
	if err != nil {
		return fail("open baseline lpk: " + err.Error())
	}
	var changes model.Changes
	if err := json.Unmarshal([]byte(u.ChangesJSON), &changes); err != nil {
		return fail("bad changes: " + err.Error())
	}
	imgs, _ := e.st.ListImages(u.PkgID)
	updates, err := buildImageUpdates(pkg, imgs, changes.Images)
	if err != nil {
		return fail(err.Error())
	}
	res, err := pkg.Repack(updates, u.ToVersion)
	if err != nil {
		return fail("repack: " + err.Error())
	}
	outPath, err := e.writeBuilt(updateID, res.Data)
	if err != nil {
		return fail("write package: " + err.Error())
	}
	e.st.UpdateState(updateID, model.StateBuilt, func(x *model.Update) {
		x.LPKPath = outPath
		x.LPKSHA256 = res.SHA256
	})
	e.hub.Publish("update", map[string]any{"updateId": updateID, "state": model.StateBuilt, "sha256": res.SHA256})
	return &built{res: res, path: outPath, app: app, changes: changes}, nil
}

// Build repacks an update and stops before installing it (dry-run build).
func (e *Engine) Build(updateID, actor string) (*lpk.BuildResult, error) {
	b, err := e.buildUpdate(updateID, actor)
	if err != nil {
		return nil, err
	}
	e.st.AddAudit(model.Audit{ActorUID: actor, Action: "build", Target: updateID})
	return b.res, nil
}

func (e *Engine) apply(ctx context.Context, updateID, actor string) {
	e.installSem <- struct{}{}
	defer func() { <-e.installSem }()

	fail := func(msg string) {
		e.st.UpdateState(updateID, model.StateFailed, func(x *model.Update) { x.Error = msg })
		e.st.AddAudit(model.Audit{ActorUID: actor, Action: "apply_failed", Target: updateID, DetailJSON: msg})
		e.hub.Publish("update", map[string]any{"updateId": updateID, "state": model.StateFailed, "error": msg})
	}

	b, err := e.buildUpdate(updateID, actor)
	if err != nil {
		return
	}
	e.RetainCurrent(b.app.PkgID)
	name := b.app.PkgID + ".lpk"
	token, sha := e.pkgs.Register(name, b.res.Data)
	taskID, err := e.prov.InstallLPK(ctx, e.OperatorUID(), platform.InstallReq{
		LPKURL: e.packageURL(token, name), SHA256: sha, PkgID: b.app.PkgID, TmpTitle: b.app.Title,
	})
	if err != nil {
		fail("install: " + err.Error())
		return
	}
	e.st.UpdateState(updateID, model.StateInstalling, func(x *model.Update) {
		x.PlatformTaskID = taskID
		x.AppliedAt = time.Now().Unix()
	})
	e.hub.Publish("update", map[string]any{"updateId": updateID, "state": model.StateInstalling, "taskId": taskID})

	if err := e.pollTask(ctx, updateID, b.app.PkgID, taskID); err != nil {
		fail(err.Error())
		return
	}
	e.st.UpdateState(updateID, model.StateVerifying, nil)
	e.hub.Publish("update", map[string]any{"updateId": updateID, "state": model.StateVerifying})

	if err := e.verify(ctx, b.app, b.changes); err != nil {
		e.st.UpdateState(updateID, model.StateDegraded, func(x *model.Update) { x.Error = err.Error() })
		e.hub.Publish("update", map[string]any{"updateId": updateID, "state": model.StateDegraded, "error": err.Error()})
		return
	}
	e.st.UpdateState(updateID, model.StateDone, func(x *model.Update) { x.VerifiedAt = time.Now().Unix() })
	for _, ch := range b.changes.Images {
		ref, _ := registry.ParseRef(ch.ToRef)
		e.st.SetImageCurrent(b.app.PkgID, ch.Service, ch.Location, ch.ToRef, ref.Tag, ch.ToDigest)
	}
	e.st.AddAudit(model.Audit{ActorUID: actor, Action: "apply_ok", Target: updateID})
	e.hub.Publish("update", map[string]any{"updateId": updateID, "state": model.StateDone})
}

// RecomputeSupport re-evaluates an app after its image sources are edited.
// Hard reasons (multi-instance, self, embedded, templated, invalid) are kept.
func (e *Engine) RecomputeSupport(pkgID string) error {
	app, err := e.st.GetApp(pkgID)
	if err != nil || app == nil {
		return err
	}
	if app.MultiInstance {
		return e.st.SetAppSupport(pkgID, false, "multi_instance")
	}
	if pkgID == selfPkgID {
		return e.st.SetAppSupport(pkgID, false, "self")
	}
	if !app.Supported && app.UnsupportedReason != "" && app.UnsupportedReason != "no_upstream" {
		return nil
	}
	imgs, err := e.st.ListImages(pkgID)
	if err != nil {
		return err
	}
	if len(imgs) == 0 {
		return e.st.SetAppSupport(pkgID, false, "no_source")
	}
	for _, im := range imgs {
		if im.CheckRepo == "" {
			return e.st.SetAppSupport(pkgID, false, "no_upstream")
		}
	}
	return e.st.SetAppSupport(pkgID, true, "")
}

func (e *Engine) pollTask(ctx context.Context, updateID, pkgID, taskID string) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Minute)
	defer cancel()
	tk := time.NewTicker(time.Second)
	defer tk.Stop()
	for {
		select {
		case <-ctx.Done():
			return errors.New("install timed out")
		case <-tk.C:
			info, err := e.prov.QueryPendingTask(ctx, e.OperatorUID(), taskID)
			if err != nil {
				continue
			}
			if info == nil {
				continue
			}
			e.st.UpsertTask(model.Task{ID: taskID, UpdateID: updateID, PlatformTaskID: taskID,
				State: model.StateInstalling, Status: info.Status, TotalSize: info.TotalSize,
				DownloadedSize: info.DownloadedSize, Detail: info.Detail, StartedAt: time.Now().Unix()})
			e.hub.Publish("task", map[string]any{"updateId": updateID, "taskId": taskID, "status": info.Status,
				"total": info.TotalSize, "downloaded": info.DownloadedSize, "detail": info.Detail})
			switch info.Status {
			case "INSTALL_OK":
				return nil
			case "DOWNLOAD_ERR", "INSTALL_ERR":
				return fmt.Errorf("platform task %s: %s", info.Status, info.Detail)
			case "PAUSED":
				return errors.New("install paused")
			}
		}
	}
}

func (e *Engine) verify(ctx context.Context, app *model.App, changes model.Changes) error {
	if e.prov.Kind() == "mock" {
		return nil
	}
	infos, err := e.prov.QueryApplications(ctx, e.OperatorUID())
	if err != nil {
		return fmt.Errorf("query after install: %w", err)
	}
	var got *platform.AppInfo
	for i := range infos {
		if infos[i].AppID == app.PkgID {
			got = &infos[i]
		}
	}
	if got == nil || got.Status != "Installed" {
		return errors.New("app not installed after update")
	}
	installed, err := lpk.Open(filepath.Join(e.cfg.LPKDir, app.PkgID+".lpk"))
	if err != nil {
		return fmt.Errorf("re-read installed lpk: %w", err)
	}
	fields, err := installed.Images()
	if err != nil {
		return err
	}
	have := map[string]bool{}
	for _, f := range fields {
		have[f.Value] = true
	}
	for _, ch := range changes.Images {
		if !have[ch.ToRef] {
			return fmt.Errorf("installed lpk missing %s", ch.ToRef)
		}
	}
	return nil
}

func (e *Engine) writeBuilt(updateID string, data []byte) (string, error) {
	dir := e.cfg.BuildDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(dir, updateID+".*.tmp")
	if err != nil {
		return "", err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return "", err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return "", err
	}
	tmp.Close()
	final := filepath.Join(dir, updateID+".lpk")
	if err := os.Rename(tmp.Name(), final); err != nil {
		return "", err
	}
	return final, nil
}

func (e *Engine) packageURL(token, name string) string {
	_, port, err := net.SplitHostPort(e.cfg.Addr)
	if err != nil || port == "" {
		port = "8080"
	}
	host := firstNonLoopbackIPv4()
	if host == "" {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port) + "/pkg/" + token + "/" + name
}

// Cancel cancels the platform task behind an update.
func (e *Engine) Cancel(ctx context.Context, updateID, actor string) error {
	u, err := e.st.GetUpdate(updateID)
	if err != nil || u == nil {
		return fmt.Errorf("unknown update")
	}
	if u.PlatformTaskID != "" {
		if err := e.prov.CancelPendingTask(ctx, e.OperatorUID(), u.PlatformTaskID, false); err != nil {
			return err
		}
	}
	e.st.UpdateState(updateID, model.StateCanceled, nil)
	e.st.AddAudit(model.Audit{ActorUID: actor, Action: "cancel", Target: updateID})
	e.hub.Publish("update", map[string]any{"updateId": updateID, "state": model.StateCanceled})
	return nil
}

// Retry re-queues a failed or degraded update.
func (e *Engine) Retry(updateID, actor string) error {
	u, err := e.st.GetUpdate(updateID)
	if err != nil || u == nil {
		return fmt.Errorf("unknown update")
	}
	e.st.UpdateState(updateID, model.StateApproved, func(x *model.Update) { x.Error = "" })
	e.st.AddAudit(model.Audit{ActorUID: actor, Action: "retry", Target: updateID})
	return e.Apply(updateID, actor)
}

// Rollback reinstalls the retained pre-update package.
func (e *Engine) Rollback(ctx context.Context, pkgID, actor string) error {
	keep, err := e.latestKeep(pkgID)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(keep)
	if err != nil {
		return err
	}
	name := pkgID + ".lpk"
	token, sha := e.pkgs.Register(name, data)
	taskID, err := e.prov.InstallLPK(ctx, e.OperatorUID(), platform.InstallReq{LPKURL: e.packageURL(token, name), SHA256: sha, PkgID: pkgID})
	if err != nil {
		return err
	}
	e.st.AddAudit(model.Audit{ActorUID: actor, Action: "rollback", Target: pkgID, DetailJSON: taskID})
	return nil
}

func (e *Engine) latestKeep(pkgID string) (string, error) {
	matches, _ := filepath.Glob(filepath.Join(e.cfg.KeepDir(), pkgID+"-*.lpk"))
	if len(matches) == 0 {
		return "", errors.New("no retained package to roll back to")
	}
	best := matches[0]
	for _, m := range matches {
		if m > best {
			best = m
		}
	}
	return best, nil
}

// RetainCurrent copies the current baseline package into the keep dir.
func (e *Engine) RetainCurrent(pkgID string) {
	if app, _ := e.st.GetApp(pkgID); app != nil && app.LPKPath != "" {
		data, err := os.ReadFile(app.LPKPath)
		if err != nil {
			return
		}
		os.MkdirAll(e.cfg.KeepDir(), 0o755)
		dst := filepath.Join(e.cfg.KeepDir(), fmt.Sprintf("%s-%d.lpk", pkgID, time.Now().Unix()))
		os.WriteFile(dst, data, 0o644)
	}
}

func buildImageUpdates(pkg *lpk.Package, imgs []model.Image, changes []model.ImageChange) ([]lpk.ImageUpdate, error) {
	fields, err := pkg.Images()
	if err != nil {
		return nil, err
	}
	pathByKey := map[string]string{}
	for _, f := range fields {
		pathByKey[f.Service+"\x00"+f.Location] = f.Path
	}
	var out []lpk.ImageUpdate
	for _, ch := range changes {
		path, ok := pathByKey[ch.Service+"\x00"+ch.Location]
		if !ok {
			return nil, fmt.Errorf("image %s/%s not found in package", ch.Service, ch.Location)
		}
		out = append(out, lpk.ImageUpdate{Path: path, Service: ch.Service, Location: ch.Location, NewRef: ch.ToRef})
	}
	return out, nil
}

// installedDigest resolves the digest of the reference currently in the LPK.
func (e *Engine) installedDigest(ctx context.Context, im model.Image) (string, bool) {
	cur, err := registry.ParseRef(im.CurrentRef)
	if err != nil {
		return "", false
	}
	local, _, _ := e.registryCfg().MapRef(cur)
	dg, err := e.reg.Digest(ctx, local)
	if err != nil || dg == "" {
		return "", false
	}
	return dg, true
}

func sameImage(im model.Image, res *registry.Resolution) bool {
	if res == nil {
		return true
	}
	if res.Tag != im.CurrentTag {
		return false
	}
	if im.CurrentDigest == "" || res.Digest == "" {
		return true
	}
	return im.CurrentDigest == res.Digest
}

func pullRefFor(im model.Image, res *registry.Resolution) string {
	pr, err := registry.ParseRef(im.PullRef)
	if err != nil {
		pr = res.Ref
	}
	ref := pr.WithTag(res.Tag).String()
	if im.Policy == registry.PolicyDigest && res.Digest != "" {
		ref = ref + "@" + res.Digest
	}
	return ref
}

func imagePolicy(im model.Image) registry.Policy {
	p := registry.Policy{Kind: im.Policy}
	if im.PolicyJSON != "" {
		json.Unmarshal([]byte(im.PolicyJSON), &p)
	}
	if p.Kind == "" {
		p.Kind = registry.PolicySemver
	}
	return p
}

func majorJump(from, to string) bool {
	return majorOf(to) > majorOf(from) && majorOf(from) > 0
}

func majorOf(tag string) int {
	i := 0
	for i < len(tag) && (tag[i] < '0' || tag[i] > '9') {
		i++
	}
	j := i
	for j < len(tag) && tag[j] >= '0' && tag[j] <= '9' {
		j++
	}
	if j == i {
		return 0
	}
	n, _ := strconv.Atoi(tag[i:j])
	return n
}

func newID(prefix string) string {
	b := make([]byte, 6)
	rand.Read(b)
	return prefix + "-" + hex.EncodeToString(b)
}

func boolStr(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

func firstNonLoopbackIPv4() string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return ""
	}
	for _, a := range addrs {
		ipnet, ok := a.(*net.IPNet)
		if !ok || ipnet.IP.IsLoopback() {
			continue
		}
		if ip4 := ipnet.IP.To4(); ip4 != nil {
			return ip4.String()
		}
	}
	return ""
}

// VersionPolicy returns the effective package version strategy.
func (e *Engine) VersionPolicy() string { return e.versionPolicy() }

// RegistryView returns the active registry configuration.
func RegistryView(e *Engine) registry.RegistryConfig { return e.registryCfg() }
