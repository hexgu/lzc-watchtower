package lpk

import (
	"bytes"
	"fmt"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// Location names where an image reference lives.
const (
	LocApplication     = "application"
	LocManifest        = "manifest"
	LocComposeOverride = "compose_override"
	LocVersion         = "version"
)

// Field is one scalar in a manifest that the updater may rewrite.
type Field struct {
	Path      string
	Service   string
	Location  string
	Value     string
	Line      int
	Column    int
	Style     yaml.Style
	Templated bool
}

// Editable reports whether the field is a plain literal that can be rewritten.
func (f Field) Editable() (bool, string) {
	if f.Templated || strings.Contains(f.Value, "{{") {
		return false, "templated"
	}
	if strings.HasPrefix(strings.TrimSpace(f.Value), "embed:") {
		return false, "embedded_image"
	}
	return true, ""
}

// NeedTrackableKey is the stable key used to match a field to an update.
func (f Field) Key() string {
	return f.Path + "\x00" + f.Service + "\x00" + f.Location
}

// Images returns every image reference declared in the archive's manifests.
func (p *Package) Images() ([]Field, error) {
	var out []Field
	for _, name := range p.ManifestNames() {
		if name == "package.yml" {
			continue
		}
		data, _ := p.File(name)
		fields, err := scanFile(name, data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		out = append(out, fields...)
	}
	return out, nil
}

// Version returns the package version declared in the metadata file.
func (p *Package) Version() (string, error) {
	name := p.MetaName()
	data, ok := p.File(name)
	if !ok {
		return "", fmt.Errorf("missing %s", name)
	}
	fields, err := scanFile(name, data)
	if err != nil {
		return "", err
	}
	for _, f := range fields {
		if f.Location == LocVersion {
			return f.Value, nil
		}
	}
	return "", nil
}

// PkgID returns the package identifier declared in the metadata file.
func (p *Package) PkgID() (string, error) {
	name := p.MetaName()
	data, ok := p.File(name)
	if !ok {
		return "", fmt.Errorf("missing %s", name)
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(maskTemplates(data), &doc); err != nil {
		return "", err
	}
	root := rootMapping(&doc)
	if root == nil {
		return "", nil
	}
	if v := mappingScalar(root, "package"); v != nil {
		return v.Value, nil
	}
	return "", nil
}

// Homepage returns the package.yml homepage URL, or "" for V1 packages and
// packages that do not declare one.
func (p *Package) Homepage() string {
	if !p.IsV2() {
		return ""
	}
	data, ok := p.File("package.yml")
	if !ok {
		return ""
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(maskTemplates(data), &doc); err != nil {
		return ""
	}
	root := rootMapping(&doc)
	if root == nil {
		return ""
	}
	if v := mappingScalar(root, "homepage"); v != nil {
		return strings.TrimSpace(v.Value)
	}
	return ""
}

// ImageUpdate asks to rewrite one image reference.
type ImageUpdate struct {
	Path     string
	Service  string
	Location string
	NewRef   string
}

// Rewrite applies image updates and a new version to the archive in place.
func (p *Package) Rewrite(updates []ImageUpdate, newVersion string) error {
	byFile := map[string][]ImageUpdate{}
	for _, u := range updates {
		byFile[u.Path] = append(byFile[u.Path], u)
	}
	for name, ups := range byFile {
		data, ok := p.File(name)
		if !ok {
			return fmt.Errorf("update references missing file %q", name)
		}
		fields, err := scanFile(name, data)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		index := map[string]Field{}
		for _, f := range fields {
			index[f.Key()] = f
		}
		var reps []replacement
		for _, u := range ups {
			f, ok := index[Field{Path: name, Service: u.Service, Location: u.Location}.Key()]
			if !ok {
				return fmt.Errorf("%s: image %s/%s not found", name, u.Service, u.Location)
			}
			if ok, reason := f.Editable(); !ok {
				return fmt.Errorf("%s: image %s/%s is %s", name, u.Service, u.Location, reason)
			}
			reps = append(reps, replacement{Line: f.Line, Column: f.Column, Old: f.Value, New: u.NewRef})
		}
		newData, err := applyRewrites(data, reps)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		p.setFile(name, newData)
	}
	if newVersion != "" && p.IsV2() {
		name := "package.yml"
		data, _ := p.File(name)
		fields, err := scanFile(name, data)
		if err != nil {
			return err
		}
		for _, f := range fields {
			if f.Location != LocVersion {
				continue
			}
			newData, err := applyRewrites(data, []replacement{{Line: f.Line, Column: f.Column, Old: f.Value, New: newVersion}})
			if err != nil {
				return fmt.Errorf("package.yml version: %w", err)
			}
			p.setFile(name, newData)
			break
		}
	}
	return nil
}

func (p *Package) setFile(name string, data []byte) {
	if i, ok := p.byName[normalize(name)]; ok {
		p.Entries[i].Data = data
	}
}

type replacement struct {
	Line, Column int
	Old, New     string
}

func applyRewrites(data []byte, reps []replacement) ([]byte, error) {
	lines := splitLines(data)
	// Apply bottom-up so earlier offsets stay valid.
	sort.SliceStable(reps, func(i, j int) bool {
		if reps[i].Line != reps[j].Line {
			return reps[i].Line > reps[j].Line
		}
		return reps[i].Column > reps[j].Column
	})
	for _, r := range reps {
		if r.Line < 1 || r.Line > len(lines) {
			return nil, fmt.Errorf("line %d out of range", r.Line)
		}
		line := lines[r.Line-1]
		// Locate the old value nearest to the node column (1-based runes).
		want := r.Column - 1
		best, bestDist := -1, 1<<31
		from := 0
		for {
			idx := strings.Index(line[from:], r.Old)
			if idx < 0 {
				break
			}
			abs := from + idx
			dist := abs - want
			if dist < 0 {
				dist = -dist
			}
			if dist < bestDist {
				best, bestDist = abs, dist
			}
			from = abs + 1
		}
		if best < 0 {
			return nil, fmt.Errorf("line %d: value %q not found", r.Line, r.Old)
		}
		lines[r.Line-1] = line[:best] + r.New + line[best+len(r.Old):]
	}
	return joinLines(lines, data), nil
}

func splitLines(data []byte) []string {
	s := string(data)
	lines := strings.Split(s, "\n")
	return lines
}

func joinLines(lines []string, original []byte) []byte {
	joined := strings.Join(lines, "\n")
	// strings.Split/Join preserves a trailing newline as an empty final element.
	_ = original
	return []byte(joined)
}

func scanFile(name string, data []byte) ([]Field, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(maskTemplates(data), &doc); err != nil {
		return nil, err
	}
	root := rootMapping(&doc)
	if root == nil {
		return nil, nil
	}
	var out []Field
	switch name {
	case "package.yml":
		if v := mappingScalar(root, "version"); v != nil {
			out = append(out, Field{Path: name, Location: LocVersion, Value: v.Value, Line: v.Line, Column: v.Column, Style: v.Style})
		}
	case "compose.override.yml":
		out = append(out, scanServices(name, root, LocComposeOverride)...)
	default: // manifest.yml / lzc-manifest.yml
		if app := mappingMap(root, "application"); app != nil {
			if v := mappingScalar(app, "image"); v != nil {
				out = append(out, Field{Path: name, Service: "app", Location: LocApplication, Value: v.Value, Line: v.Line, Column: v.Column, Style: v.Style})
			}
		}
		out = append(out, scanServices(name, root, LocManifest)...)
	}
	for i := range out {
		out[i].Templated = strings.Contains(lineString(data, out[i].Line), "{{")
	}
	return out, nil
}

func scanServices(path string, root *yaml.Node, location string) []Field {
	services := mappingMap(root, "services")
	if services == nil {
		return nil
	}
	var out []Field
	for i := 0; i+1 < len(services.Content); i += 2 {
		name := services.Content[i].Value
		svc := services.Content[i+1]
		if svc.Kind != yaml.MappingNode {
			continue
		}
		if v := mappingScalar(svc, "image"); v != nil {
			out = append(out, Field{Path: path, Service: name, Location: location, Value: v.Value, Line: v.Line, Column: v.Column, Style: v.Style})
		}
	}
	return out
}

func rootMapping(doc *yaml.Node) *yaml.Node {
	if doc == nil || len(doc.Content) == 0 {
		return nil
	}
	n := doc.Content[0]
	if n.Kind != yaml.MappingNode {
		return nil
	}
	return n
}

func mappingScalar(m *yaml.Node, key string) *yaml.Node {
	if m == nil || m.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key && m.Content[i+1].Kind == yaml.ScalarNode {
			return m.Content[i+1]
		}
	}
	return nil
}

func mappingMap(m *yaml.Node, key string) *yaml.Node {
	if m == nil || m.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key && m.Content[i+1].Kind == yaml.MappingNode {
			return m.Content[i+1]
		}
	}
	return nil
}

// maskTemplates replaces Go template actions with same-length YAML-safe text
// so the surrounding manifest can be parsed and rewritten. Line numbers and
// byte offsets are preserved; a standalone action becomes a comment line.
func maskTemplates(data []byte) []byte {
	out := append([]byte(nil), data...)
	for i := 0; i < len(out); {
		start := bytes.Index(out[i:], []byte("{{"))
		if start < 0 {
			break
		}
		start += i
		rel := bytes.Index(out[start+2:], []byte("}}"))
		if rel < 0 {
			break
		}
		end := start + 2 + rel + 2
		lineStart := bytes.LastIndexByte(out[:start], '\n') + 1
		lineEnd := len(out)
		if n := bytes.IndexByte(out[end:], '\n'); n >= 0 {
			lineEnd = end + n
		}
		before := strings.TrimSpace(string(out[lineStart:start]))
		after := strings.TrimSpace(string(out[end:lineEnd]))
		standalone := before == "" && (after == "" || strings.HasPrefix(after, "#"))
		for j := start; j < end; j++ {
			if isSpace(out[j]) {
				continue
			}
			if standalone {
				out[j] = ' '
			} else {
				out[j] = 'z'
			}
		}
		if standalone {
			out[start] = '#'
			if start+1 < len(out) && !isSpace(out[start+1]) {
				out[start+1] = ' '
			}
		}
		i = end
	}
	return out
}

func isSpace(b byte) bool { return b == ' ' || b == '\t' || b == '\r' || b == '\n' }

func lineString(data []byte, line int) string {
	if line < 1 {
		return ""
	}
	lines := bytes.Split(data, []byte("\n"))
	if line > len(lines) {
		return ""
	}
	return string(lines[line-1])
}

// countOccurrences is used by tests.
func countOccurrences(haystack []byte, needle string) int {
	return bytes.Count(haystack, []byte(needle))
}
