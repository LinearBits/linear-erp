package documents

import (
	"bytes"
	"cmp"
	"compress/zlib"
	"encoding/hex"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
)

// Page is A4, in points.
const (
	pageWidth  = 595.28
	pageHeight = 841.89
)

// pdfWriter writes a PDF: pages of text, rules and pictures. The same document
// always gives the same bytes, so a kept copy can be compared.
type pdfWriter struct {
	objects [][]byte
	pages   []*bytes.Buffer
	page    *bytes.Buffer
	fonts   []*pdfFont
	images  []int
}

// pdfFont is a face the document uses and the glyphs it uses of it.
type pdfFont struct {
	face *typeface
	used map[int][]rune
}

// rgb is a colour, 0 to 1 in each part.
type rgb struct{ r, g, b float64 }

func (w *pdfWriter) newPage() {
	w.page = &bytes.Buffer{}
	w.pages = append(w.pages, w.page)
}

func num(v float64) string { return strconv.FormatFloat(math.Round(v*1000)/1000+0, 'f', -1, 64) }

// font is the resource name of a face, "F1" the first one used.
func (w *pdfWriter) font(face *typeface) (string, *pdfFont) {
	i := slices.IndexFunc(w.fonts, func(f *pdfFont) bool { return f.face == face })
	if i < 0 {
		i = len(w.fonts)
		w.fonts = append(w.fonts, &pdfFont{face: face, used: map[int][]rune{}})
	}
	return "F" + strconv.Itoa(i+1), w.fonts[i]
}

// text draws a laid-out line with its left end at x and its baseline y points
// from the top.
func (w *pdfWriter) text(l line, x, y, size float64, colour rgb) {
	if len(l.pieces) == 0 {
		return
	}
	fmt.Fprintf(w.page, "BT\n%s %s %s rg\n", num(colour.r), num(colour.g), num(colour.b))
	for _, p := range l.pieces {
		name, font := w.font(p.face)
		fmt.Fprintf(w.page, "/%s %s Tf\n1 0 0 1 %s %s Tm\n[", name, num(size), num(x), num(pageHeight-y))
		w.glyphs(p, font, size)
		w.page.WriteString("] TJ\n")
		x += p.width * size / 1000
	}
	w.page.WriteString("ET\n")
}

// glyphs writes a piece's glyphs into the open TJ array. A glyph says which
// text it stands for through its font. Where that is not so, because the glyph
// stands for another text elsewhere or is a part of a letter (its dots), the
// text is written beside it, so the paper is searched and copied as it reads.
func (w *pdfWriter) glyphs(p piece, font *pdfFont, size float64) {
	// drift is how far the pen is from where the next glyph belongs, in
	// thousandths; rise is the height glyphs are drawn at.
	drift, rise := 0.0, 0.0
	for _, g := range p.glyphs {
		known, seen := font.used[g.id]
		if !seen {
			font.used[g.id] = g.text
		}
		apart := len(g.text) == 0 || (seen && !slices.Equal(known, g.text))
		if apart {
			fmt.Fprintf(w.page, "] TJ\n/Span <</ActualText <%s>>> BDC\n[", utf16Hex(g.text, true))
		}
		if g.y != rise {
			rise = g.y
			fmt.Fprintf(w.page, "] TJ\n%s Ts\n[", num(rise*size/1000))
		}
		if move := drift + g.x; math.Abs(move) > 0.5 {
			w.page.WriteString(num(-move))
			drift -= move
		}
		fmt.Fprintf(w.page, "<%04X>", g.id)
		drift += g.advance - float64(p.face.advance(g.id))
		if apart {
			w.page.WriteString("] TJ\nEMC\n[")
		}
	}
	if rise != 0 {
		w.page.WriteString("] TJ\n0 Ts\n[")
	}
}

// rule draws a horizontal line y points from the top.
func (w *pdfWriter) rule(x1, x2, y, width float64, colour rgb) {
	fmt.Fprintf(w.page, "%s %s %s RG %s w %s %s m %s %s l S\n", num(colour.r), num(colour.g), num(colour.b), num(width),
		num(x1), num(pageHeight-y), num(x2), num(pageHeight-y))
}

// box draws a rectangle's outline with its top left corner at x, y.
func (w *pdfWriter) box(x, y, width, height float64, colour rgb) {
	fmt.Fprintf(w.page, "%s %s %s RG 0.8 w %s %s %s %s re S\n", num(colour.r), num(colour.g), num(colour.b),
		num(x), num(pageHeight-y-height), num(width), num(height))
}

// fill paints a rectangle with its top left corner at x, y.
func (w *pdfWriter) fill(x, y, width, height float64, colour rgb) {
	fmt.Fprintf(w.page, "%s %s %s rg %s %s %s %s re f\n", num(colour.r), num(colour.g), num(colour.b),
		num(x), num(pageHeight-y-height), num(width), num(height))
}

// image draws picture number i with its top left corner at x, y.
func (w *pdfWriter) image(i int, x, y, width, height float64) {
	fmt.Fprintf(w.page, "q %s 0 0 %s %s %s cm /I%d Do Q\n", num(width), num(height), num(x), num(pageHeight-y-height), i+1)
}

// add stores an object and returns its number.
func (w *pdfWriter) add(body []byte) int {
	w.objects = append(w.objects, body)
	return len(w.objects)
}

// addStream stores data compressed, with entries in its dictionary.
func (w *pdfWriter) addStream(entries string, data []byte) int {
	return w.addRaw(entries+" /Filter /FlateDecode", deflate(data))
}

func (w *pdfWriter) addRaw(entries string, data []byte) int {
	body := fmt.Appendf(nil, "<<%s /Length %d>>\nstream\n", entries, len(data))
	return w.add(append(append(body, data...), "\nendstream"...))
}

func deflate(data []byte) []byte {
	var buf bytes.Buffer
	z := zlib.NewWriter(&buf)
	_, _ = z.Write(data)
	_ = z.Close()
	return buf.Bytes()
}

// bytes closes the document and returns the file.
func (w *pdfWriter) bytes(title, author string) []byte {
	var resources strings.Builder
	resources.WriteString("<</Font <<")
	for i, f := range w.fonts {
		fmt.Fprintf(&resources, "/F%d %d 0 R ", i+1, w.addFont(f))
	}
	resources.WriteString(">> /XObject <<")
	for i, object := range w.images {
		fmt.Fprintf(&resources, "/I%d %d 0 R ", i+1, object)
	}
	resources.WriteString(">>>>")
	shared := w.add([]byte(resources.String()))
	parent := len(w.objects) + 2*len(w.pages) + 1
	var kids strings.Builder
	for _, page := range w.pages {
		content := w.addStream("", page.Bytes())
		fmt.Fprintf(&kids, "%d 0 R ", w.add(fmt.Appendf(nil,
			"<</Type /Page /Parent %d 0 R /MediaBox [0 0 %s %s] /Resources %d 0 R /Contents %d 0 R>>",
			parent, num(pageWidth), num(pageHeight), shared, content)))
	}
	w.add(fmt.Appendf(nil, "<</Type /Pages /Kids [%s] /Count %d>>", kids.String(), len(w.pages)))
	catalog := w.add(fmt.Appendf(nil, "<</Type /Catalog /Pages %d 0 R /ViewerPreferences <</DisplayDocTitle true>>>>", parent))
	info := w.add(fmt.Appendf(nil, "<</Title <%s> /Author <%s> /Producer (LinearBits)>>", utf16Hex([]rune(title), true), utf16Hex([]rune(author), true)))

	var out bytes.Buffer
	out.WriteString("%PDF-1.7\n%\xe2\xe3\xcf\xd3\n")
	offsets := make([]int, len(w.objects))
	for i, object := range w.objects {
		offsets[i] = out.Len()
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}
	start := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(offsets)+1)
	for _, offset := range offsets {
		fmt.Fprintf(&out, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&out, "trailer\n<</Size %d /Root %d 0 R /Info %d 0 R>>\nstartxref\n%d\n%%%%EOF\n", len(offsets)+1, catalog, info, start)
	return out.Bytes()
}

// addFont writes a face with the outlines the document uses, their widths, and
// which text each stands for.
func (w *pdfWriter) addFont(f *pdfFont) int {
	face := f.face
	glyphs := sortedKeys(f.used)
	used := map[int]bool{}
	var name uint32 = 2166136261
	for _, g := range glyphs {
		used[g] = true
		name = (name ^ uint32(g)) * 16777619 //nolint:gosec // a glyph number, for a name
	}
	// A part of a font is named with six letters of its own.
	tag := make([]byte, 6)
	for i := range tag {
		tag[i] = 'A' + byte(name%26) //nolint:gosec // below 26
		name /= 26
	}
	full := string(tag) + "+" + face.name
	data := face.subset(used)
	file := w.addStream(fmt.Sprintf("/Length1 %d", len(data)), data)
	weight, stem := 4, 80
	if face.bold {
		weight, stem = 4|1<<18, 140
	}
	descriptor := w.add(fmt.Appendf(nil,
		"<</Type /FontDescriptor /FontName /%s /Flags %d /FontBBox [%d %d %d %d] /ItalicAngle 0 /Ascent %d /Descent %d /CapHeight 714 /StemV %d /FontFile2 %d 0 R>>",
		full, weight, face.xMin, face.yMin, face.xMax, face.yMax, face.ascent, face.descent, stem, file))
	var widths strings.Builder
	for _, g := range glyphs {
		fmt.Fprintf(&widths, "%d [%d] ", g, face.advance(g))
	}
	descendant := w.add(fmt.Appendf(nil,
		"<</Type /Font /Subtype /CIDFontType2 /BaseFont /%s /CIDSystemInfo <</Registry (Adobe) /Ordering (Identity) /Supplement 0>> /FontDescriptor %d 0 R /DW 0 /W [%s] /CIDToGIDMap /Identity>>",
		full, descriptor, widths.String()))
	toUnicode := w.addStream("", toUnicodeMap(glyphs, f.used))
	return w.add(fmt.Appendf(nil,
		"<</Type /Font /Subtype /Type0 /BaseFont /%s /Encoding /Identity-H /DescendantFonts [%d 0 R] /ToUnicode %d 0 R>>", full, descendant, toUnicode))
}

func toUnicodeMap(glyphs []int, used map[int][]rune) []byte {
	var out bytes.Buffer
	out.WriteString("/CIDInit /ProcSet findresource begin\n12 dict begin\nbegincmap\n/CIDSystemInfo <</Registry (Adobe) /Ordering (UCS) /Supplement 0>> def\n" +
		"/CMapName /Adobe-Identity-UCS def\n/CMapType 2 def\n1 begincodespacerange\n<0000> <FFFF>\nendcodespacerange\n")
	named := slices.DeleteFunc(slices.Clone(glyphs), func(g int) bool { return len(used[g]) == 0 })
	for block := range slices.Chunk(named, 100) {
		fmt.Fprintf(&out, "%d beginbfchar\n", len(block))
		for _, g := range block {
			fmt.Fprintf(&out, "<%04X> <%s>\n", g, utf16Hex(used[g], false))
		}
		out.WriteString("endbfchar\n")
	}
	out.WriteString("endcmap\nCMapName currentdict /CMap defineresource pop\nend\nend\n")
	return out.Bytes()
}

func utf16Hex(text []rune, mark bool) string {
	var raw []byte
	if mark {
		raw = append(raw, 0xfe, 0xff)
	}
	for _, unit := range utf16.Encode(text) {
		raw = append(raw, byte(unit>>8), byte(unit)) //nolint:gosec // the two halves
	}
	return strings.ToUpper(hex.EncodeToString(raw))
}

func sortedKeys[K cmp.Ordered, V any](m map[K]V) []K { return slices.Sorted(maps.Keys(m)) }
