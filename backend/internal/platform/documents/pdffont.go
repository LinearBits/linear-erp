package documents

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"sync"

	"github.com/go-text/typesetting/font"

	"github.com/LinearBits/linear-erp/assets/fonts"
)

// typeface is an embedded TrueType font: parsed for shaping, and its tables
// for writing the part of it a document uses.
type typeface struct {
	name   string
	bold   bool
	font   *font.Font
	tables map[string][]byte
	// upem is the font's units to the em; the rest are in thousandths of it.
	upem                                  int
	ascent, descent                       int
	xMin, yMin, xMax, yMax                int
	glyphs, longMetrics, longGlyphOffsets int
}

// typefaces are the faces of one weight, in the order they are tried: Noto
// Sans draws Latin, Greek and Cyrillic, Noto Naskh Arabic draws Arabic.
type typefaces struct{ regular, bold []*typeface }

var loadTypefaces = sync.OnceValues(func() (*typefaces, error) {
	var out typefaces
	for _, f := range []struct {
		name string
		bold bool
		data []byte
	}{
		{"NotoSans-Regular", false, fonts.NotoSansRegular},
		{"NotoNaskhArabic-Regular", false, fonts.NotoNaskhArabicRegular},
		{"NotoSans-Bold", true, fonts.NotoSansBold},
		{"NotoNaskhArabic-Bold", true, fonts.NotoNaskhArabicBold},
	} {
		face, err := parseTypeface(f.name, f.data)
		if err != nil {
			return nil, fmt.Errorf("font %s: %w", f.name, err)
		}
		face.bold = f.bold
		if f.bold {
			out.bold = append(out.bold, face)
		} else {
			out.regular = append(out.regular, face)
		}
	}
	return &out, nil
})

func parseTypeface(name string, data []byte) (*typeface, error) {
	parsed, err := font.ParseTTF(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	t := &typeface{name: name, font: parsed.Font, tables: map[string][]byte{}}
	if len(data) < 12 {
		return nil, errors.New("not a TrueType font")
	}
	for i := range int(u16(data, 4)) {
		record := data[12+16*i:]
		offset, length := int(u32(record, 8)), int(u32(record, 12))
		if offset+length > len(data) {
			return nil, errors.New("a table lies outside the file")
		}
		t.tables[string(record[:4])] = data[offset : offset+length]
	}
	for _, tag := range []string{"glyf", "head", "hhea", "hmtx", "loca", "maxp"} {
		if len(t.tables[tag]) == 0 {
			return nil, fmt.Errorf("no %s table", tag)
		}
	}
	head, hhea := t.tables["head"], t.tables["hhea"]
	t.upem = int(u16(head, 18))
	thousandths := func(table []byte, at int) int { return int(int16(u16(table, at))) * 1000 / t.upem } //nolint:gosec // a signed font unit
	t.xMin, t.yMin, t.xMax, t.yMax = thousandths(head, 36), thousandths(head, 38), thousandths(head, 40), thousandths(head, 42)
	t.ascent, t.descent = thousandths(hhea, 4), thousandths(hhea, 6)
	t.longGlyphOffsets = int(u16(head, 50))
	t.longMetrics = int(u16(hhea, 34))
	t.glyphs = int(u16(t.tables["maxp"], 4))
	return t, nil
}

func u16(b []byte, at int) uint16 { return binary.BigEndian.Uint16(b[at:]) }
func u32(b []byte, at int) uint32 { return binary.BigEndian.Uint32(b[at:]) }

// advance is a glyph's width in thousandths of the em.
func (t *typeface) advance(glyph int) int {
	return int(u16(t.tables["hmtx"], 4*min(glyph, t.longMetrics-1))) * 1000 / t.upem
}

func (t *typeface) outline(glyph int) []byte {
	loca := t.tables["loca"]
	var from, to int
	if t.longGlyphOffsets == 1 {
		from, to = int(u32(loca, 4*glyph)), int(u32(loca, 4*glyph+4))
	} else {
		from, to = 2*int(u16(loca, 2*glyph)), 2*int(u16(loca, 2*glyph+2))
	}
	return t.tables["glyf"][from:to]
}

// parts are the glyphs a composite glyph is drawn from.
func parts(outline []byte) []int {
	const wordArguments, hasScale, moreParts, hasXYScale, hasMatrix = 0x1, 0x8, 0x20, 0x40, 0x80
	if len(outline) < 10 || int16(u16(outline, 0)) >= 0 { //nolint:gosec // negative marks a composite
		return nil
	}
	var out []int
	for at := 10; ; {
		flags := u16(outline, at)
		out = append(out, int(u16(outline, at+2)))
		at += 6
		if flags&wordArguments != 0 {
			at += 2
		}
		switch {
		case flags&hasScale != 0:
			at += 2
		case flags&hasXYScale != 0:
			at += 4
		case flags&hasMatrix != 0:
			at += 8
		}
		if flags&moreParts == 0 {
			return out
		}
	}
}

// subset is the font with the outlines of the used glyphs only. Glyphs keep
// their numbers, so the text written with them stays valid.
func (t *typeface) subset(used map[int]bool) []byte {
	keep := map[int]bool{0: true}
	var add func(glyph int)
	add = func(glyph int) {
		if keep[glyph] && glyph != 0 {
			return
		}
		keep[glyph] = true
		for _, part := range parts(t.outline(glyph)) {
			add(part)
		}
	}
	for glyph := range used {
		add(glyph)
	}
	loca := make([]byte, 4*(t.glyphs+1))
	hmtx := bytes.Clone(t.tables["hmtx"])
	var glyf []byte
	for glyph := range t.glyphs {
		binary.BigEndian.PutUint32(loca[4*glyph:], uint32(len(glyf))) //nolint:gosec // below the font's own size
		if keep[glyph] {
			glyf = append(glyf, t.outline(glyph)...)
			for len(glyf)%4 != 0 {
				glyf = append(glyf, 0)
			}
		} else if glyph < t.longMetrics-1 {
			clear(hmtx[4*glyph : 4*glyph+4])
		}
	}
	binary.BigEndian.PutUint32(loca[4*t.glyphs:], uint32(len(glyf))) //nolint:gosec // below the font's own size
	head := bytes.Clone(t.tables["head"])
	binary.BigEndian.PutUint32(head[8:], 0)
	binary.BigEndian.PutUint16(head[50:], 1)
	tables := map[string][]byte{
		"glyf": glyf, "head": head, "hhea": t.tables["hhea"], "hmtx": hmtx, "loca": loca, "maxp": t.tables["maxp"],
	}
	for _, tag := range []string{"cvt ", "fpgm", "prep"} {
		if table := t.tables[tag]; len(table) > 0 {
			tables[tag] = table
		}
	}
	return writeSFNT(tables)
}

func writeSFNT(tables map[string][]byte) []byte {
	tags := sortedKeys(tables)
	power, exponent := 1, 0
	for power*2 <= len(tags) {
		power, exponent = power*2, exponent+1
	}
	out := binary.BigEndian.AppendUint32(nil, 0x00010000)
	for _, v := range []int{len(tags), 16 * power, exponent, 16 * (len(tags) - power)} {
		out = binary.BigEndian.AppendUint16(out, uint16(v)) //nolint:gosec // at most nine tables
	}
	offset := 12 + 16*len(tags)
	for _, tag := range tags {
		table := tables[tag]
		out = append(out, tag...)
		for _, v := range []uint32{checksum(table), uint32(offset), uint32(len(table))} { //nolint:gosec // below the font's own size
			out = binary.BigEndian.AppendUint32(out, v)
		}
		offset += (len(table) + 3) &^ 3
	}
	for _, tag := range tags {
		out = append(out, tables[tag]...)
		for len(out)%4 != 0 {
			out = append(out, 0)
		}
	}
	return out
}

func checksum(table []byte) uint32 {
	var sum uint32
	for at := 0; at < len(table); at += 4 {
		var word [4]byte
		copy(word[:], table[at:])
		sum += binary.BigEndian.Uint32(word[:])
	}
	return sum
}
