package service

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	salesrepo "github.com/LinearBits/linear-erp/internal/modules/sales/repository"
	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/documents"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/mailqueue"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/publicpage"
	"github.com/LinearBits/linear-erp/internal/platform/salessettings"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// QuotationAnswerNotification is the type of the notice that a customer
// answered a quotation online.
const QuotationAnswerNotification = "quotation_answer"

var errNoShared = apperr.NotFoundMsg("This link does not work. It may have expired or been withdrawn. Ask the sender for a new one.")

// SharedDocument is a document as the person with its link sees it: what is
// printed, what was paid since, and what they can do.
type SharedDocument struct {
	// Kind is quotation, sales_order, invoice (a credit note too) or statement.
	Kind string `json:"document"`
	*documents.Document
	// LogoURL is the company's logo in the answer itself.
	LogoURL string `json:"logo_url,omitempty"`
	// Settled is what was paid of an invoice since it was issued.
	Settled []documents.Total `json:"settled,omitempty"`
	// Pay says how to pay what is still due.
	Pay *HowToPay `json:"pay,omitempty"`
	// Online is where paying an invoice online stands.
	Online *OnlinePay `json:"online,omitempty"`
	// Quotation is where a quotation stands.
	Quotation *SharedQuotation `json:"quotation,omitempty"`
	// Version changes with everything above. An answer names the version its
	// reader saw.
	Version string `json:"version"`
	// ExpiresAt is when the link ends.
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

// HowToPay is what is due and the company's own words on how to pay it.
type HowToPay struct {
	Amount       string `json:"amount"`
	Instructions string `json:"instructions"`
}

// SharedQuotation is a quotation's state: open (it can be answered), accepted,
// declined or expired.
type SharedQuotation struct {
	State string `json:"state"`
	// Name and At are the reader's own answer, given through this link.
	Name string     `json:"name,omitempty"`
	At   *time.Time `json:"at,omitempty"`
}

// MountShared registers the pages behind document links, below /api/v1/public.
func (s *DefaultService) MountShared(r chi.Router) {
	const plugin, page = "sales", "shared_document"
	publicpage.Looks(r, func(r chi.Router) {
		r.Post("/shared-documents/view", publicpage.Handler(plugin, page, func(r *http.Request, b sharedRequest) (any, error) {
			return s.ViewShared(r.Context(), b.Token, visitorOf(r))
		}))
	})
	publicpage.Writes(r, s.deps, page+"_pdf", func(r chi.Router) {
		r.Post("/shared-documents/pdf", publicpage.Handler(plugin, page+"_pdf", func(r *http.Request, b sharedRequest) (any, error) {
			return s.SharedPDF(r.Context(), b.Token)
		}))
	})
	publicpage.Writes(r, s.deps, page+"_pay", func(r chi.Router) {
		r.Post("/shared-documents/pay", publicpage.Handler(plugin, page+"_pay", func(r *http.Request, b sharedRequest) (any, error) {
			return s.PayShared(r.Context(), b.Token)
		}))
	})
	publicpage.Writes(r, s.deps, page+"_paid", func(r chi.Router) {
		r.Post("/shared-documents/paid", publicpage.Handler(plugin, page+"_paid", func(r *http.Request, b sharedRequest) (any, error) {
			return s.SharedPaid(r.Context(), b.Token)
		}))
	})
	publicpage.Writes(r, s.deps, page+"_answer", func(r chi.Router) {
		r.Post("/shared-documents/answer", publicpage.Handler(plugin, page+"_answer", func(r *http.Request, b QuotationAnswer) (any, error) {
			return s.AnswerShared(r.Context(), b, visitorOf(r))
		}))
	})
}

type sharedRequest struct {
	Token string `json:"token"`
}

type visitor struct{ ip, device string }

func visitorOf(r *http.Request) visitor {
	return visitor{ip: platformhttp.ClientIP(r), device: publicpage.Device(r.UserAgent())}
}

// openShared resolves a link's token to its company and the link, while the
// company has links switched on.
func (s *DefaultService) openShared(ctx context.Context, token string) (context.Context, *types.ShareLink, error) {
	if s.shareLinks == nil || !publicpage.IsSecret(token) {
		return nil, nil, errNoShared
	}
	ctx, id, err := publicpage.Open(ctx, s.deps, "sales", salesrepo.ShareLinkByHashSQL, publicpage.Hash(token), errNoShared)
	if err != nil {
		return nil, nil, err
	}
	settings, err := salessettings.Load(ctx, s.Repo(), tenant.FromContext(ctx).CompanyID)
	if err != nil {
		return nil, nil, err
	}
	link, err := s.shareLinks.Find(ctx, id, false)
	if err != nil {
		return nil, nil, err
	}
	if link == nil || !settings.ShareLinks || !link.Works(s.deps.Now(ctx)) {
		return nil, nil, errNoShared
	}
	return ctx, link, nil
}

// ViewShared returns the document behind a link and notes who opened it.
func (s *DefaultService) ViewShared(ctx context.Context, token string, by visitor) (*SharedDocument, error) {
	ctx, link, err := s.openShared(ctx, token)
	if err != nil {
		return nil, err
	}
	out, err := s.drawShared(ctx, link)
	if err != nil {
		return nil, err
	}
	if err := s.shareLinks.Opened(ctx, link.ID, by.ip, by.device); err != nil {
		return nil, err
	}
	return out, nil
}

// SharedPDF is the PDF of the document behind a link.
func (s *DefaultService) SharedPDF(ctx context.Context, token string) (*documents.File, error) {
	ctx, link, err := s.openShared(ctx, token)
	if err != nil {
		return nil, err
	}
	if link.Document == documentStatement {
		_, doc, err := s.sharedStatement(ctx, link)
		if err != nil {
			return nil, err
		}
		return doc.File()
	}
	kind, row, err := s.sharedRow(ctx, link)
	if err != nil {
		return nil, err
	}
	p, err := s.paperOf(ctx, kind, row)
	if err != nil {
		return nil, err
	}
	return s.paperFile(ctx, kind, row, p)
}

func (s *DefaultService) sharedStatement(ctx context.Context, link *types.ShareLink) (*plugincaps.FinanceCustomerStatement, *documents.Document, error) {
	if s.receivables == nil {
		return nil, nil, errNoShared
	}
	st, err := s.receivables.CustomerStatement(ctx, link.EntityID, link.PeriodFrom, link.PeriodTo)
	if apperr.IsNotFound(err) {
		return nil, nil, errNoShared
	}
	if err != nil {
		return nil, nil, err
	}
	doc, err := s.statementPaper(ctx, st, false)
	return st, doc, err
}

// sharedRow is the record behind a link, as long as it is one that is shown to
// customers: not deleted, not put back to draft.
func (s *DefaultService) sharedRow(ctx context.Context, link *types.ShareLink) (paperKind, map[string]any, error) {
	kind, ok := paperKinds[link.Document]
	if !ok {
		return kind, nil, errNoShared
	}
	row, err := s.Repo().Get(ctx, kind.entity, link.EntityID)
	if err != nil && !apperr.IsNotFound(err) {
		return kind, nil, err
	}
	if !showsCustomers(kind, row, link.CustomerID) {
		return kind, nil, errNoShared
	}
	return kind, row, nil
}

// showsCustomers reports whether the record is still the customer's document.
func showsCustomers(kind paperKind, row map[string]any, customerID string) bool {
	return row != nil && conv.ToTime(row["deleted_at"]).IsZero() && !strings.EqualFold(conv.AsString(row["status"]), "draft") &&
		conv.AsString(row["customer_id"]) == customerID && checkSalesDocument(kind, row) == nil
}

func (s *DefaultService) drawShared(ctx context.Context, link *types.ShareLink) (*SharedDocument, error) {
	out := &SharedDocument{Kind: link.Document, ExpiresAt: &link.ExpiresAt}
	if link.Document == documentStatement {
		st, doc, err := s.sharedStatement(ctx, link)
		if err != nil {
			return nil, err
		}
		out.fill(doc)
		if st.ClosingBalance > 0 {
			err = s.sayHowToPay(ctx, out, documents.Amount(st.Currency, st.ClosingBalance, st.Decimals))
		}
		return out, err
	}
	kind, row, err := s.sharedRow(ctx, link)
	if err != nil {
		return nil, err
	}
	if err := s.drawRow(ctx, out, kind, row); err != nil {
		return nil, err
	}
	if kind.entity == entityQuotation {
		out.Quotation, err = s.quotationState(ctx, link, row)
	}
	return out, err
}

// drawRow fills out with the document of row.
func (s *DefaultService) drawRow(ctx context.Context, out *SharedDocument, kind paperKind, row map[string]any) error {
	p, err := s.paperOf(ctx, kind, row)
	if err != nil {
		return err
	}
	p.Logo = s.logos.Of(ctx, tenant.FromContext(ctx).TenantID, p.logoURL)
	out.fill(p.Document)
	if p.Mark != "" || len(p.settled) == 0 {
		return nil
	}
	out.Settled = p.settled
	if out.Online, err = s.onlinePay(ctx, row, p.settled[len(p.settled)-1].Amount); err != nil {
		return err
	}
	if conv.ToFloat64(row["balance_due"]) > 0 {
		return s.sayHowToPay(ctx, out, p.settled[len(p.settled)-1].Amount)
	}
	return nil
}

func (d *SharedDocument) fill(doc *documents.Document) {
	d.Document, d.Version = doc, documentVersion(doc)
	if len(doc.Logo) > 0 {
		d.LogoURL = "data:" + http.DetectContentType(doc.Logo) + ";base64," + base64.StdEncoding.EncodeToString(doc.Logo)
	}
}

// documentVersion is a digest of all that is printed on the document.
func documentVersion(doc *documents.Document) string {
	printed, _ := json.Marshal(doc)
	sum := sha256.Sum256(printed)
	return hex.EncodeToString(sum[:16])
}

func (s *DefaultService) sayHowToPay(ctx context.Context, out *SharedDocument, amount string) error {
	settings, err := salessettings.Load(ctx, s.Repo(), tenant.FromContext(ctx).CompanyID)
	if err != nil {
		return err
	}
	if settings.PaymentInstructions != "" {
		out.Pay = &HowToPay{Amount: amount, Instructions: settings.PaymentInstructions}
	}
	return nil
}

func (s *DefaultService) quotationState(ctx context.Context, link *types.ShareLink, row map[string]any) (*SharedQuotation, error) {
	out := &SharedQuotation{}
	if link != nil && link.Decision != "" {
		out.Name, out.At = link.DecidedName, link.DecidedAt
	}
	switch status := strings.ToLower(conv.AsString(row["status"])); status {
	case "sent":
		company, err := s.Repo().Get(ctx, "Company", conv.AsString(row["company_id"]))
		if err != nil {
			return nil, err
		}
		out.State = "open"
		if until := conv.ToTime(row["valid_until"]); !until.IsZero() && quotationPastValidity(until, conv.AsString(company["timezone"]), s.deps.Now(ctx)) {
			out.State = "expired"
		}
	case quotationAccepted, quotationConverted:
		out.State = types.QuotationAnswerAccepted
	case "rejected":
		out.State = types.QuotationAnswerDeclined
	default:
		out.State = status
	}
	return out, nil
}

// QuotationAnswer is a customer's answer to a quotation. Version is the one
// they read.
type QuotationAnswer struct {
	Token    string `json:"token"`
	Decision string `json:"decision"`
	Name     string `json:"name"`
	Note     string `json:"note"`
	Version  string `json:"version"`
}

func (a *QuotationAnswer) check() error {
	a.Name, a.Note = mailqueue.SingleLine(a.Name), strings.TrimSpace(a.Note)
	switch {
	case a.Decision != types.QuotationAnswerAccepted && a.Decision != types.QuotationAnswerDeclined:
		return apperr.Validation("Choose whether you accept or decline.")
	case len([]rune(a.Name)) < 2 || len([]rune(a.Name)) > 120:
		return apperr.Validation("Enter your full name.")
	case len([]rune(a.Note)) > 1000:
		return apperr.Validation("Keep the note under 1000 characters.")
	}
	return nil
}

// AnswerShared accepts or declines the quotation behind a link: once, while it
// is sent and still valid, and only as the customer read it. The quotation and
// the link are locked, so of two answers at the same moment one is refused.
// The same answer from the same person again changes nothing.
func (s *DefaultService) AnswerShared(ctx context.Context, answer QuotationAnswer, by visitor) (*SharedDocument, error) {
	if err := answer.check(); err != nil {
		return nil, err
	}
	ctx, link, err := s.openShared(ctx, answer.Token)
	if err != nil {
		return nil, err
	}
	if link.Document != "quotation" {
		return nil, errNoShared
	}
	err = db.WithReadCommittedTx(ctx, s.txMgr, func(ctx context.Context, _ db.Tx) error {
		return s.answerQuotation(ctx, link.ID, answer, by)
	})
	if err != nil {
		return nil, err
	}
	if link, err = s.shareLinks.Find(ctx, link.ID, false); err != nil {
		return nil, err
	}
	if link == nil {
		return nil, errNoShared
	}
	return s.drawShared(ctx, link)
}

func (s *DefaultService) answerQuotation(ctx context.Context, linkID string, answer QuotationAnswer, by visitor) error {
	link, err := s.shareLinks.Find(ctx, linkID, false)
	if err != nil || link == nil {
		if err == nil {
			err = errNoShared
		}
		return err
	}
	locked, _, err := s.Repo().ListForUpdate(ctx, entityQuotation, map[string]any{"id": link.EntityID}, 1, 0)
	if err != nil {
		return err
	}
	if link, err = s.shareLinks.Find(ctx, linkID, true); err != nil {
		return err
	}
	if len(locked) == 0 || link == nil || !link.Works(s.deps.Now(ctx)) || !showsCustomers(paperKinds["quotation"], locked[0], link.CustomerID) {
		return errNoShared
	}
	row := locked[0]
	state, err := s.quotationState(ctx, link, row)
	if err != nil {
		return err
	}
	if state.State != "open" {
		if link.Decision == answer.Decision && state.State == answer.Decision && strings.EqualFold(link.DecidedName, answer.Name) {
			return nil
		}
		return quotationClosed(state.State)
	}
	p, err := s.paperOf(ctx, paperKinds["quotation"], row)
	if err != nil {
		return err
	}
	if documentVersion(p.Document) != answer.Version {
		return apperr.Conflict("This quotation was changed since you opened it. Read it again before you answer.")
	}
	status := quotationAccepted
	if answer.Decision == types.QuotationAnswerDeclined {
		status = "rejected"
	}
	if _, err := s.quotations.Update(ctx, link.EntityID, map[string]any{"status": status}); err != nil {
		return err
	}
	now := s.deps.Now(ctx)
	link.Decision, link.DecidedAt, link.DecidedName, link.DecidedIP, link.DecisionNote = answer.Decision, &now, answer.Name, by.ip, answer.Note
	if err := s.shareLinks.Answer(ctx, link); err != nil {
		return err
	}
	if err := s.auditLink(ctx, entityQuotation, link, "quotation_"+answer.Decision+"_online"); err != nil {
		return err
	}
	return s.tellAboutAnswer(ctx, link, row)
}

func quotationClosed(state string) error {
	switch state {
	case "expired":
		return apperr.Conflict("This quotation is no longer valid. Ask the sender for a new one.")
	case types.QuotationAnswerAccepted, types.QuotationAnswerDeclined:
		return apperr.Conflict("This quotation was already " + state + ".")
	}
	return apperr.Conflict("This quotation can no longer be answered. Ask the sender for a new one.")
}

// tellAboutAnswer tells who sent the link, if they still see quotations. The
// name and note the customer typed are on the quotation's page only: a notice
// may be mailed, and must not carry a stranger's text.
func (s *DefaultService) tellAboutAnswer(ctx context.Context, link *types.ShareLink, quotation map[string]any) error {
	notes, scope := crud.Get("Notification"), tenant.FromContext(ctx)
	if notes == nil || link.CreatedBy == "" || !plugincaps.UserMayOpen(ctx, s.auth, plugincaps.AuthorizeRequest{
		UserID: link.CreatedBy, TenantID: scope.TenantID, CompanyID: scope.CompanyID,
	}, entityQuotation, quotation) {
		return nil
	}
	_, err := notes.Create(ctx, map[string]any{
		"auth_user_id": link.CreatedBy, "type": QuotationAnswerNotification, "priority": "normal",
		"title":       strings.TrimSpace("Quotation "+conv.AsString(quotation["quotation_number"])) + " was " + link.Decision,
		"message":     firstNonBlankString(conv.AsString(quotation["customer_name"]), "The customer") + " answered it online.",
		"entity_type": entityQuotation, "entity_id": link.EntityID,
		"action_url": "/sales/quotation?id=" + link.EntityID,
	})
	if err != nil {
		return fmt.Errorf("tell %s about the answer to quotation %s: %w", link.CreatedBy, link.EntityID, err)
	}
	return nil
}
