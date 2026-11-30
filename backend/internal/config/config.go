// Package config holds runtime configuration for the updater.
package config

import (
	"errors"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Config is the process configuration assembled from flags and environment.
type Config struct {
	Addr     string
	StateDir string
	LPKDir   string
	PkgmRun  string
	Demo     bool
	Version  string

	// AdminUID is the saved operator used for background install calls.
	AdminUID string

	// GitHubAPI is the release-notes endpoint (api.github.com unless a test or
	// a mirror overrides it).
	GitHubAPI string

	CheckInterval time.Duration
	DryRun        bool
}

// Load parses flags, falling back to environment defaults used by run.sh.
func Load(version string) (*Config, error) {
	c := &Config{Version: version}

	flag.StringVar(&c.Addr, "addr", env("UPDATER_ADDR", "0.0.0.0:8080"), "listen address")
	flag.StringVar(&c.StateDir, "data", env("UPDATER_STATE_DIR", "/lzcapp/var"), "state directory")
	flag.StringVar(&c.LPKDir, "lpks", env("UPDATER_LPK_DIR", "/lpks"), "installed LPK directory")
	flag.StringVar(&c.PkgmRun, "pkgm-run", env("UPDATER_PKGM_RUN", "/pkgm-run"), "platform run directory")
	flag.BoolVar(&c.Demo, "demo", env("UPDATER_DEMO", "") == "1", "serve seed data for local preview")
	flag.StringVar(&c.AdminUID, "admin-uid", env("UPDATER_ADMIN_UID", ""), "operator uid for background installs")
	flag.StringVar(&c.GitHubAPI, "github-api", env("UPDATER_GITHUB_API", "https://api.github.com"), "GitHub API base URL for release notes")
	flag.DurationVar(&c.CheckInterval, "check-interval", 6*time.Hour, "scheduled check interval")
	flag.BoolVar(&c.DryRun, "dry-run", env("UPDATER_DRY_RUN", "") != "0", "detect only, never install")
	flag.Parse()

	if c.Addr == "" {
		return nil, errors.New("empty listen address")
	}
	if c.StateDir == "" {
		return nil, errors.New("empty state dir")
	}
	var err error
	if c.StateDir, err = filepath.Abs(c.StateDir); err != nil {
		return nil, err
	}
	return c, nil
}

// DBDir is where the SQLite database and secret key live.
func (c *Config) DBDir() string { return filepath.Join(c.StateDir, "db") }

// BuildDir is the scratch area for repacked LPKs.
func (c *Config) BuildDir() string { return filepath.Join(c.StateDir, "lpks", ".tmp") }

// KeepDir retains built packages for rollback.
func (c *Config) KeepDir() string { return filepath.Join(c.StateDir, "lpks", "keep") }

// EnsureDirs creates writable state directories.
func (c *Config) EnsureDirs() error {
	for _, d := range []string{c.DBDir(), c.BuildDir(), c.KeepDir()} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	return nil
}

func env(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && strings.TrimSpace(v) != "" {
		return v
	}
	return def
}
