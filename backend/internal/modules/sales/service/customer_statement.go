package service

import (
	"bytes"
	"context"
	"html/template"
	"log/slog"
	"strconv"
	"strings"
	"time"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// CustomerStatementRequest asks for a customer's statement over a period
// (YYYY-MM-DD, inclusive; the last 90 days to today when empty).
type CustomerStatementRequest struct {
	CustomerID string `json:"customer_id"`
	From       string `json:"from,omitempty"`
	To         string `json:"to,omitempty"`
}

// CustomerStatementResponse is the statement and the same statement as the
// printable page the customer is emailed.
type CustomerStatementResponse struct {
	plugincaps.FinanceCustomerStatement
	HTML string `json:"html"`
}

// GetCustomerStatement is the customer's account over a period, from the
// receivables subledger, with its printable page.
func (s *DefaultService) GetCustomerStatement(ctx context.Context, req CustomerStatementRequest) (*CustomerStatementResponse, error) {
	st, err := s.customerStatement(ctx, req)
	if err != nil {
		return nil, err
	}
	html, err := renderStatementEmail(st)
	if err != nil {
		return nil, err
	}
	return &CustomerStatementResponse{FinanceCustomerStatement: *st, HTML: html}, nil
}

func (s *DefaultService) customerStatement(ctx context.Context, req CustomerStatementRequest) (*plugincaps.FinanceCustomerStatement, error) {
	if s.receivables == nil {
		return nil, apperr.NotImplemented("customer statements need the finance module")
	}
	authz := pluginkit.AuthorizationFromRegistry(s.deps.Registry)
	if _, limited := plugincaps.BranchLimit(ctx, authz, "invoice", plugincaps.ActionView); limited {
		return nil, apperr.Forbidden("A statement covers what the customer owes in every branch, and your role covers some of them only.")
	}
	return s.receivables.CustomerStatement(ctx, req.CustomerID, req.From, req.To)
}

// emailCustomerStatement sends the customer's statement for a period. It is
// the "statement" document of emailSalesDocument: ID is the customer.
func (s *DefaultService) emailCustomerStatement(ctx context.Context, req EmailSalesDocumentRequest) (*EmailSalesDocumentResponse, error) {
	authz := pluginkit.AuthorizationFromRegistry(s.deps.Registry)
	if err := authz.CheckPermission(ctx, "invoice", plugincaps.ActionEdit); err != nil {
		return nil, err
	}
	if s.mailer == nil || !s.mailer.Available() {
		return nil, apperr.NotImplemented("Email delivery is not configured")
	}
	st, err := s.customerStatement(ctx, CustomerStatementRequest{CustomerID: req.ID, From: req.PeriodFrom, To: req.PeriodTo})
	if err != nil {
		return nil, err
	}
	to := strings.TrimSpace(req.To)
	if to == "" {
		to = st.CustomerEmail
	}
	if to == "" {
		return nil, apperr.Validation("the customer has no email address; enter one to send it to")
	}
	if to, err = receiptRecipient(to); err != nil {
		return nil, err
	}
	html, err := renderStatementEmail(st)
	if err != nil {
		return nil, err
	}
	subject := "Statement " + statementDate(st.From) + " to " + statementDate(st.To)
	if st.CompanyName != "" {
		subject = st.CompanyName + ": " + subject
	}
	if err := s.mailer.SendRaw(ctx, to, subject, html); err != nil {
		logging.InfraEvent(ctx, slog.LevelError, "sales.statement.email_failed",
			slog.String("customer_id", req.ID), logging.ErrorAttr(err))
		return nil, apperr.Internal("email delivery failed", err)
	}
	return &EmailSalesDocumentResponse{Status: "sent", To: to, Number: st.From + ".." + st.To, DocumentStatus: "sent"}, nil
}

type statementEmailLine struct {
	Date, Description, Due, Debit, Credit, Balance string
}

type statementEmailView struct {
	Company, Customer, From, To, Opening, Closing string
	Lines                                         []statementEmailLine
	Aging                                         [5]string
}

var statementEmailTemplate = template.Must(template.New("statement").Parse(`<!doctype html>
<html><body style="font-family:Arial,Helvetica,sans-serif;color:#111;font-size:13px;margin:0;padding:24px">
<div style="max-width:680px;margin:0 auto">
<p style="margin:0;color:#555">{{.Company}}</p>
<h2 style="margin:4px 0 12px;font-size:18px">Statement of account</h2>
<p style="margin:0 0 12px">{{if .Customer}}To: {{.Customer}}<br>{{end}}Period: {{.From}} to {{.To}}</p>
<table style="width:100%;border-collapse:collapse" cellpadding="6">
<tr style="background:#f3f4f6;text-align:left"><th>Date</th><th>Details</th><th style="text-align:right">Charges</th><th style="text-align:right">Credits</th><th style="text-align:right">Balance</th></tr>
<tr style="border-bottom:1px solid #e5e7eb"><td>{{.From}}</td><td>Balance brought forward</td><td></td><td></td><td style="text-align:right">{{.Opening}}</td></tr>
{{range .Lines}}<tr style="border-bottom:1px solid #e5e7eb"><td>{{.Date}}</td><td>{{.Description}}{{if .Due}}<br><span style="color:#555">Due {{.Due}}</span>{{end}}</td><td style="text-align:right">{{.Debit}}</td><td style="text-align:right">{{.Credit}}</td><td style="text-align:right">{{.Balance}}</td></tr>
{{end}}<tr><td></td><td><b>Balance due</b></td><td></td><td></td><td style="text-align:right"><b>{{.Closing}}</b></td></tr>
</table>
<table style="width:100%;border-collapse:collapse;margin-top:16px" cellpadding="6">
<tr style="background:#f3f4f6"><th style="text-align:right">Current</th><th style="text-align:right">1-30 days</th><th style="text-align:right">31-60 days</th><th style="text-align:right">61-90 days</th><th style="text-align:right">Over 90 days</th></tr>
<tr>{{range .Aging}}<td style="text-align:right">{{.}}</td>{{end}}</tr>
</table>
</div></body></html>`))

func renderStatementEmail(st *plugincaps.FinanceCustomerStatement) (string, error) {
	money := func(v float64) string {
		return strings.TrimSpace(st.Currency + " " + strconv.FormatFloat(v, 'f', st.Decimals, 64))
	}
	amount := func(v float64) string {
		if v == 0 {
			return ""
		}
		return money(v)
	}
	view := statementEmailView{
		Company: st.CompanyName, Customer: st.CustomerName,
		From: statementDate(st.From), To: statementDate(st.To),
		Opening: money(st.OpeningBalance), Closing: money(st.ClosingBalance),
		Aging: [5]string{money(st.Aging.Current), money(st.Aging.Days1To30), money(st.Aging.Days31To60),
			money(st.Aging.Days61To90), money(st.Aging.Over90)},
	}
	for _, l := range st.Lines {
		desc := l.Description
		if l.Number != "" {
			desc += " " + l.Number
		}
		view.Lines = append(view.Lines, statementEmailLine{
			Date: statementDate(l.Date), Description: desc, Due: statementDate(l.DueDate),
			Debit: amount(l.Debit), Credit: amount(l.Credit), Balance: money(l.Balance),
		})
	}
	var buf bytes.Buffer
	if err := statementEmailTemplate.Execute(&buf, view); err != nil {
		return "", apperr.Internal("render statement email", err)
	}
	return buf.String(), nil
}

func statementDate(day string) string {
	if t, err := time.Parse(time.DateOnly, day); err == nil {
		return t.Format("2 Jan 2006")
	}
	return day
}
