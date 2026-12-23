package documents

import (
	"bytes"
	"fmt"
	"html/template"

	"github.com/LinearBits/linear-erp/internal/platform/email"
)

// Email is what a document's email says besides the document itself.
type Email struct {
	// Intro is a sentence before the document.
	Intro string
	// Button opens the document in a browser, and Until says how long it does.
	Button email.MailButton
	Until  string
	// Totals follow the document's own: what was paid and is still due, which
	// changes after the document was issued.
	Totals []Total
}

var emailTemplate = template.Must(template.New("document").Parse(`<!doctype html>
<html><body style="font-family:Arial,Helvetica,sans-serif;color:#111;font-size:13px;margin:0;padding:24px">
<div style="max-width:680px;margin:0 auto">
{{with .Email.Intro}}<p style="margin:0 0 20px;white-space:pre-wrap">{{.}}</p>{{end}}
{{if .Email.Button.URL}}<p style="margin:0 0 20px"><a href="{{.Email.Button.URL}}" style="display:inline-block;padding:10px 18px;background:#111;color:#fff;border-radius:6px;text-decoration:none;font-weight:bold">{{.Email.Button.Label}}</a>{{with .Email.Until}}<br><span style="display:inline-block;margin-top:8px;color:#555;font-size:12px">{{.}}</span>{{end}}</p>
{{end}}{{with .Seller}}<p style="margin:0;font-weight:bold" dir="auto">{{.Name}}</p>
{{range .Details}}<p style="margin:0;color:#555;font-size:12px;white-space:pre-wrap" dir="auto">{{.}}</p>
{{end}}{{end}}<h2 style="margin:16px 0 12px;font-size:18px">{{.Title}} {{.Number}}{{with .Mark}} ({{.}}){{end}}</h2>
<table style="font-size:13px;margin:0 0 12px" cellpadding="0" cellspacing="0">
{{range .Facts}}<tr><td style="padding:1px 16px 1px 0;color:#555">{{.Label}}</td><td>{{.Value}}</td></tr>
{{end}}</table>
{{if .Parties}}<table style="width:100%;margin:0 0 16px;font-size:13px" cellpadding="0" cellspacing="0"><tr>
{{range .Parties}}<td style="vertical-align:top;padding-right:24px"><span style="color:#555;font-size:12px">{{.Label}}</span>{{with .Name}}<br><b><bdi>{{.}}</bdi></b>{{end}}{{range .Details}}<br><span style="color:#555;white-space:pre-wrap"><bdi>{{.}}</bdi></span>{{end}}</td>
{{end}}</tr></table>
{{end}}{{template "table" .Lines}}
{{if .AllTotals}}<table style="width:100%;margin-top:12px" cellpadding="4">
{{range .AllTotals}}<tr><td style="text-align:right;width:75%">{{if .Strong}}<b>{{.Label}}</b>{{else}}{{.Label}}{{end}}</td><td style="text-align:right">{{if .Strong}}<b>{{.Amount}}</b>{{else}}{{.Amount}}{{end}}</td></tr>
{{end}}</table>
{{end}}{{range .After}}<div style="margin-top:16px">{{template "table" .}}</div>
{{end}}{{range .Sections}}<p style="margin:16px 0 4px;font-weight:bold">{{.Title}}</p><p style="margin:0;white-space:pre-wrap;color:#555" dir="auto">{{.Text}}</p>
{{end}}{{with .Footer}}<p style="margin-top:24px;padding-top:12px;border-top:1px solid #e5e7eb;white-space:pre-wrap;color:#555;font-size:12px" dir="auto">{{.}}</p>
{{end}}</div></body></html>
{{define "table"}}{{$columns := .Columns}}<table style="width:100%;border-collapse:collapse" cellpadding="6">
<tr style="background:#f3f4f6;text-align:left">{{range .Columns}}<th{{if .Number}} style="text-align:right"{{end}}>{{.Title}}</th>{{end}}</tr>
{{range .Rows}}{{$strong := .Strong}}<tr style="border-bottom:1px solid #e5e7eb">{{range $i, $cell := .Cells}}<td style="vertical-align:top{{if (index $columns $i).Number}};text-align:right{{end}}">{{if $strong}}<b><bdi>{{.Text}}</bdi></b>{{else}}<bdi>{{.Text}}</bdi>{{end}}{{with .Detail}}<br><span style="color:#555;font-size:12px"><bdi>{{.}}</bdi></span>{{end}}</td>{{end}}</tr>
{{else}}<tr><td colspan="{{len .Columns}}" style="color:#555">{{.Empty}}</td></tr>
{{end}}</table>{{end}}`))

// HTML renders the document as the body of the email that sends it.
func (d *Document) HTML(mail Email) (string, error) {
	view := struct {
		*Document
		Email     Email
		AllTotals []Total
	}{d, mail, append(append([]Total{}, d.Totals...), mail.Totals...)}
	var buf bytes.Buffer
	if err := emailTemplate.Execute(&buf, view); err != nil {
		return "", fmt.Errorf("render document email: %w", err)
	}
	return buf.String(), nil
}
