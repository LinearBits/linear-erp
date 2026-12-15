// Package defaultimage knows the built-in images a record can use instead of an
// upload. A record stores "default:<group>/<id>" in its image field
// ("default:avatar/person-03", "default:product/apparel",
// "default:logo/circle-teal"); the web app draws them. Logo presets carry the
// company initials, so documents rendered here (receipts, invoices) draw those
// too.
//
// The logo table, the name → preset hash and the initials rule mirror
// frontend/packages/ui/src/default-images/logo.ts — keep both in step.
package defaultimage

import (
	"fmt"
	"hash/fnv"
	"html"
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Prefix starts every built-in image value.
const Prefix = "default:"

// Groups are the built-in image groups.
var Groups = []string{"avatar", "role", "product", "party", "place", "logo"}

var (
	logoShapes   = []string{"circle", "rounded", "hexagon"}
	logoPalettes = []struct{ name, from, to string }{
		{"teal", "#14B8A6", "#0F766E"},
		{"indigo", "#6366F1", "#4338CA"},
		{"coral", "#FB7185", "#E11D48"},
		{"emerald", "#34D399", "#047857"},
		{"amber", "#FBBF24", "#D97706"},
		{"plum", "#C084FC", "#7E22CE"},
		{"ocean", "#38BDF8", "#0369A1"},
		{"slate", "#64748B", "#1E293B"},
	}
	idRE = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
)

// LogoIDs lists the logo presets, shape-major (circle-teal … hexagon-slate).
func LogoIDs() []string {
	ids := make([]string, 0, len(logoShapes)*len(logoPalettes))
	for _, shape := range logoShapes {
		for _, p := range logoPalettes {
			ids = append(ids, shape+"-"+p.name)
		}
	}
	return ids
}

// Parse splits a built-in image value into its group and id.
func Parse(value string) (group, id string, ok bool) {
	rest, found := strings.CutPrefix(strings.TrimSpace(value), Prefix)
	if !found {
		return "", "", false
	}
	group, id, found = strings.Cut(rest, "/")
	if !found || !idRE.MatchString(id) {
		return "", "", false
	}
	for _, g := range Groups {
		if g == group {
			return group, id, true
		}
	}
	return "", "", false
}

// Valid reports whether value is a well-formed built-in image value.
func Valid(value string) bool {
	_, _, ok := Parse(value)
	return ok
}

// LogoForName is the logo preset a company named name gets when nobody picks one.
func LogoForName(name string) string {
	h := fnv.New32a()
	_, _ = h.Write([]byte(strings.ToLower(strings.TrimSpace(name))))
	ids := LogoIDs()
	return Prefix + "logo/" + ids[h.Sum32()%uint32(len(ids))]
}

// Initials are up to two letters for a logo: the first letter of the first two
// words; an Arabic name (whose letters join) gets one, skipping the article ال.
func Initials(name string) string {
	words := strings.FieldsFunc(strings.TrimSpace(name), func(r rune) bool {
		return unicode.IsSpace(r) || r == '-' || r == '_' || r == '.'
	})
	cleaned := words[:0]
	for _, w := range words {
		w = strings.TrimLeftFunc(w, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
		if w != "" {
			cleaned = append(cleaned, w)
		}
	}
	if len(cleaned) == 0 {
		return ""
	}
	first, _ := utf8.DecodeRuneInString(cleaned[0])
	if unicode.Is(unicode.Arabic, first) {
		w := cleaned[0]
		if utf8.RuneCountInString(w) > 3 {
			w = strings.TrimPrefix(w, "ال")
		}
		r, _ := utf8.DecodeRuneInString(w)
		return string(r)
	}
	var second rune
	if len(cleaned) > 1 {
		second, _ = utf8.DecodeRuneInString(cleaned[1])
	} else if rs := []rune(cleaned[0]); len(rs) > 1 {
		second = rs[1]
	}
	out := string(first)
	if second != 0 {
		out += string(second)
	}
	return strings.ToUpper(out)
}

var shapePath = map[string]string{
	"circle":  `<circle cx="64" cy="64" r="60" fill="url(#g)"/>`,
	"rounded": `<rect x="4" y="4" width="120" height="120" rx="30" fill="url(#g)"/>`,
	"hexagon": `<path d="M64 3L117 33.5V94.5L64 125L11 94.5V33.5Z" fill="url(#g)" stroke-linejoin="round"/>`,
}

// LogoSVG draws a logo preset with the initials of name.
func LogoSVG(id, name string) (string, bool) {
	shape, palette, ok := strings.Cut(id, "-")
	if !ok {
		return "", false
	}
	path, ok := shapePath[shape]
	if !ok {
		return "", false
	}
	var from, to string
	for _, p := range logoPalettes {
		if p.name == palette {
			from, to = p.from, p.to
		}
	}
	if from == "" {
		return "", false
	}
	mark := `<path d="M64 34L94 64L64 94L34 64Z" fill="#FFFFFF" opacity="0.92"/><path d="M64 50L78 64L64 78L50 64Z" fill="url(#g)"/>`
	if initials := Initials(name); initials != "" {
		size := 62
		if utf8.RuneCountInString(initials) > 1 {
			size = 50
		}
		mark = fmt.Sprintf(`<text x="64" y="66" text-anchor="middle" dominant-baseline="middle" font-family="'IBM Plex Sans Arabic','Segoe UI',Tahoma,Arial,sans-serif" font-size="%d" font-weight="700" fill="#FFFFFF">%s</text>`,
			size, html.EscapeString(initials))
	}
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 128 128" width="128" height="128"><defs><linearGradient id="g" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="%s"/><stop offset="1" stop-color="%s"/></linearGradient></defs><clipPath id="c">%s</clipPath>%s<path d="M0 46C34 22 94 18 128 40V0H0Z" fill="#FFFFFF" fill-opacity="0.12" clip-path="url(#c)"/>%s</svg>`,
		from, to, path, path, mark), true
}

// DocumentSrc is the <img src> for an image value in a document rendered on the
// server: URLs pass through, logo presets become an SVG data URI with the
// initials of name, and other built-in images (drawn only by the web app) give "".
func DocumentSrc(value, name string) string {
	value = strings.TrimSpace(value)
	if !strings.HasPrefix(value, Prefix) {
		if strings.HasPrefix(value, "icon:") {
			return ""
		}
		return value
	}
	group, id, ok := Parse(value)
	if !ok || group != "logo" {
		return ""
	}
	svg, ok := LogoSVG(id, name)
	if !ok {
		return ""
	}
	return "data:image/svg+xml;charset=utf-8," + strings.ReplaceAll(url.QueryEscape(svg), "+", "%20")
}
