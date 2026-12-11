// Package update finds, downloads and verifies newer releases of the
// application. See docs/adr/0005-graphical-updates.md.
package update

import (
	"cmp"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Channels, from the most to the least conservative.
const (
	Stable = "stable"
	Beta   = "beta"
	Alpha  = "alpha"
)

// Version is a semantic version. Build metadata is ignored.
type Version struct {
	Major, Minor, Patch int
	Pre                 []string
}

var semver = regexp.MustCompile(`^v?(\d{1,9})\.(\d{1,9})\.(\d{1,9})(?:-([0-9A-Za-z.-]+))?(?:\+[0-9A-Za-z.-]+)?$`)

// ParseVersion accepts "1.2.3", "v1.2.3-alpha.4" and the like.
func ParseVersion(s string) (Version, error) {
	m := semver.FindStringSubmatch(s)
	if m == nil {
		return Version{}, fmt.Errorf("%q is not a version", s)
	}
	var v Version
	v.Major, _ = strconv.Atoi(m[1])
	v.Minor, _ = strconv.Atoi(m[2])
	v.Patch, _ = strconv.Atoi(m[3])
	if m[4] != "" {
		v.Pre = strings.Split(m[4], ".")
	}
	return v, nil
}

// Compare orders two versions as semantic versioning does: a pre-release comes
// before its release.
func Compare(a, b Version) int {
	if c := cmp.Or(cmp.Compare(a.Major, b.Major), cmp.Compare(a.Minor, b.Minor), cmp.Compare(a.Patch, b.Patch)); c != 0 {
		return c
	}
	if len(a.Pre) == 0 || len(b.Pre) == 0 {
		return cmp.Compare(len(b.Pre), len(a.Pre))
	}
	for i := range min(len(a.Pre), len(b.Pre)) {
		x, errX := strconv.Atoi(a.Pre[i])
		y, errY := strconv.Atoi(b.Pre[i])
		var c int
		switch {
		case errX == nil && errY == nil:
			c = cmp.Compare(x, y)
		case errX == nil: // numbers come before words
			c = -1
		case errY == nil:
			c = 1
		default:
			c = cmp.Compare(a.Pre[i], b.Pre[i])
		}
		if c != 0 {
			return c
		}
	}
	return cmp.Compare(len(a.Pre), len(b.Pre))
}

// Channel is the channel a version belongs to. Unknown pre-releases count as the
// most experimental.
func (v Version) Channel() string {
	if len(v.Pre) == 0 {
		return Stable
	}
	if first := strings.ToLower(v.Pre[0]); strings.HasPrefix(first, "beta") || strings.HasPrefix(first, "rc") {
		return Beta
	}
	return Alpha
}

// offered reports whether someone on the channel wants to hear about v.
func offered(channel string, v Version) bool {
	switch v.Channel() {
	case Stable:
		return true
	case Beta:
		return channel == Beta || channel == Alpha
	}
	return channel == Alpha
}
