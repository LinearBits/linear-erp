package companycode

import (
	"regexp"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
)

// Letters and digits of any script: a company named in Arabic keeps its name
// as its code instead of every such company reading "COMP".
var nonAlnum = regexp.MustCompile(`[^\p{L}\p{N}]+`)

// FromName builds a stable slug such as "Noor Shop" -> "NOOR-SHOP".
func FromName(name string) string {
	words := strings.Fields(strings.TrimSpace(name))
	parts := make([]string, 0, len(words))
	for _, w := range words {
		clean := nonAlnum.ReplaceAllString(w, "")
		if clean == "" {
			continue
		}
		parts = append(parts, strings.ToUpper(clean))
	}
	if len(parts) == 0 {
		return "COMP"
	}
	return strings.Join(parts, "-")
}

// Resolve returns the stored company code or derives one from the display name.
func Resolve(rec map[string]any) string {
	if rec == nil {
		return ""
	}
	if code := strings.TrimSpace(conv.AsString(rec["code"])); code != "" {
		return code
	}
	return FromName(conv.AsString(rec["name"]))
}
