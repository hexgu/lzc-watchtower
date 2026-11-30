package registry

import (
	"context"
	"sort"
	"strings"
)

// channelSuffix is the variant part of a floating alias: "-pg17" for
// latest-pg17, "-alpine" for 16-alpine, "" for latest.
func channelSuffix(alias string) string {
	lower := strings.ToLower(alias)
	for _, p := range channelPrefixes {
		if lower == p {
			return ""
		}
		if strings.HasPrefix(lower, p+"-") {
			return alias[len(p):]
		}
	}
	if v, ok := parseSemver(alias); ok {
		return v.suffix
	}
	return ""
}

// channelMajor constrains a numeric alias such as 16-alpine to its major.
func channelMajor(alias string) int {
	if _, ok := channelPrefix(alias); ok {
		return -1
	}
	if v, ok := parseSemver(alias); ok && len(v.nums) > 0 {
		return v.nums[0]
	}
	return -1
}

// channelCandidates lists the concrete tags that may represent a floating
// alias, newest first. A concrete tag shares the alias's variant suffix and,
// for numeric aliases, its major version.
func channelCandidates(alias string, tags []string) []string {
	suffix, major := channelSuffix(alias), channelMajor(alias)
	type cand struct {
		raw string
		v   semver
	}
	var cands []cand
	for _, tag := range tags {
		if tag == alias || !IsVersionTag(tag) {
			continue
		}
		v, ok := parseSemver(tag)
		if !ok {
			continue
		}
		if suffix != "" && !strings.HasSuffix(tag, suffix) {
			continue
		}
		if major >= 0 && v.nums[0] != major {
			continue
		}
		if isPrerelease(v.suffix) {
			continue
		}
		cands = append(cands, cand{raw: tag, v: v})
	}
	sort.Slice(cands, func(i, j int) bool {
		if c := cmpNums(cands[i].v.nums, cands[j].v.nums); c != 0 {
			return c > 0
		}
		if len(cands[i].v.suffix) != len(cands[j].v.suffix) {
			return len(cands[i].v.suffix) < len(cands[j].v.suffix)
		}
		if len(cands[i].raw) != len(cands[j].raw) {
			return len(cands[i].raw) < len(cands[j].raw)
		}
		return cands[i].raw > cands[j].raw
	})
	if len(cands) > 12 {
		cands = cands[:12]
	}
	out := make([]string, len(cands))
	for i := range cands {
		out[i] = cands[i].raw
	}
	return out
}

// concreteChannelTag finds the newest concrete tag that still has digest.
// Checking digests is required because a channel alias is just another name
// for that manifest.
func (c *Client) concreteChannelTag(ctx context.Context, ref Ref, digest string) (string, error) {
	tags, _, err := c.Tags(ctx, ref)
	if err != nil {
		return "", err
	}
	for _, tag := range channelCandidates(ref.Tag, tags) {
		dg, err := c.Digest(ctx, ref.WithTag(tag))
		if err != nil {
			continue
		}
		if dg == digest {
			return tag, nil
		}
	}
	return "", nil
}
