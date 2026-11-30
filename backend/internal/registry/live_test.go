package registry

import (
	"context"
	"os"
	"strings"
	"testing"
)

// TestLiveChannelAliases resolves floating database aliases against the real
// mirror. Set WATCHTOWER_LIVE_REGISTRY=1 to run it.
func TestLiveChannelAliases(t *testing.T) {
	if os.Getenv("WATCHTOWER_LIVE_REGISTRY") == "" {
		t.Skip("set WATCHTOWER_LIVE_REGISTRY=1 to probe the mirror")
	}
	cfg := RegistryConfig{Mirrors: []Mirror{{From: "docker.io", To: "docker.1ms.run", Enabled: true}}}
	client := NewClient(cfg)
	for _, want := range []struct{ ref, suffix string }{
		{"docker.io/library/postgres:16-alpine", "-alpine"},
		{"docker.io/paradedb/paradedb:latest-pg17", "-pg17"},
	} {
		ref, err := ParseRef(want.ref)
		if err != nil {
			t.Fatal(err)
		}
		if p := DefaultPolicy(ref.Tag); p.Kind != PolicyChannel {
			t.Fatalf("%s policy = %q, want channel", want.ref, p.Kind)
		}
		local, _, _ := cfg.MapRef(ref)
		res, err := client.Resolve(context.Background(), local, DefaultPolicy(ref.Tag))
		if err != nil {
			t.Fatal(err)
		}
		if res.Tag == ref.Tag || !strings.HasSuffix(res.Tag, want.suffix) || !strings.HasPrefix(res.Digest, "sha256:") {
			t.Fatalf("%s resolution = %+v", want.ref, res)
		}
		t.Logf("%s -> %s (%s)", want.ref, res.Tag, res.Digest)
	}
}
