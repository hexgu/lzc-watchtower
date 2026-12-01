// Package httpapi exposes the admin REST API, SSE stream and package download.
package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"strings"
	"time"

	"github.com/hexgu/lzc-watchtower/internal/config"
	"github.com/hexgu/lzc-watchtower/internal/engine"
	"github.com/hexgu/lzc-watchtower/internal/model"
	"github.com/hexgu/lzc-watchtower/internal/pkgserve"
	"github.com/hexgu/lzc-watchtower/internal/platform"
	"github.com/hexgu/lzc-watchtower/internal/registry"
	"github.com/hexgu/lzc-watchtower/internal/release"
	"github.com/hexgu/lzc-watchtower/internal/store"
	"github.com/hexgu/lzc-watchtower/internal/web"
)

// Server wires the HTTP surface.
type Server struct {
	cfg  *config.Config
	st   *store.Store
	eng  *engine.Engine
	hub  *engine.Hub
	pkgs *pkgserve.Registry
	prov platform.Provider
}

// New builds a Server.
func New(cfg *config.Config, st *store.Store, eng *engine.Engine, hub *engine.Hub, pkgs *pkgserve.Registry, prov platform.Provider) *Server {
	return &Server{cfg: cfg, st: st, eng: eng, hub: hub, pkgs: pkgs, prov: prov}
}

// Handler returns the root HTTP handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/healthz", s.handleHealth)
	mux.HandleFunc("GET /api/me", s.handleMe)
	mux.HandleFunc("GET /api/apps", s.handleApps)
	mux.HandleFunc("POST /api/apps/refresh", s.handleRefresh)
	mux.HandleFunc("POST /api/check", s.handleCheckAll)
	mux.HandleFunc("GET /api/apps/{pkgId}", s.handleApp)
	mux.HandleFunc("PATCH /api/apps/{pkgId}/tracking", s.handleTracking)
	mux.HandleFunc("PUT /api/apps/{pkgId}/images/{id}", s.handleImage)
	mux.HandleFunc("POST /api/apps/{pkgId}/check", s.handleCheck)
	mux.HandleFunc("GET /api/apps/{pkgId}/release-notes", s.handleReleaseNotes)
	mux.HandleFunc("PUT /api/apps/{pkgId}/release-source", s.handleReleaseSource)

	mux.HandleFunc("GET /api/updates", s.handleUpdates)
	mux.HandleFunc("GET /api/updates/{id}/diff", s.handleDiff)
	mux.HandleFunc("POST /api/updates/{id}/build", s.handleBuild)
	mux.HandleFunc("POST /api/updates/{id}/approve", s.handleApprove)
	mux.HandleFunc("POST /api/updates/{id}/apply", s.handleApply)
	mux.HandleFunc("POST /api/updates/{id}/cancel", s.handleCancel)
	mux.HandleFunc("POST /api/updates/{id}/retry", s.handleRetry)
	mux.HandleFunc("POST /api/updates/{id}/rollback", s.handleRollback)
	mux.HandleFunc("GET /api/updates/{id}/lpk", s.handleLPKDownload)
	mux.HandleFunc("GET /api/tasks/{id}", s.handleTask)

	mux.HandleFunc("GET /api/events", s.handleEvents)
	mux.HandleFunc("GET /api/history", s.handleHistory)
	mux.HandleFunc("GET /api/settings", s.handleGetSettings)
	mux.HandleFunc("PUT /api/settings", s.handlePutSettings)
	mux.HandleFunc("POST /api/setup/verify", s.handleVerify)
	mux.HandleFunc("GET /api/audit", s.handleAudit)

	mux.HandleFunc("/pkg/", s.pkgs.Handle)
	mux.HandleFunc("/", s.handleStatic)

	return s.adminOnly(mux)
}

func (s *Server) adminOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/pkg/") {
			next.ServeHTTP(w, r)
			return
		}
		uid := r.Header.Get("X-HC-User-ID")
		if s.cfg.Demo {
			if uid == "" {
				uid = "uid-admin"
			}
			s.eng.EnsureOperator(uid)
			next.ServeHTTP(w, r)
			return
		}
		role := r.Header.Get("X-HC-User-Role")
		if uid == "" {
			writeErr(w, http.StatusForbidden, "missing identity header")
			return
		}
		if !strings.EqualFold(role, "ADMIN") {
			writeErr(w, http.StatusForbidden, "administrator role required")
			return
		}
		if isWrite(r.Method) {
			if r.Header.Get("X-Updater-Request") != "1" {
				writeErr(w, http.StatusForbidden, "missing X-Updater-Request header")
				return
			}
			if !sameOrigin(r) {
				writeErr(w, http.StatusForbidden, "cross-origin write rejected")
				return
			}
		}
		s.eng.EnsureOperator(uid)
		next.ServeHTTP(w, r)
	})
}

func isWrite(m string) bool {
	switch m {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	}
	return false
}

func sameOrigin(r *http.Request) bool {
	if r.Header.Get("Sec-Fetch-Site") == "same-origin" {
		return true
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	host := r.Host
	return strings.HasSuffix(origin, "://"+host)
}

func (s *Server) actor(r *http.Request) string {
	return s.eng.OperatorUID()
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	dbErr := s.st.Ping()
	gw := "ok"
	if err := s.prov.Ping(r.Context()); err != nil {
		gw = "unavailable: " + err.Error()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"version": s.cfg.Version, "db": errStr(dbErr), "gateway": gw, "provider": s.prov.Kind(),
		"dryRun": s.eng.DryRun(), "demo": s.cfg.Demo, "time": time.Now().Unix(),
	})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	uid := s.actor(r)
	role := "ADMIN"
	perms := true
	if s.prov.Kind() == "lzc" {
		if ui, err := s.prov.QueryUserInfo(r.Context(), uid); err == nil {
			role = ui.Role
			perms = ui.HasAppInstallPermission
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"uid": uid, "role": role, "hasInstallPermission": perms,
		"initialized": s.eng.OperatorUID() != "", "demo": s.cfg.Demo,
	})
}

func (s *Server) handleApps(w http.ResponseWriter, r *http.Request) {
	apps, err := s.st.ListApps()
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	avail, _ := s.st.ListUpdates("AVAILABLE")
	cand := map[string]model.Update{}
	for _, u := range avail {
		cand[u.PkgID] = u
	}
	type row struct {
		model.App
		ImageCount   int    `json:"imageCount"`
		Tracked      bool   `json:"tracked"`
		NeedsSource  int    `json:"needsSource"`
		CandidateID  string `json:"candidateId,omitempty"`
		CandidateVer string `json:"candidateVersion,omitempty"`
	}
	out := make([]row, 0, len(apps))
	for _, a := range apps {
		imgs, _ := s.st.ListImages(a.PkgID)
		rw := row{App: a, ImageCount: len(imgs)}
		for _, im := range imgs {
			if im.Enabled {
				rw.Tracked = true
			}
			if im.CheckRepo == "" {
				rw.NeedsSource++
			}
		}
		if u, ok := cand[a.PkgID]; ok {
			rw.CandidateID = u.ID
			rw.CandidateVer = u.ToVersion
		}
		out = append(out, rw)
	}
	writeJSON(w, 200, map[string]any{"apps": out})
}

func (s *Server) handleRefresh(w http.ResponseWriter, r *http.Request) {
	if err := s.eng.Refresh(r.Context()); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	s.st.AddAudit(model.Audit{ActorUID: s.actor(r), Action: "refresh", Target: "inventory"})
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) handleCheckAll(w http.ResponseWriter, r *http.Request) {
	n, err := s.eng.CheckAll(r.Context())
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	s.st.AddAudit(model.Audit{ActorUID: s.actor(r), Action: "check_all", Target: "inventory"})
	writeJSON(w, 200, map[string]any{"ok": true, "checked": n})
}

func (s *Server) handleApp(w http.ResponseWriter, r *http.Request) {
	pkgID := r.PathValue("pkgId")
	app, err := s.st.GetApp(pkgID)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if app == nil {
		writeErr(w, 404, "unknown app")
		return
	}
	imgs, _ := s.st.ListImages(pkgID)
	all, _ := s.st.ListUpdates("")
	var ups []model.Update
	for _, u := range all {
		if u.PkgID == pkgID {
			ups = append(ups, u)
		}
	}
	repo, source := engine.ReleaseSource(app)
	writeJSON(w, 200, map[string]any{
		"app": app, "images": imgs, "updates": ups,
		"release": map[string]any{"repo": repo, "source": source},
	})
}

// handleReleaseNotes returns the GitHub release notes for one app version. The
// upstream failure is reported in the payload's status, not as an HTTP error,
// so the UI can still render the reason and the quota state.
func (s *Server) handleReleaseNotes(w http.ResponseWriter, r *http.Request) {
	pkgID := r.PathValue("pkgId")
	version := r.URL.Query().Get("version")
	if version == "" {
		app, err := s.st.GetApp(pkgID)
		if err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		if app == nil {
			writeErr(w, 404, "unknown app")
			return
		}
		version = app.Version
	}
	notes, err := s.eng.ReleaseNotes(r.Context(), pkgID, version)
	if err != nil {
		writeErr(w, 404, err.Error())
		return
	}
	writeJSON(w, 200, notes)
}

// handleReleaseSource stores the operator-chosen GitHub repo; "" clears it and
// falls back to the package.yml homepage.
func (s *Server) handleReleaseSource(w http.ResponseWriter, r *http.Request) {
	pkgID := r.PathValue("pkgId")
	var body struct {
		Repo string `json:"repo"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	repo := ""
	if strings.TrimSpace(body.Repo) != "" {
		normalized, ok := release.ParseGitHubRepo(body.Repo)
		if !ok {
			writeErr(w, 400, "不是有效的 GitHub 仓库，请填写 owner/repo 或 github.com 链接")
			return
		}
		repo = normalized
	}
	app, err := s.st.GetApp(pkgID)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if app == nil {
		writeErr(w, 404, "unknown app")
		return
	}
	if err := s.eng.SetReleaseRepo(pkgID, repo); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	s.st.AddAudit(model.Audit{ActorUID: s.actor(r), Action: "release_source", Target: pkgID, DetailJSON: repo})
	writeJSON(w, 200, map[string]any{"ok": true, "repo": repo})
}

func (s *Server) handleTracking(w http.ResponseWriter, r *http.Request) {
	pkgID := r.PathValue("pkgId")
	var body struct {
		Enabled   *bool `json:"enabled"`
		AutoApply *bool `json:"autoApply"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	app, err := s.st.GetApp(pkgID)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if app == nil {
		writeErr(w, 404, "unknown app")
		return
	}
	if body.Enabled != nil {
		if *body.Enabled && !app.Supported {
			writeErr(w, 409, "app is not trackable yet; configure its upstream image first")
			return
		}
		if err := s.st.SetAllImagesEnabled(pkgID, *body.Enabled); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
	}
	if body.AutoApply != nil {
		imgs, err := s.st.ListImages(pkgID)
		if err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		for _, im := range imgs {
			im.AutoApply = *body.AutoApply
			if err := s.st.SaveImage(im); err != nil {
				writeErr(w, 500, err.Error())
				return
			}
		}
	}
	s.st.AddAudit(model.Audit{ActorUID: s.actor(r), Action: "tracking", Target: pkgID})
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) handleImage(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		Policy        string `json:"policy"`
		PolicyJSON    string `json:"policyJson"`
		CheckRepo     string `json:"checkRepo"`
		PullRef       string `json:"pullRef"`
		UpstreamRef   string `json:"upstreamRef"`
		Enabled       *bool  `json:"enabled"`
		AutoApply     *bool  `json:"autoApply"`
		VersionSource *bool  `json:"versionSource"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	imgs, _ := s.st.ListImages(r.PathValue("pkgId"))
	var target *model.Image
	idn := atoi64(id)
	for i := range imgs {
		if imgs[i].ID == idn {
			target = &imgs[i]
		}
	}
	if target == nil {
		writeErr(w, 404, "unknown image")
		return
	}
	pkgID := r.PathValue("pkgId")
	app, _ := s.st.GetApp(pkgID)
	if body.UpstreamRef != "" {
		ref, err := registry.ParseRef(body.UpstreamRef)
		if err != nil {
			writeErr(w, 400, "invalid upstream image: "+err.Error())
			return
		}
		local, _, _ := engine.RegistryView(s.eng).MapRef(ref)
		// A tag typed by the operator wins verbatim. Only a bare repository
		// borrows the app version, which is the shape of store cache refs.
		explicitTag := hasExplicitTag(body.UpstreamRef)
		repoChanged := target.CheckRepo != "" && ref.Name() != target.CheckRepo
		// A tag that the stored strategy cannot parse, or one configured for
		// another repository, is unusable: re-derive both from the installed
		// reference instead of carrying the broken pair forward.
		staleTag := (registry.Policy{Kind: target.Policy}).Validate(target.CheckTag) != nil
		prevTag := target.CheckTag
		if repoChanged && !explicitTag {
			staleTag = true
		}
		if staleTag {
			prevTag = ""
		}
		checkTag := prevTag
		if explicitTag && ref.Tag != "" {
			checkTag = ref.Tag
		}
		if checkTag == "" {
			checkTag = target.CurrentTag
		}
		if checkTag == "" {
			checkTag = "latest"
		}
		borrowed := false
		if !explicitTag && prevTag == "" && !registry.IsVersionTag(checkTag) &&
			app != nil && registry.IsVersionTag(app.Version) {
			checkTag = app.Version
			borrowed = true
		}
		policy, policyJSON := target.Policy, target.PolicyJSON
		switch {
		case explicitTag || !registry.IsVersionTag(checkTag):
			p := registry.DefaultPolicy(checkTag)
			policy, policyJSON = p.Kind, ""
		case borrowed:
			// An upstream tag shaped like 4.1.4-r0-ls370: same version, extra
			// build suffix, so only a regex finds the newer build.
			policy = registry.PolicyRegex
			policyJSON = `{"kind":"regex","regex":"^(?P<version>[vV]?\\d+(?:\\.\\d+)*)"}`
		case repoChanged || staleTag:
			p := registry.DefaultPolicy(checkTag)
			policy, policyJSON = p.Kind, ""
		case policy == "" || policy == registry.PolicyPinned:
			policy = registry.PolicyRegex
			policyJSON = `{"kind":"regex","regex":"^(?P<version>[vV]?\\d+(?:\\.\\d+)*)"}`
		}
		pull := local.WithTag(checkTag).String()
		if body.PullRef != "" {
			pr, err := registry.ParseRef(body.PullRef)
			if err != nil {
				writeErr(w, 400, "invalid pull image: "+err.Error())
				return
			}
			if pr.Tag == "" && pr.Digest == "" {
				pr = pr.WithTag(checkTag)
			}
			pull = pr.String()
		}
		if err := s.st.SetImageSource(pkgID, target.ID, target.OriginRef, ref.Name(), checkTag, pull, policy, policyJSON); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		target.CheckRepo = ref.Name()
		target.CheckTag = checkTag
		target.PullRef = pull
		target.Policy = policy
		target.PolicyJSON = policyJSON
		target.SourceOverride = true
	}
	if body.Policy != "" {
		target.Policy = body.Policy
	}
	if body.PolicyJSON != "" {
		target.PolicyJSON = body.PolicyJSON
	}
	if body.CheckRepo != "" {
		target.CheckRepo = body.CheckRepo
	}
	if body.PullRef != "" && body.UpstreamRef == "" {
		target.PullRef = body.PullRef
	}
	if body.Enabled != nil {
		target.Enabled = *body.Enabled
	}
	if body.AutoApply != nil {
		target.AutoApply = *body.AutoApply
	}
	// Refuse a strategy that cannot parse this tag: it would stick at
	// invalid_ref on every check.
	if err := (registry.Policy{Kind: target.Policy}).Validate(target.CheckTag); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if err := s.st.SaveImage(*target); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if body.VersionSource != nil && *body.VersionSource {
		if err := s.st.SetVersionSource(pkgID, target.ID); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
	}
	if err := s.eng.RecomputeSupport(pkgID); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	app, _ = s.st.GetApp(pkgID)
	resp := map[string]any{"ok": true}
	if app != nil {
		resp["supported"] = app.Supported
		resp["reason"] = app.UnsupportedReason
	}
	writeJSON(w, 200, resp)
}

func (s *Server) handleCheck(w http.ResponseWriter, r *http.Request) {
	u, err := s.eng.CheckApp(r.Context(), r.PathValue("pkgId"))
	if err != nil {
		writeErr(w, 409, err.Error())
		return
	}
	if u == nil {
		writeJSON(w, 200, map[string]any{"ok": true, "state": "UP_TO_DATE"})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "updateId": u.ID, "state": u.State})
}

func (s *Server) handleUpdates(w http.ResponseWriter, r *http.Request) {
	ups, err := s.st.ListUpdates(r.URL.Query().Get("state"))
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"updates": ups})
}

func (s *Server) handleDiff(w http.ResponseWriter, r *http.Request) {
	u, err := s.st.GetUpdate(r.PathValue("id"))
	if err != nil || u == nil {
		writeErr(w, 404, "unknown update")
		return
	}
	var changes model.Changes
	json.Unmarshal([]byte(u.ChangesJSON), &changes)
	risk := "low"
	for _, c := range changes.Images {
		if c.MajorJump {
			risk = "high"
		} else if risk != "high" && repoPath(c.FromRef) != repoPath(c.ToRef) {
			risk = "medium"
		}
	}
	writeJSON(w, 200, map[string]any{"update": u, "changes": changes, "risk": risk})
}

func (s *Server) handleBuild(w http.ResponseWriter, r *http.Request) {
	res, err := s.eng.Build(r.PathValue("id"), s.actor(r))
	if err != nil {
		writeErr(w, 409, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "sha256": res.SHA256, "entryCount": res.EntryCount, "version": res.Version})
}

func (s *Server) handleApprove(w http.ResponseWriter, r *http.Request) {
	if err := s.eng.Approve(r.PathValue("id"), s.actor(r)); err != nil {
		writeErr(w, 409, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) handleApply(w http.ResponseWriter, r *http.Request) {
	actor := s.actor(r)
	if err := s.eng.Apply(r.PathValue("id"), actor); err != nil {
		writeErr(w, 409, err.Error())
		return
	}
	s.st.AddAudit(model.Audit{ActorUID: actor, Action: "apply", Target: r.PathValue("id")})
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) handleCancel(w http.ResponseWriter, r *http.Request) {
	if err := s.eng.Cancel(r.Context(), r.PathValue("id"), s.actor(r)); err != nil {
		writeErr(w, 409, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) handleRetry(w http.ResponseWriter, r *http.Request) {
	if err := s.eng.Retry(r.PathValue("id"), s.actor(r)); err != nil {
		writeErr(w, 409, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) handleRollback(w http.ResponseWriter, r *http.Request) {
	u, _ := s.st.GetUpdate(r.PathValue("id"))
	if u == nil {
		writeErr(w, 404, "unknown update")
		return
	}
	if err := s.eng.Rollback(r.Context(), u.PkgID, s.actor(r)); err != nil {
		writeErr(w, 409, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) handleLPKDownload(w http.ResponseWriter, r *http.Request) {
	u, err := s.st.GetUpdate(r.PathValue("id"))
	if err != nil || u == nil || u.LPKPath == "" {
		writeErr(w, 404, "no built package")
		return
	}
	http.ServeFile(w, r, u.LPKPath)
}

func (s *Server) handleTask(w http.ResponseWriter, r *http.Request) {
	t, err := s.st.GetTask(r.PathValue("id"))
	if err != nil || t == nil {
		writeErr(w, 404, "unknown task")
		return
	}
	writeJSON(w, 200, t)
}

func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
	ups, err := s.st.ListUpdates("")
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	terminal := map[string]bool{model.StateDone: true, model.StateFailed: true, model.StateDegraded: true, model.StateCanceled: true}
	var out []model.Update
	for _, u := range ups {
		if terminal[u.State] {
			out = append(out, u)
		}
	}
	writeJSON(w, 200, map[string]any{"updates": out})
}

func (s *Server) handleAudit(w http.ResponseWriter, r *http.Request) {
	rows, err := s.st.ListAudit(200)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"audit": rows})
}

func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	cfg := s.eng.PublicRegistryConfig()
	writeJSON(w, 200, map[string]any{
		"adminUid":       s.eng.OperatorUID(),
		"dryRun":         s.eng.DryRun(),
		"versionPolicy":  s.eng.VersionPolicy(),
		"checkInterval":  s.cfg.CheckInterval.String(),
		"registry":       cfg,
		"githubTokenSet": s.eng.GitHubTokenSet(),
		"provider":       s.prov.Kind(),
		"demo":           s.cfg.Demo,
		"version":        s.cfg.Version,
	})
}

func (s *Server) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	var body struct {
		AdminUid      *string                  `json:"adminUid"`
		DryRun        *bool                    `json:"dryRun"`
		VersionPolicy *string                  `json:"versionPolicy"`
		Registry      *registry.RegistryConfig `json:"registry"`
		GitHubToken   *string                  `json:"githubToken"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if body.AdminUid != nil {
		s.st.SetSetting(engine.KeyAdminUID, *body.AdminUid)
	}
	if body.DryRun != nil {
		s.eng.SetDryRun(*body.DryRun)
	}
	if body.VersionPolicy != nil {
		s.st.SetSetting(engine.KeyVersionPolicy, *body.VersionPolicy)
	}
	if body.Registry != nil {
		if err := s.eng.SetRegistryConfig(*body.Registry); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
	}
	if body.GitHubToken != nil {
		if err := s.eng.SetGitHubToken(*body.GitHubToken); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
	}
	s.st.AddAudit(model.Audit{ActorUID: s.actor(r), Action: "settings", Target: "global"})
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) handleVerify(w http.ResponseWriter, r *http.Request) {
	gwErr := s.prov.Ping(r.Context())
	lpksOK := true
	if _, err := os.Stat(s.cfg.LPKDir); err != nil {
		lpksOK = false
	}
	admin := map[string]any{"uid": s.actor(r), "ok": true}
	if s.prov.Kind() == "lzc" {
		if ui, err := s.prov.QueryUserInfo(r.Context(), s.actor(r)); err == nil {
			admin["role"] = ui.Role
			admin["hasInstallPermission"] = ui.HasAppInstallPermission
		} else {
			admin["ok"] = false
			admin["error"] = err.Error()
		}
	}
	writeJSON(w, 200, map[string]any{
		"gateway": errStr(gwErr), "lpks": lpksOK, "admin": admin, "provider": s.prov.Kind(),
	})
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, 500, "streaming unsupported")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	ch, unsub := s.hub.Subscribe()
	defer unsub()
	fmt.Fprintf(w, ": connected\n\n")
	flusher.Flush()
	hb := time.NewTicker(25 * time.Second)
	defer hb.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-hb.C:
			fmt.Fprintf(w, ": ping\n\n")
			flusher.Flush()
		case e := <-ch:
			data, _ := json.Marshal(e.Data)
			fmt.Fprintf(w, "id: %d\nevent: %s\ndata: %s\n\n", e.ID, e.Type, data)
			flusher.Flush()
		}
	}
}

func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		http.NotFound(w, r)
		return
	}
	dist := web.Dist()
	p := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if p == "" || p == "." {
		serveIndex(w, r, dist)
		return
	}
	if _, err := fs.Stat(dist, p); err != nil {
		serveIndex(w, r, dist)
		return
	}
	http.FileServer(http.FS(dist)).ServeHTTP(w, r)
}

func serveIndex(w http.ResponseWriter, r *http.Request, dist fs.FS) {
	data, err := fs.ReadFile(dist, "index.html")
	if err != nil {
		http.Error(w, "frontend not built", 500)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(data)
}

// helpers

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]any{"error": msg})
}

func readJSON(r *http.Request, v any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	if err := dec.Decode(v); err != nil {
		return errors.New("invalid json: " + err.Error())
	}
	return nil
}

func errStr(err error) string {
	if err == nil {
		return "ok"
	}
	return err.Error()
}

func atoi64(s string) int64 {
	var n int64
	for _, c := range s {
		if c < '0' || c > '9' {
			return -1
		}
		n = n*10 + int64(c-'0')
	}
	return n
}

// repoPath drops the registry host, tag and digest so mirror rewrites are not
// mistaken for repository changes.
func repoPath(ref string) string {
	s := ref
	if i := strings.Index(s, "@"); i >= 0 {
		s = s[:i]
	}
	if i := strings.LastIndex(s, ":"); i >= 0 && !strings.Contains(s[i+1:], "/") {
		s = s[:i]
	}
	if _, rest, ok := strings.Cut(s, "/"); ok {
		return rest
	}
	return s
}

// hasExplicitTag reports whether a reference names a tag. The tag is the
// ":..." in the last path segment, so a registry port does not count.
func hasExplicitTag(ref string) bool {
	seg := ref
	if i := strings.LastIndex(seg, "/"); i >= 0 {
		seg = seg[i+1:]
	}
	if i := strings.Index(seg, "@"); i >= 0 {
		seg = seg[:i]
	}
	return strings.Contains(seg, ":")
}
