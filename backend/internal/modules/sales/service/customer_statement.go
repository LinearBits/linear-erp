package service

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/documents"
	"github.com/LinearBits/linear-erp/internal/platform/email"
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
	paper, err := s.statementPaper(ctx, st, true)
	if err != nil {
		return nil, err
	}
	html, err := paper.HTML(documents.Email{})
	if err != nil {
		return nil, err
	}
	out := &CustomerStatementResponse{FinanceCustomerStatement: *st, HTML: html}
	if plugincaps.ShownCustomerEmail(ctx, s.auth, st.CustomerEmail) != st.CustomerEmail {
		out.CustomerEmail = ""
	}
	return out, nil
}

func (s *DefaultService) customerStatement(ctx context.Context, req CustomerStatementRequest) (*plugincaps.FinanceCustomerStatement, error) {
	if s.receivables == nil {
		return nil, apperr.NotImplemented("customer statements need the finance module")
	}
	authz := pluginkit.AuthorizationFromRegistry(s.deps.Registry)
	if _, limited := plugincaps.BranchLimit(ctx, authz, "invoice", plugincaps.ActionView); limited {
		return nil, apperr.Forbidden("A statement covers what the customer owes in every branch, and your role covers some of them only.")
	}
	st, err := s.receivables.CustomerStatement(ctx, req.CustomerID, req.From, req.To)
	if err != nil {
		return nil, err
	}
	// The books know no owner: a role that sees only its own customers does
	// not read another's account.
	customer, err := s.Repo().Get(ctx, "Customer", st.CustomerID)
	if err != nil && !apperr.IsNotFound(err) {
		return nil, err
	}
	if customer != nil && !s.records.InScope(ctx, "Customer", customer) {
		return nil, apperr.NotFound("Customer", req.CustomerID)
	}
	return st, nil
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
	addresses, err := documentRecipients(to)
	if err != nil {
		return nil, err
	}
	paper, err := s.statementPaper(ctx, st, strings.TrimSpace(req.To) != "")
	if err != nil {
		return nil, err
	}
	pdf, err := paper.File()
	if err != nil {
		return nil, err
	}
	link, err := s.statementMailLink(ctx, st, strings.Join(addresses, ", "), strings.TrimSpace(req.To) != "")
	if err != nil {
		return nil, err
	}
	var body documents.Email
	if link != nil {
		body = link.email
	}
	html, err := paper.HTML(body)
	if err != nil {
		s.dropMailLink(ctx, link)
		return nil, err
	}
	subject := "Statement " + documents.Day(st.From, time.UTC) + " to " + documents.Day(st.To, time.UTC)
	if st.CompanyName != "" {
		subject = st.CompanyName + ": " + subject
	}
	reached, err := email.SendEach(ctx, s.mailer.SendAsCompany, email.Message{
		FromName: paper.Seller.Name, ReplyTo: paper.Seller.Email, Subject: subject, HTML: html, Attachments: []email.Attachment{pdf.Attachment()},
	}, addresses)
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelError, "sales.statement.email_failed",
			slog.String("customer_id", req.ID), logging.ErrorAttr(err))
	}
	if len(reached) == 0 {
		s.dropMailLink(ctx, link)
		return nil, email.DeliveryFailed(err)
	}
	out := &EmailSalesDocumentResponse{Status: "sent", Number: st.From + ".." + st.To, DocumentStatus: "sent"}
	out.addressed(addresses, reached, func(to string) string {
		if strings.TrimSpace(req.To) != "" {
			return to
		}
		return plugincaps.ShownCustomerEmail(ctx, authz, to)
	})
	return out, nil
}

// statementMailLink is the link an emailed statement carries. It shows the
// customer in full, so a statement sent to an address the caller typed has none
// when their role hides some of that.
func (s *DefaultService) statementMailLink(ctx context.Context, st *plugincaps.FinanceCustomerStatement, to string, typed bool) (*mailLink, error) {
	if typed && s.checkShowsCustomer(ctx, st.CustomerID) != nil {
		//nolint:nilerr // intentional fallback/not-found return
		return nil, nil
	}
	link, err := s.statementLink(ctx, st)
	if err != nil {
		return nil, err
	}
	return s.linkForMail(ctx, link, to, "")
}
