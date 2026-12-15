package defaultimage

import (
	"net/url"
	"strings"
	"testing"
)

// The same names must give the same presets as the web app
// (frontend/packages/ui/src/default-images/default-images.test.ts).
func TestLogoForNameMatchesTheWebApp(t *testing.T) {
	for name, want := range map[string]string{
		"Noor Shop":    "default:logo/hexagon-indigo",
		"  NOOR shop ": "default:logo/hexagon-indigo",
		"مخبز الأمل":   "default:logo/rounded-emerald",
		"":             "default:logo/rounded-plum",
		"ACME":         "default:logo/circle-slate",
	} {
		if got := LogoForName(name); got != want {
			t.Errorf("LogoForName(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestInitials(t *testing.T) {
	for name, want := range map[string]string{
		"Noor Shop":  "NS",
		"acme":       "AC",
		"مخبز الأمل": "م",
		"الأمل":      "أ",
		"  ":         "",
	} {
		if got := Initials(name); got != want {
			t.Errorf("Initials(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestParseAndValid(t *testing.T) {
	if g, id, ok := Parse("default:role/cashier"); !ok || g != "role" || id != "cashier" {
		t.Fatalf("Parse role = %q %q %v", g, id, ok)
	}
	for _, bad := range []string{"default:nope/x", "default:product/../x", "default:product/", "https://x", "icon:User"} {
		if Valid(bad) {
			t.Errorf("Valid(%q) = true", bad)
		}
	}
}

func TestDocumentSrc(t *testing.T) {
	if got := DocumentSrc("https://cdn.example.com/l.png", "X"); got != "https://cdn.example.com/l.png" {
		t.Fatalf("url passthrough = %q", got)
	}
	if got := DocumentSrc("default:product/apparel", "X"); got != "" {
		t.Fatalf("web-only default = %q", got)
	}
	src := DocumentSrc("default:logo/circle-teal", "Noor Shop")
	if !strings.HasPrefix(src, "data:image/svg+xml;charset=utf-8,") {
		t.Fatalf("logo src = %q", src)
	}
	svg, err := url.PathUnescape(strings.TrimPrefix(src, "data:image/svg+xml;charset=utf-8,"))
	if err != nil || !strings.Contains(svg, ">NS</text>") {
		t.Fatalf("logo svg = %q (%v)", svg, err)
	}
	if DocumentSrc("default:logo/blob-teal", "X") != "" {
		t.Fatal("unknown logo preset should not render")
	}
}
