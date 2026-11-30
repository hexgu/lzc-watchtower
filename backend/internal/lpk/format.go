// Package lpk reads, rewrites and repacks LazyCat LPK archives.
//
// The package never turns a legacy V1 archive into V2: it keeps the input
// container format and only rewrites image references and the package version.
package lpk

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strings"
	"time"
)

// Format identifies the container and metadata generation of an LPK.
type Format string

const (
	FormatZipV1 Format = "zip-v1"
	FormatTarV1 Format = "tar-v1"
	FormatZipV2 Format = "zip-v2"
	FormatTarV2 Format = "tar-v2"
)

const (
	maxPackageBytes  = 2 << 30 // 2 GiB
	maxManifestBytes = 4 << 20 // 4 MiB
	maxEntries       = 10000
)

// Entry is one file inside an LPK archive.
type Entry struct {
	Name       string
	Mode       os.FileMode
	IsDir      bool
	LinkTarget string // symbolic link target, empty otherwise
	ModTime    time.Time
	Data       []byte
	Method     uint16 // zip compression method
}

// Package is a fully-read LPK archive.
type Package struct {
	Format  Format
	Entries []Entry
	byName  map[string]int
}

// Open reads an LPK from disk.
func Open(p string) (*Package, error) {
	data, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	return Parse(data)
}

// Parse detects the container format and reads all entries into memory.
func Parse(data []byte) (*Package, error) {
	if len(data) > maxPackageBytes {
		return nil, fmt.Errorf("lpk larger than %d bytes", maxPackageBytes)
	}
	var p *Package
	var err error
	switch {
	case isZip(data):
		p, err = readZip(data)
	case isTar(data):
		p, err = readTar(data)
	default:
		return nil, errors.New("unrecognised lpk container (not zip or tar)")
	}
	if err != nil {
		return nil, err
	}
	if len(p.Entries) > maxEntries {
		return nil, fmt.Errorf("lpk has %d entries, over the %d limit", len(p.Entries), maxEntries)
	}
	if err := p.classify(); err != nil {
		return nil, err
	}
	return p, nil
}

func (p *Package) classify() error {
	p.byName = make(map[string]int, len(p.Entries))
	for i, e := range p.Entries {
		name := normalize(e.Name)
		if name == "" {
			continue
		}
		if _, dup := p.byName[name]; dup {
			return fmt.Errorf("duplicate archive entry %q", name)
		}
		p.byName[name] = i
	}
	_, hasPkg := p.byName["package.yml"]
	_, hasManifest := p.byName["lzc-manifest.yml"]
	if !hasManifest {
		_, hasManifest = p.byName["manifest.yml"]
	}
	zipContainer := strings.HasPrefix(string(p.Format), "zip")
	switch {
	case hasPkg && zipContainer:
		p.Format = FormatZipV2
	case hasPkg:
		p.Format = FormatTarV2
	case zipContainer:
		p.Format = FormatZipV1
	default:
		p.Format = FormatTarV1
	}
	if !hasPkg && !hasManifest {
		return errors.New("lpk has neither package.yml nor manifest.yml")
	}
	return nil
}

// IsV2 reports whether the package uses V2 metadata (package.yml).
func (p *Package) IsV2() bool { return p.Format == FormatZipV2 || p.Format == FormatTarV2 }

// MetaName is the metadata file that carries the package version.
func (p *Package) MetaName() string {
	if p.IsV2() {
		return "package.yml"
	}
	if _, ok := p.byName["manifest.yml"]; ok {
		return "manifest.yml"
	}
	return "lzc-manifest.yml"
}

// ManifestNames returns the runtime manifests present in the archive.
func (p *Package) ManifestNames() []string {
	var out []string
	for _, n := range []string{"lzc-manifest.yml", "manifest.yml", "compose.override.yml", "package.yml"} {
		if _, ok := p.byName[n]; ok {
			out = append(out, n)
		}
	}
	return out
}

// File returns the bytes of an entry.
func (p *Package) File(name string) ([]byte, bool) {
	if p.byName == nil {
		return nil, false
	}
	i, ok := p.byName[normalize(name)]
	if !ok {
		return nil, false
	}
	return p.Entries[i].Data, true
}

func normalize(name string) string {
	name = strings.TrimPrefix(name, "./")
	name = path.Clean(name)
	if name == "." || name == "/" {
		return ""
	}
	if strings.HasPrefix(name, "../") || strings.Contains(name, "/../") || path.IsAbs(name) {
		return ""
	}
	return name
}

func isZip(data []byte) bool {
	return len(data) >= 4 && data[0] == 'P' && data[1] == 'K' &&
		(data[2] == 3 || data[2] == 5 || data[2] == 7)
}

func isTar(data []byte) bool {
	if len(data) >= 262 && string(data[257:262]) == "ustar" {
		return true
	}
	// Fall back to a header probe for old-style tar without ustar magic.
	tr := tar.NewReader(bytes.NewReader(data))
	_, err := tr.Next()
	return err == nil
}

func readZip(data []byte) (*Package, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	p := &Package{Format: FormatZipV2}
	for _, f := range zr.File {
		name := normalize(f.Name)
		if name == "" {
			return nil, fmt.Errorf("unsafe zip entry %q", f.Name)
		}
		e := Entry{Name: name, Mode: f.Mode(), ModTime: f.Modified, Method: f.Method}
		if strings.HasSuffix(f.Name, "/") || f.FileInfo().IsDir() {
			e.IsDir = true
		}
		if f.Mode()&os.ModeSymlink != 0 {
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			b, err := io.ReadAll(rc)
			rc.Close()
			if err != nil {
				return nil, err
			}
			e.LinkTarget = string(b)
		} else if !e.IsDir {
			if f.UncompressedSize64 > maxPackageBytes {
				return nil, fmt.Errorf("entry %q too large", name)
			}
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			b, err := io.ReadAll(io.LimitReader(rc, maxPackageBytes))
			rc.Close()
			if err != nil {
				return nil, err
			}
			if isManifest(name) && len(b) > maxManifestBytes {
				return nil, fmt.Errorf("manifest %q exceeds %d bytes", name, maxManifestBytes)
			}
			e.Data = b
		}
		p.Entries = append(p.Entries, e)
	}
	return p, nil
}

func readTar(data []byte) (*Package, error) {
	tr := tar.NewReader(bytes.NewReader(data))
	p := &Package{Format: FormatTarV2}
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		name := normalize(hdr.Name)
		if name == "" {
			return nil, fmt.Errorf("unsafe tar entry %q", hdr.Name)
		}
		e := Entry{Name: name, Mode: os.FileMode(hdr.Mode), ModTime: hdr.ModTime}
		switch hdr.Typeflag {
		case tar.TypeDir:
			e.IsDir = true
		case tar.TypeSymlink:
			e.LinkTarget = hdr.Linkname
		case tar.TypeReg:
			b, err := io.ReadAll(io.LimitReader(tr, maxPackageBytes))
			if err != nil {
				return nil, err
			}
			if isManifest(name) && len(b) > maxManifestBytes {
				return nil, fmt.Errorf("manifest %q exceeds %d bytes", name, maxManifestBytes)
			}
			e.Data = b
		default:
			// Skip device/fifo entries; they are not part of an LPK.
			continue
		}
		p.Entries = append(p.Entries, e)
	}
	return p, nil
}

func isManifest(name string) bool {
	switch name {
	case "package.yml", "manifest.yml", "lzc-manifest.yml", "compose.override.yml":
		return true
	}
	return false
}

// Bytes serialises the package back into its original container format.
func (p *Package) Bytes() ([]byte, error) {
	if p.Format == FormatZipV1 || p.Format == FormatZipV2 {
		return p.zipBytes()
	}
	return p.tarBytes()
}

func (p *Package) zipBytes() ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range p.Entries {
		name := e.Name
		if e.IsDir && !strings.HasSuffix(name, "/") {
			name += "/"
		}
		hdr := &zip.FileHeader{Name: name, Method: zip.Deflate, Modified: e.ModTime}
		if e.IsDir {
			hdr.SetMode(e.Mode | os.ModeDir)
		} else if e.LinkTarget != "" {
			hdr.SetMode(os.ModeSymlink | 0o777)
		} else {
			hdr.SetMode(e.Mode)
		}
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			return nil, err
		}
		if e.IsDir {
			continue
		}
		if e.LinkTarget != "" {
			_, err = io.WriteString(w, e.LinkTarget)
		} else {
			_, err = w.Write(e.Data)
		}
		if err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (p *Package) tarBytes() ([]byte, error) {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, e := range p.Entries {
		hdr := &tar.Header{
			Name:    e.Name,
			Mode:    int64(e.Mode.Perm()),
			ModTime: time.Unix(0, 0).UTC(),
			Format:  tar.FormatPAX,
		}
		switch {
		case e.IsDir:
			hdr.Typeflag = tar.TypeDir
			hdr.Name = strings.TrimSuffix(e.Name, "/") + "/"
		case e.LinkTarget != "":
			hdr.Typeflag = tar.TypeSymlink
			hdr.Linkname = e.LinkTarget
		default:
			hdr.Typeflag = tar.TypeReg
			hdr.Size = int64(len(e.Data))
		}
		if err := tw.WriteHeader(hdr); err != nil {
			return nil, err
		}
		if hdr.Typeflag == tar.TypeReg {
			if _, err := tw.Write(e.Data); err != nil {
				return nil, err
			}
		}
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
