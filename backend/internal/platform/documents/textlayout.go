package documents

import (
	"slices"
	"strings"
	"unicode"

	"github.com/go-text/typesetting/bidi"
	"github.com/go-text/typesetting/di"
	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/language"
	"github.com/go-text/typesetting/segmenter"
	"github.com/go-text/typesetting/shaping"
	"golang.org/x/image/math/fixed"
)

// typesetter turns text into placed glyphs: it finds each run's direction
// (Unicode bidirectional algorithm), joins and orders its letters with the
// font's own rules (HarfBuzz shaping), and breaks lines where the language
// allows.
type typesetter struct {
	faces  *typefaces
	opened map[*typeface]*font.Face
	shaper shaping.HarfbuzzShaper
	lines  segmenter.Segmenter
	bidi   bidi.Paragraph
}

func newTypesetter() (*typesetter, error) {
	faces, err := loadTypefaces()
	if err != nil {
		return nil, err
	}
	return &typesetter{faces: faces, opened: map[*typeface]*font.Face{}}, nil
}

// glyph is one placed glyph, in thousandths of the font size.
type glyph struct {
	id            int
	advance, x, y float64
	// text is what the glyph stands for; the other parts of a letter drawn from
	// several glyphs stand for nothing.
	text []rune
}

// piece is glyphs of one face in one direction that no line break divides.
type piece struct {
	face   *typeface
	level  bidi.Level
	glyphs []glyph
	width  float64
	// from and to are its place in the paragraph's text; space marks blanks,
	// which hang over the end of a line.
	from, to int
	space    bool
}

// line is a laid-out line in the order it is drawn, left to right.
type line struct {
	pieces []piece
	width  float64 // of the text, in thousandths of the font size
	text   string
	rtl    bool // the paragraph reads right to left
}

// layout breaks text into lines no wider than width (points) at size. Line
// feeds start a new paragraph; an empty one is an empty line.
func (t *typesetter) layout(text string, bold bool, size, width float64) []line {
	var out []line
	for _, paragraph := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		out = append(out, t.paragraph(cleanText(paragraph), bold, width*1000/size)...)
	}
	return out
}

// cleanText drops the controls a font has no picture for, and direction marks
// that would let one value reorder the text around it.
func cleanText(s string) []rune {
	return []rune(strings.Map(func(r rune) rune {
		switch {
		case r == '\t':
			return ' '
		case unicode.IsControl(r), r >= '\u202a' && r <= '\u202e', r >= '\u2066' && r <= '\u2069', r == '\ufeff':
			return -1
		}
		return r
	}, s))
}

func (t *typesetter) paragraph(text []rune, bold bool, width float64) []line {
	if len(text) == 0 {
		return []line{{}}
	}
	base := bidi.Level(0)
	if startsRightToLeft(text) {
		base = 1
	}
	p := &shapedParagraph{text: text, levels: t.levels(text, base), styles: t.styles(text, bold)}
	var lines []line
	var current []piece
	used := 0.0
	flush := func() {
		if len(current) > 0 {
			lines = append(lines, finishLine(current, text, base))
		}
		current, used = nil, 0
	}
	t.lines.Init(text)
	for words := t.lines.LineIterator(); words.Next(); {
		at, end := words.Line().Offset, words.Line().Offset+len(words.Line().Text)
		word, shaped := t.opening(p, at, end, width)
		wordWidth, blank := measure(word)
		if used+wordWidth-blank > width {
			flush()
		}
		// A word wider than a whole line breaks between its letters.
		for wordWidth-blank > width {
			cut := t.fitting(p, at, shaped, width)
			current = t.shape(p, at, cut)
			flush()
			at = cut
			word, shaped = t.opening(p, at, end, width)
			wordWidth, blank = measure(word)
		}
		current = append(current, word...)
		used += wordWidth
	}
	flush()
	return lines
}

// shapedParagraph is a paragraph with what was worked out for each character.
type shapedParagraph struct {
	text   []rune
	levels []bidi.Level
	styles []style
}

// style is the face and writing system a character is drawn in.
type style struct {
	face   *typeface
	script language.Script
}

// styles chooses each character's face. Digits, blanks and signs take the one
// of the letters before them (or after, at the start) when it has them.
func (t *typesetter) styles(text []rune, bold bool) []style {
	faces := t.faces.regular
	if bold {
		faces = t.faces.bold
	}
	pick := func(r rune) *typeface {
		for _, face := range faces {
			if face.has(r) {
				return face
			}
		}
		return faces[0]
	}
	shared := func(r rune) bool {
		script := language.LookupScript(r)
		return script == language.Common || script == language.Inherited
	}
	around := style{face: faces[0], script: language.Latin}
	if first := slices.IndexFunc(text, func(r rune) bool { return !shared(r) }); first >= 0 {
		around = style{face: pick(text[first]), script: language.LookupScript(text[first])}
	}
	out := make([]style, len(text))
	for i, r := range text {
		if !shared(r) {
			around = style{face: pick(r), script: language.LookupScript(r)}
		}
		out[i] = around
		if !around.face.has(r) {
			out[i].face = pick(r)
		}
	}
	return out
}

// fitting is the end of the longest start of the text between from and to that
// fits in width, and of at least one letter with its marks.
func (t *typesetter) fitting(p *shapedParagraph, from, to int, width float64) int {
	withMarks := func(end int) int {
		for end < to && unicode.Is(unicode.M, p.text[end]) {
			end++
		}
		return end
	}
	best := withMarks(from + 1)
	for low, high := best+1, to-1; low <= high; {
		middle := (low + high) / 2
		if w, _ := measure(t.shape(p, from, withMarks(middle))); w <= width {
			best, low = withMarks(middle), middle+1
		} else {
			high = middle - 1
		}
	}
	return best
}

// opening shapes the text between from and to, or only its start when that is
// already wider than width: a word of many lines is not shaped to its end again
// for each of them. The second result is where it stopped.
func (t *typesetter) opening(p *shapedParagraph, from, to int, width float64) ([]piece, int) {
	for length := 256; ; length *= 2 {
		stop := min(from+length, to)
		word := t.shape(p, from, stop)
		if w, blank := measure(word); stop == to || w-blank > width {
			return word, stop
		}
	}
}

// measure is the pieces' width, and how much of it is blanks at the end.
func measure(pieces []piece) (width, blank float64) {
	for _, p := range pieces {
		width += p.width
		if p.space {
			blank += p.width
		} else {
			blank = 0
		}
	}
	return width, blank
}

func (t *typesetter) levels(text []rune, base bidi.Level) []bidi.Level {
	direction := bidi.LeftToRight
	if base == 1 {
		direction = bidi.RightToLeft
	}
	runs := t.bidi.Segment(text, direction)
	levels := make([]bidi.Level, len(text))
	for i := range runs.NumRuns() {
		run := runs.Run(i)
		for at := run.Start; at < run.End; at++ {
			levels[at] = run.Level
		}
	}
	return levels
}

// startsRightToLeft reports whether the first letter is of a right-to-left
// script, which is how a paragraph's own direction is told.
func startsRightToLeft(text []rune) bool {
	for _, r := range text {
		if unicode.IsLetter(r) {
			return unicode.In(r, unicode.Arabic, unicode.Hebrew, unicode.Syriac, unicode.Thaana, unicode.Nko)
		}
	}
	return false
}

// shape turns part of the paragraph into pieces: one for each change of
// direction or face, and for blanks.
func (t *typesetter) shape(p *shapedParagraph, from, to int) []piece {
	var out []piece
	for at := from; at < to; {
		start := at
		for at++; at < to && p.levels[at] == p.levels[start] && p.styles[at] == p.styles[start] &&
			(p.text[at] == ' ') == (p.text[start] == ' '); at++ {
		}
		out = append(out, t.shapePiece(p, start, at))
	}
	return out
}

func (t *typeface) has(r rune) bool {
	_, ok := t.font.NominalGlyph(r)
	return ok
}

func (t *typesetter) shapePiece(p *shapedParagraph, from, to int) piece {
	out := piece{face: p.styles[from].face, level: p.levels[from], from: from, to: to, space: p.text[from] == ' '}
	open := t.opened[out.face]
	if open == nil {
		open = font.NewFace(out.face.font)
		t.opened[out.face] = open
	}
	direction := di.DirectionLTR
	if out.level%2 == 1 {
		direction = di.DirectionRTL
	}
	// Shaped at one unit of the font to the pixel, so widths come out exact at
	// any size.
	shaped := t.shaper.ShapeNoExtents(shaping.Input{
		Text: p.text, RunStart: from, RunEnd: to, Direction: direction, Face: open, Size: fixed.I(out.face.upem), Script: p.styles[from].script,
	})
	units := func(v fixed.Int26_6) float64 { return float64(v) / 64 * 1000 / float64(out.face.upem) }
	for _, g := range shaped.Glyphs {
		out.glyphs = append(out.glyphs, glyph{id: int(g.GlyphID), advance: units(g.Advance), x: units(g.XOffset), y: units(g.YOffset)})
		out.width += units(g.Advance)
	}
	// A letter drawn from several glyphs is stood for by the widest of them.
	for i := 0; i < len(shaped.Glyphs); {
		cluster, widest := shaped.Glyphs[i].TextIndex(), i
		runes := shaped.Glyphs[i].RunesCount()
		for ; i < len(shaped.Glyphs) && shaped.Glyphs[i].TextIndex() == cluster; i++ {
			if out.glyphs[i].advance > out.glyphs[widest].advance {
				widest = i
			}
		}
		out.glyphs[widest].text = p.text[cluster : cluster+runes]
	}
	return out
}

// finishLine puts a line's pieces in the order they are drawn: runs of a higher
// level are reversed inside those of a lower one (rule L2). Blanks at the end
// take the paragraph's direction and no room (rule L1).
func finishLine(pieces []piece, text []rune, base bidi.Level) line {
	out := line{rtl: base == 1}
	last := len(pieces)
	for last > 1 && pieces[last-1].space {
		last--
	}
	pieces = pieces[:last]
	out.text = string(text[pieces[0].from:pieces[last-1].to])
	highest := base
	for _, p := range pieces {
		out.width += p.width
		highest = max(highest, p.level)
	}
	for level := highest; level > 0; level-- {
		for i := 0; i < len(pieces); i++ {
			if pieces[i].level < level {
				continue
			}
			end := i
			for end < len(pieces) && pieces[end].level >= level {
				end++
			}
			slices.Reverse(pieces[i:end])
			i = end
		}
	}
	out.pieces = pieces
	return out
}
