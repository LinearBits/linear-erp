package reportdoc

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/email"
)

const (
	// shownRows is how many rows of a table the email itself lists.
	shownRows = 50
	// fileRows bounds a CSV file, so a mail stays small enough to deliver.
	fileRows = 5000
	// utf8BOM tells spreadsheet programs the file is UTF-8.
	utf8BOM = "\uFEFF"
)

// Mail is the report as an email from company. The caller adds who asked for
// it and how to stop it.
func (d Document) Mail(company string) email.CompanyMail {
	m := email.CompanyMail{Company: company, Heading: d.Title, Intro: []string{d.Period}}
	if d.currency != "" {
		m.Intro[0] += ". Amounts are in " + d.currency + "."
	}
	for _, f := range d.facts {
		m.Details = append(m.Details, email.MailDetail{Label: f.label, Value: d.show(f.kind, f.value)})
	}
	if d.blank() {
		m.Outro = append([]string{d.empty}, d.notes...)
		return m
	}
	for _, t := range d.tables {
		shown := email.MailTable{Title: t.title}
		for _, c := range t.columns {
			shown.Columns = append(shown.Columns, email.MailColumn{Label: c.label, Numeric: c.kind != text})
		}
		for _, r := range t.rows[:min(len(t.rows), shownRows)] {
			shown.Rows = append(shown.Rows, d.mailRow(t, r))
		}
		if t.total != nil {
			shown.Rows = append(shown.Rows, d.mailRow(t, *t.total))
		}
		if len(t.rows) > shownRows {
			shown.Note = fmt.Sprintf("The first %d of %d rows. The attached file has the rest.", shownRows, len(t.rows))
		}
		m.Tables = append(m.Tables, shown)
	}
	m.Outro = slices.Clone(d.notes)
	for _, t := range d.tables {
		if len(t.rows) > fileRows {
			m.Outro = append(m.Outro, fmt.Sprintf("The attached file has the first %d of %d rows. Open the report in the app for all of them.", fileRows, len(t.rows)))
		}
	}
	return m
}

func (d Document) blank() bool {
	for _, t := range d.tables {
		if len(t.rows) > 0 {
			return false
		}
	}
	return true
}

func (d Document) mailRow(t table, r row) email.MailRow {
	out := email.MailRow{Strong: r.strong}
	for i, cell := range r.cells {
		out.Cells = append(out.Cells, d.show(t.columns[i].kind, cell))
	}
	return out
}

// show writes a value for people: "1,234.50".
func (d Document) show(k kind, value any) string {
	number, ok := value.(float64)
	if !ok {
		s, _ := value.(string)
		return s
	}
	plain := strings.TrimPrefix(d.plain(k, number), "-")
	whole, fraction, _ := strings.Cut(plain, ".")
	var b strings.Builder
	if strings.ContainsAny(plain, "123456789") && number < 0 {
		b.WriteByte('-')
	}
	for i, digit := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(digit)
	}
	if fraction != "" {
		b.WriteString("." + fraction)
	}
	return b.String()
}

// plain writes a number for a spreadsheet: "1234.50".
func (d Document) plain(k kind, number float64) string {
	if math.IsNaN(number) || math.IsInf(number, 0) {
		return ""
	}
	if k == amount {
		return strconv.FormatFloat(money.Round(number, d.decimals), 'f', d.decimals, 64)
	}
	return strconv.FormatFloat(math.Round(number*1e4)/1e4, 'f', -1, 64)
}

// Files are the document's tables as CSV files, one each, named after name.
func (d Document) Files(name string) ([]email.Attachment, error) {
	files := make([]email.Attachment, 0, len(d.tables))
	for _, t := range d.tables {
		if len(t.rows) == 0 {
			continue
		}
		var buf bytes.Buffer
		buf.WriteString(utf8BOM)
		w := csv.NewWriter(&buf)
		w.UseCRLF = true
		header := make([]string, 0, len(t.columns))
		for _, c := range t.columns {
			header = append(header, c.label)
		}
		if err := w.Write(header); err != nil {
			return nil, fmt.Errorf("reportdoc: write csv: %w", err)
		}
		rows := t.rows[:min(len(t.rows), fileRows)]
		if t.total != nil && len(rows) == len(t.rows) {
			rows = append(rows[:len(rows):len(rows)], *t.total)
		}
		for _, r := range rows {
			record := make([]string, 0, len(r.cells))
			for i, cell := range r.cells {
				if number, ok := cell.(float64); ok {
					record = append(record, d.plain(t.columns[i].kind, number))
					continue
				}
				s, _ := cell.(string)
				record = append(record, inert(s))
			}
			if err := w.Write(record); err != nil {
				return nil, fmt.Errorf("reportdoc: write csv: %w", err)
			}
		}
		w.Flush()
		if err := w.Error(); err != nil {
			return nil, fmt.Errorf("reportdoc: write csv: %w", err)
		}
		files = append(files, email.Attachment{
			Filename: slug(strings.TrimSpace(name+" "+t.title)) + ".csv", ContentType: "text/csv; charset=utf-8", Content: buf.Bytes(),
		})
	}
	return files, nil
}

// inert keeps a spreadsheet from running a name or a note as a formula.
func inert(s string) string {
	if trimmed := strings.TrimLeft(s, " \t\r\n"); trimmed != "" && strings.ContainsRune("=+-@", rune(trimmed[0])) {
		return "'" + s
	}
	return s
}

func slug(s string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !(r >= 'a' && r <= 'z') && !(r >= '0' && r <= '9')
	}), "-")
}
