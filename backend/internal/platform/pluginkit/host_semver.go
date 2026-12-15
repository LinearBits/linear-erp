package pluginkit

import (
	"strings"
)

func compareSemver(a, b string) int {
	am, an, ap, apre := parseSemver(a)
	bm, bn, bp, bpre := parseSemver(b)
	switch {
	case am != bm:
		return sign(am - bm)
	case an != bn:
		return sign(an - bn)
	case ap != bp:
		return sign(ap - bp)
	}
	// Equal triple: no pre-release outranks any pre-release.
	switch {
	case apre == bpre:
		return 0
	case apre == "":
		return 1
	case bpre == "":
		return -1
	default:
		return comparePrerelease(apre, bpre)
	}
}

// comparePrerelease compares two non-empty pre-release strings per semver §11:
// identifiers are compared left to right; purely-numeric identifiers compare
// numerically and always rank below alphanumeric ones; alphanumeric identifiers
// compare in ASCII order; a shorter identifier list ranks below a longer one
// when all shared identifiers are equal.
func comparePrerelease(a, b string) int {
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(as) && i < len(bs); i++ {
		x, y := as[i], bs[i]
		if x == y {
			continue
		}
		xn, xNumeric := numericIdentifier(x)
		yn, yNumeric := numericIdentifier(y)
		switch {
		case xNumeric && yNumeric:
			if xn != yn {
				return sign(xn - yn)
			}
		case xNumeric:
			return -1
		case yNumeric:
			return 1
		case x < y:
			return -1
		default:
			return 1
		}
	}
	return sign(len(as) - len(bs))
}

// numericIdentifier reports whether a pre-release identifier consists solely of
// digits, returning its numeric value when it does.
func numericIdentifier(s string) (int, bool) {
	if s == "" {
		return 0, false
	}
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, false
		}
		n = n*10 + int(r-'0')
	}
	return n, true
}

// CompareSemver compares semantic versions; see compareSemver.
func CompareSemver(a, b string) int {
	return compareSemver(a, b)
}

// parseSemver extracts the numeric major.minor.patch and the pre-release string
// from a validated semver, dropping a leading "v" and any "+build" metadata.
func parseSemver(v string) (major, minor, patch int, prerelease string) {
	v = strings.TrimPrefix(v, "v")
	if i := strings.IndexByte(v, '+'); i >= 0 { // strip build metadata
		v = v[:i]
	}
	if i := strings.IndexByte(v, '-'); i >= 0 { // split off pre-release
		prerelease = v[i+1:]
		v = v[:i]
	}
	parts := strings.SplitN(v, ".", 3)
	get := func(idx int) int {
		if idx >= len(parts) {
			return 0
		}
		n := 0
		for _, r := range parts[idx] {
			if r < '0' || r > '9' {
				return n
			}
			n = n*10 + int(r-'0')
		}
		return n
	}
	return get(0), get(1), get(2), prerelease
}

func sign(n int) int {
	switch {
	case n < 0:
		return -1
	case n > 0:
		return 1
	default:
		return 0
	}
}
