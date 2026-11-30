// Package web embeds the built SolidJS single-page application.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var embedded embed.FS

// Dist returns the built client assets rooted at dist/.
func Dist() fs.FS {
	sub, err := fs.Sub(embedded, "dist")
	if err != nil {
		panic(err)
	}
	return sub
}

// HasIndex reports whether a real index.html was embedded (not the placeholder).
func HasIndex() bool {
	b, err := fs.ReadFile(embedded, "dist/index.html")
	if err != nil {
		return false
	}
	return len(b) > 0 && !containsPlaceholder(b)
}

func containsPlaceholder(b []byte) bool {
	return len(b) > 0 && string(b) == placeholder
}

const placeholder = `<!doctype html><html><head><meta charset="utf-8"><title>Watchtower</title></head><body><p>Frontend not built. Run ./build.sh</p></body></html>`
