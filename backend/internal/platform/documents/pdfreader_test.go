package documents

import (
	"bytes"
	"compress/zlib"
	"encoding/hex"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf16"
)

var (
	objectRe  = regexp.MustCompile(`(?s)(\d+) 0 obj\n(.*?)\nendobj\n`)
	fontRefRe = regexp.MustCompile(`/(F\d+) (\d+) 0 R`)
	bfcharRe  = regexp.MustCompile(`<([0-9A-F]{4})> <([0-9A-F]*)>`)
	contentRe = regexp.MustCompile(`/(F\d+) [\d.]+ Tf|<FEFF([0-9A-F]*)>>> BDC|(EMC)|<([0-9A-F]{4})>`)
)

// readPages reads a PDF of this package back: the text of each page, a line for
// each row of it, letters in reading order. A piece drawn right to left is
// turned round, as a reader does.
func readPages(t *testing.T, data []byte) []string {
	t.Helper()
	objects := map[int]string{}
	for _, m := range objectRe.FindAllSubmatch(data, -1) {
		n, _ := strconv.Atoi(string(m[1]))
		objects[n] = string(m[2])
	}
	ref := func(object, key string) int {
		m := regexp.MustCompile(key + ` (\d+) 0 R`).FindStringSubmatch(object)
		if m == nil {
			t.Fatalf("no %s in %.80s", key, object)
		}
		n, _ := strconv.Atoi(m[1])
		return n
	}
	fonts := map[string]map[string]string{}
	var pages []string
	for n := 1; n <= len(objects); n++ {
		page := objects[n]
		if !strings.HasPrefix(page, "<</Type /Page ") {
			continue
		}
		for _, m := range fontRefRe.FindAllStringSubmatch(objects[ref(page, "/Resources")], -1) {
			if fonts[m[1]] != nil {
				continue
			}
			number, _ := strconv.Atoi(m[2])
			glyphs := map[string]string{}
			for _, c := range bfcharRe.FindAllStringSubmatch(inflate(t, objects[ref(objects[number], "/ToUnicode")]), -1) {
				glyphs[c[1]] = fromUTF16(t, c[2])
			}
			fonts[m[1]] = glyphs
		}
		pages = append(pages, pageText(t, inflate(t, objects[ref(page, "/Contents")]), fonts))
	}
	return pages
}

func pageText(t *testing.T, content string, fonts map[string]map[string]string) string {
	var out strings.Builder
	var font string
	var run, pieces []string
	stood := false // the text of the glyphs was written beside them
	flushLine := func() {
		// Pieces of a right-to-left line are drawn last first.
		rtl := false
		for _, p := range pieces {
			rtl = rtl || isArabic(p)
		}
		if rtl && (isArabic(pieces[len(pieces)-1]) || !isLatin(pieces[0])) {
			slices.Reverse(pieces)
		}
		out.WriteString(strings.Join(pieces, "") + "\n")
		pieces = nil
	}
	flushRun := func() {
		text := strings.Join(run, "")
		if isArabic(text) {
			slices.Reverse(run)
			text = strings.Join(run, "")
		}
		if text != "" {
			pieces = append(pieces, text)
		}
		run = nil
	}
	for _, block := range strings.Split(content, "BT\n")[1:] {
		for _, m := range contentRe.FindAllStringSubmatch(block, -1) {
			switch {
			case m[1] != "":
				flushRun()
				font = m[1]
			case m[3] != "":
				stood = false
			case m[4] != "":
				if !stood {
					run = append(run, fonts[font][m[4]])
				}
			default:
				stood = true
				run = append(run, fromUTF16(t, m[2]))
			}
		}
		flushRun()
		if len(pieces) > 0 {
			flushLine()
		}
	}
	return out.String()
}

func isArabic(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return r >= 0x600 && r <= 0x6ff && (r < 0x660 || r > 0x669) })
}

func isLatin(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return r >= 'A' && r <= 'z' })
}

func inflate(t *testing.T, object string) string {
	t.Helper()
	_, stream, ok := strings.Cut(object, ">>\nstream\n")
	if !ok {
		t.Fatalf("no stream in %.80s", object)
	}
	z, err := zlib.NewReader(bytes.NewReader([]byte(strings.TrimSuffix(stream, "\nendstream"))))
	if err != nil {
		t.Fatal(err)
	}
	text, err := io.ReadAll(z)
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

func fromUTF16(t *testing.T, digits string) string {
	t.Helper()
	raw, err := hex.DecodeString(digits)
	if err != nil {
		t.Fatal(err)
	}
	units := make([]uint16, len(raw)/2)
	for i := range units {
		units[i] = uint16(raw[2*i])<<8 | uint16(raw[2*i+1])
	}
	return string(utf16.Decode(units))
}
