package email

import (
	"bytes"
	"fmt"
	"html/template"
	"strings"
)

// CompanyMail is a mail a company sends to its own customer or team: a ticket
// reply, a booking confirmation, a scheduled report. It carries the company's
// name instead of the platform's, and Render gives it as HTML and as text.
type CompanyMail struct {
	Company string
	Heading string
	// Intro comes before the details and Message; Outro after them.
	Intro   []string
	Details []MailDetail
	// Message is what a person wrote; its line breaks are kept.
	Message string
	// MessageHTML is Message as HTML that is safe to send as it is, such as
	// package mailmarkup renders. Without it Message is escaped.
	MessageHTML template.HTML
	Outro       []string
	Button      MailButton
	// ButtonVia is where the button of the HTML goes when that is an address
	// which counts the click and sends the reader on to Button.URL. The text
	// shows Button.URL.
	ButtonVia string
	Tables    []MailTable
	Footer    []string
	// FooterLink stands under the footer, such as the way to stop these mails.
	FooterLink MailButton
	// Pixel is the address of an image nobody sees. Loading it tells the
	// sender that the mail was opened.
	Pixel string
}

// MailDetail is one line of facts: "When", "Mon 4 Jan 2027, 10:30".
type MailDetail struct{ Label, Value string }

// MailButton is the mail's one action.
type MailButton struct{ Label, URL string }

// MailTable is a small table of figures. Numeric columns are right-aligned.
type MailTable struct {
	// Title stands over the table; a mail with one table needs none.
	Title   string
	Columns []MailColumn
	Rows    []MailRow
	// Note stands under the table, such as "The first 200 of 940 rows".
	Note string
}

// MailColumn is a table column.
type MailColumn struct {
	Label   string
	Numeric bool
}

// MailRow is a table row; Strong marks a total or a section heading.
type MailRow struct {
	Cells  []string
	Strong bool
}

var companyMailTemplate = template.Must(template.New("company_mail").Funcs(template.FuncMap{
	"numeric": func(columns []MailColumn, i int) bool { return i < len(columns) && columns[i].Numeric },
}).Parse(`<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width,initial-scale=1.0">
  <meta name="color-scheme" content="light">
  <title>{{.Heading}}</title>
</head>
<body style="margin:0;padding:0;background-color:` + ColorCanvas + `;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Helvetica,Arial,sans-serif">
  <table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="background-color:` + ColorCanvas + `">
    <tr>
      <td align="center" style="padding:32px 16px">
        <table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="max-width:{{if .Tables}}760{{else}}560{{end}}px;margin:0 auto">
          <tr>
            <td dir="auto" style="padding:0 4px 16px;font-size:15px;font-weight:600;color:` + ColorText + `">{{.Company}}</td>
          </tr>
          <tr>
            <td style="background-color:` + ColorSurface + `;border:1px solid ` + ColorBorder + `;border-radius:12px;padding:28px">
              <h1 dir="auto" style="margin:0 0 12px;color:` + ColorText + `;font-size:20px;font-weight:600;line-height:1.3">{{.Heading}}</h1>
              {{range .Intro}}<p dir="auto" style="margin:0 0 16px;color:` + ColorMuted + `;font-size:14px;line-height:1.6">{{.}}</p>
              {{end}}{{if .Details}}<table role="presentation" cellpadding="0" cellspacing="0" border="0" style="margin:0 0 16px">
                {{range .Details}}<tr><td style="padding:4px 16px 4px 0;color:` + ColorFaint + `;font-size:13px;vertical-align:top;white-space:nowrap">{{.Label}}</td><td dir="auto" style="padding:4px 0;color:` + ColorText + `;font-size:14px;line-height:1.5">{{.Value}}</td></tr>
                {{end}}</table>
              {{end}}{{if .MessageHTML}}<div dir="auto" style="margin:0 0 16px;color:` + ColorText + `;font-size:15px;line-height:1.6;word-break:break-word">{{.MessageHTML}}</div>
              {{else if .Message}}<div dir="auto" style="margin:0 0 16px;color:` + ColorText + `;font-size:15px;line-height:1.6;white-space:pre-wrap;word-break:break-word">{{.Message}}</div>
              {{end}}{{range .Tables}}{{$columns := .Columns}}{{if .Title}}<h2 dir="auto" style="margin:8px 0 4px;color:` + ColorText + `;font-size:15px;font-weight:600;line-height:1.4">{{.Title}}</h2>
              {{end}}<table width="100%" cellpadding="0" cellspacing="0" border="0" style="margin:0 0 16px;border-collapse:collapse">
                <tr>{{range .Columns}}<th style="padding:6px 8px;border-bottom:2px solid ` + ColorBorder + `;color:` + ColorMuted + `;font-size:12px;font-weight:600;text-align:{{if .Numeric}}right{{else}}left{{end}}">{{.Label}}</th>{{end}}</tr>
                {{range .Rows}}{{$strong := .Strong}}<tr>{{range $i, $cell := .Cells}}<td dir="auto" style="padding:6px 8px;border-bottom:1px solid ` + ColorBorder + `;color:` + ColorText + `;font-size:13px;{{if $strong}}font-weight:600;{{end}}text-align:{{if numeric $columns $i}}right;white-space:nowrap{{else}}left{{end}}">{{$cell}}</td>{{end}}</tr>
                {{end}}</table>
              {{if .Note}}<p style="margin:0 0 16px;color:` + ColorFaint + `;font-size:12px;line-height:1.5">{{.Note}}</p>
              {{end}}{{end}}{{if .Button.URL}}<table role="presentation" cellpadding="0" cellspacing="0" border="0" style="margin:0 0 16px"><tr><td style="background-color:` + ColorAccent + `;border-radius:8px"><a href="{{if .ButtonVia}}{{.ButtonVia}}{{else}}{{.Button.URL}}{{end}}" style="display:inline-block;padding:10px 18px;font-size:14px;font-weight:600;color:#ffffff;text-decoration:none">{{.Button.Label}}</a></td></tr></table>
              {{end}}{{range .Outro}}<p dir="auto" style="margin:0 0 12px;color:` + ColorMuted + `;font-size:13px;line-height:1.6">{{.}}</p>
              {{end}}</td>
          </tr>
          {{if .Footer}}<tr>
            <td style="padding:16px 4px 0">{{range .Footer}}<p dir="auto" style="margin:0 0 4px;color:` + ColorFaint + `;font-size:11px;line-height:1.5">{{.}}</p>{{end}}{{if .FooterLink.URL}}<p dir="auto" style="margin:0 0 4px;font-size:11px;line-height:1.5"><a href="{{.FooterLink.URL}}" style="color:` + ColorFaint + `;text-decoration:underline">{{.FooterLink.Label}}</a></p>{{end}}</td>
          </tr>{{end}}
        </table>
      </td>
    </tr>
  </table>{{if .Pixel}}
  <img src="{{.Pixel}}" width="1" height="1" alt="" style="display:block;width:1px;height:1px;border:0">{{end}}
</body>
</html>`))

// Render returns the mail's HTML and plain text bodies.
func (m CompanyMail) Render() (html, text string, err error) {
	var buf bytes.Buffer
	if err := companyMailTemplate.Execute(&buf, m); err != nil {
		return "", "", fmt.Errorf("render company mail: %w", err)
	}
	return buf.String(), m.text(), nil
}

func (m CompanyMail) text() string {
	var b strings.Builder
	block := func(s string) {
		if s = strings.TrimSpace(s); s != "" {
			b.WriteString(s + "\n\n")
		}
	}
	block(m.Heading)
	for _, p := range m.Intro {
		block(p)
	}
	facts := make([]string, 0, len(m.Details))
	for _, d := range m.Details {
		facts = append(facts, d.Label+": "+d.Value)
	}
	block(strings.Join(facts, "\n"))
	block(m.Message)
	for _, t := range m.Tables {
		block(t.Title)
		lines := make([]string, 0, len(t.Rows)+1)
		labels := make([]string, 0, len(t.Columns))
		for _, c := range t.Columns {
			labels = append(labels, c.Label)
		}
		lines = append(lines, strings.Join(labels, " | "))
		for _, r := range t.Rows {
			lines = append(lines, strings.Join(r.Cells, " | "))
		}
		block(strings.Join(lines, "\n"))
		block(t.Note)
	}
	if m.Button.URL != "" {
		block(m.Button.Label + ": " + m.Button.URL)
	}
	for _, p := range m.Outro {
		block(p)
	}
	if len(m.Footer) == 0 || !strings.HasPrefix(m.Footer[0], m.Company) {
		block(m.Company)
	}
	for _, p := range m.Footer {
		block(p)
	}
	if m.FooterLink.URL != "" {
		block(m.FooterLink.Label + ": " + m.FooterLink.URL)
	}
	return strings.TrimSpace(b.String()) + "\n"
}
