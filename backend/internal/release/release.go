// Package release reads public GitHub release notes for a tracked app.
//
// A repo is derived from the app's package.yml homepage or set by the
// operator. Responses are cached per repo and revalidated with ETag so the
// UI can poll without spending GitHub's hourly quota.
package release

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultBase = "https://api.github.com"
	defaultTTL  = 10 * time.Minute
	maxBody     = 4 << 20
	perPage     = 30
)

// Release is one GitHub release as the UI needs it.
type Release struct {
	Tag         string `json:"tag"`
	Name        string `json:"name"`
	Body        string `json:"body"`
	URL         string `json:"url"`
	PublishedAt int64  `json:"publishedAt"`
	Prerelease  bool   `json:"prerelease"`
}

// Rate is the GitHub quota state seen on the last call.
type Rate struct {
	Limit         int   `json:"limit"`
	Remaining     int   `json:"remaining"`
	ResetAt       int64 `json:"resetAt"`
	Authenticated bool  `json:"authenticated"`
}

// Snapshot is one cached release listing.
type Snapshot struct {
	Repo        string
	Releases    []Release
	FetchedAt   int64
	Stale       bool
	NotModified bool
	Rate        Rate

	etag string
}

// Notes is the API payload for one app version.
type Notes struct {
	Repo      string   `json:"repo"`
	Source    string   `json:"source"` // manual | homepage | none
	Homepage  string   `json:"homepage"`
	Version   string   `json:"version"`
	Status    string   `json:"status"` // ok | no_repo | not_found | rate_limited | auth_failed | error
	Message   string   `json:"message,omitempty"`
	Matched   bool     `json:"matched"`
	Release   *Release `json:"release,omitempty"`
	Rate      Rate     `json:"rate"`
	Stale     bool     `json:"stale"`
	FetchedAt int64    `json:"fetchedAt"`
	ResetAt   int64    `json:"resetAt,omitempty"`
}

// Notes status values.
const (
	StatusOK          = "ok"
	StatusNoRepo      = "no_repo"
	StatusNotFound    = "not_found"
	StatusRateLimited = "rate_limited"
	StatusAuthFailed  = "auth_failed"
	StatusError       = "error"
)

// Kind classifies a failed GitHub call.
type Kind string

const (
	KindRateLimited Kind = "rate_limited"
	KindAuth        Kind = "auth"
	KindNotFound    Kind = "not_found"
	KindNetwork     Kind = "network"
	KindServer      Kind = "server"
)

// Error is a classified GitHub failure.
type Error struct {
	Kind    Kind
	Message string
	ResetAt int64
}

func (e *Error) Error() string { return string(e.Kind) + ": " + e.Message }

var (
	ownerRe = regexp.MustCompile(`^[A-Za-z0-9-]+$`)
	repoRe  = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)
)

// ParseGitHubRepo extracts owner/repo from a package homepage or from what an
// operator typed (full URL, git@ URL or the owner/repo shorthand).
func ParseGitHubRepo(input string) (string, bool) {
	s := strings.TrimSpace(input)
	if i := strings.IndexAny(s, "#?"); i >= 0 {
		s = s[:i]
	}
	s = strings.TrimRight(s, "/ ")
	if s == "" {
		return "", false
	}
	if strings.HasPrefix(s, "git@github.com:") {
		s = "https://github.com/" + strings.TrimPrefix(s, "git@github.com:")
	}
	if !strings.Contains(s, "://") {
		lower := strings.ToLower(s)
		if strings.HasPrefix(lower, "github.com/") || strings.HasPrefix(lower, "www.github.com/") {
			s = "https://" + s
		} else if parts := strings.SplitN(s, "/", 2); len(parts) == 2 && ownerRe.MatchString(parts[0]) {
			return cleanRepo(parts[0], parts[1])
		}
	}
	u, err := url.Parse(s)
	if err != nil || (u.Host != "github.com" && u.Host != "www.github.com") {
		return "", false
	}
	seg := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(seg) < 2 {
		return "", false
	}
	return cleanRepo(seg[0], seg[1])
}

func cleanRepo(owner, repo string) (string, bool) {
	repo = strings.TrimSuffix(strings.TrimRight(repo, "/"), ".git")
	if !ownerRe.MatchString(owner) || !repoRe.MatchString(repo) {
		return "", false
	}
	return owner + "/" + repo, true
}

// Client fetches release listings with per-repo caching and rate-limit backoff.
type Client struct {
	base string
	hc   *http.Client
	ttl  time.Duration

	mu           sync.Mutex
	token        string
	cache        map[string]*entry
	inflight     map[string]*flight
	blockedUntil time.Time
}

type entry struct {
	releases  []Release
	etag      string
	fetchedAt time.Time
	rate      Rate
}

type flight struct {
	done chan struct{}
	snap *Snapshot
	err  error
}

// NewClient builds a GitHub API client. base defaults to api.github.com and is
// overridable so a test or a mirror can stand in.
func NewClient(base string) *Client {
	if strings.TrimSpace(base) == "" {
		base = defaultBase
	}
	return &Client{
		base:     strings.TrimRight(base, "/"),
		hc:       &http.Client{Timeout: 15 * time.Second},
		ttl:      defaultTTL,
		cache:    map[string]*entry{},
		inflight: map[string]*flight{},
	}
}

// SetToken stores the API token. Changing the token changes the quota, so the
// cache and any backoff are dropped.
func (c *Client) SetToken(token string) {
	token = strings.TrimSpace(token)
	c.mu.Lock()
	if token != c.token {
		c.token = token
		c.cache = map[string]*entry{}
		c.blockedUntil = time.Time{}
	}
	c.mu.Unlock()
}

// HasToken reports whether a token is configured.
func (c *Client) HasToken() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.token != ""
}

// Get returns the cached or freshly fetched releases for repo. On a failed
// refresh, the previous listing is returned alongside the error with Stale set.
func (c *Client) Get(ctx context.Context, repo string) (*Snapshot, error) {
	repo = strings.ToLower(repo)
	c.mu.Lock()
	e := c.cache[repo]
	if e != nil && time.Since(e.fetchedAt) < c.ttl {
		snap := e.snapshot(repo, false)
		c.mu.Unlock()
		return snap, nil
	}
	if until := c.blockedUntil; time.Now().Before(until) {
		err := &Error{Kind: KindRateLimited, Message: "GitHub API 已触发速率限制", ResetAt: until.Unix()}
		var snap *Snapshot
		if e != nil {
			snap = e.snapshot(repo, true)
		}
		c.mu.Unlock()
		return snap, err
	}
	if f, ok := c.inflight[repo]; ok {
		c.mu.Unlock()
		<-f.done
		return f.snap, f.err
	}
	f := &flight{done: make(chan struct{})}
	c.inflight[repo] = f
	var cached *entry
	if e != nil {
		cp := *e
		cached = &cp
	}
	token := c.token
	c.mu.Unlock()

	snap, err := c.fetch(ctx, repo, cached, token)

	c.mu.Lock()
	delete(c.inflight, repo)
	if snap != nil {
		c.cache[repo] = &entry{releases: snap.Releases, etag: snap.etag, fetchedAt: time.Now(), rate: snap.Rate}
		if snap.Rate.Remaining > 0 {
			c.blockedUntil = time.Time{}
		}
	}
	if err != nil {
		var re *Error
		if errors.As(err, &re) && re.Kind == KindRateLimited && re.ResetAt > 0 {
			c.blockedUntil = time.Unix(re.ResetAt, 0)
		}
		if snap == nil && cached != nil {
			snap = cached.snapshot(repo, true)
		}
	}
	c.mu.Unlock()

	f.snap, f.err = snap, err
	close(f.done)
	return snap, err
}

func (e *entry) snapshot(repo string, stale bool) *Snapshot {
	return &Snapshot{
		Repo:      repo,
		Releases:  e.releases,
		FetchedAt: e.fetchedAt.Unix(),
		Stale:     stale,
		Rate:      e.rate,
		etag:      e.etag,
	}
}

type ghRelease struct {
	TagName     string `json:"tag_name"`
	Name        string `json:"name"`
	Body        string `json:"body"`
	HTMLURL     string `json:"html_url"`
	PublishedAt string `json:"published_at"`
	CreatedAt   string `json:"created_at"`
	Prerelease  bool   `json:"prerelease"`
	Draft       bool   `json:"draft"`
}

func (r ghRelease) toRelease() Release {
	at, _ := time.Parse(time.RFC3339, r.PublishedAt)
	if at.IsZero() {
		at, _ = time.Parse(time.RFC3339, r.CreatedAt)
	}
	name := strings.TrimSpace(r.Name)
	if name == "" {
		name = r.TagName
	}
	return Release{Tag: r.TagName, Name: name, Body: r.Body, URL: r.HTMLURL, PublishedAt: at.Unix(), Prerelease: r.Prerelease}
}

func (c *Client) fetch(ctx context.Context, repo string, cached *entry, token string) (*Snapshot, error) {
	u := c.base + "/repos/" + repo + "/releases?per_page=" + strconv.Itoa(perPage)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, &Error{Kind: KindNetwork, Message: err.Error()}
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "lzc-watchtower")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if cached != nil && cached.etag != "" {
		req.Header.Set("If-None-Match", cached.etag)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, &Error{Kind: KindNetwork, Message: err.Error()}
	}
	defer resp.Body.Close()
	rate := parseRate(resp.Header, token != "")
	switch resp.StatusCode {
	case http.StatusNotModified:
		if cached == nil {
			return nil, &Error{Kind: KindServer, Message: "GitHub 返回 304 但本地没有缓存"}
		}
		return &Snapshot{Repo: repo, Releases: cached.releases, FetchedAt: time.Now().Unix(),
			NotModified: true, Rate: rate, etag: cached.etag}, nil
	case http.StatusOK:
		body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
		if err != nil {
			return nil, &Error{Kind: KindNetwork, Message: err.Error()}
		}
		var raw []ghRelease
		if err := json.Unmarshal(body, &raw); err != nil {
			return nil, &Error{Kind: KindServer, Message: "GitHub 响应无法解析: " + err.Error()}
		}
		rels := make([]Release, 0, len(raw))
		for _, r := range raw {
			if r.Draft {
				continue
			}
			rels = append(rels, r.toRelease())
		}
		return &Snapshot{Repo: repo, Releases: rels, FetchedAt: time.Now().Unix(),
			Rate: rate, etag: resp.Header.Get("ETag")}, nil
	case http.StatusNotFound:
		return nil, &Error{Kind: KindNotFound, Message: "仓库不存在或不是公开仓库"}
	case http.StatusUnauthorized:
		return nil, &Error{Kind: KindAuth, Message: "仓库不可访问：私有仓库需要 Token，或 Token 无效"}
	case http.StatusForbidden, http.StatusTooManyRequests:
		msg := strings.TrimSpace(readShort(resp.Body))
		if msg == "" {
			msg = "GitHub API 速率限制"
		}
		reset := rate.ResetAt
		if ra := resp.Header.Get("Retry-After"); ra != "" && reset == 0 {
			if secs, err := strconv.Atoi(ra); err == nil {
				reset = time.Now().Unix() + int64(secs)
			}
		}
		if reset == 0 {
			reset = time.Now().Add(time.Hour).Unix()
		}
		return nil, &Error{Kind: KindRateLimited, Message: msg, ResetAt: reset}
	default:
		return nil, &Error{Kind: KindServer, Message: fmt.Sprintf("GitHub 返回 HTTP %d", resp.StatusCode)}
	}
}

func parseRate(h http.Header, authenticated bool) Rate {
	r := Rate{Authenticated: authenticated}
	if v, err := strconv.Atoi(h.Get("X-RateLimit-Limit")); err == nil {
		r.Limit = v
	}
	if v, err := strconv.Atoi(h.Get("X-RateLimit-Remaining")); err == nil {
		r.Remaining = v
	}
	if v, err := strconv.ParseInt(h.Get("X-RateLimit-Reset"), 10, 64); err == nil && v > 0 {
		r.ResetAt = v
	}
	return r
}

func readShort(r io.Reader) string {
	b, _ := io.ReadAll(io.LimitReader(r, 512))
	return string(b)
}

// Match picks the release whose tag equals version (v-prefix ignored), else
// the newest stable release, else the newest release.
func Match(releases []Release, version string) (*Release, bool) {
	want := normalizeVersion(version)
	if want != "" {
		for i := range releases {
			if normalizeVersion(releases[i].Tag) == want {
				return &releases[i], true
			}
		}
	}
	for i := range releases {
		if !releases[i].Prerelease {
			return &releases[i], false
		}
	}
	if len(releases) > 0 {
		return &releases[0], false
	}
	return nil, false
}

func normalizeVersion(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(strings.TrimPrefix(s, "v"), "V")
	if i := strings.Index(s, "+"); i >= 0 {
		s = s[:i]
	}
	return s
}

// NotesFor assembles the API payload from the app's repo choice and GitHub.
func NotesFor(ctx context.Context, c *Client, repo, source, homepage, version string) *Notes {
	notes := &Notes{Repo: repo, Source: source, Homepage: homepage, Version: version}
	if repo == "" {
		notes.Status = StatusNoRepo
		return notes
	}
	snap, err := c.Get(ctx, repo)
	if snap != nil {
		notes.FetchedAt = snap.FetchedAt
		notes.Rate = snap.Rate
		notes.Stale = snap.Stale
		notes.Release, notes.Matched = Match(snap.Releases, version)
	}
	if err == nil {
		if notes.Release == nil {
			notes.Status = StatusNotFound
			notes.Message = "该仓库没有公开的 Release"
		} else {
			notes.Status = StatusOK
		}
		return notes
	}
	var re *Error
	if !errors.As(err, &re) {
		notes.Status = StatusError
		notes.Message = err.Error()
		return notes
	}
	switch re.Kind {
	case KindRateLimited:
		notes.Status = StatusRateLimited
		notes.ResetAt = re.ResetAt
	case KindAuth:
		notes.Status = StatusAuthFailed
	case KindNotFound:
		notes.Status = StatusNotFound
	default:
		notes.Status = StatusError
	}
	notes.Message = re.Message
	return notes
}
