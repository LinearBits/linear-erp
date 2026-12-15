package http

import (
	"path/filepath"
	"strings"
	"unicode"
)

// SanitizeContentDispositionFilename returns a safe filename for use in
// Content-Disposition headers by removing or replacing characters that could
// break the header or enable injection (quotes, backslashes, newlines).
func SanitizeContentDispositionFilename(name string) string {
	var b strings.Builder
	for _, r := range name {
		switch r {
		case '"', '\\', '\r', '\n':
			continue
		default:
			if unicode.IsPrint(r) && r < 0x7f {
				b.WriteRune(r)
			}
		}
	}
	s := b.String()
	if len(s) > 255 {
		s = s[:255]
	}
	if s == "" {
		s = "download"
	}
	return s
}

// SafeFilenameForPath returns the filename for use in filepath.Join(base, filename).
// It rejects path traversal (".."), absolute paths, and path separators so that
// filepath.Join(base, SafeFilenameForPath(name)) cannot escape base.
func SafeFilenameForPath(name string) string {
	cleaned := filepath.Clean(name)
	if cleaned == "" || cleaned == "." || cleaned == ".." {
		return ""
	}
	// Reject if Clean produced something outside current dir (e.g. ".." or "/").
	if strings.Contains(cleaned, "..") || filepath.IsAbs(cleaned) {
		return ""
	}
	// Reject path separators so result is a single segment.
	if strings.ContainsRune(cleaned, filepath.Separator) {
		return ""
	}
	if len(cleaned) > 255 {
		cleaned = cleaned[:255]
	}
	return cleaned
}
