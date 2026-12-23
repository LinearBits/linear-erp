package config

import (
	"strings"
	"testing"
)

func TestEmbeddedAppBaseURL(t *testing.T) {
	for in, want := range map[string]string{
		"https://linearbits.com":    "https://linearbits.com/erp",
		" https://linearbits.com/ ": "https://linearbits.com/erp",
		"http://localhost:5173":     "http://localhost:5173/erp",
		"":                          "",
		"   ":                       "",
	} {
		if got := EmbeddedAppBaseURL(in); got != want {
			t.Errorf("EmbeddedAppBaseURL(%q) = %q, want %q", in, got, want)
		}
		if got := (Config{AppBaseURL: want}).WebOrigin(); got != strings.TrimSuffix(want, "/erp") {
			t.Errorf("WebOrigin at %q = %q", want, got)
		}
	}
}
