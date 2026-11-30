// Package pkgserve hands a built LPK to the platform through a one-time token.
package pkgserve

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"strings"
	"sync"
	"time"
)

type entry struct {
	data    []byte
	name    string
	sha     string
	expires time.Time
	uses    int
}

// Registry keeps short-lived download tokens in memory.
type Registry struct {
	mu     sync.Mutex
	tokens map[string]*entry
	ttl    time.Duration
	maxGet int
}

// New returns a registry with a 15 minute TTL and five downloads per token.
func New() *Registry {
	return &Registry{tokens: map[string]*entry{}, ttl: 15 * time.Minute, maxGet: 5}
}

// Register stores a package and returns its token and the stored sha256.
func (r *Registry) Register(name string, data []byte) (token, sha string) {
	buf := make([]byte, 32)
	rand.Read(buf)
	token = base64.RawURLEncoding.EncodeToString(buf)
	sum := sha256.Sum256(data)
	sha = hex.EncodeToString(sum[:])
	r.mu.Lock()
	r.tokens[token] = &entry{data: data, name: name, sha: sha, expires: time.Now().Add(r.ttl)}
	r.mu.Unlock()
	return token, sha
}

// Handle serves GET /pkg/{token}/{name}; auth is the token itself.
func (r *Registry) Handle(w http.ResponseWriter, req *http.Request) {
	parts := strings.Split(strings.TrimPrefix(req.URL.Path, "/pkg/"), "/")
	if len(parts) != 2 {
		http.NotFound(w, req)
		return
	}
	token, name := parts[0], parts[1]
	r.mu.Lock()
	e, ok := r.tokens[token]
	if !ok || time.Now().After(e.expires) || e.uses >= r.maxGet || e.name != name {
		r.mu.Unlock()
		http.NotFound(w, req)
		return
	}
	e.uses++
	data := e.data
	r.mu.Unlock()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	http.ServeContent(w, req, name, time.Now(), bytes.NewReader(data))
}

// GC drops expired tokens.
func (r *Registry) GC() {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now()
	for k, e := range r.tokens {
		if now.After(e.expires) || e.uses >= r.maxGet {
			delete(r.tokens, k)
		}
	}
}
