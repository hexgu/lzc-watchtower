// Package store persists apps, images, updates, tasks, settings and audit in SQLite.
package store

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/hexgu/lzc-watchtower/internal/model"
	"github.com/hexgu/lzc-watchtower/internal/registry"
	_ "modernc.org/sqlite"
)

// Store wraps the SQLite database.
type Store struct {
	db *sql.DB
}

const schema = `
CREATE TABLE IF NOT EXISTS settings(
  key TEXT PRIMARY KEY, value TEXT NOT NULL, updated_at INTEGER);

CREATE TABLE IF NOT EXISTS apps(
  pkg_id TEXT PRIMARY KEY, version TEXT, owner_uid TEXT, title TEXT,
  icon TEXT, deploy_id TEXT, multi_instance INTEGER, subdomain TEXT, domain TEXT,
  homepage TEXT, release_repo TEXT,
  lpk_path TEXT, lpk_sha256 TEXT, format TEXT, signed INTEGER,
  supported INTEGER, unsupported_reason TEXT,
  last_seen_at INTEGER, last_check_at INTEGER, next_check_at INTEGER);

CREATE TABLE IF NOT EXISTS images(
  id INTEGER PRIMARY KEY AUTOINCREMENT, pkg_id TEXT, service TEXT, location TEXT,
  origin_ref TEXT, current_ref TEXT, current_tag TEXT, current_digest TEXT,
  check_repo TEXT, check_tag TEXT, pull_ref TEXT, policy TEXT, policy_json TEXT,
  source_override INTEGER NOT NULL DEFAULT 0, version_source INTEGER NOT NULL DEFAULT 0,
  enabled INTEGER, auto_apply INTEGER, latest_ref TEXT, latest_digest TEXT,
  status TEXT, error TEXT, last_checked_at INTEGER,
  UNIQUE(pkg_id, service, location));

CREATE TABLE IF NOT EXISTS updates(
  id TEXT PRIMARY KEY, pkg_id TEXT, state TEXT, from_version TEXT, to_version TEXT,
  changes_json TEXT, lpk_path TEXT, lpk_sha256 TEXT, platform_task_id TEXT, error TEXT,
  created_at INTEGER, updated_at INTEGER, approved_at INTEGER, applied_at INTEGER,
  verified_at INTEGER, actor_uid TEXT);

CREATE TABLE IF NOT EXISTS tasks(
  id TEXT PRIMARY KEY, update_id TEXT, platform_task_id TEXT, state TEXT, status TEXT,
  total_size INTEGER, downloaded_size INTEGER, detail TEXT, started_at INTEGER, finished_at INTEGER);

CREATE TABLE IF NOT EXISTS audit(
  id INTEGER PRIMARY KEY AUTOINCREMENT, at INTEGER, actor_uid TEXT, action TEXT,
  target TEXT, detail_json TEXT);
`

// Open opens (and migrates) the database.
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "updater.db")
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(ON)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	st := &Store{db: db}
	if err := st.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return st, nil
}

// migrate adds columns introduced after the first release and performs
// one-time data migrations.
func (s *Store) migrate() error {
	have := map[string]bool{}
	rows, err := s.db.Query(`PRAGMA table_info(images)`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var cid int
		var name, typ string
		var notnull, pk int
		var dflt any
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			rows.Close()
			return err
		}
		have[name] = true
	}
	rows.Close()
	cols := map[string]string{
		"origin_ref":      "TEXT",
		"check_tag":       "TEXT",
		"source_override": "INTEGER NOT NULL DEFAULT 0",
		"version_source":  "INTEGER NOT NULL DEFAULT 0",
	}
	for name, typ := range cols {
		if have[name] {
			continue
		}
		if _, err := s.db.Exec(`ALTER TABLE images ADD COLUMN ` + name + ` ` + typ); err != nil {
			return err
		}
	}
	if _, err := s.db.Exec(`UPDATE images SET origin_ref=current_ref WHERE origin_ref IS NULL OR origin_ref=''`); err != nil {
		return err
	}
	appCols := map[string]string{"homepage": "TEXT", "release_repo": "TEXT"}
	for name, typ := range appCols {
		if err := s.addColumn("apps", name, typ); err != nil {
			return err
		}
	}
	// Tracking is now opt-in: reset once so the operator chooses apps explicitly.
	if v, _ := s.GetSetting("tracking_reset_v2"); v == "" {
		if _, err := s.db.Exec(`UPDATE images SET enabled=0`); err != nil {
			return err
		}
		if err := s.SetSetting("tracking_reset_v2", "1"); err != nil {
			return err
		}
	}
	// Re-run the version-source heuristic once after the multi-image fix.
	if v, _ := s.GetSetting("version_source_fix_v1"); v == "" {
		if _, err := s.db.Exec(`UPDATE images SET version_source=0`); err != nil {
			return err
		}
		if err := s.SetSetting("version_source_fix_v1", "1"); err != nil {
			return err
		}
	}
	// Floating runtime tags (postgres:16-alpine) used to qualify as the app
	// version source; let the next scan re-pick only full version tags.
	if v, _ := s.GetSetting("version_source_fix_v2"); v == "" {
		if _, err := s.db.Exec(`UPDATE images SET version_source=0`); err != nil {
			return err
		}
		if err := s.SetSetting("version_source_fix_v2", "1"); err != nil {
			return err
		}
	}
	// The upstream tag now lives in check_tag; current_tag stays the installed
	// LPK tag so a floating alias can keep following across updates.
	if v, _ := s.GetSetting("check_tag_v1"); v == "" {
		if _, err := s.db.Exec(`UPDATE images SET check_tag=current_tag
			WHERE source_override=1 AND COALESCE(check_tag,'')=''`); err != nil {
			return err
		}
		if err := s.SetSetting("check_tag_v1", "1"); err != nil {
			return err
		}
	}
	// Floating aliases (latest-pg17, 16-alpine) move to the channel policy so
	// an update can rewrite them to a concrete tag.
	if v, _ := s.GetSetting("channel_policy_v1"); v == "" {
		if err := s.migratePolicyTo(registry.PolicyChannel); err != nil {
			return err
		}
		if err := s.SetSetting("channel_policy_v1", "1"); err != nil {
			return err
		}
	}
	// Timestamp releases (pgsty/mc:RELEASE.2026-11-12T00-00-00Z) were pinned;
	// move them to the dated policy so new releases are offered.
	if v, _ := s.GetSetting("dated_policy_v1"); v == "" {
		if err := s.migratePolicyTo(registry.PolicyDated); err != nil {
			return err
		}
		if err := s.SetSetting("dated_policy_v1", "1"); err != nil {
			return err
		}
	}
	return nil
}

// addColumn adds a missing column to an existing table (SQLite has no
// IF NOT EXISTS for columns).
func (s *Store) addColumn(table, name, typ string) error {
	rows, err := s.db.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return err
	}
	found := false
	for rows.Next() {
		var cid int
		var col, ctype string
		var notnull, pk int
		var dflt any
		if err := rows.Scan(&cid, &col, &ctype, &notnull, &dflt, &pk); err != nil {
			rows.Close()
			return err
		}
		if col == name {
			found = true
		}
	}
	rows.Close()
	if found {
		return nil
	}
	_, err = s.db.Exec(`ALTER TABLE ` + table + ` ADD COLUMN ` + name + ` ` + typ)
	return err
}

// migratePolicyTo moves rows still on the default pinned policy whose tag now
// maps to another strategy (floating aliases, timestamp releases).
func (s *Store) migratePolicyTo(kind string) error {
	rows, err := s.db.Query(`SELECT id,
		COALESCE(NULLIF(check_tag,''), COALESCE(current_tag,'')), COALESCE(policy,'') FROM images`)
	if err != nil {
		return err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		var tag, policy string
		if err := rows.Scan(&id, &tag, &policy); err != nil {
			rows.Close()
			return err
		}
		if policy != "" && policy != registry.PolicyDigest && policy != registry.PolicyPinned {
			continue
		}
		if registry.DefaultPolicy(tag).Kind == kind {
			ids = append(ids, id)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, id := range ids {
		if _, err := s.db.Exec(`UPDATE images SET policy=?, policy_json='' WHERE id=?`,
			kind, id); err != nil {
			return err
		}
	}
	return nil
}

// Close releases the database.
func (s *Store) Close() error { return s.db.Close() }

// Ping verifies the database is reachable.
func (s *Store) Ping() error { return s.db.Ping() }

func now() int64 { return time.Now().Unix() }

// GetSetting returns a setting value or "" when unset.
func (s *Store) GetSetting(key string) (string, error) {
	var v string
	err := s.db.QueryRow(`SELECT value FROM settings WHERE key=?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

// SetSetting stores a setting value.
func (s *Store) SetSetting(key, value string) error {
	_, err := s.db.Exec(`INSERT INTO settings(key,value,updated_at) VALUES(?,?,?)
		ON CONFLICT(key) DO UPDATE SET value=excluded.value, updated_at=excluded.updated_at`, key, value, now())
	return err
}

// UpsertApp inserts or updates an application record. release_repo is only
// changed through SetAppReleaseRepo, so a rescan keeps the manual override.
func (s *Store) UpsertApp(a model.App) error {
	_, err := s.db.Exec(`INSERT INTO apps(pkg_id,version,owner_uid,title,icon,deploy_id,multi_instance,
		subdomain,domain,homepage,release_repo,lpk_path,lpk_sha256,format,signed,supported,unsupported_reason,
		last_seen_at,last_check_at,next_check_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(pkg_id) DO UPDATE SET version=excluded.version, owner_uid=excluded.owner_uid,
		title=excluded.title, icon=excluded.icon, deploy_id=excluded.deploy_id,
		multi_instance=excluded.multi_instance, subdomain=excluded.subdomain, domain=excluded.domain,
		homepage=excluded.homepage,
		lpk_path=excluded.lpk_path, lpk_sha256=excluded.lpk_sha256, format=excluded.format,
		signed=excluded.signed, supported=excluded.supported, unsupported_reason=excluded.unsupported_reason,
		last_seen_at=excluded.last_seen_at, last_check_at=excluded.last_check_at, next_check_at=excluded.next_check_at`,
		a.PkgID, a.Version, a.OwnerUID, a.Title, a.Icon, a.DeployID, boolInt(a.MultiInstance),
		a.Subdomain, a.Domain, a.Homepage, a.ReleaseRepo, a.LPKPath, a.LPKSHA256, a.Format, boolInt(a.Signed),
		boolInt(a.Supported), a.UnsupportedReason, a.LastSeenAt, a.LastCheckAt, a.NextCheckAt)
	return err
}

// PruneApps drops applications the platform no longer reports (uninstalled),
// along with their image rows and any open candidate updates. Finished history
// (DONE/FAILED/DEGRADED/CANCELED) is kept as an audit trail.
func (s *Store) PruneApps(keep []string) error {
	keepSet := make(map[string]bool, len(keep))
	for _, id := range keep {
		keepSet[id] = true
	}
	rows, err := s.db.Query(`SELECT pkg_id FROM apps`)
	if err != nil {
		return err
	}
	var gone []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		if !keepSet[id] {
			gone = append(gone, id)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if len(gone) == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	const terminal = `('DONE','FAILED','DEGRADED','CANCELED')`
	for _, id := range gone {
		if _, err := tx.Exec(`DELETE FROM images WHERE pkg_id=?`, id); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM updates WHERE pkg_id=? AND state NOT IN `+terminal, id); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM apps WHERE pkg_id=?`, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// SetAppReleaseRepo records the operator-chosen GitHub repo; "" clears it.
func (s *Store) SetAppReleaseRepo(pkgID, repo string) error {
	_, err := s.db.Exec(`UPDATE apps SET release_repo=? WHERE pkg_id=?`, repo, pkgID)
	return err
}

// ListApps returns all applications ordered by title.
func (s *Store) ListApps() ([]model.App, error) {
	rows, err := s.db.Query(`SELECT pkg_id,COALESCE(version,''),COALESCE(owner_uid,''),COALESCE(title,''),
		COALESCE(icon,''),COALESCE(deploy_id,''),multi_instance,COALESCE(subdomain,''),COALESCE(domain,''),
		COALESCE(homepage,''),COALESCE(release_repo,''),
		COALESCE(lpk_path,''),COALESCE(lpk_sha256,''),COALESCE(format,''),signed,supported,
		COALESCE(unsupported_reason,''),last_seen_at,last_check_at,next_check_at FROM apps ORDER BY title, pkg_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.App
	for rows.Next() {
		var a model.App
		var multi, signed, supported int
		if err := rows.Scan(&a.PkgID, &a.Version, &a.OwnerUID, &a.Title, &a.Icon, &a.DeployID, &multi,
			&a.Subdomain, &a.Domain, &a.Homepage, &a.ReleaseRepo, &a.LPKPath, &a.LPKSHA256, &a.Format,
			&signed, &supported, &a.UnsupportedReason, &a.LastSeenAt, &a.LastCheckAt, &a.NextCheckAt); err != nil {
			return nil, err
		}
		a.MultiInstance, a.Signed, a.Supported = multi != 0, signed != 0, supported != 0
		out = append(out, a)
	}
	return out, rows.Err()
}

// GetApp returns one application.
func (s *Store) GetApp(pkgID string) (*model.App, error) {
	apps, err := s.ListApps()
	if err != nil {
		return nil, err
	}
	for i := range apps {
		if apps[i].PkgID == pkgID {
			return &apps[i], nil
		}
	}
	return nil, nil
}

// ReplaceImages syncs the image rows for an app. Rows are matched by
// (service, location); user settings and source overrides are preserved.
func (s *Store) ReplaceImages(pkgID string, imgs []model.Image) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var existingSources int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM images WHERE pkg_id=? AND version_source=1`, pkgID).Scan(&existingSources); err != nil {
		return err
	}
	keep := map[string]bool{}
	for _, im := range imgs {
		keep[im.Service+"\x00"+im.Location] = true
		_, err := tx.Exec(`INSERT INTO images(pkg_id,service,location,origin_ref,current_ref,current_tag,
			current_digest,check_repo,check_tag,pull_ref,policy,policy_json,source_override,version_source,
			enabled,auto_apply,latest_ref,latest_digest,status,error,last_checked_at)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
			ON CONFLICT(pkg_id,service,location) DO UPDATE SET
			origin_ref=excluded.origin_ref,
			current_ref=excluded.current_ref,
			current_tag=excluded.current_tag,
			current_digest=CASE WHEN images.current_ref=excluded.current_ref
				AND COALESCE(images.current_digest,'')<>'' THEN images.current_digest
				ELSE excluded.current_digest END,
			check_repo=CASE WHEN images.source_override=1 THEN images.check_repo ELSE excluded.check_repo END,
			check_tag=COALESCE(NULLIF(images.check_tag,''), excluded.check_tag),
			pull_ref=CASE WHEN images.source_override=1 THEN images.pull_ref ELSE excluded.pull_ref END,
			version_source=CASE WHEN ?=1 THEN images.version_source ELSE excluded.version_source END,
			status=CASE WHEN images.source_override=1 THEN images.status ELSE excluded.status END,
			error=CASE WHEN images.source_override=1 THEN images.error ELSE excluded.error END`,
			pkgID, im.Service, im.Location, im.OriginRef, im.CurrentRef, im.CurrentTag, im.CurrentDigest,
			im.CheckRepo, im.CheckTag, im.PullRef, im.Policy, im.PolicyJSON, boolInt(im.SourceOverride),
			boolInt(im.VersionSource), boolInt(im.Enabled), boolInt(im.AutoApply), im.LatestRef,
			im.LatestDigest, im.Status, im.Error, im.LastChecked, boolInt(existingSources > 0))
		if err != nil {
			return err
		}
	}
	rows, err := tx.Query(`SELECT id,service,location FROM images WHERE pkg_id=?`, pkgID)
	if err != nil {
		return err
	}
	var drop []int64
	for rows.Next() {
		var id int64
		var svc, loc string
		rows.Scan(&id, &svc, &loc)
		if !keep[svc+"\x00"+loc] {
			drop = append(drop, id)
		}
	}
	rows.Close()
	for _, id := range drop {
		if _, err := tx.Exec(`DELETE FROM images WHERE id=?`, id); err != nil {
			return err
		}
	}
	if existingSources > 1 {
		if _, err := tx.Exec(`UPDATE images SET version_source=0 WHERE pkg_id=? AND id NOT IN
			(SELECT MIN(id) FROM images WHERE pkg_id=? AND version_source=1)`, pkgID, pkgID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ListImages returns the images of an app.
func (s *Store) ListImages(pkgID string) ([]model.Image, error) {
	rows, err := s.db.Query(`SELECT id,pkg_id,service,location,COALESCE(origin_ref,''),COALESCE(current_ref,''),
		COALESCE(current_tag,''),COALESCE(current_digest,''),COALESCE(check_repo,''),COALESCE(check_tag,''),
		COALESCE(pull_ref,''),COALESCE(policy,''),COALESCE(policy_json,''),source_override,version_source,
		enabled,auto_apply,COALESCE(latest_ref,''),COALESCE(latest_digest,''),COALESCE(status,''),
		COALESCE(error,''),last_checked_at FROM images WHERE pkg_id=? ORDER BY service, location`, pkgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Image{}
	for rows.Next() {
		var im model.Image
		var enabled, auto, override, verSrc int
		if err := rows.Scan(&im.ID, &im.PkgID, &im.Service, &im.Location, &im.OriginRef, &im.CurrentRef,
			&im.CurrentTag, &im.CurrentDigest, &im.CheckRepo, &im.CheckTag, &im.PullRef, &im.Policy,
			&im.PolicyJSON, &override, &verSrc, &enabled, &auto, &im.LatestRef, &im.LatestDigest,
			&im.Status, &im.Error, &im.LastChecked); err != nil {
			return nil, err
		}
		im.Enabled, im.AutoApply = enabled != 0, auto != 0
		im.SourceOverride, im.VersionSource = override != 0, verSrc != 0
		out = append(out, im)
	}
	return out, rows.Err()
}

// SaveImage writes tracking settings for one image row.
func (s *Store) SaveImage(im model.Image) error {
	_, err := s.db.Exec(`UPDATE images SET policy=?, policy_json=?, check_repo=?, pull_ref=?,
		enabled=?, auto_apply=? WHERE id=?`,
		im.Policy, im.PolicyJSON, im.CheckRepo, im.PullRef, boolInt(im.Enabled), boolInt(im.AutoApply), im.ID)
	return err
}

// SetImageSource records a user-provided upstream source and marks the row as
// overridden so a later inventory scan keeps it.
func (s *Store) SetImageSource(pkgID string, id int64, originRef, checkRepo, checkTag, pullRef, policy, policyJSON string) error {
	_, err := s.db.Exec(`UPDATE images SET origin_ref=?, check_repo=?, check_tag=?, pull_ref=?,
		policy=?, policy_json=?, source_override=1, status='OK', error='' WHERE id=? AND pkg_id=?`,
		originRef, checkRepo, checkTag, pullRef, policy, policyJSON, id, pkgID)
	return err
}

// SetVersionSource makes one image the source of the app version.
func (s *Store) SetVersionSource(pkgID string, id int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE images SET version_source=0 WHERE pkg_id=?`, pkgID); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE images SET version_source=1 WHERE pkg_id=? AND id=?`, pkgID, id); err != nil {
		return err
	}
	return tx.Commit()
}

// EnsureVersionSource picks a full-version image when no source is set.
// Floating tags (latest, 16-alpine) never qualify, so a runtime sidecar
// cannot rename the app version.
func (s *Store) EnsureVersionSource(pkgID string) error {
	var src bool
	if err := s.db.QueryRow(`SELECT COUNT(*) > 0 FROM images WHERE pkg_id=? AND version_source=1`, pkgID).Scan(&src); err != nil {
		return err
	}
	if src {
		return nil
	}
	rows, err := s.db.Query(`SELECT id, COALESCE(NULLIF(check_tag,''), COALESCE(current_tag,''))
		FROM images WHERE pkg_id=? ORDER BY id`, pkgID)
	if err != nil {
		return err
	}
	defer rows.Close()
	var bestID int64
	bestScore := 0
	for rows.Next() {
		var id int64
		var tag string
		if err := rows.Scan(&id, &tag); err != nil {
			return err
		}
		if !registry.IsVersionTag(tag) {
			continue
		}
		if score := 1 + strings.Count(tag, "."); score > bestScore {
			bestID, bestScore = id, score
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if bestID == 0 {
		return nil
	}
	return s.SetVersionSource(pkgID, bestID)
}

// SetAllImagesEnabled turns tracking on or off for every image of an app.
func (s *Store) SetAllImagesEnabled(pkgID string, enabled bool) error {
	_, err := s.db.Exec(`UPDATE images SET enabled=? WHERE pkg_id=?`, boolInt(enabled), pkgID)
	return err
}

// SetAppSupport updates the support verdict for an app.
func (s *Store) SetAppSupport(pkgID string, supported bool, reason string) error {
	_, err := s.db.Exec(`UPDATE apps SET supported=?, unsupported_reason=? WHERE pkg_id=?`,
		boolInt(supported), reason, pkgID)
	return err
}

// AnyImagesEnabled reports whether at least one image is tracked.
func (s *Store) AnyImagesEnabled(pkgID string) (bool, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM images WHERE pkg_id=? AND enabled=1`, pkgID).Scan(&n)
	return n > 0, err
}

// CreateUpdate inserts a candidate update.
func (s *Store) CreateUpdate(u model.Update) error {
	_, err := s.db.Exec(`INSERT INTO updates(id,pkg_id,state,from_version,to_version,changes_json,lpk_path,
		lpk_sha256,platform_task_id,error,created_at,updated_at,approved_at,applied_at,verified_at,actor_uid)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		u.ID, u.PkgID, u.State, u.FromVersion, u.ToVersion, u.ChangesJSON, u.LPKPath, u.LPKSHA256,
		u.PlatformTaskID, u.Error, u.CreatedAt, u.UpdatedAt, u.ApprovedAt, u.AppliedAt, u.VerifiedAt, u.ActorUID)
	return err
}

// GetUpdate returns one update.
func (s *Store) GetUpdate(id string) (*model.Update, error) {
	row := s.db.QueryRow(`SELECT u.id,u.pkg_id,COALESCE(a.title,''),u.state,COALESCE(u.from_version,''),
		COALESCE(u.to_version,''),COALESCE(u.changes_json,''),COALESCE(u.lpk_path,''),COALESCE(u.lpk_sha256,''),
		COALESCE(u.platform_task_id,''),COALESCE(u.error,''),u.created_at,u.updated_at,u.approved_at,u.applied_at,
		u.verified_at,COALESCE(u.actor_uid,'')
		FROM updates u LEFT JOIN apps a ON a.pkg_id=u.pkg_id WHERE u.id=?`, id)
	var u model.Update
	err := row.Scan(&u.ID, &u.PkgID, &u.Title, &u.State, &u.FromVersion, &u.ToVersion, &u.ChangesJSON, &u.LPKPath,
		&u.LPKSHA256, &u.PlatformTaskID, &u.Error, &u.CreatedAt, &u.UpdatedAt, &u.ApprovedAt, &u.AppliedAt,
		&u.VerifiedAt, &u.ActorUID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// ListUpdates returns updates newest first, optionally filtered by state.
func (s *Store) ListUpdates(state string) ([]model.Update, error) {
	q := `SELECT u.id,u.pkg_id,COALESCE(a.title,''),u.state,COALESCE(u.from_version,''),COALESCE(u.to_version,''),
		COALESCE(u.changes_json,''),COALESCE(u.lpk_path,''),COALESCE(u.lpk_sha256,''),COALESCE(u.platform_task_id,''),
		COALESCE(u.error,''),u.created_at,u.updated_at,u.approved_at,u.applied_at,u.verified_at,COALESCE(u.actor_uid,'')
		FROM updates u LEFT JOIN apps a ON a.pkg_id=u.pkg_id`
	var args []any
	if state != "" {
		q += ` WHERE u.state=?`
		args = append(args, state)
	}
	q += ` ORDER BY u.created_at DESC`
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Update{}
	for rows.Next() {
		var u model.Update
		if err := rows.Scan(&u.ID, &u.PkgID, &u.Title, &u.State, &u.FromVersion, &u.ToVersion, &u.ChangesJSON,
			&u.LPKPath, &u.LPKSHA256, &u.PlatformTaskID, &u.Error, &u.CreatedAt, &u.UpdatedAt, &u.ApprovedAt,
			&u.AppliedAt, &u.VerifiedAt, &u.ActorUID); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// UpdateState moves an update to a new state, setting optional fields.
func (s *Store) UpdateState(id, state string, mut func(*model.Update)) error {
	u, err := s.GetUpdate(id)
	if err != nil || u == nil {
		return err
	}
	u.State = state
	u.UpdatedAt = now()
	if mut != nil {
		mut(u)
	}
	_, err = s.db.Exec(`UPDATE updates SET state=?,updated_at=?,lpk_path=?,lpk_sha256=?,platform_task_id=?,
		error=?,approved_at=?,applied_at=?,verified_at=?,changes_json=?,to_version=? WHERE id=?`,
		u.State, u.UpdatedAt, u.LPKPath, u.LPKSHA256, u.PlatformTaskID, u.Error, u.ApprovedAt, u.AppliedAt,
		u.VerifiedAt, u.ChangesJSON, u.ToVersion, id)
	return err
}

// UpsertTask stores a platform task snapshot.
func (s *Store) UpsertTask(t model.Task) error {
	_, err := s.db.Exec(`INSERT INTO tasks(id,update_id,platform_task_id,state,status,total_size,downloaded_size,
		detail,started_at,finished_at) VALUES(?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET state=excluded.state,status=excluded.status,total_size=excluded.total_size,
		downloaded_size=excluded.downloaded_size,detail=excluded.detail,finished_at=excluded.finished_at`,
		t.ID, t.UpdateID, t.PlatformTaskID, t.State, t.Status, t.TotalSize, t.DownloadedSize, t.Detail,
		t.StartedAt, t.FinishedAt)
	return err
}

// GetTask returns a task by id.
func (s *Store) GetTask(id string) (*model.Task, error) {
	row := s.db.QueryRow(`SELECT id,update_id,platform_task_id,state,status,total_size,downloaded_size,
		COALESCE(detail,''),started_at,finished_at FROM tasks WHERE id=?`, id)
	var t model.Task
	err := row.Scan(&t.ID, &t.UpdateID, &t.PlatformTaskID, &t.State, &t.Status, &t.TotalSize,
		&t.DownloadedSize, &t.Detail, &t.StartedAt, &t.FinishedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// AddAudit appends an audit row.
func (s *Store) AddAudit(a model.Audit) error {
	if a.At == 0 {
		a.At = now()
	}
	_, err := s.db.Exec(`INSERT INTO audit(at,actor_uid,action,target,detail_json) VALUES(?,?,?,?,?)`,
		a.At, a.ActorUID, a.Action, a.Target, a.DetailJSON)
	return err
}

// ListAudit returns recent audit rows.
func (s *Store) ListAudit(limit int) ([]model.Audit, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.db.Query(`SELECT id,at,COALESCE(actor_uid,''),action,COALESCE(target,''),
		COALESCE(detail_json,'') FROM audit ORDER BY at DESC, id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Audit{}
	for rows.Next() {
		var a model.Audit
		if err := rows.Scan(&a.ID, &a.At, &a.ActorUID, &a.Action, &a.Target, &a.DetailJSON); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// SetImageCheck records the latest resolution for an image.
func (s *Store) SetImageCheck(id int64, latestRef, latestDigest, status, errMsg string, at int64) error {
	_, err := s.db.Exec(`UPDATE images SET latest_ref=?, latest_digest=?, status=?, error=?, last_checked_at=? WHERE id=?`,
		latestRef, latestDigest, status, errMsg, at, id)
	return err
}

// SetImageDigest records the resolved digest of the current reference while
// keeping the configured pull reference intact.
func (s *Store) SetImageDigest(pkgID, service, location, tag, digest string) error {
	_, err := s.db.Exec(`UPDATE images SET current_tag=?, current_digest=?, last_checked_at=?
		WHERE pkg_id=? AND service=? AND location=?`, tag, digest, now(), pkgID, service, location)
	return err
}

// SetImageCurrent records the applied reference for an image.
func (s *Store) SetImageCurrent(pkgID, service, location, ref, tag, digest string) error {
	_, err := s.db.Exec(`UPDATE images SET current_ref=?, current_tag=?, current_digest=?, pull_ref=?,
		latest_ref='', latest_digest='', status='OK', error='', last_checked_at=? WHERE pkg_id=? AND service=? AND location=?`,
		ref, tag, digest, ref, now(), pkgID, service, location)
	return err
}

// DeleteUpdate removes an update row.
func (s *Store) DeleteUpdate(id string) error {
	_, err := s.db.Exec(`DELETE FROM updates WHERE id=?`, id)
	return err
}

// Stats returns counts used by the overview page.
func (s *Store) Stats() (apps int, updates int, failed int, err error) {
	if err = s.db.QueryRow(`SELECT COUNT(*) FROM apps`).Scan(&apps); err != nil {
		return
	}
	if err = s.db.QueryRow(`SELECT COUNT(*) FROM updates WHERE state='AVAILABLE'`).Scan(&updates); err != nil {
		return
	}
	err = s.db.QueryRow(`SELECT COUNT(*) FROM updates WHERE state IN ('FAILED','DEGRADED')`).Scan(&failed)
	return
}
