package service

import (
	"bytes"
	"html/template"
	"strconv"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/pkg/collections"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

type noticeText struct{ subject, message string }

// noticeTexts is the standard wording of each stage. {customer}, {company},
// {amount} and {days} are filled in, here and in the company's own wording.
var noticeTexts = map[string]noticeText{
	collections.StageReminder: {"Payment reminder from {company}", `Hello {customer},

This is a friendly reminder that {amount} is past its due date. The invoices are listed below.

If you have already paid, thank you, and please ignore this message. If something is wrong with an invoice, please tell us.

{company}`},
	collections.StageSecondNotice: {"Second notice: payment due to {company}", `Hello {customer},

We wrote to you about {amount} that is past its due date, and we have not received it. The oldest invoice is now {days} days late.

Please pay the invoices below this week, or tell us today when we can expect the payment.

{company}`},
	collections.StageFinalNotice: {"Final notice: payment due to {company}", `Hello {customer},

{amount} is still unpaid, and the oldest invoice is {days} days late. This is our last reminder before we stop supplying on credit and take further steps to collect it.

Please pay the invoices below now, or contact us today to agree on a payment plan.

{company}`},
}

// noticeStageFor is the stage to write to a customer at whose oldest invoice
// has reached a stage of the worklist.
func noticeStageFor(reached string) string {
	switch reached {
	case collections.StageSecondNotice:
		return collections.StageSecondNotice
	case collections.StageFinalNotice, collections.StageEscalate:
		return collections.StageFinalNotice
	default:
		return collections.StageReminder
	}
}

func noticeWording(draft *types.CollectionNoticeDraft, company *collectionCompany) noticeText {
	text := noticeTexts[draft.Stage]
	if own := company.settings.Messages[draft.Stage]; own != "" {
		text.message = own
	}
	amounts := make([]string, len(draft.Totals))
	for i, total := range draft.Totals {
		amounts[i] = noticeMoney(total, total.Overdue)
	}
	customer := draft.CustomerName
	if customer == "" {
		customer = "customer"
	}
	companyName := company.name
	if companyName == "" {
		companyName = "us"
	}
	fill := strings.NewReplacer("{customer}", customer, "{company}", companyName,
		"{amount}", strings.Join(amounts, " and "), "{days}", strconv.Itoa(draft.DaysOverdue))
	return noticeText{subject: strings.Join(strings.Fields(fill.Replace(text.subject)), " "), message: strings.TrimSpace(fill.Replace(text.message))}
}

func noticeMoney(total types.CollectionNoticeTotal, v float64) string {
	return total.Currency + " " + money.Text(v, total.Decimals)
}

type noticeEmailTable struct {
	Lines          []noticeEmailLine
	Credits, Total string
}

type noticeEmailLine struct{ Number, Due, Days, Amount string }

var noticeEmailTemplate = template.Must(template.New("collection_notice").Parse(`<!doctype html>
<html><body style="font-family:Arial,Helvetica,sans-serif;color:#111;font-size:14px;margin:0;padding:24px">
<div style="max-width:620px;margin:0 auto">
<p style="margin:0 0 16px;color:#555">{{.Company}}</p>
{{range .Paragraphs}}<p style="margin:0 0 12px;white-space:pre-line">{{.}}</p>
{{end}}{{range .Tables}}<table style="width:100%;border-collapse:collapse;margin-top:16px" cellpadding="6">
<tr style="background:#f3f4f6;text-align:left"><th>Invoice</th><th>Due</th><th style="text-align:right">Days late</th><th style="text-align:right">Still to pay</th></tr>
{{range .Lines}}<tr style="border-bottom:1px solid #e5e7eb"><td>{{.Number}}</td><td>{{.Due}}</td><td style="text-align:right">{{.Days}}</td><td style="text-align:right">{{.Amount}}</td></tr>
{{end}}{{if .Credits}}<tr><td colspan="4" style="color:#555">Your payments and credits of {{.Credits}} have been taken off.</td></tr>
{{end}}<tr><td colspan="3"><b>Total past due</b></td><td style="text-align:right"><b>{{.Total}}</b></td></tr>
</table>
{{end}}</div></body></html>`))

func renderNoticeEmail(draft *types.CollectionNoticeDraft, company *collectionCompany) (string, error) {
	view := struct {
		Company    string
		Paragraphs []string
		Tables     []noticeEmailTable
	}{Company: company.name}
	for _, paragraph := range strings.Split(strings.ReplaceAll(draft.Message, "\r\n", "\n"), "\n\n") {
		if paragraph = strings.TrimSpace(paragraph); paragraph != "" {
			view.Paragraphs = append(view.Paragraphs, paragraph)
		}
	}
	for _, total := range draft.Totals {
		table := noticeEmailTable{Total: noticeMoney(total, total.Overdue)}
		if total.Credits > 0 {
			table.Credits = noticeMoney(total, total.Credits)
		}
		for _, invoice := range total.Invoices {
			due := invoice.Due
			if day, err := time.Parse(time.DateOnly, due); err == nil {
				due = day.Format("2 Jan 2006")
			}
			table.Lines = append(table.Lines, noticeEmailLine{
				Number: invoice.Number, Due: due, Days: strconv.Itoa(invoice.DaysOverdue), Amount: noticeMoney(total, invoice.Amount),
			})
		}
		view.Tables = append(view.Tables, table)
	}
	var buf bytes.Buffer
	if err := noticeEmailTemplate.Execute(&buf, view); err != nil {
		return "", apperr.Internal("render the payment reminder", err)
	}
	return buf.String(), nil
}
