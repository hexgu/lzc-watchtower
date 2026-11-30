// Package registry resolves image references and upstream tags without any
// third-party registry SDK: only the OCI distribution HTTP API is used.
package registry

import (
	"fmt"
	"strings"
)

// Ref is a normalised container image reference.
type Ref struct {
	Registry   string // e.g. docker.io, ghcr.io
	Repository string // e.g. library/nginx
	Tag        string // empty when only a digest is given
	Digest     string // sha256:... when pinned
}

// String renders the reference, preferring a tag over a digest.
func (r Ref) String() string {
	base := r.Registry + "/" + r.Repository
	switch {
	case r.Tag != "":
		return base + ":" + r.Tag
	case r.Digest != "":
		return base + "@" + r.Digest
	default:
		return base + ":latest"
	}
}

// Name is registry+repository without tag or digest.
func (r Ref) Name() string { return r.Registry + "/" + r.Repository }

// ParseRef normalises a docker-style reference following distribution rules.
func ParseRef(s string) (Ref, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return Ref{}, fmt.Errorf("empty reference")
	}
	var r Ref
	rest := s
	if i := strings.Index(rest, "@"); i >= 0 {
		r.Digest = rest[i+1:]
		rest = rest[:i]
	}
	if i := strings.LastIndex(rest, ":"); i >= 0 && !strings.Contains(rest[i+1:], "/") {
		r.Tag = rest[i+1:]
		rest = rest[:i]
	}
	parts := strings.Split(rest, "/")
	if len(parts) > 1 && isRegistryHost(parts[0]) {
		r.Registry = parts[0]
		r.Repository = strings.Join(parts[1:], "/")
	} else {
		r.Registry = "docker.io"
		r.Repository = rest
		if !strings.Contains(rest, "/") {
			r.Repository = "library/" + rest
		}
	}
	if r.Repository == "" {
		return Ref{}, fmt.Errorf("no repository in %q", s)
	}
	if r.Tag == "" && r.Digest == "" {
		r.Tag = "latest"
	}
	return r, nil
}

func isRegistryHost(s string) bool {
	return s == "localhost" || strings.ContainsAny(s, ".:") || strings.HasPrefix(s, "127.")
}

// WithRegistry returns a copy of the reference pointing at another registry
// while keeping the repository path and tag.
func (r Ref) WithRegistry(host string) Ref {
	c := r
	c.Registry = host
	return c
}

// WithTag returns a copy of the reference with a new tag.
func (r Ref) WithTag(tag string) Ref {
	c := r
	c.Tag = tag
	c.Digest = ""
	return c
}

// Mirror rewrites a reference's registry according to a mapping.
type Mirror struct {
	From    string `json:"from"`
	To      string `json:"to"`
	Enabled bool   `json:"enabled"`
}

// RegistryConfig is the mirror/credential configuration.
type RegistryConfig struct {
	Mirrors            []Mirror `json:"mirrors"`
	FallbackToUpstream bool     `json:"fallbackToUpstream"`
	// Credentials are keyed by registry host and never reused across hosts.
	Credentials map[string]Credential `json:"credentials,omitempty"`
}

// Credential is a basic-auth pair scoped to one registry host.
type Credential struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// MapRef applies mirror mapping. It returns the local ref to probe and whether
// an upstream fallback exists.
func (c RegistryConfig) MapRef(ref Ref) (local Ref, upstream Ref, mapped bool) {
	for _, m := range c.Mirrors {
		if m.Enabled && m.From == ref.Registry && m.To != "" {
			return ref.WithRegistry(m.To), ref, true
		}
	}
	return ref, ref, false
}
