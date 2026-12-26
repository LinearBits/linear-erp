package mailmarkup

import (
	"html"
	"html/template"
	"strconv"
	"strings"
)

// Render gives the message as HTML and as plain text.
func (d Document) Render(o Options) Rendered {
	words := o.Words
	if words == nil {
		words = func(s string) string { return s }
	}
	return Rendered{HTML: template.HTML(d.html(words, o)), Text: d.text(words)} //nolint:gosec // every word is escaped in htmlSpans
}

func (d Document) html(words func(string) string, o Options) string {
	var b strings.Builder
	for i, block := range d.blocks {
		top := "margin:" + strconv.Itoa(block.gap*lineHeight) + "px 0 0"
		if i == 0 {
			top = "margin:0"
		}
		switch block.kind {
		case heading:
			b.WriteString(`<h2 dir="auto" style="` + top + `;font-size:19px;font-weight:600;line-height:1.35">`)
			htmlSpans(&b, block.parts[0], words, o)
			b.WriteString("</h2>")
		case subheading:
			b.WriteString(`<h3 dir="auto" style="` + top + `;font-size:16px;font-weight:600;line-height:1.5">`)
			htmlSpans(&b, block.parts[0], words, o)
			b.WriteString("</h3>")
		case bullets, numbers:
			tag := "ul"
			if block.kind == numbers {
				tag = "ol"
			}
			b.WriteString("<" + tag)
			if block.kind == numbers && block.first != 1 {
				b.WriteString(` start="` + strconv.Itoa(block.first) + `"`)
			}
			b.WriteString(` style="` + top + `;padding:0 0 0 24px">`)
			for _, item := range block.parts {
				b.WriteString(`<li dir="auto" style="margin:0">`)
				htmlSpans(&b, item, words, o)
				b.WriteString("</li>")
			}
			b.WriteString("</" + tag + ">")
		default:
			b.WriteString(`<p dir="auto" style="` + top + `;white-space:pre-wrap">`)
			htmlSpans(&b, block.parts[0], words, o)
			b.WriteString("</p>")
		}
	}
	return b.String()
}

func htmlSpans(b *strings.Builder, spans []span, words func(string) string, o Options) {
	for i := 0; i < len(spans); i++ {
		s := spans[i]
		if s.br {
			b.WriteString("<br>")
			continue
		}
		if s.href == "" {
			htmlWords(b, s, words)
			continue
		}
		target := s.href
		if o.Href != nil {
			target = o.Href(target)
		}
		style := "text-decoration:underline"
		if color := cssColor(o.LinkColor); color != "" {
			style = "color:" + color + ";" + style
		}
		b.WriteString(`<a href="` + html.EscapeString(target) + `" style="` + style + `">`)
		i = eachOfLink(spans, i, func(word span) { htmlWords(b, word, words) })
		b.WriteString("</a>")
	}
}

// eachOfLink calls do for the spans of the link that starts at spans[i] and
// returns where its last one is. An address typed as it is is a link alone.
func eachOfLink(spans []span, i int, do func(span)) int {
	j := i
	for j < len(spans) && spans[j].href == spans[i].href && !spans[j].br && (j == i || (!spans[j].bare && !spans[i].bare)) {
		do(spans[j])
		j++
	}
	return j - 1
}

func htmlWords(b *strings.Builder, s span, words func(string) string) {
	text := s.text
	if !s.bare {
		text = words(text)
	}
	if s.bold {
		b.WriteString("<strong>")
	}
	if s.italic {
		b.WriteString("<em>")
	}
	b.WriteString(html.EscapeString(text))
	if s.italic {
		b.WriteString("</em>")
	}
	if s.bold {
		b.WriteString("</strong>")
	}
}

// cssColor lets a color through that is written as # and hexadecimal digits.
func cssColor(color string) string {
	if len(color) < 4 || len(color) > 9 || color[0] != '#' {
		return ""
	}
	for _, c := range color[1:] {
		if !strings.ContainsRune("0123456789abcdefABCDEF", c) {
			return ""
		}
	}
	return color
}

func (d Document) text(words func(string) string) string {
	var b strings.Builder
	for i, block := range d.blocks {
		if i > 0 {
			b.WriteString(strings.Repeat("\n", block.gap+1))
		}
		for n, part := range block.parts {
			if n > 0 {
				b.WriteByte('\n')
			}
			switch block.kind {
			case bullets:
				b.WriteString("- ")
			case numbers:
				b.WriteString(strconv.Itoa(block.first+n) + ". ")
			}
			textSpans(&b, part, words, block.kind == bullets || block.kind == numbers)
		}
	}
	return b.String()
}

func textSpans(b *strings.Builder, spans []span, words func(string) string, item bool) {
	for i := 0; i < len(spans); i++ {
		s := spans[i]
		switch {
		case s.br && item:
			b.WriteString("\n  ")
		case s.br:
			b.WriteByte('\n')
		case s.bare:
			b.WriteString(s.text)
		case s.href == "":
			b.WriteString(words(s.text))
		default:
			var label strings.Builder
			i = eachOfLink(spans, i, func(word span) { label.WriteString(words(word.text)) })
			if label.String() == s.href {
				b.WriteString(s.href)
			} else {
				b.WriteString(label.String() + " (" + s.href + ")")
			}
		}
	}
}
