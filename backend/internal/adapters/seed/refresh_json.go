package seed

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/big"
	"strings"
	"time"
)

// refreshDoc is a JSON-array seed file as written: the bytes around its rows
// and each row's own bytes, so a refresh rewrites only the rows it changes
// and leaves the file's layout alone.
type refreshDoc struct {
	original []byte
	open     []byte // after '[' up to the first row
	sep      []byte // between two rows, comma included
	close    []byte // after the last row to the end of the file
	rows     []*refreshRow
}

// refreshRow is one object of a seed file: its keys in file order, each
// value's bytes as written and decoded, and the whitespace it uses.
type refreshRow struct {
	raw      []byte
	keys     []string
	rawVals  map[string][]byte
	values   map[string]any
	firstSep string // between '{' and the first key
	entrySep string // after each comma
	kvSep    string // between a key and its value
	closeWS  string // before '}'
	changed  bool
}

func parseRefreshDoc(data []byte) (*refreshDoc, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if d, ok := tok.(json.Delim); !ok || d != '[' {
		return nil, fmt.Errorf("not a JSON array")
	}
	doc := &refreshDoc{original: data}
	prevEnd := int(dec.InputOffset())
	for dec.More() {
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return nil, err
		}
		end := int(dec.InputOffset())
		begin := end - len(raw)
		gap := data[prevEnd:begin]
		switch {
		case len(doc.rows) == 0:
			doc.open = gap
		case doc.sep == nil:
			doc.sep = gap
		}
		row, err := parseRefreshRow(data[begin:end])
		if err != nil {
			return nil, fmt.Errorf("row %d: %w", len(doc.rows), err)
		}
		doc.rows = append(doc.rows, row)
		prevEnd = end
	}
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	if len(doc.rows) > 0 {
		doc.close = data[prevEnd:]
	}
	if doc.sep == nil && len(doc.open) > 0 {
		doc.sep = append([]byte{','}, doc.open...)
	}
	return doc, nil
}

func isJSONSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r'
}

func parseRefreshRow(raw []byte) (*refreshRow, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return nil, fmt.Errorf("not a JSON object")
	}
	row := &refreshRow{raw: raw, rawVals: map[string][]byte{}, values: map[string]any{}}
	pos := int(dec.InputOffset())
	for i := 0; dec.More(); i++ {
		keyStart := pos
		for keyStart < len(raw) && (isJSONSpace(raw[keyStart]) || raw[keyStart] == ',') {
			keyStart++
		}
		gap := string(raw[pos:keyStart])
		keyTok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, _ := keyTok.(string)
		keyEnd := int(dec.InputOffset())
		var val json.RawMessage
		if err := dec.Decode(&val); err != nil {
			return nil, err
		}
		valEnd := int(dec.InputOffset())
		valStart := valEnd - len(val)
		if _, dup := row.rawVals[key]; dup {
			return nil, fmt.Errorf("duplicate key %q", key)
		}
		switch i {
		case 0:
			row.firstSep = gap
			row.kvSep = string(raw[keyEnd:valStart])
		case 1:
			row.entrySep = strings.TrimPrefix(strings.TrimLeft(gap, " \t\r\n"), ",")
		}
		decoded, err := decodeRefreshValue(val)
		if err != nil {
			return nil, err
		}
		row.keys = append(row.keys, key)
		row.rawVals[key] = val
		row.values[key] = decoded
		pos = valEnd
	}
	row.closeWS = string(raw[pos : len(raw)-1])
	if row.entrySep == "" {
		row.entrySep = row.firstSep
	}
	if row.kvSep == "" && len(row.keys) == 0 {
		row.kvSep = ": "
	}
	return row, nil
}

func decodeRefreshValue(raw []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	return v, nil
}

// expanded is true for a row written one key per line.
func (r *refreshRow) expanded() bool {
	return strings.Contains(r.firstSep, "\n")
}

// keyIndent is the whitespace a key starts its line with.
func (r *refreshRow) keyIndent() string {
	if i := strings.LastIndex(r.entrySep, "\n"); i >= 0 {
		return r.entrySep[i+1:]
	}
	return ""
}

func (r *refreshRow) has(key string) bool {
	_, ok := r.rawVals[key]
	return ok
}

// set gives key the value v, appending the key when the row lacks it.
func (r *refreshRow) set(key string, v any) {
	if !r.has(key) {
		r.keys = append(r.keys, key)
	}
	r.rawVals[key] = formatRefreshValue(v, r.expanded(), r.keyIndent())
	r.values[key] = v
	r.changed = true
}

func (r *refreshRow) remove(key string) {
	if !r.has(key) {
		return
	}
	delete(r.rawVals, key)
	delete(r.values, key)
	keys := r.keys[:0]
	for _, k := range r.keys {
		if k != key {
			keys = append(keys, k)
		}
	}
	r.keys = keys
	r.changed = true
}

func (r *refreshRow) render() []byte {
	if !r.changed {
		return r.raw
	}
	var b bytes.Buffer
	b.WriteByte('{')
	for i, k := range r.keys {
		if i == 0 {
			b.WriteString(r.firstSep)
		} else {
			b.WriteByte(',')
			b.WriteString(r.entrySep)
		}
		quoted, _ := json.Marshal(k)
		b.Write(quoted)
		b.WriteString(r.kvSep)
		b.Write(r.rawVals[k])
	}
	b.WriteString(r.closeWS)
	b.WriteByte('}')
	return b.Bytes()
}

// newRow is an empty row written in the style of template.
func newRefreshRow(template *refreshRow) *refreshRow {
	row := &refreshRow{rawVals: map[string][]byte{}, values: map[string]any{}, changed: true}
	if template == nil {
		row.firstSep, row.entrySep, row.kvSep, row.closeWS = "\n    ", "\n    ", ": ", "\n  "
		return row
	}
	row.firstSep, row.entrySep, row.kvSep, row.closeWS = template.firstSep, template.entrySep, template.kvSep, template.closeWS
	return row
}

func (d *refreshDoc) render() []byte {
	trailing := ""
	if bytes.HasSuffix(d.original, []byte("\n")) {
		trailing = "\n"
	}
	if len(d.rows) == 0 {
		return []byte("[]" + trailing)
	}
	open, sep, closing := d.open, d.sep, d.close
	if open == nil {
		open, sep, closing = []byte("\n  "), []byte(",\n  "), []byte("\n]"+trailing)
	}
	var b bytes.Buffer
	b.WriteByte('[')
	b.Write(open)
	for i, row := range d.rows {
		if i > 0 {
			b.Write(sep)
		}
		b.Write(row.render())
	}
	b.Write(closing)
	return b.Bytes()
}

// formatRefreshValue encodes v as a seed file writes it: HTML left
// unescaped, and nested objects and arrays one entry per line in an expanded
// row, indented below the key.
func formatRefreshValue(v any, expanded bool, indent string) []byte {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return []byte("null")
	}
	compact := bytes.TrimRight(b.Bytes(), "\n")
	if !expanded || len(compact) < 3 || (compact[0] != '{' && compact[0] != '[') {
		return compact
	}
	var out bytes.Buffer
	if err := json.Indent(&out, compact, indent, "  "); err != nil {
		return compact
	}
	return out.Bytes()
}

// normalizeRefreshNumbers rewrites PostgreSQL numerics the way the seed files
// write them: "600.00" as 600.0, "0.50" as 0.5.
func normalizeRefreshNumbers(v any) any {
	switch x := v.(type) {
	case json.Number:
		s := x.String()
		if strings.ContainsAny(s, "eE") || !strings.Contains(s, ".") {
			return x
		}
		s = strings.TrimRight(s, "0")
		if strings.HasSuffix(s, ".") {
			s += "0"
		}
		return json.Number(s)
	case map[string]any:
		for k, e := range x {
			x[k] = normalizeRefreshNumbers(e)
		}
		return x
	case []any:
		for i, e := range x {
			x[i] = normalizeRefreshNumbers(e)
		}
		return x
	}
	return v
}

var refreshTimeLayouts = []string{
	time.RFC3339Nano,
	"2006-01-02T15:04:05.999999999Z07",
	"2006-01-02 15:04:05.999999999Z07:00",
	"2006-01-02 15:04:05.999999999Z07",
	"2006-01-02T15:04:05.999999999",
	"2006-01-02 15:04:05.999999999",
	"2006-01-02",
}

func parseRefreshTime(s string) (time.Time, bool) {
	if len(s) < 10 || s[4] != '-' || s[7] != '-' {
		return time.Time{}, false
	}
	for _, layout := range refreshTimeLayouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

func refreshRat(v any) (*big.Rat, bool) {
	var s string
	switch x := v.(type) {
	case json.Number:
		s = x.String()
	case string:
		s = strings.TrimSpace(x)
	default:
		return nil, false
	}
	r, ok := new(big.Rat).SetString(s)
	return r, ok
}

// refreshValuesEqual compares two decoded JSON values by meaning: numbers by
// value whatever their scale or quoting, timestamps by instant whatever
// their zone or layout, and objects key by key.
func refreshValuesEqual(a, b any) bool {
	switch x := a.(type) {
	case nil:
		return b == nil
	case bool:
		y, ok := b.(bool)
		return ok && x == y
	case json.Number, string:
		if xs, ok := a.(string); ok {
			if ys, ok := b.(string); ok {
				if xs == ys {
					return true
				}
				tx, okx := parseRefreshTime(xs)
				ty, oky := parseRefreshTime(ys)
				return okx && oky && tx.Equal(ty)
			}
		}
		rx, okx := refreshRat(a)
		ry, oky := refreshRat(b)
		return okx && oky && rx.Cmp(ry) == 0
	case map[string]any:
		y, ok := b.(map[string]any)
		if !ok {
			return false
		}
		for k, v := range x {
			if !refreshValuesEqual(v, y[k]) {
				return false
			}
		}
		for k, v := range y {
			if _, seen := x[k]; !seen && v != nil {
				return false
			}
		}
		return true
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for i := range x {
			if !refreshValuesEqual(x[i], y[i]) {
				return false
			}
		}
		return true
	}
	return false
}

func isEmptyRefreshValue(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return x == ""
	case []any:
		return len(x) == 0
	case map[string]any:
		return len(x) == 0
	}
	return false
}

func refreshKeyString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case json.Number:
		return x.String()
	case nil:
		return ""
	}
	return fmt.Sprint(v)
}
