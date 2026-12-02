// Package inventory discovers installed applications and their image references.
package inventory

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/hexgu/lzc-watchtower/internal/lpk"
	"github.com/hexgu/lzc-watchtower/internal/model"
	"github.com/hexgu/lzc-watchtower/internal/platform"
	"github.com/hexgu/lzc-watchtower/internal/registry"
)

// Options configures a scan.
type Options struct {
	LPKDir      string
	PkgmRun     string
	Registry    registry.RegistryConfig
	OperatorUID string
	SelfPkgID   string
}

// Result is the outcome of scanning the box.
type Result struct {
	Apps   []model.App
	Images map[string][]model.Image
	// Present lists every app the platform still reports (any status except
	// NotInstalled). The engine prunes stored apps missing from this set so an
	// uninstalled app disappears from the UI instead of lingering forever.
	Present []string
}

// Scan enumerates applications and reads each local LPK for image references.
func Scan(ctx context.Context, p platform.Provider, uid string, opts Options) (*Result, error) {
	infos, err := p.QueryApplications(ctx, uid)
	if err != nil {
		return nil, fmt.Errorf("query applications: %w", err)
	}
	res := &Result{Images: map[string][]model.Image{}}
	for _, info := range infos {
		// NotInstalled means the app was uninstalled; anything else still exists
		// on the box (Installed, or Failed mid-install) and must be kept.
		if info.Status == "NotInstalled" {
			continue
		}
		res.Present = append(res.Present, info.AppID)
		if info.Status != "Installed" {
			continue
		}
		app := model.App{
			PkgID:         info.AppID,
			Version:       info.Version,
			OwnerUID:      info.Owner,
			Title:         info.Title,
			Icon:          info.Icon,
			DeployID:      info.DeployID,
			MultiInstance: info.MultiInstance,
			Subdomain:     info.Subdomain,
			Domain:        info.Domain,
			LastSeenAt:    nowUnix(),
		}
		lpkPath := filepath.Join(opts.LPKDir, info.AppID+".lpk")
		if _, statErr := os.Stat(lpkPath); statErr != nil {
			app.Supported = false
			app.UnsupportedReason = "no_source"
			app.LPKPath = ""
			res.Apps = append(res.Apps, app)
			continue
		}
		app.LPKPath = lpkPath
		sha, err := hashFile(lpkPath)
		if err != nil {
			app.Supported = false
			app.UnsupportedReason = "read_error"
			res.Apps = append(res.Apps, app)
			continue
		}
		app.LPKSHA256 = sha
		pkg, err := lpk.Open(lpkPath)
		if err != nil {
			app.Supported = false
			app.UnsupportedReason = "invalid_lpk"
			res.Apps = append(res.Apps, app)
			continue
		}
		app.Format = string(pkg.Format)
		app.Signed = hasSignature(pkg)
		app.Homepage = pkg.Homepage()
		imgs, reason := buildImages(app.PkgID, pkg, opts.Registry)
		if info.MultiInstance {
			reason = "multi_instance"
		} else if opts.SelfPkgID != "" && info.AppID == opts.SelfPkgID {
			reason = "self"
		}
		app.Supported = reason == ""
		app.UnsupportedReason = reason
		res.Apps = append(res.Apps, app)
		res.Images[app.PkgID] = imgs
	}
	return res, nil
}

func buildImages(pkgID string, pkg *lpk.Package, cfg registry.RegistryConfig) ([]model.Image, string) {
	if embedded(pkg) {
		return nil, "embedded_image"
	}
	fields, err := pkg.Images()
	if err != nil {
		return nil, "invalid_lpk"
	}
	var out []model.Image
	needsSource := false
	for _, f := range fields {
		if ok, reason := f.Editable(); !ok {
			return nil, reason
		}
		ref, err := registry.ParseRef(f.Value)
		if err != nil {
			return nil, "invalid_ref"
		}
		local, _, mapped := cfg.MapRef(ref)
		checkRepo := local.Name()
		pullRef := local.String()
		status := "NEW"
		if ref.Registry == "registry.lazycat.cloud" && !mapped {
			// Store the row anyway so the operator can supply the real upstream.
			checkRepo = ""
			pullRef = f.Value
			status = "NEEDS_SOURCE"
			needsSource = true
		}
		out = append(out, model.Image{
			PkgID:         pkgID,
			Service:       f.Service,
			Location:      f.Location,
			OriginRef:     f.Value,
			CurrentRef:    f.Value,
			CurrentTag:    ref.Tag,
			CurrentDigest: ref.Digest,
			CheckRepo:     checkRepo,
			PullRef:       pullRef,
			Policy:        registry.DefaultPolicy(ref.Tag).Kind,
			Status:        status,
		})
	}
	chooseVersionSource(pkgID, out)
	if needsSource {
		return out, "no_upstream"
	}
	return out, ""
}

// chooseVersionSource marks the image whose Docker tag should become the
// application version: the image named like the app wins, then the tag with
// the most version components. Floating tags (latest, 16-alpine) never
// qualify, so a runtime sidecar cannot rename the app version.
func chooseVersionSource(pkgID string, imgs []model.Image) {
	if len(imgs) == 0 {
		return
	}
	slug := strings.TrimPrefix(pkgID, "cloud.lazycat.app.")
	best, bestScore := -1, 0
	for i := range imgs {
		if !registry.IsVersionTag(imgs[i].CurrentTag) {
			continue
		}
		score := 20 + strings.Count(imgs[i].CurrentTag, ".")*5
		if ref, err := registry.ParseRef(imgs[i].OriginRef); err == nil {
			parts := strings.Split(ref.Repository, "/")
			if strings.EqualFold(parts[len(parts)-1], slug) {
				score += 100
			}
		}
		if score > bestScore {
			best, bestScore = i, score
		}
	}
	if best >= 0 {
		imgs[best].VersionSource = true
	}
}

func embedded(pkg *lpk.Package) bool {
	for _, e := range pkg.Entries {
		if e.Name == "images.lock" || e.Name == "images" || strings.HasPrefix(e.Name, "images/") {
			return true
		}
	}
	return false
}

func hasSignature(pkg *lpk.Package) bool {
	for _, name := range []string{"sign.sha256", "sign.by.crt", "sign.data", "META/release.lock"} {
		if _, ok := pkg.File(name); ok {
			return true
		}
	}
	for _, e := range pkg.Entries {
		if strings.HasPrefix(e.Name, "META/signatures/") || strings.HasPrefix(e.Name, "META/keys/") {
			return true
		}
	}
	return false
}

func hashFile(p string) (string, error) {
	data, err := os.ReadFile(p)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

func nowUnix() int64 { return time.Now().Unix() }
