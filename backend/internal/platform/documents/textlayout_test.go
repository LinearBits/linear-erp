package documents

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func setText(t *testing.T, text string, width float64) []line {
	t.Helper()
	set, err := newTypesetter()
	if err != nil {
		t.Fatal(err)
	}
	return set.layout(text, false, 10, width)
}

// drawn is the line's text in the order its glyphs are drawn, left to right.
func drawn(l line) string {
	var out strings.Builder
	for _, p := range l.pieces {
		for _, g := range p.glyphs {
			out.WriteString(string(g.text))
		}
	}
	return out.String()
}

func reversed(s string) string {
	runes := []rune(s)
	slices.Reverse(runes)
	return string(runes)
}

func TestArabicRunsRightToLeftAroundItsNumbers(t *testing.T) {
	for _, tc := range []struct{ text, want string }{
		{"Espresso 1 kg", "Espresso 1 kg"},
		{"قهوة", reversed("قهوة")},
		// The phrase runs from the right; the number inside it does not.
		{"قهوة 250 جم", reversed("جم") + " 250 " + reversed("قهوة")},
		// Inside a line of Latin the Arabic phrase keeps its own order.
		{"Charger شاحن 20 واط", "Charger " + reversed("واط") + " 20 " + reversed("شاحن")},
		{"شاحن USB 20", "USB 20 " + reversed("شاحن")},
	} {
		lines := setText(t, tc.text, 1000)
		if len(lines) != 1 {
			t.Fatalf("%q took %d lines", tc.text, len(lines))
		}
		if got := drawn(lines[0]); got != tc.want {
			t.Errorf("%q is drawn as %q, want %q", tc.text, got, tc.want)
		}
	}
}

// Letters take the form their place in the word needs, and lam and alef lean
// into each other.
func TestArabicLettersJoin(t *testing.T) {
	alone, joined := setText(t, "ع", 1000)[0], setText(t, "ععع", 1000)[0]
	forms := map[int]bool{}
	for _, l := range []line{alone, joined} {
		for _, g := range l.pieces[0].glyphs {
			if len(g.text) > 0 {
				forms[g.id] = true
			}
		}
	}
	if len(forms) != 4 {
		t.Errorf("ain has %d forms, want its isolated, initial, medial and final ones", len(forms))
	}
	shape := func(word, letter string) int {
		glyphs := setText(t, word, 1000)[0].pieces[0].glyphs
		return glyphs[slices.IndexFunc(glyphs, func(g glyph) bool { return string(g.text) == letter })].id
	}
	if shape("لا", "ل") == shape("لب", "ل") || shape("لا", "ا") == shape("با", "ا") {
		t.Error("lam-alef is drawn as two ordinary letters")
	}
}

func TestParagraphDirection(t *testing.T) {
	for text, rtl := range map[string]bool{"Net 30": false, "الدفع خلال 30": true, "30 يومًا": true, "2026": false, "Charger شاحن": false} {
		if got := setText(t, text, 1000)[0].rtl; got != rtl {
			t.Errorf("%q reads right to left = %v", text, got)
		}
	}
}

func TestLinesBreakInsideTheirWidth(t *testing.T) {
	const width = 60
	for _, text := range []string{
		"Paper cups, double wall, 8 oz, box of 500 with matching lids",
		"الدفع خلال 30 يومًا من تاريخ الفاتورة، وتضاف غرامة تأخير بنسبة 2% عن كل شهر",
		"https://example.com/a/very/long/address/without/any/blank/in/it/at/all",
		strings.Repeat("م", 200),
	} {
		lines := setText(t, text, width)
		if len(lines) < 2 {
			t.Fatalf("%q was not broken", text)
		}
		var whole strings.Builder
		for _, l := range lines {
			if l.width*10/1000 > width+0.01 {
				t.Errorf("line %q is %.1f wide", l.text, l.width*10/1000)
			}
			whole.WriteString(l.text)
		}
		if got := strings.ReplaceAll(whole.String(), " ", ""); got != strings.ReplaceAll(text, " ", "") {
			t.Errorf("breaking %q lost text: %q", text, got)
		}
	}
	if lines := setText(t, "one\n\ntwo", width); len(lines) != 3 {
		t.Errorf("a blank line is not kept: %d lines", len(lines))
	}
}

// A value cannot carry a mark that reorders what is around it.
func TestDirectionOverridesAreDropped(t *testing.T) {
	if got := drawn(setText(t, "INV-\u202e24\u202c", 1000)[0]); got != "INV-24" {
		t.Errorf("drawn as %q", got)
	}
}

func TestSubsetKeepsOnlyTheUsedOutlines(t *testing.T) {
	faces, err := loadTypefaces()
	if err != nil {
		t.Fatal(err)
	}
	face := faces.regular[0]
	eacute, _ := face.font.NominalGlyph('é')
	zed, _ := face.font.NominalGlyph('Z')
	data := face.subset(map[int]bool{int(eacute): true})
	if len(data) > len(face.tables["glyf"])/4 {
		t.Errorf("the subset is %d bytes", len(data))
	}
	part := &typeface{tables: map[string][]byte{}, longGlyphOffsets: 1}
	for i := range int(u16(data, 4)) {
		record := data[12+16*i:]
		part.tables[string(record[:4])] = data[u32(record, 8) : u32(record, 8)+u32(record, 12)]
	}
	if got, want := part.outline(int(eacute)), face.outline(int(eacute)); !slices.Equal(got[:len(want)], want) {
		t.Error("the used glyph's outline changed")
	}
	for _, p := range parts(face.outline(int(eacute))) {
		if len(part.outline(p)) == 0 {
			t.Errorf("glyph %d, a part of é, is missing", p)
		}
	}
	if len(part.outline(int(zed))) != 0 {
		t.Error("an unused outline is kept")
	}
}

// A paper is made while its reader waits, and a note may be one word of any
// length: the work grows with the text, not with its square.
func TestAVeryLongWordIsLaidOutInTime(t *testing.T) {
	set, err := newTypesetter()
	if err != nil {
		t.Fatal(err)
	}
	for name, letter := range map[string]string{"latin": "W", "arabic": "\u0645", "marks": "\u0301"} {
		text := "a" + strings.Repeat(letter, 40_000)
		start := time.Now()
		var got strings.Builder
		for _, l := range set.layout(text, false, 10, 250) {
			if l.width > 25_000 && name != "marks" {
				t.Fatalf("%s: a line is %v wide", name, l.width)
			}
			got.WriteString(l.text)
		}
		if took := time.Since(start); took > 5*time.Second {
			t.Errorf("%s: %d letters took %s", name, len(text), took)
		}
		if got.String() != text {
			t.Errorf("%s: letters were lost", name)
		}
	}
}
