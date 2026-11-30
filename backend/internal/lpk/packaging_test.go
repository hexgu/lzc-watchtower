package lpk

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"gopkg.in/yaml.v3"
)

func readRootFile(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "..", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func decodeYAML(t *testing.T, name string) map[string]any {
	t.Helper()
	var out map[string]any
	if err := yaml.Unmarshal(readRootFile(t, name), &out); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return out
}

func TestPackageYAML(t *testing.T) {
	m := decodeYAML(t, "package.yml")
	if m["package"] != "cloud.lazycat.app.watchtower" {
		t.Fatalf("package = %v", m["package"])
	}
	if m["admin_only"] != true {
		t.Fatalf("admin_only = %v", m["admin_only"])
	}
	if m["min_os_version"] != "1.5.0" {
		t.Fatalf("min_os_version = %v", m["min_os_version"])
	}
	perms, _ := m["permissions"].(map[string]any)
	required, _ := perms["required"].([]any)
	want := map[string]bool{"net.internet": false, "net.lan": false, "compose.override": false}
	for _, p := range required {
		if _, ok := want[p.(string)]; ok {
			want[p.(string)] = true
		}
	}
	for k, v := range want {
		if !v {
			t.Errorf("missing required permission %s", k)
		}
	}
	if _, ok := m["locales"].(map[string]any)["zh-CN"]; !ok {
		t.Error("missing zh-CN locale")
	}
}

func TestManifestYAML(t *testing.T) {
	m := decodeYAML(t, "lzc-manifest.yml")
	app, _ := m["application"].(map[string]any)
	if app["subdomain"] != "watchtower" {
		t.Fatalf("subdomain = %v", app["subdomain"])
	}
	ups, _ := app["upstreams"].([]any)
	if len(ups) != 1 {
		t.Fatalf("upstreams = %d", len(ups))
	}
	up, _ := ups[0].(map[string]any)
	if up["backend_launch_command"] != "/lzcapp/pkg/content/run.sh" {
		t.Fatalf("launch command = %v", up["backend_launch_command"])
	}
	if up["location"] != "/" || up["backend"] != "http://127.0.0.1:8080" {
		t.Fatalf("upstream = %v", up)
	}
}

func TestBuildYAML(t *testing.T) {
	m := decodeYAML(t, "lzc-build.yml")
	if m["buildscript"] != "sh build.sh" || m["manifest"] != "./lzc-manifest.yml" {
		t.Fatalf("build config = %v", m)
	}
	if m["contentdir"] != "./content" || m["icon"] != "./icon.png" {
		t.Fatalf("build config = %v", m)
	}
	co, _ := m["compose_override"].(map[string]any)
	svcs, _ := co["services"].(map[string]any)
	app, _ := svcs["app"].(map[string]any)
	vols, _ := app["volumes"].([]any)
	want := map[string]bool{"/lzcsys/data/system/pkgm/lpks:/lpks:ro": false, "/lzcsys/data/system/pkgm/run:/pkgm-run:ro": false}
	for _, v := range vols {
		if _, ok := want[v.(string)]; ok {
			want[v.(string)] = true
		}
	}
	for k, v := range want {
		if !v {
			t.Errorf("missing volume %s", k)
		}
	}
	// The packaging files must be valid JSON-compatible YAML too.
	if _, err := json.Marshal(m); err != nil {
		t.Fatal(err)
	}
}

func TestIconIsPNG(t *testing.T) {
	img, err := png.Decode(bytes.NewReader(readRootFile(t, "icon.png")))
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 512 || b.Dy() != 512 {
		t.Fatalf("icon size = %dx%d, want 512x512", b.Dx(), b.Dy())
	}
}
