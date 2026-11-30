package registry

import (
	"context"
	"os"
	"strings"
	"testing"
)

// TestLivePostgres16Alpine resolves a floating database tag against the real
// mirror. Set WATCHTOWER_LIVE_REGISTRY=1 to run it.
func TestLivePostgres16Alpine(t *testing.T) {
	if os.Getenv("WATCHTOWER_LIVE_REGISTRY") == "" {
		t.Skip("set WATCHTOWER_LIVE_REGISTRY=1 to probe the mirror")
	}
	cfg := RegistryConfig{Mirrors: []Mirror{{From: "docker.io", To: "docker.1ms.run", Enabled: true}}}
	ref, err := ParseRef("docker.io/library/postgres:16-alpine")
	if err != nil {
		t.Fatal(err)
	}
	if p := DefaultPolicy(ref.Tag); p.Kind != PolicyDigest {
		t.Fatalf("policy = %q, want digest", p.Kind)
	}
	local, _, _ := cfg.MapRef(ref)
	res, err := NewClient(cfg).Resolve(context.Background(), local, DefaultPolicy(ref.Tag))
	if err != nil {
		t.Fatal(err)
	}
	if res.Tag != "16-alpine" || !strings.HasPrefix(res.Digest, "sha256:") {
		t.Fatalf("resolution = %+v", res)
	}
	t.Logf("postgres:16-alpine -> %s", res.Digest)
}
