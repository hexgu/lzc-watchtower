package lpk

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"strings"
	"testing"
)

func tarFixture(files map[string]string) []byte {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	// Deterministic order.
	order := []string{"package.yml", "lzc-manifest.yml", "content/index.html"}
	for _, name := range order {
		body, ok := files[name]
		if !ok {
			continue
		}
		_ = tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg})
		tw.Write([]byte(body))
	}
	tw.Close()
	return buf.Bytes()
}

func zipFixture(files map[string]string) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, name := range []string{"package.yml", "lzc-manifest.yml", "content/index.html"} {
		body, ok := files[name]
		if !ok {
			continue
		}
		w, _ := zw.Create(name)
		w.Write([]byte(body))
	}
	zw.Close()
	return buf.Bytes()
}

const demoPackage = "package: cloud.lazycat.app.demo\nversion: \"1.2.3\"\nname: Demo\n"
const demoManifest = `application:
  subdomain: demo
  image: ghcr.io/foo/app:1.0.0
services:
  web:
    image: docker.io/library/nginx:1.25   # keep this comment
`

func TestRepackTarV2(t *testing.T) {
	data := tarFixture(map[string]string{
		"package.yml":        demoPackage,
		"lzc-manifest.yml":   demoManifest,
		"content/index.html": "<h1>hi</h1>",
	})
	p, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if p.Format != FormatTarV2 {
		t.Fatalf("format = %s", p.Format)
	}
	if id, _ := p.PkgID(); id != "cloud.lazycat.app.demo" {
		t.Fatalf("pkgid = %q", id)
	}
	imgs, err := p.Images()
	if err != nil {
		t.Fatal(err)
	}
	if len(imgs) != 2 {
		t.Fatalf("want 2 images, got %d: %#v", len(imgs), imgs)
	}
	updates := []ImageUpdate{
		{Path: "lzc-manifest.yml", Service: "app", Location: LocApplication, NewRef: "ghcr.nju.edu.cn/foo/app:1.1.0"},
		{Path: "lzc-manifest.yml", Service: "web", Location: LocManifest, NewRef: "docker.1ms.run/library/nginx:1.26"},
	}
	res, err := p.Repack(updates, "1.2.4")
	if err != nil {
		t.Fatal(err)
	}
	out, err := Parse(res.Data)
	if err != nil {
		t.Fatal(err)
	}
	ver, _ := out.Version()
	if ver != "1.2.4" {
		t.Fatalf("version = %q", ver)
	}
	body, _ := out.File("lzc-manifest.yml")
	s := string(body)
	if !strings.Contains(s, "ghcr.nju.edu.cn/foo/app:1.1.0") {
		t.Fatalf("application image not rewritten:\n%s", s)
	}
	if !strings.Contains(s, "docker.1ms.run/library/nginx:1.26") {
		t.Fatalf("service image not rewritten:\n%s", s)
	}
	if !strings.Contains(s, "# keep this comment") {
		t.Fatalf("comment lost:\n%s", s)
	}
	if len(res.SHA256) != 64 {
		t.Fatalf("bad sha %q", res.SHA256)
	}
}

func TestRepackZipV2(t *testing.T) {
	data := zipFixture(map[string]string{
		"package.yml":        demoPackage,
		"lzc-manifest.yml":   demoManifest,
		"content/index.html": "<h1>hi</h1>",
	})
	p, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if p.Format != FormatZipV2 {
		t.Fatalf("format = %s", p.Format)
	}
	res, err := p.Repack([]ImageUpdate{
		{Path: "lzc-manifest.yml", Service: "app", Location: LocApplication, NewRef: "ghcr.io/foo/app:2.0.0"},
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	out, _ := Parse(res.Data)
	body, _ := out.File("lzc-manifest.yml")
	if !strings.Contains(string(body), "ghcr.io/foo/app:2.0.0") {
		t.Fatalf("not rewritten:\n%s", body)
	}
}

func TestTemplatedImageNotEditable(t *testing.T) {
	manifest := "application:\n  image: ghcr.io/foo/app:{{ .VER }}\n"
	p, err := Parse(tarFixture(map[string]string{"package.yml": demoPackage, "lzc-manifest.yml": manifest}))
	if err != nil {
		t.Fatal(err)
	}
	imgs, _ := p.Images()
	if len(imgs) != 1 {
		t.Fatalf("want 1 image")
	}
	if ok, reason := imgs[0].Editable(); ok || reason != "templated" {
		t.Fatalf("expected templated, got ok=%v reason=%q", ok, reason)
	}
	if _, err := p.Repack([]ImageUpdate{{Path: "lzc-manifest.yml", Service: "app", Location: LocApplication, NewRef: "x:1"}}, ""); err == nil {
		t.Fatalf("expected rewrite to refuse templated image")
	}
}

func TestRejectUnsafeEntry(t *testing.T) {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	tw.WriteHeader(&tar.Header{Name: "../evil", Mode: 0o644, Size: 1, Typeflag: tar.TypeReg})
	tw.Write([]byte("x"))
	tw.Close()
	if _, err := Parse(buf.Bytes()); err == nil {
		t.Fatal("expected unsafe entry rejection")
	}
}

func TestTemplateDirectivesAreMasked(t *testing.T) {
	manifest := `services:
  web:
    image: registry.lazycat.cloud/demo/web:1.0.0
{{if .U.enable_auth}}
    environment:
      - USER={{ .U.admin_username }}
{{end}}
    command: serve
`
	raw := tarFixture(map[string]string{
		"package.yml":        demoPackage,
		"lzc-manifest.yml":   manifest,
		"content/index.html": "<h1>hi</h1>",
	})
	p, err := Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	imgs, err := p.Images()
	if err != nil {
		t.Fatalf("template manifest should parse: %v", err)
	}
	if len(imgs) != 1 || imgs[0].Value != "registry.lazycat.cloud/demo/web:1.0.0" {
		t.Fatalf("images = %#v", imgs)
	}
	if ok, reason := imgs[0].Editable(); !ok {
		t.Fatalf("plain image marked uneditable: %s", reason)
	}
	res, err := p.Repack([]ImageUpdate{{Path: "lzc-manifest.yml", Service: "web", Location: LocManifest, NewRef: "mirror.example/demo/web:1.1.0"}}, "")
	if err != nil {
		t.Fatal(err)
	}
	out, _ := Parse(res.Data)
	body, _ := out.File("lzc-manifest.yml")
	s := string(body)
	if !strings.Contains(s, "registry.lazycat.cloud/demo/web:1.1.0") && !strings.Contains(s, "mirror.example/demo/web:1.1.0") {
		t.Fatalf("image not rewritten:\n%s", s)
	}
	if !strings.Contains(s, "{{if .U.enable_auth}}") || !strings.Contains(s, "{{end}}") {
		t.Fatalf("template directives lost:\n%s", s)
	}
}

func TestMaskTemplatesPreservesShape(t *testing.T) {
	in := []byte("a:\n{{if .X}}\n  b: {{ .Y }}\n{{end}}\n")
	out := maskTemplates(in)
	if bytes.Count(out, []byte("\n")) != bytes.Count(in, []byte("\n")) {
		t.Fatal("line count changed")
	}
	if len(out) != len(in) {
		t.Fatal("byte length changed")
	}
	if !bytes.Contains(out, []byte("#")) {
		t.Fatal("standalone action should become a comment")
	}
}

func TestHomepage(t *testing.T) {
	data := tarFixture(map[string]string{
		"package.yml":      "package: cloud.lazycat.app.demo\nversion: \"1.0.0\"\nname: Demo\nhomepage: https://github.com/owner/repo\n",
		"lzc-manifest.yml": demoManifest,
	})
	p, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if got := p.Homepage(); got != "https://github.com/owner/repo" {
		t.Fatalf("homepage = %q", got)
	}

	noHome := tarFixture(map[string]string{
		"package.yml":      demoPackage,
		"lzc-manifest.yml": demoManifest,
	})
	p2, _ := Parse(noHome)
	if got := p2.Homepage(); got != "" {
		t.Fatalf("homepage = %q, want empty", got)
	}

	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	body := []byte(demoManifest)
	_ = tw.WriteHeader(&tar.Header{Name: "manifest.yml", Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg})
	tw.Write(body)
	tw.Close()
	p3, err := Parse(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if got := p3.Homepage(); got != "" {
		t.Fatalf("v1 homepage = %q, want empty", got)
	}
}
