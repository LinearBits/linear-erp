package service

import (
	"context"
	"log/slog"
	"net/mail"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/templateengine"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/documents"
	"github.com/LinearBits/linear-erp/internal/platform/email"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// A receipts row records each receipt the server issues for a sale. The
// sale's first printed receipt (the till prints it at checkout) and its first
// emailed receipt are originals; every later print or email is a copy,
// numbered in reprint_count.
const (
	receiptOriginal    = "original"
	receiptCopy        = "copy"
	receiptView        = "view"
	receiptFormatPrint = "print"
	receiptFormatEmail = "email"
)

// receiptMailer sends a rendered receipt or document (the shared email service).
type receiptMailer interface {
	Available() bool
	SendAsCompany(ctx context.Context, message email.Message) error
}

// SaleReceiptRequest names the sale whose receipt is shown or printed.
type SaleReceiptRequest struct {
	SaleID string `json:"sale_id"`
	// Language is the till's display language ("ar" prints an Arabic,
	// right-to-left receipt); empty prints English.
	Language string `json:"language"`
}

// SaleReceiptResponse is a sale's receipt, rendered on the server.
type SaleReceiptResponse struct {
	SaleID        string `json:"sale_id"`
	InvoiceNumber string `json:"invoice_number"`
	HTML          string `json:"html"`
	// ReceiptType is original or copy for a printed receipt; a preview
	// issues nothing and leaves it empty.
	ReceiptType string `json:"receipt_type,omitempty"`
	CopyNumber  int    `json:"copy_number,omitempty"`
}

// EmailSaleReceiptRequest sends a sale's receipt to one address.
type EmailSaleReceiptRequest struct {
	SaleID string `json:"sale_id"`
	To     string `json:"to"`
	// Language: see SaleReceiptRequest.
	Language string `json:"language"`
}

type EmailSaleReceiptResponse struct {
	Status      string `json:"status"`
	To          string `json:"to"`
	ReceiptType string `json:"receipt_type"`
	CopyNumber  int    `json:"copy_number,omitempty"`
}

// issuedReceipt is how a receipt about to be issued is marked, and the
// language it prints in.
type issuedReceipt struct {
	kind       string
	copyNumber int
	language   string
}

func saleDocumentNumber(saleRow map[string]any) string {
	for _, key := range []string{"invoice_number", "sale_number"} {
		if number := strings.TrimSpace(crud.Stringify(saleRow[key])); number != "" {
			return number
		}
	}
	return ""
}

// GetSaleReceipt renders a sale's receipt for viewing on screen. It issues
// nothing and is not a printed copy, so it carries no COPY mark; printing it
// goes through PrintSaleReceipt, which marks reprints.
func (s *DefaultService) GetSaleReceipt(ctx context.Context, req SaleReceiptRequest) (*SaleReceiptResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.GetSaleReceipt")
	defer span.End()
	saleRow, err := s.receiptSale(ctx, s.Repo(), req.SaleID)
	if err != nil {
		return nil, err
	}
	html, err := s.renderSaleReceipt(ctx, s.Repo(), saleRow, issuedReceipt{kind: receiptView, language: req.Language})
	if err != nil {
		return nil, err
	}
	return &SaleReceiptResponse{
		SaleID: crud.Stringify(saleRow["id"]), InvoiceNumber: saleDocumentNumber(saleRow), HTML: html,
	}, nil
}

// PrintSaleReceipt issues a printed receipt of a sale. The first one (the
// till prints it right after checkout) is the original; every later print
// is a numbered copy marked COPY n, allowed to whoever may use the till
// (pos:access).
func (s *DefaultService) PrintSaleReceipt(ctx context.Context, req SaleReceiptRequest) (*SaleReceiptResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.PrintSaleReceipt")
	defer span.End()
	out := &SaleReceiptResponse{}
	err := s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		repo := s.Repo()
		saleRow, err := s.lockReceiptSale(txCtx, repo, req.SaleID)
		if err != nil {
			return err
		}
		prior, err := s.priorReceipts(txCtx, repo, saleRow)
		if err != nil {
			return err
		}
		issued := issuedReceipt{kind: receiptOriginal, language: req.Language}
		if prior.printed {
			if err := s.checkReceiptCopyAuthority(txCtx, receiptFormatPrint); err != nil {
				return err
			}
			issued.kind, issued.copyNumber = receiptCopy, prior.copies+1
		}
		html, err := s.renderSaleReceipt(txCtx, repo, saleRow, issued)
		if err != nil {
			return err
		}
		if _, err := s.recordReceipt(txCtx, repo, saleRow, issued, receiptFormatPrint, ""); err != nil {
			return err
		}
		out.SaleID, out.InvoiceNumber = crud.Stringify(saleRow["id"]), saleDocumentNumber(saleRow)
		out.HTML, out.ReceiptType, out.CopyNumber = html, issued.kind, issued.copyNumber
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// EmailSaleReceipt renders a sale's receipt and sends it as HTML to one
// address. The sale's first emailed receipt is the original; any later one
// is a numbered copy and needs a supervisor's right (sale:edit): a cashier
// may reprint on the till but not re-send. The receipt is recorded under the
// sale's row lock (so two sends cannot both be the original), the mail goes
// out after that transaction, and a failed send takes the record back: a
// slow mail server used to hold the sale's lock for the whole send, blocking
// a void or a return of it.
func (s *DefaultService) EmailSaleReceipt(ctx context.Context, req EmailSaleReceiptRequest) (*EmailSaleReceiptResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.EmailSaleReceipt")
	defer span.End()
	to, err := receiptRecipient(req.To)
	if err != nil {
		return nil, err
	}
	if s.mailer == nil || !s.mailer.Available() {
		return nil, apperr.NotImplemented("Email delivery is not configured")
	}
	out := &EmailSaleReceiptResponse{Status: "sent", To: to}
	var receipt map[string]any
	var saleID, subject, html string
	var seller documents.Party
	err = s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		repo := s.Repo()
		saleRow, err := s.lockReceiptSale(txCtx, repo, req.SaleID)
		if err != nil {
			return err
		}
		prior, err := s.priorReceipts(txCtx, repo, saleRow)
		if err != nil {
			return err
		}
		issued := issuedReceipt{kind: receiptOriginal, language: req.Language}
		if prior.emailed {
			if err := s.checkReceiptCopyAuthority(txCtx, receiptFormatEmail); err != nil {
				return err
			}
			issued.kind, issued.copyNumber = receiptCopy, prior.copies+1
		}
		body, err := s.renderSaleReceipt(txCtx, repo, saleRow, issued)
		if err != nil {
			return err
		}
		if receipt, err = s.recordReceipt(txCtx, repo, saleRow, issued, receiptFormatEmail, to); err != nil {
			return err
		}
		saleID, html = crud.Stringify(saleRow["id"]), body
		subject = conv.AsString(templateengine.ReceiptLabels(req.Language)["receipt"]) + " " + saleDocumentNumber(saleRow)
		out.ReceiptType, out.CopyNumber = issued.kind, issued.copyNumber
		company, err := repo.Get(txCtx, "Company", crud.Stringify(saleRow["company_id"]))
		if err != nil && !apperr.IsNotFound(err) {
			return err
		}
		seller = documents.SellerParty(company)
		return nil
	})
	if err != nil {
		return nil, err
	}
	if sendErr := s.mailer.SendAsCompany(ctx, email.Message{
		To: []string{to}, FromName: seller.Name, ReplyTo: seller.Email, Subject: subject, HTML: html,
	}); sendErr != nil {
		logging.InfraEvent(ctx, slog.LevelError, "sales.receipt.email_failed",
			slog.String("sale_id", saleID), logging.ErrorAttr(sendErr))
		// Nothing was sent, so nothing stays recorded: the next attempt is
		// the original again, not a copy.
		undo, receiptID := context.WithoutCancel(ctx), crud.Stringify(receipt["id"])
		if txErr := s.withTx(undo, func(txCtx context.Context, _ db.Tx) error {
			if _, err := s.Repo().Delete(txCtx, "Receipt", receiptID); err != nil {
				return err
			}
			return crud.PublishDeleted(rulehooks.Settled(txCtx), "Receipt", receiptID, receipt)
		}); txErr != nil {
			logging.InfraEvent(ctx, slog.LevelError, "sales.receipt.email_record_not_removed",
				slog.String("sale_id", saleID), slog.String("receipt_id", receiptID), logging.ErrorAttr(txErr))
		}
		return nil, email.DeliveryFailed(sendErr)
	}
	return out, nil
}

func receiptRecipient(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", apperr.Validation("to is required")
	}
	if strings.ContainsAny(raw, "\r\n") {
		return "", apperr.Validation("to must not contain line breaks")
	}
	addr, err := mail.ParseAddress(raw)
	if err != nil {
		return "", apperr.Validation("to must be a valid email address")
	}
	return addr.Address, nil
}

// checkReceiptCopyAuthority decides who may issue a copy. A reprint on the
// till's printer is the till user's (pos:access): it is marked COPY n, numbered
// and recorded with who printed it. Sending a copy to an address needs
// sale:edit, so cashiers ask a supervisor to re-send one.
func (s *DefaultService) checkReceiptCopyAuthority(ctx context.Context, format string) error {
	if format == receiptFormatPrint {
		if s.auth.CheckPermission(ctx, "pos", plugincaps.ActionAccess) != nil {
			return apperr.Forbidden("reprinting a receipt needs access to the till")
		}
		return nil
	}
	if s.auth.CheckPermission(ctx, "sale", plugincaps.ActionEdit) != nil {
		return apperr.Forbidden("a supervisor must re-send a receipt")
	}
	return nil
}

// receiptSale is the sale the caller may view in its company.
func (s *DefaultService) receiptSale(ctx context.Context, repo plugincaps.CRUDPort, saleID string) (map[string]any, error) {
	saleID = strings.TrimSpace(saleID)
	if saleID == "" {
		return nil, apperr.Validation("sale_id is required")
	}
	scope, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	if scope.CompanyID == "" {
		return nil, apperr.Forbidden("receipts require company scope")
	}
	saleRow, err := repo.Get(ctx, "Sale", saleID)
	if err != nil && !apperr.IsNotFound(err) {
		return nil, err
	}
	if saleRow == nil || crud.Stringify(saleRow["company_id"]) != scope.CompanyID || !s.auth.PassesDataScope(ctx, "Sale", saleRow) {
		return nil, apperr.NotFound("Sale", saleID)
	}
	return saleRow, nil
}

// lockReceiptSale is receiptSale with the sale's row locked, so concurrent
// receipts of one sale are numbered one after another.
func (s *DefaultService) lockReceiptSale(ctx context.Context, repo plugincaps.CRUDPort, saleID string) (map[string]any, error) {
	saleRow, err := s.receiptSale(ctx, repo, saleID)
	if err != nil {
		return nil, err
	}
	if _, _, err := repo.ListForUpdate(ctx, "Sale", map[string]any{
		"id": saleRow["id"], "tenant_id": saleRow["tenant_id"], "company_id": saleRow["company_id"],
	}, 1, 0); err != nil {
		return nil, err
	}
	return saleRow, nil
}

// saleReceipts is what the server has issued for a sale so far.
type saleReceipts struct {
	copies           int
	printed, emailed bool
}

// priorReceipts reads the receipts issued for the sale: its highest copy
// number and whether it was printed or emailed before.
func (s *DefaultService) priorReceipts(ctx context.Context, repo plugincaps.CRUDPort, saleRow map[string]any) (saleReceipts, error) {
	rows, _, err := repo.List(ctx, "Receipt", map[string]any{
		"sale_id": saleRow["id"], "tenant_id": saleRow["tenant_id"], "company_id": saleRow["company_id"], "__skip_total": true,
	}, 1000, 0)
	if err != nil {
		return saleReceipts{}, err
	}
	var out saleReceipts
	for _, r := range rows {
		if crud.Stringify(r["receipt_type"]) == receiptCopy {
			out.copies = max(out.copies, conv.ToInt(r["reprint_count"]))
		}
		switch crud.Stringify(r["format"]) {
		case receiptFormatPrint:
			out.printed = true
		case receiptFormatEmail:
			out.emailed = true
		}
	}
	return out, nil
}

// recordReceipt records an issued receipt and returns it.
func (s *DefaultService) recordReceipt(ctx context.Context, repo plugincaps.CRUDPort, saleRow map[string]any, issued issuedReceipt, format, email string) (map[string]any, error) {
	now := time.Now().UTC()
	userID := strings.TrimSpace(tenant.FromContext(ctx).UserID)
	row := map[string]any{
		"id":             uuid.New().String(),
		"tenant_id":      saleRow["tenant_id"],
		"company_id":     saleRow["company_id"],
		"sale_id":        saleRow["id"],
		"customer_id":    nilIfEmpty(crud.Stringify(saleRow["customer_id"])),
		"receipt_number": nilIfEmpty(saleDocumentNumber(saleRow)),
		"receipt_type":   issued.kind,
		"format":         format,
		"reprint_count":  issued.copyNumber,
		"issued_at":      now,
		"created_by_id":  nilIfEmpty(userID),
		"created_at":     now,
		"updated_at":     now,
	}
	if issued.kind == receiptCopy {
		row["reprint_authorized_by"] = nilIfEmpty(userID)
	}
	switch format {
	case receiptFormatPrint:
		row["printed_at"], row["printed_by"] = now, nilIfEmpty(userID)
	case receiptFormatEmail:
		row["emailed_at"], row["customer_email"] = now, email
	}
	receipt, err := createRecord(ctx, repo, "Receipt", row)
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(ctx, "sales.receipt.record_failed", "sales.service", "record_receipt", err)
	}
	return receipt, nil
}
