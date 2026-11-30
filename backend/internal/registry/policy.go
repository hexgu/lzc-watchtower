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
	PolicyDigest = "digest"
	PolicySemver = "semver"
	PolicyRegex  = "regex"
	PolicyPinned = "pinned"
)

// Policy controls how the latest tag is chosen.
type Policy struct {
	Kind            string `json:"kind"`
	Regex           string `json:"regex,omitempty"`
	AllowPrerelease bool   `json:"allowPrerelease,omitempty"`
	AllowMajor      bool   `json:"allowMajor,omitempty"`
}

var versionRe = regexp.MustCompile(`^([vV]?)(\d+(?:\.\d+)*)(.*)$`)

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
	case PolicyPinned:
		return "", nil
	case PolicyDigest:
		// The tag is fixed; freshness is decided by digest, not by a new tag.
		return "", nil
	case PolicySemver:
		return p.selectSemver(current, tags)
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
	var cands []semver
	for _, t := range tags {
		v, ok := parseSemver(t)
		if !ok {
			continue
		}
		if v.prefix != cur.prefix || v.suffix != cur.suffix {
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

func isPrerelease(suffix string) bool {
	for _, p := range []string{"-alpha", "-beta", "-rc", ".alpha", ".beta", ".rc"} {
		if strings.HasPrefix(strings.ToLower(suffix), p) {
			return true
		}
	}
	return false
}

// DefaultPolicy guesses a sensible policy for a tag.
func DefaultPolicy(tag string) Policy {
	if tag == "" || tag == "latest" || tag == "stable" || tag == "edge" || tag == "main" || tag == "master" {
		return Policy{Kind: PolicyDigest}
	}
	if _, ok := parseSemver(tag); ok {
		return Policy{Kind: PolicySemver}
	}
	return Policy{Kind: PolicyPinned}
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
	suffix := m[3]
	return suffix == "" || strings.HasPrefix(suffix, "-") || strings.HasPrefix(suffix, "+")
}
