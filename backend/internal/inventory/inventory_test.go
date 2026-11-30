package inventory

import (
	"archive/tar"
	"bytes"
	"testing"

	"github.com/hexgu/lzc-watchtower/internal/lpk"
	"github.com/hexgu/lzc-watchtower/internal/registry"
)

func tarLPK(files map[string]string) []byte {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for name, body := range files {
		tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg})
		tw.Write([]byte(body))
	}
	tw.Close()
	return buf.Bytes()
}

func TestRegistryLazycatWithoutUpstreamIsUnsupported(t *testing.T) {
	raw := tarLPK(map[string]string{
		"package.yml":      "package: cloud.lazycat.app.demo\nversion: \"1.0.0\"\n",
		"lzc-manifest.yml": "services:\n  web:\n    image: registry.lazycat.cloud/demo/web:1.0.0\n",
	})
	p, err := lpk.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if _, reason := buildImages("cloud.lazycat.app.demo", p, registry.RegistryConfig{}); reason != "no_upstream" {
		t.Fatalf("reason = %q, want no_upstream", reason)
	}
	cfg := registry.RegistryConfig{Mirrors: []registry.Mirror{{From: "registry.lazycat.cloud", To: "mirror.example", Enabled: true}}}
	imgs, reason := buildImages("cloud.lazycat.app.demo", p, cfg)
	if reason != "" {
		t.Fatalf("mapped registry should be supported, got %q", reason)
	}
	if len(imgs) != 1 || imgs[0].CheckRepo != "mirror.example/demo/web" {
		t.Fatalf("images = %#v", imgs)
	}
}

func TestVersionSourcePrefersAppImage(t *testing.T) {
	raw := tarLPK(map[string]string{
		"package.yml": "package: cloud.lazycat.app.beszel\nversion: \"0.21.2\"\n",
		"lzc-manifest.yml": `services:
  agent-init:
    image: docker.1ms.run/curlimages/curl:8.10.1
  beszel:
    image: docker.1ms.run/henrygd/beszel:0.21.2
`,
	})
	p, err := lpk.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	imgs, reason := buildImages("cloud.lazycat.app.beszel", p, registry.RegistryConfig{})
	if reason != "" {
		t.Fatal(reason)
	}
	var src string
	for _, im := range imgs {
		if im.VersionSource {
			src = im.Service
		}
	}
	if src != "beszel" {
		t.Fatalf("version source = %q, want beszel", src)
	}
}

func TestVersionSourceSkipsFloatingTags(t *testing.T) {
	raw := tarLPK(map[string]string{
		"package.yml": "package: cloud.lazycat.app.demo\nversion: \"1.0.0\"\n",
		"lzc-manifest.yml": `services:
  app:
    image: docker.1ms.run/example/demo:latest
  db:
    image: docker.1ms.run/library/postgres:16-alpine
`,
	})
	p, err := lpk.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	imgs, reason := buildImages("cloud.lazycat.app.demo", p, registry.RegistryConfig{})
	if reason != "" {
		t.Fatal(reason)
	}
	for _, im := range imgs {
		if im.VersionSource {
			t.Fatalf("floating tag %q must not be the version source", im.CurrentTag)
		}
		if im.Service == "db" && im.Policy != registry.PolicyChannel {
			t.Fatalf("16-alpine policy = %q, want channel", im.Policy)
		}
	}
}
