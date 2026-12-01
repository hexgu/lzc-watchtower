package registry

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ErrorKind classifies a registry failure.
type ErrorKind string

const (
	ErrInvalidRef   ErrorKind = "invalid_ref"
	ErrAuthRequired ErrorKind = "auth_required"
	ErrNotFound     ErrorKind = "not_found"
	ErrRateLimited  ErrorKind = "rate_limited"
	ErrNetwork      ErrorKind = "network"
	ErrServer       ErrorKind = "server_error"
	ErrDigest       ErrorKind = "digest_mismatch"
)

// Error is a classified registry failure.
type Error struct {
	Kind    ErrorKind
	Message string
}

func (e *Error) Error() string { return string(e.Kind) + ": " + e.Message }

func regErr(kind ErrorKind, format string, args ...any) *Error {
	return &Error{Kind: kind, Message: fmt.Sprintf(format, args...)}
}

// Client speaks the OCI distribution API with per-host token auth and caching.
type Client struct {
	hc    *http.Client
	cfg   RegistryConfig
	mu    sync.Mutex
	cache map[string]cacheEntry
	hostQ map[string]time.Time
}

type cacheEntry struct {
	value   any
	expires time.Time
}

// NewClient builds a registry client.
func NewClient(cfg RegistryConfig) *Client {
	return &Client{
		hc:    &http.Client{Timeout: 20 * time.Second},
		cfg:   cfg,
		cache: map[string]cacheEntry{},
		hostQ: map[string]time.Time{},
	}
}

// Resolution is the result of resolving the newest reference for a policy.
type Resolution struct {
	Ref    Ref
	Tag    string
	Digest string
}

const manifestAccept = "application/vnd.oci.image.index.v1+json, application/vnd.docker.distribution.manifest.list.v2+json, application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.v2+json"

// Resolve finds the newest tag (per policy) and its digest for checkRef.
func (c *Client) Resolve(ctx context.Context, checkRef Ref, policy Policy) (*Resolution, error) {
	switch policy.Kind {
	case PolicyPinned:
		return nil, nil
	case PolicySemver, PolicyRegex, PolicyDated:
		tags, truncated, err := c.Tags(ctx, checkRef)
		if err != nil {
			return nil, err
		}
		_ = truncated
		tag, err := policy.Select(checkRef.Tag, tags)
		if err != nil {
			return nil, regErr(ErrInvalidRef, "%v", err)
		}
		if tag == "" {
			return nil, nil
		}
		ref := checkRef.WithTag(tag)
		dg, err := c.Digest(ctx, ref)
		if err != nil {
			return nil, err
		}
		return &Resolution{Ref: ref, Tag: tag, Digest: dg}, nil
	case PolicyChannel:
		dg, err := c.Digest(ctx, checkRef)
		if err != nil {
			return nil, err
		}
		tag, err := c.concreteChannelTag(ctx, checkRef, dg)
		if err != nil {
			return nil, err
		}
		if tag == "" {
			// No concrete tag shares this digest; the alias is the only name.
			return &Resolution{Ref: checkRef, Tag: checkRef.Tag, Digest: dg}, nil
		}
		return &Resolution{Ref: checkRef.WithTag(tag), Tag: tag, Digest: dg}, nil
	case PolicyDigest:
		dg, err := c.Digest(ctx, checkRef)
		if err != nil {
			return nil, err
		}
		return &Resolution{Ref: checkRef, Tag: checkRef.Tag, Digest: dg}, nil
	}
	return nil, regErr(ErrInvalidRef, "unknown policy %q", policy.Kind)
}

// Tags lists repository tags with pagination and a hard cap.
func (c *Client) Tags(ctx context.Context, ref Ref) ([]string, bool, error) {
	key := ref.Registry + "/" + ref.Repository + ":tags"
	if v, ok := c.getCache(key); ok {
		t := v.(tagList)
		return t.tags, t.truncated, nil
	}
	var out []string
	pageURL := c.url(ref.Registry, "/v2/"+ref.Repository+"/tags/list?n=1000")
	truncated := false
	for page := 0; page < 5; page++ {
		body, header, err := c.do(ctx, ref.Registry, http.MethodGet, pageURL, "")
		if err != nil {
			return nil, false, err
		}
		var resp struct {
			Tags []string `json:"tags"`
		}
		if err := json.Unmarshal(body, &resp); err != nil {
			return nil, false, regErr(ErrServer, "bad tag list json: %v", err)
		}
		out = append(out, resp.Tags...)
		if len(out) >= 5000 {
			truncated = true
			out = out[:5000]
			break
		}
		next := parseNextLink(header.Get("Link"))
		if next == "" {
			break
		}
		if strings.HasPrefix(next, "/") {
			next = c.url(ref.Registry, next)
		} else if !strings.HasPrefix(next, "http://") && !strings.HasPrefix(next, "https://") {
			if base, err := url.Parse(pageURL); err == nil {
				if rel, err := url.Parse(next); err == nil {
					next = base.ResolveReference(rel).String()
				}
			}
		}
		pageURL = next
		if page == 4 {
			truncated = true
		}
	}
	c.setCache(key, tagList{tags: out, truncated: truncated}, 15*time.Minute)
	return out, truncated, nil
}

type tagList struct {
	tags      []string
	truncated bool
}

// Digest resolves the manifest digest for a tag or digest reference.
func (c *Client) Digest(ctx context.Context, ref Ref) (string, error) {
	refTag := ref.Tag
	if refTag == "" {
		refTag = "latest"
	}
	key := ref.Registry + "/" + ref.Repository + "@" + refTag
	if v, ok := c.getCache(key); ok {
		return v.(string), nil
	}
	u := c.url(ref.Registry, "/v2/"+ref.Repository+"/manifests/"+refTag)
	body, header, err := c.do(ctx, ref.Registry, http.MethodGet, u, manifestAccept)
	if err != nil {
		return "", err
	}
	dg := header.Get("Docker-Content-Digest")
	if dg == "" {
		sum := sha256.Sum256(body)
		dg = "sha256:" + hex.EncodeToString(sum[:])
	}
	c.setCache(key, dg, 5*time.Minute)
	return dg, nil
}

func (c *Client) do(ctx context.Context, host, method, u, accept string) ([]byte, http.Header, error) {
	c.wait(ctx, host)
	req, err := http.NewRequestWithContext(ctx, method, u, nil)
	if err != nil {
		return nil, nil, regErr(ErrNetwork, "%v", err)
	}
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, nil, regErr(ErrNetwork, "%v", err)
	}
	if resp.StatusCode == http.StatusUnauthorized {
		resp.Body.Close()
		token, terr := c.getToken(ctx, host, resp.Header.Get("WWW-Authenticate"))
		if terr != nil {
			return nil, nil, terr
		}
		req2, _ := http.NewRequestWithContext(ctx, method, u, nil)
		if accept != "" {
			req2.Header.Set("Accept", accept)
		}
		req2.Header.Set("Authorization", "Bearer "+token)
		resp, err = c.hc.Do(req2)
		if err != nil {
			return nil, nil, regErr(ErrNetwork, "%v", err)
		}
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, nil, regErr(ErrNotFound, "%s", u)
	case resp.StatusCode == http.StatusTooManyRequests:
		return nil, nil, regErr(ErrRateLimited, "%s", u)
	case resp.StatusCode >= 500:
		return nil, nil, regErr(ErrServer, "%s: %d", u, resp.StatusCode)
	case resp.StatusCode >= 400:
		return nil, nil, regErr(ErrAuthRequired, "%s: %d", u, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return nil, nil, regErr(ErrNetwork, "%v", err)
	}
	return body, resp.Header, nil
}

func (c *Client) getToken(ctx context.Context, host, challenge string) (string, error) {
	realm, service, scope := parseChallenge(challenge)
	if realm == "" {
		return "", regErr(ErrAuthRequired, "no bearer realm for %s", host)
	}
	u, err := url.Parse(realm)
	if err != nil {
		return "", regErr(ErrAuthRequired, "bad realm: %v", err)
	}
	q := u.Query()
	if service != "" {
		q.Set("service", service)
	}
	if scope != "" {
		q.Set("scope", scope)
	}
	u.RawQuery = q.Encode()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if cred, ok := c.cfg.Credentials[host]; ok {
		req.SetBasicAuth(cred.Username, cred.Password)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return "", regErr(ErrNetwork, "%v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", regErr(ErrAuthRequired, "token endpoint %d", resp.StatusCode)
	}
	var tok struct {
		Token       string `json:"token"`
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&tok); err != nil {
		return "", regErr(ErrAuthRequired, "bad token json: %v", err)
	}
	if tok.Token != "" {
		return tok.Token, nil
	}
	return tok.AccessToken, nil
}

func parseChallenge(h string) (realm, service, scope string) {
	if !strings.HasPrefix(strings.ToLower(h), "bearer ") {
		return
	}
	for _, part := range strings.Split(h[7:], ",") {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) != 2 {
			continue
		}
		val := strings.Trim(kv[1], `"`)
		switch kv[0] {
		case "realm":
			realm = val
		case "service":
			service = val
		case "scope":
			scope = val
		}
	}
	return
}

func parseNextLink(h string) string {
	for _, part := range strings.Split(h, ",") {
		if !strings.Contains(part, `rel="next"`) {
			continue
		}
		start := strings.Index(part, "<")
		end := strings.Index(part, ">")
		if start >= 0 && end > start {
			return part[start+1 : end]
		}
	}
	return ""
}

func (c *Client) url(host, path string) string {
	scheme := "https"
	if strings.HasPrefix(host, "127.") || strings.HasPrefix(host, "localhost") {
		scheme = "http"
	}
	return scheme + "://" + host + path
}

// wait enforces a coarse two-requests-per-second limit per host.
func (c *Client) wait(ctx context.Context, host string) {
	c.mu.Lock()
	last := c.hostQ[host]
	now := time.Now()
	var sleep time.Duration
	if !last.IsZero() && now.Sub(last) < 500*time.Millisecond {
		sleep = 500*time.Millisecond - now.Sub(last)
	}
	c.hostQ[host] = now.Add(sleep)
	c.mu.Unlock()
	if sleep > 0 {
		select {
		case <-time.After(sleep):
		case <-ctx.Done():
		}
	}
}

func (c *Client) getCache(key string) (any, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.cache[key]
	if !ok || time.Now().After(e.expires) {
		return nil, false
	}
	return e.value, true
}

func (c *Client) setCache(key string, v any, ttl time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cache[key] = cacheEntry{value: v, expires: time.Now().Add(ttl)}
}

// Classify maps any error to a stable kind string for the UI.
func Classify(err error) string {
	var re *Error
	if errors.As(err, &re) {
		return string(re.Kind)
	}
	return string(ErrNetwork)
}

// parseRetryAfter is used by callers that want to honour 429 responses.
func parseRetryAfter(h string) time.Duration {
	if h == "" {
		return 0
	}
	if secs, err := strconv.Atoi(h); err == nil {
		return time.Duration(secs) * time.Second
	}
	return 0
}
