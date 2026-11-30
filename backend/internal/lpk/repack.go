package lpk

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

// BuildResult is the outcome of rewriting and serialising a package.
type BuildResult struct {
	Data       []byte
	SHA256     string
	EntryCount int
	Format     Format
	PkgID      string
	Version    string
}

// Repack rewrites an already-parsed package and serialises it back to its
// container format, then verifies the result.
func (p *Package) Repack(updates []ImageUpdate, newVersion string) (*BuildResult, error) {
	before := len(p.Entries)
	pkgID, _ := p.PkgID()
	if err := p.Rewrite(updates, newVersion); err != nil {
		return nil, err
	}
	data, err := p.Bytes()
	if err != nil {
		return nil, err
	}
	out, err := Parse(data)
	if err != nil {
		return nil, fmt.Errorf("repacked archive unreadable: %w", err)
	}
	if len(out.Entries) != before {
		return nil, fmt.Errorf("entry count changed %d→%d", before, len(out.Entries))
	}
	if err := out.verify(updates, pkgID, newVersion); err != nil {
		return nil, err
	}
	sum := sha256.Sum256(data)
	ver, _ := out.Version()
	return &BuildResult{Data: data, SHA256: hex.EncodeToString(sum[:]), EntryCount: len(out.Entries), Format: out.Format, PkgID: pkgID, Version: ver}, nil
}

func (p *Package) verify(updates []ImageUpdate, pkgID, version string) error {
	got, err := p.PkgID()
	if err != nil {
		return err
	}
	if pkgID != "" && got != pkgID {
		return fmt.Errorf("package id changed %q→%q", pkgID, got)
	}
	if version != "" {
		gotVer, _ := p.Version()
		if gotVer != version {
			return fmt.Errorf("version not applied (want %q, got %q)", version, gotVer)
		}
	}
	fields, err := p.Images()
	if err != nil {
		return err
	}
	present := map[string]bool{}
	for _, f := range fields {
		present[f.Service+"\x00"+f.Location] = true
	}
	for _, u := range updates {
		if !present[u.Service+"\x00"+u.Location] {
			return fmt.Errorf("image %s/%s missing after repack", u.Service, u.Location)
		}
	}
	return nil
}
