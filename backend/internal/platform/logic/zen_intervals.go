package logic

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// ErrJDMIntervalTooLarge is returned for a decision document whose expressions
// would build an array the API cannot afford.
var ErrJDMIntervalTooLarge = errors.New("decision document builds an array from an interval that is too large")

// maxIntervalElements bounds an interval the engine turns into an array. The
// engine walks an interval passed to map, count, sum and the other array
// functions element by element in the API process, and cannot be interrupted:
// [1..30000000] there takes about 2 GB. An interval tested with in, or kept as
// a value, is never expanded and is not bounded.
const maxIntervalElements = 100_000

type zenToken struct {
	kind byte // 'i' identifier, 'n' number, 's' string, 'r' the .. operator, else the character
	text string
}

type zenFrame struct {
	open     byte // '(' call or group, '[' bracket, '{' brace or template
	call     bool
	arg      int
	start    int // index of the opening token
	interval bool
}

// zenKeywords are words a bracket may follow without being a call.
var zenKeywords = map[string]bool{"in": true, "not": true, "and": true, "or": true, "true": true, "false": true, "null": true}

// checkZenIntervals refuses an expression that expands an interval with
// bounds that are not number literals, or with more than
// maxIntervalElements elements, or once per element of another array.
func checkZenIntervals(expression string) error {
	if !strings.Contains(expression, "..") {
		return nil
	}
	tokens := lexZen(expression)
	var stack []zenFrame
	for i, tok := range tokens {
		switch tok.kind {
		case '(':
			call := i > 0 && tokens[i-1].kind == 'i' && !zenKeywords[tokens[i-1].text]
			stack = append(stack, zenFrame{open: '(', call: call, start: i})
		case '[', '{':
			stack = append(stack, zenFrame{open: tok.kind, start: i})
		case 'r':
			if len(stack) > 0 && !stack[len(stack)-1].call {
				stack[len(stack)-1].interval = true
			}
		case ',':
			if len(stack) > 0 {
				stack[len(stack)-1].arg++
			}
		case ')', ']', '}':
			if len(stack) == 0 {
				continue
			}
			top := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if top.interval && tok.kind != '}' {
				if err := checkExpandedInterval(tokens, top.start, i, stack); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// checkExpandedInterval checks the interval tokens[start..end] whose
// enclosing frames are outer.
func checkExpandedInterval(tokens []zenToken, start, end int, outer []zenFrame) error {
	if start > 0 && tokens[start-1].kind == 'i' && tokens[start-1].text == "in" {
		return nil
	}
	expanded, perElement := false, false
	for _, frame := range outer {
		if !frame.call {
			continue
		}
		if frame.arg == 0 {
			expanded = true
		} else {
			perElement = true
		}
	}
	if !expanded {
		return nil
	}
	text := zenTokensText(tokens[start : end+1])
	if perElement {
		return fmt.Errorf("%w: %s is expanded once per element of another array", ErrJDMIntervalTooLarge, text)
	}
	span, ok := intervalSpan(tokens[start+1 : end])
	if !ok {
		return fmt.Errorf("%w: %s must have number bounds", ErrJDMIntervalTooLarge, text)
	}
	if span > maxIntervalElements {
		return fmt.Errorf("%w: %s has more than %d elements", ErrJDMIntervalTooLarge, text, maxIntervalElements)
	}
	return nil
}

// intervalSpan reads "lo .. hi" where each bound is a number literal,
// optionally negative.
func intervalSpan(inner []zenToken) (float64, bool) {
	lo, rest, ok := zenNumberLiteral(inner)
	if !ok || len(rest) == 0 || rest[0].kind != 'r' {
		return 0, false
	}
	hi, rest, ok := zenNumberLiteral(rest[1:])
	if !ok || len(rest) != 0 {
		return 0, false
	}
	span := math.Abs(hi - lo)
	if math.IsNaN(span) || math.IsInf(span, 0) {
		return 0, false
	}
	return span, true
}

func zenNumberLiteral(tokens []zenToken) (float64, []zenToken, bool) {
	sign := 1.0
	if len(tokens) > 0 && tokens[0].kind == '-' {
		sign, tokens = -1, tokens[1:]
	}
	if len(tokens) == 0 || tokens[0].kind != 'n' {
		return 0, nil, false
	}
	value, err := strconv.ParseFloat(strings.ReplaceAll(tokens[0].text, "_", ""), 64)
	if err != nil {
		return 0, nil, false
	}
	return sign * value, tokens[1:], true
}

func zenTokensText(tokens []zenToken) string {
	var b strings.Builder
	for _, tok := range tokens {
		b.WriteString(tok.text)
	}
	return b.String()
}

// lexZen splits an expression into the tokens checkZenIntervals reads. A
// template string's ${...} parts are expressions and are lexed as such inside
// a '{' frame; its text and other strings are single tokens.
func lexZen(src string) []zenToken {
	var out []zenToken
	var templates []int // brace depth at which each open template's ${ began
	depth := 0
	for i := 0; i < len(src); {
		c := src[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			i++
		case c == '"' || c == '\'':
			j := skipQuoted(src, i+1, c)
			out = append(out, zenToken{kind: 's', text: src[i:j]})
			i = j
		case c == '`' || (c == '}' && len(templates) > 0 && templates[len(templates)-1] == depth):
			if c == '}' {
				templates = templates[:len(templates)-1]
				depth--
				out = append(out, zenToken{kind: '}', text: "}"})
			}
			j, interpolation := templateText(src, i+1)
			out = append(out, zenToken{kind: 's', text: src[i:j]})
			if interpolation {
				depth++
				templates = append(templates, depth)
				out = append(out, zenToken{kind: '{', text: "${"})
			}
			i = j
		case c == '.' && i+1 < len(src) && src[i+1] == '.':
			out = append(out, zenToken{kind: 'r', text: ".."})
			i += 2
		case c >= '0' && c <= '9':
			j := i
			for j < len(src) && (isDigit(src[j]) || src[j] == '_') {
				j++
			}
			if j+1 < len(src) && src[j] == '.' && isDigit(src[j+1]) {
				j++
				for j < len(src) && (isDigit(src[j]) || src[j] == '_') {
					j++
				}
			}
			if j < len(src) && (src[j] == 'e' || src[j] == 'E') {
				k := j + 1
				if k < len(src) && (src[k] == '+' || src[k] == '-') {
					k++
				}
				if k < len(src) && isDigit(src[k]) {
					for j = k; j < len(src) && isDigit(src[j]); j++ {
					}
				}
			}
			out = append(out, zenToken{kind: 'n', text: src[i:j]})
			i = j
		case isIdentStart(c):
			j := i + 1
			for j < len(src) && (isIdentStart(src[j]) || isDigit(src[j])) {
				j++
			}
			out = append(out, zenToken{kind: 'i', text: src[i:j]})
			i = j
		default:
			if c == '{' {
				depth++
			} else if c == '}' {
				depth--
			}
			out = append(out, zenToken{kind: c, text: string(c)})
			i++
		}
	}
	return out
}

// skipQuoted returns the index just past the string closed by quote.
func skipQuoted(src string, i int, quote byte) int {
	for i < len(src) {
		switch src[i] {
		case '\\':
			i += 2
		case quote:
			return i + 1
		default:
			i++
		}
	}
	return len(src)
}

// templateText returns the index just past a template's text: past its
// closing backtick, or past a ${ that starts an expression (interpolation).
func templateText(src string, i int) (next int, interpolation bool) {
	for i < len(src) {
		switch {
		case src[i] == '\\':
			i += 2
		case src[i] == '`':
			return i + 1, false
		case src[i] == '$' && i+1 < len(src) && src[i+1] == '{':
			return i + 2, true
		default:
			i++
		}
	}
	return len(src), false
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func isIdentStart(c byte) bool {
	return c == '_' || c == '$' || c == '#' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c >= 0x80
}
