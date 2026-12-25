// Package mailmarkup turns the few marks a person may write in the message of a
// mail into HTML and into plain text: paragraphs, **bold**, *italic*, headings
// that start with "# " or "## ", lists whose lines start with "- " or "1. ",
// and links written [text](https://…) or as a bare address.
//
// Nothing else has a meaning. Every other character reaches the reader as it
// was typed, escaped, so no HTML of the writer's is ever sent, and a link goes
// to an http or https address or is not a link.
package mailmarkup

import (
	"html/template"
	"net/url"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxAddress is the longest address a link may go to.
const MaxAddress = 2000

// lineHeight is one line of the message in a mail, in pixels: an empty line
// between two paragraphs is as high as it was before messages had marks.
const lineHeight = 24

// maxGap is how many empty lines between two blocks are kept.
const maxGap = 4

type kind uint8

const (
	paragraph kind = iota
	heading
	subheading
	bullets
	numbers
)

// span is a run of words written one way. A line break inside a paragraph or a
// list item is a span of its own.
type span struct {
	text         string
	href         string
	bold, italic bool
	// bare marks an address that was typed as it is: its words are the address.
	bare bool
	br   bool
}

type block struct {
	kind kind
	// gap is the number of empty lines before the block.
	gap int
	// parts are the items of a list; anything else has one.
	parts [][]span
	// first is the number of the first item of a numbered list.
	first int
}

// Document is a message that was read once and can be rendered for many
// readers.
type Document struct{ blocks []block }

// Link is an address a message links to and the words that carry it; a bare
// address has none.
type Link struct{ URL, Text string }

// Options say how a document is rendered for one reader.
type Options struct {
	// Words changes the words the reader sees, such as putting their name in.
	// It gets the text as it was written and its result is escaped. It is not
	// asked about an address.
	Words func(string) string
	// Href changes where a link of the HTML goes. The plain text keeps the
	// address as it was written.
	Href func(string) string
	// LinkColor is the CSS color of links, such as "#2563eb".
	LinkColor string
}

// Rendered is a message for one reader.
type Rendered struct {
	HTML template.HTML
	Text string
}

// Address reports whether s is a web address a link may go to.
func Address(s string) bool {
	if s == "" || len(s) > MaxAddress {
		return false
	}
	for _, r := range s {
		if r <= ' ' || r == 0x7f || r == utf8.RuneError || strings.ContainsRune("<>\"\\`", r) {
			return false
		}
	}
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != ""
}

// Parse reads a message.
func Parse(source string) Document {
	var (
		doc  Document
		open *block
		gap  int
	)
	start := func(k kind, first int) *block {
		doc.blocks = append(doc.blocks, block{kind: k, gap: min(gap, maxGap), first: first})
		gap = 0
		return &doc.blocks[len(doc.blocks)-1]
	}
	for _, raw := range strings.Split(clean(source), "\n") {
		line := strings.TrimRight(raw, " \t")
		if line == "" {
			if len(doc.blocks) > 0 {
				gap++
			}
			open = nil
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " \t"))
		body := line[indent:]
		switch {
		case strings.HasPrefix(line, "# ") || strings.HasPrefix(line, "## "):
			k, rest := heading, line[2:]
			if line[1] == '#' {
				k, rest = subheading, line[3:]
			}
			if rest = strings.TrimSpace(rest); rest != "" {
				b := start(k, 0)
				b.parts = [][]span{inline(rest, span{}, nil)}
				open = nil
				continue
			}
		case indent <= 3 && (strings.HasPrefix(body, "- ") || strings.HasPrefix(body, "* ")) && strings.TrimSpace(body[2:]) != "":
			if open == nil || open.kind != bullets {
				open = start(bullets, 0)
			}
			open.parts = append(open.parts, inline(strings.TrimSpace(body[2:]), span{}, nil))
			continue
		case indent <= 3:
			if n, rest, ok := numbered(body); ok && (open == nil || open.kind == numbers || open.kind == bullets || n == 1) {
				if open == nil || open.kind != numbers {
					open = start(numbers, n)
				}
				open.parts = append(open.parts, inline(rest, span{}, nil))
				continue
			}
		}
		if open != nil && open.kind != paragraph && indent >= 2 {
			last := len(open.parts) - 1
			open.parts[last] = inline(body, span{}, append(open.parts[last], span{br: true}))
			continue
		}
		if open == nil || open.kind != paragraph {
			open = start(paragraph, 0)
			open.parts = [][]span{nil}
		} else {
			open.parts[0] = append(open.parts[0], span{br: true})
		}
		open.parts[0] = inline(line, span{}, open.parts[0])
	}
	return doc
}

// clean gives every line one ending and drops what no reader can see.
func clean(source string) string {
	source = strings.ToValidUTF8(source, "\uFFFD")
	source = strings.NewReplacer("\r\n", "\n", "\r", "\n", "\u2028", "\n", "\u2029", "\n").Replace(source)
	return strings.Map(func(r rune) rune {
		if (r < ' ' && r != '\n' && r != '\t') || r == 0x7f {
			return -1
		}
		return r
	}, source)
}

// numbered reads "12. words" or "12) words".
func numbered(line string) (n int, rest string, ok bool) {
	digits := 0
	for digits < len(line) && digits < 4 && line[digits] >= '0' && line[digits] <= '9' {
		digits++
	}
	if digits == 0 || digits > 3 || len(line) < digits+3 || (line[digits] != '.' && line[digits] != ')') || line[digits+1] != ' ' {
		return 0, "", false
	}
	rest = strings.TrimSpace(line[digits+2:])
	n, err := strconv.Atoi(line[:digits])
	return n, rest, err == nil && rest != ""
}

// inline reads the marks inside one line and adds its spans to out. in is how
// the words around it are written.
func inline(s string, in span, out []span) []span {
	var words strings.Builder
	flush := func() {
		if words.Len() > 0 {
			piece := in
			piece.text = words.String()
			out = append(out, piece)
			words.Reset()
		}
	}
	for i := 0; i < len(s); {
		switch c := s[i]; {
		case c == '[' && in.href == "":
			if label, target, end, ok := linkAt(s, i); ok {
				flush()
				inner := in
				inner.href = target
				out = inline(label, inner, out)
				i = end
				continue
			}
		case c == '*':
			run := i
			for run < len(s) && s[run] == '*' {
				run++
			}
			if stars, end, ok := emphasisAt(s, i, run, in); ok {
				flush()
				inner := in
				inner.bold = in.bold || stars == 2
				inner.italic = in.italic || stars == 1
				out = inline(s[i+stars:end-stars], inner, out)
				i = end
				continue
			}
			words.WriteString(s[i:run])
			i = run
			continue
		case c == 'h' && in.href == "" && !wordBefore(s, i):
			if target, end, ok := addressAt(s, i); ok {
				flush()
				piece := in
				piece.text, piece.href, piece.bare = target, target, true
				out = append(out, piece)
				i = end
				continue
			}
		}
		words.WriteByte(s[i])
		i++
	}
	flush()
	return out
}

// emphasisAt reads **bold** or *italic* whose opening stars are s[i:run]. It
// returns how many stars stand on each side and where the closing ones end.
// Stars that touch a word on the outside, or a space on the inside, are stars:
// "5*3*2" and "2 * 3" stay as they are.
func emphasisAt(s string, i, run int, in span) (stars, end int, ok bool) {
	switch n := run - i; {
	case n >= 2 && n <= 3 && !in.bold:
		stars = 2
	case n == 1 && !in.italic:
		stars = 1
	default:
		return 0, 0, false
	}
	if run >= len(s) || isSpace(s[run]) || wordBefore(s, i) {
		return 0, 0, false
	}
	for j := run; j < len(s); j++ {
		if s[j] != '*' {
			continue
		}
		last := j
		for last < len(s) && s[last] == '*' {
			last++
		}
		// The closing stars are the last of their run: in "*a **b***" two of
		// the three close the bold inside.
		closes := last-j >= 2
		if stars == 1 {
			closes = (last-j)%2 == 1
		}
		if closes && !isSpace(s[j-1]) && !wordAfter(s, last) && last-stars > i+stars {
			return stars, last, true
		}
		j = last - 1
	}
	return 0, 0, false
}

// linkAt reads [words](address) at s[i]. Anything that is not exactly that,
// with an address a link may go to, stays text.
func linkAt(s string, i int) (label, target string, end int, ok bool) {
	closing := strings.IndexByte(s[i+1:], ']')
	if closing < 1 {
		return "", "", 0, false
	}
	closing += i + 1
	label = strings.TrimSpace(s[i+1 : closing])
	if label == "" || strings.ContainsRune(label, '[') || closing+1 >= len(s) || s[closing+1] != '(' {
		return "", "", 0, false
	}
	depth := 0
	for k := closing + 1; k < len(s) && k <= closing+2+MaxAddress; k++ {
		switch s[k] {
		case '(':
			depth++
		case ')':
			depth--
		}
		if depth > 0 {
			continue
		}
		target = s[closing+2 : k]
		return label, target, k + 1, Address(target)
	}
	return "", "", 0, false
}

// addressAt reads an address typed as it is at s[i]. What usually ends a
// sentence, or closes a bracket that was opened before the address, is not part
// of it.
func addressAt(s string, i int) (target string, end int, ok bool) {
	rest := s[i:]
	if !strings.HasPrefix(rest, "https://") && !strings.HasPrefix(rest, "http://") {
		return "", 0, false
	}
	stop := strings.IndexAny(rest, " \t<>\"`*")
	if stop < 0 {
		stop = len(rest)
	}
	target = rest[:stop]
	for target != "" {
		last := target[len(target)-1]
		if strings.IndexByte(".,;:!?'", last) < 0 &&
			(last != ')' || strings.Count(target, ")") <= strings.Count(target, "(")) &&
			(last != ']' || strings.Count(target, "]") <= strings.Count(target, "[")) &&
			(last != '}' || strings.Count(target, "}") <= strings.Count(target, "{")) {
			break
		}
		target = target[:len(target)-1]
	}
	return target, i + len(target), Address(target)
}

func isSpace(c byte) bool { return c == ' ' || c == '\t' }

// unspaced are the scripts that write words without spaces between them, where
// a mark may stand right against a letter.
var unspaced = []*unicode.RangeTable{unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Thai, unicode.Lao, unicode.Khmer, unicode.Myanmar}

func isWord(r rune) bool {
	return (unicode.IsLetter(r) || unicode.IsDigit(r)) && !unicode.In(r, unspaced...)
}

func wordBefore(s string, i int) bool {
	r, _ := utf8.DecodeLastRuneInString(s[:i])
	return i > 0 && isWord(r)
}

func wordAfter(s string, i int) bool {
	r, _ := utf8.DecodeRuneInString(s[i:])
	return i < len(s) && isWord(r)
}

// Links are the addresses the message links to, each once, in the order they
// come.
func (d Document) Links() []Link {
	var out []Link
	seen := map[string]bool{}
	for _, b := range d.blocks {
		for _, part := range b.parts {
			for i, s := range part {
				if s.href == "" || seen[s.href] {
					continue
				}
				seen[s.href] = true
				link := Link{URL: s.href}
				for _, word := range part[i:] {
					if word.href != s.href || word.bare {
						break
					}
					link.Text += word.text
				}
				out = append(out, link)
			}
		}
	}
	return out
}
