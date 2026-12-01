package registry

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// PolicyKind are the supported tag-selection strategies.
const (
	PolicyChannel = "channel"
	PolicyDigest  = "digest"
	PolicySemver  = "semver"
	PolicyRegex   = "regex"
	PolicyDated   = "dated"
	PolicyPinned  = "pinned"
)

// Policy controls how the latest tag is chosen.
type Policy struct {
	Kind            string `json:"kind"`
	Regex           string `json:"regex,omitempty"`
	AllowPrerelease bool   `json:"allowPrerelease,omitempty"`
	AllowMajor      bool   `json:"allowMajor,omitempty"`
}

var versionRe = regexp.MustCompile(`^([vV]?)(\d+(?:\.\d+)*)(.*)$`)

// datedRe matches timestamp release tags such as MinIO's
// RELEASE.2026-11-12T00-00-00Z: any prefix, a UTC timestamp, any suffix.
// The timestamp is zero padded, so string order is time order.
var datedRe = regexp.MustCompile(`^(.*?)(\d{4}-\d{2}-\d{2}T\d{2}-\d{2}-\d{2}Z)(.*)$`)

type semver struct {
	prefix string
	nums   []int
	suffix string
	raw    string
}

func parseSemver(tag string) (semver, bool) {
	m := versionRe.FindStringSubmatch(tag)
	if m == nil {
		return semver{}, false
	}
	parts := strings.Split(m[2], ".")
	nums := make([]int, len(parts))
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return semver{}, false
		}
		nums[i] = n
	}
	return semver{prefix: m[1], nums: nums, suffix: m[3], raw: tag}, true
}

// parseDated splits a timestamp release tag into prefix, timestamp key and
// suffix (MinIO FIPS tags carry ".fips").
func parseDated(tag string) (prefix, key, suffix string, ok bool) {
	m := datedRe.FindStringSubmatch(tag)
	if m == nil {
		return "", "", "", false
	}
	return m[1], m[2], m[3], true
}

func cmpNums(a, b []int) int {
	n := len(a)
	if len(b) > n {
		n = len(b)
	}
	for i := 0; i < n; i++ {
		var av, bv int
		if i < len(a) {
			av = a[i]
		}
		if i < len(b) {
			bv = b[i]
		}
		if av != bv {
			if av < bv {
				return -1
			}
			return 1
		}
	}
	return 0
}

// Select chooses the best tag for the current reference from a listing of
// available tags. An empty result means no better tag was found.
func (p Policy) Select(current string, tags []string) (string, error) {
	switch p.Kind {
	case PolicyPinned, PolicyChannel:
		return "", nil
	case PolicyDigest:
		// The tag is fixed; freshness is decided by digest, not by a new tag.
		return "", nil
	case PolicySemver:
		return p.selectSemver(current, tags)
	case PolicyDated:
		return p.selectDated(current, tags)
	case PolicyRegex:
		return p.selectRegex(current, tags)
	default:
		return "", fmt.Errorf("unknown policy %q", p.Kind)
	}
}

func (p Policy) selectSemver(current string, tags []string) (string, error) {
	cur, ok := parseSemver(current)
	if !ok {
		return "", fmt.Errorf("current tag %q is not semver", current)
	}
	// Build tags such as searxng's 2026.5.10-df1f24fb7 carry a commit hash, and
	// every release has a different one, so the suffix cannot be required to
	// match; compare the numeric core and keep the family (hash or plain).
	byHash := isBuildHash(cur.suffix)
	var cands []semver
	for _, t := range tags {
		v, ok := parseSemver(t)
		if !ok {
			continue
		}
		if v.prefix != cur.prefix {
			continue
		}
		if byHash {
			if v.suffix != "" && !isBuildHash(v.suffix) {
				continue
			}
		} else if v.suffix != cur.suffix {
			continue
		}
		if !p.AllowPrerelease && isPrerelease(v.suffix) {
			continue
		}
		if !p.AllowMajor && v.nums[0] > cur.nums[0] {
			continue
		}
		cands = append(cands, v)
	}
	if len(cands) == 0 {
		return "", nil
	}
	sort.Slice(cands, func(i, j int) bool { return cmpNums(cands[i].nums, cands[j].nums) < 0 })
	best := cands[len(cands)-1]
	if cmpNums(best.nums, cur.nums) <= 0 {
		return "", nil
	}
	return best.raw, nil
}

// selectDated picks the newest tag that shares the current tag's prefix and
// suffix and carries a later UTC timestamp.
func (p Policy) selectDated(current string, tags []string) (string, error) {
	prefix, curKey, suffix, ok := parseDated(current)
	if !ok {
		return "", fmt.Errorf("current tag %q is not a dated release", current)
	}
	best, bestKey := "", curKey
	for _, t := range tags {
		pre, key, suf, ok := parseDated(t)
		if !ok || pre != prefix || suf != suffix {
			continue
		}
		if key > bestKey {
			best, bestKey = t, key
		}
	}
	return best, nil
}

func (p Policy) selectRegex(current string, tags []string) (string, error) {
	re, err := regexp.Compile(p.Regex)
	if err != nil {
		return "", fmt.Errorf("bad regex: %w", err)
	}
	cur, hasCur := parseSemver(current)
	type hit struct {
		tag string
		v   semver
	}
	var hits []hit
	for _, t := range tags {
		m := re.FindStringSubmatch(t)
		if m == nil {
			continue
		}
		ver := matchGroup(re, m, "version")
		v, ok := parseSemver(ver)
		if !ok {
			continue
		}
		if hasCur && !p.AllowMajor && len(v.nums) > 0 && len(cur.nums) > 0 && v.nums[0] > cur.nums[0] {
			continue
		}
		hits = append(hits, hit{tag: t, v: v})
	}
	if len(hits) == 0 {
		return "", nil
	}
	sort.Slice(hits, func(i, j int) bool { return cmpNums(hits[i].v.nums, hits[j].v.nums) < 0 })
	best := hits[len(hits)-1]
	if IsVersionTag(current) {
		if cur, ok := parseSemver(current); ok && cmpNums(best.v.nums, cur.nums) <= 0 {
			return "", nil
		}
	}
	return best.tag, nil
}

func matchGroup(re *regexp.Regexp, m []string, name string) string {
	for i, n := range re.SubexpNames() {
		if n == name && i < len(m) {
			return m[i]
		}
	}
	return ""
}

// isBuildHash reports whether a tag suffix is a commit/build hash such as
// -df1f24fb7: a separator plus hex digits that include at least one digit.
func isBuildHash(suffix string) bool {
	if len(suffix) < 8 || (suffix[0] != '-' && suffix[0] != '.' && suffix[0] != '_') {
		return false
	}
	digit := false
	for _, c := range strings.ToLower(suffix[1:]) {
		switch {
		case c >= '0' && c <= '9':
			digit = true
		case c >= 'a' && c <= 'f':
		default:
			return false
		}
	}
	return digit
}

// versionSuffix reports whether a tag's suffix is semver metadata rather than
// the rest of a content hash (81f735f...) or a prerelease word (16beta1).
func versionSuffix(suffix string) bool {
	return suffix == "" || strings.HasPrefix(suffix, "-") || strings.HasPrefix(suffix, "+")
}

func isPrerelease(suffix string) bool {
	for _, p := range []string{"-alpha", "-beta", "-rc", ".alpha", ".beta", ".rc"} {
		if strings.HasPrefix(strings.ToLower(suffix), p) {
			return true
		}
	}
	return false
}

// channelPrefixes are moving alias families: latest, latest-pg17, stable-alpine.
var channelPrefixes = []string{
	"latest", "stable", "edge", "main", "master",
	"nightly", "dev", "develop", "testing", "rolling",
}

func channelPrefix(tag string) (string, bool) {
	lower := strings.ToLower(tag)
	for _, p := range channelPrefixes {
		if lower == p || strings.HasPrefix(lower, p+"-") {
			return p, true
		}
	}
	return "", false
}

// Validate reports whether p can select versions from tag. A strategy that
// cannot parse its own current tag would fail every check with invalid_ref, so
// the API refuses to store the combination.
func (p Policy) Validate(tag string) error {
	if tag == "" {
		return nil
	}
	switch p.Kind {
	case PolicySemver:
		if _, ok := parseSemver(tag); !ok {
			return fmt.Errorf("tag %q is not a semantic version", tag)
		}
	case PolicyDated:
		if _, _, _, ok := parseDated(tag); !ok {
			return fmt.Errorf("tag %q is not a timestamp release", tag)
		}
	}
	return nil
}

// DefaultPolicy guesses a sensible policy for a tag.
func DefaultPolicy(tag string) Policy {
	t := strings.ToLower(strings.TrimSpace(tag))
	if t == "" {
		return Policy{Kind: PolicyChannel}
	}
	if _, ok := channelPrefix(t); ok {
		return Policy{Kind: PolicyChannel}
	}
	v, ok := parseSemver(tag)
	if !ok || !versionSuffix(v.suffix) {
		// Timestamp releases (pgsty/mc:RELEASE.2026-11-12T00-00-00Z) order by
		// time, not by semver numbers, so they get their own strategy.
		if _, _, _, dated := parseDated(tag); dated {
			return Policy{Kind: PolicyDated}
		}
		return Policy{Kind: PolicyPinned}
	}
	// A major-only tag such as 16 or 16-alpine is a moving alias for the
	// newest release in that line. Dated snapshots (240915) and prereleases
	// (16beta1) stay pinned.
	if len(v.nums) == 1 {
		if v.nums[0] < 1000 {
			return Policy{Kind: PolicyChannel}
		}
		return Policy{Kind: PolicyPinned}
	}
	return Policy{Kind: PolicySemver}
}

// IsVersionTag reports whether a tag looks like a real version rather than a
// content hash. A hash such as 81f735... parses as a number plus suffix, so
// require at least one dot and a suffix that starts like semver metadata.
func IsVersionTag(tag string) bool {
	m := versionRe.FindStringSubmatch(tag)
	if m == nil {
		return false
	}
	if !strings.Contains(m[2], ".") {
		return false
	}
	return versionSuffix(m[3])
}
