package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/finance/einvoice"
	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/documents"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// EInvoiceService is the electronic form of issued invoices.
type EInvoiceService interface {
	GetEInvoice(ctx context.Context, req types.EInvoiceRequest) (*types.EInvoice, error)
	MakeEInvoice(ctx context.Context, req types.MakeEInvoiceRequest) (*types.EInvoice, error)
	GetEInvoiceFile(ctx context.Context, req types.EInvoiceRequest) (*documents.File, error)
	plugincaps.EInvoicePort
}

const einvoiceContentType = "application/xml"

const (
	einvoiceHidden = "Your role does not show everything on this document, so you cannot open its electronic invoice."
	einvoiceErased = "The customer's details were erased, and the electronic invoice with them."
)

// einvoiceRefusal says why an invoice has no electronic form, whatever it
// holds, or "".
func einvoiceRefusal(invoice map[string]any) string {
	switch invoicekind.Classify(crud.Stringify(invoice["invoice_type"])) {
	case invoicekind.Sales, invoicekind.SalesCredit:
	default:
		return "Only invoices and credit notes to customers have an electronic form."
	}
	switch status := invoiceStatusOf(invoice); {
	case status == "draft":
		return "Issue it first."
	case deadDocument(status):
		return "It is cancelled."
	case conv.ToBool(invoice["is_opening"]):
		return "It was issued before this workspace was used."
	}
	return ""
}

// showsEInvoice reports whether the caller's roles show all an electronic
// invoice says.
func (s *DefaultService) showsEInvoice(ctx context.Context, invoice map[string]any) (bool, error) {
	if !s.records.ShowsAll(ctx, "Invoice", invoice) {
		return false, nil
	}
	customer, err := s.customerOf(ctx, invoice)
	if err != nil || customer == nil {
		return err == nil, err
	}
	fields := append(append([]string{}, documents.CustomerFields...), plugincaps.EInvoiceCustomerFields...)
	return s.records.ShowsFields(ctx, "Customer", customer, fields), nil
}

// GetEInvoice says where the electronic form of an invoice stands, and what is
// missing before it can be made.
func (s *DefaultService) GetEInvoice(ctx context.Context, req types.EInvoiceRequest) (*types.EInvoice, error) {
	invoice, err := s.records.Open(ctx, "Invoice", req.InvoiceID)
	if err != nil {
		return nil, err
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	out := &types.EInvoice{Problems: []einvoice.Problem{}}
	kept, err := s.financeRepo.CurrentEInvoice(ctx, resolved.TenantID, resolved.CompanyID, crud.Stringify(invoice["id"]))
	if err != nil {
		return nil, err
	}
	if kept != nil {
		out.State, out.Provider, out.MadeAt, out.Reference, out.Messages = kept.State, kept.Provider, &kept.CreatedAt, kept.Reference, kept.Messages
	}
	if out.Reason = einvoiceRefusal(invoice); out.Reason != "" {
		return out, nil
	}
	shown, err := s.showsEInvoice(ctx, invoice)
	if err != nil {
		return nil, err
	}
	switch {
	case !shown:
		out.Reason = einvoiceHidden
		return out, nil
	case kept != nil && kept.Content == "":
		out.Reason = einvoiceErased
		return out, nil
	case kept != nil && (kept.State == einvoice.Submitted || kept.State == einvoice.Accepted):
		return out, nil
	}
	doc, err := s.einvoiceOf(ctx, invoice)
	if err != nil {
		return nil, err
	}
	out.Problems = append(out.Problems, s.einvoiceProblems(doc)...)
	out.CanMake = einvoice.Refusal(out.Problems) == nil && s.mayChange(ctx, invoice)
	out.Changed = kept != nil && einvoiceHash(doc.UBL()) != kept.Hash
	return out, nil
}

func (s *DefaultService) mayChange(ctx context.Context, invoice map[string]any) bool {
	return s.authz != nil && s.authz.CheckPermission(plugincaps.WithSilentPermissionCheck(ctx), "invoice", plugincaps.ActionEdit) == nil &&
		s.records.InScopeFor(ctx, "Invoice", invoice, plugincaps.ActionEdit)
}

func (s *DefaultService) einvoiceProblems(doc *einvoice.Document) []einvoice.Problem {
	return append(doc.Check(), s.einvoices.Check(doc)...)
}

func einvoiceHash(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}

// MakeEInvoice makes the electronic form of an issued invoice or credit note
// and hands it to the provider. Asking again gives the one there is, unless
// Again wants a new one in its place.
func (s *DefaultService) MakeEInvoice(ctx context.Context, req types.MakeEInvoiceRequest) (*types.EInvoice, error) {
	ctx = s.ContextWithOp(ctx, "MakeEInvoice")
	invoice, err := s.records.Open(ctx, "Invoice", req.InvoiceID)
	if err != nil {
		return nil, err
	}
	if !s.mayChange(ctx, invoice) {
		return nil, apperr.Forbidden("record outside data scope")
	}
	if shown, err := s.showsEInvoice(ctx, invoice); err != nil {
		return nil, err
	} else if !shown {
		return nil, apperr.Forbidden(einvoiceHidden)
	}
	want := einvoiceThere
	if req.Again {
		want = einvoiceAnew
	}
	if _, err := s.keepEInvoice(ctx, crud.Stringify(invoice["id"]), want); err != nil {
		return nil, err
	}
	return s.GetEInvoice(ctx, types.EInvoiceRequest{InvoiceID: req.InvoiceID})
}

// einvoiceWanted is which electronic form a caller needs when there is one.
type einvoiceWanted int

const (
	// einvoiceThere is the one there is.
	einvoiceThere einvoiceWanted = iota
	// einvoiceCurrent is the one there is, or a new one when it did not go
	// anywhere yet and something it says changed since.
	einvoiceCurrent
	// einvoiceAnew is a new one, in place of one that was not submitted.
	einvoiceAnew
)

const einvoiceEntity = "EInvoice"

// einvoiceEvent is an electronic invoice as the company's workflows hear of it:
// where it stands is its status, and the document itself is left out.
func einvoiceEvent(e *types.EInvoiceRecord) map[string]any {
	return map[string]any{
		"id": e.ID, "tenant_id": e.TenantID, "company_id": e.CompanyID, "status": e.State,
		"invoice_id": e.InvoiceID, "customer_id": conv.NullIfEmpty(e.CustomerID),
		"document_type": e.DocumentType, "document_number": e.Number, "document_date": e.Date.Format(time.DateOnly),
		"provider": e.Provider, "provider_reference": e.Reference, "provider_messages": e.Messages,
		"made_by_id": conv.NullIfEmpty(e.MadeByID), "created_at": e.CreatedAt,
	}
}

// keepEInvoice returns the invoice's electronic form, made now when there is
// none.
func (s *DefaultService) keepEInvoice(ctx context.Context, invoiceID string, want einvoiceWanted) (*types.EInvoiceRecord, error) {
	var kept *types.EInvoiceRecord
	handOver := false
	// Whoever waited for the invoice's lock has to see what its holder made.
	err := db.WithReadCommittedTx(ctx, s.txMgr, func(txCtx context.Context, _ db.Tx) error {
		invoice, err := s.lockInvoiceForWrite(txCtx, invoiceID)
		if err != nil {
			return err
		}
		if invoice == nil {
			return apperr.NotFound("Invoice", invoiceID)
		}
		if reason := einvoiceRefusal(invoice); reason != "" {
			return apperr.Validation("The electronic invoice cannot be made. " + reason)
		}
		tenantID, companyID := crud.Stringify(invoice["tenant_id"]), crud.Stringify(invoice["company_id"])
		kept, err = s.financeRepo.CurrentEInvoice(txCtx, tenantID, companyID, invoiceID)
		if err != nil {
			return err
		}
		if kept != nil {
			switch {
			case want == einvoiceThere || (want == einvoiceCurrent && kept.State != einvoice.Ready):
				return nil
			case kept.State == einvoice.Submitted || kept.State == einvoice.Accepted:
				return apperr.Conflict("This electronic invoice was submitted, so it cannot be made again. Correct the invoice with a credit note.")
			case kept.Content == "":
				return apperr.NotFoundMsg(einvoiceErased)
			}
		}
		doc, err := s.einvoiceOf(txCtx, invoice)
		if err != nil {
			return err
		}
		if err := einvoice.Refusal(s.einvoiceProblems(doc)); err != nil {
			return err
		}
		content := doc.UBL()
		hash := einvoiceHash(content)
		if kept != nil {
			if kept.State == einvoice.Ready && kept.Hash == hash {
				// The same one again: the provider may not have had it.
				handOver = want == einvoiceAnew
				return nil
			}
			if err := s.withdrawEInvoice(txCtx, kept, "made_again"); err != nil {
				return err
			}
		}
		documentType := "invoice"
		if doc.Credit {
			documentType = "credit_note"
		}
		kept = &types.EInvoiceRecord{
			ID: uuid.NewString(), TenantID: tenantID, CompanyID: companyID, InvoiceID: invoiceID, CustomerID: crud.Stringify(invoice["customer_id"]),
			DocumentType: documentType, Number: doc.Number, Date: doc.Issued, Provider: s.einvoices.ID(), State: einvoice.Ready,
			Content: string(content), Hash: hash, MadeByID: tenant.FromContext(ctx).UserID,
		}
		if err := s.financeRepo.InsertEInvoice(txCtx, kept); err != nil {
			return err
		}
		if err := crud.PublishCreated(txCtx, einvoiceEntity, kept.ID, einvoiceEvent(kept)); err != nil {
			return err
		}
		handOver = true
		return s.recordAudit(txCtx, tenantID, companyID, "Invoice", invoiceID, "make_einvoice", map[string]any{
			"einvoice_id": kept.ID, "provider": kept.Provider, "content_hash": hash,
		})
	})
	if err != nil || !handOver {
		return kept, err
	}
	return kept, s.handOverEInvoice(ctx, kept)
}

// handOverEInvoice gives a finished document to the provider and records where
// it says it stands. One the provider could not be reached for stays ready.
func (s *DefaultService) handOverEInvoice(ctx context.Context, kept *types.EInvoiceRecord) error {
	result, err := s.einvoices.HandOver(ctx, einvoice.Made{ID: kept.ID, Number: kept.Number, XML: []byte(kept.Content)})
	if err != nil {
		return err
	}
	switch result.State {
	case einvoice.Ready:
		return nil
	case einvoice.Submitted, einvoice.Accepted, einvoice.Rejected:
	default:
		return fmt.Errorf("electronic invoice provider %s answered with state %q", kept.Provider, result.State)
	}
	// What the provider did stands even if the caller has gone away.
	return db.WithReadCommittedTx(context.WithoutCancel(ctx), s.txMgr, func(txCtx context.Context, _ db.Tx) error {
		if _, err := s.lockInvoiceForWrite(txCtx, kept.InvoiceID); err != nil {
			return err
		}
		ready := einvoiceEvent(kept)
		kept.State, kept.Reference, kept.Messages = result.State, result.Reference, result.Messages
		if err := s.financeRepo.MoveEInvoice(txCtx, kept, einvoice.Ready); err != nil {
			return err
		}
		if err := crud.PublishStatusChange(rulehooks.Settled(txCtx), einvoiceEntity, kept.ID, ready, einvoiceEvent(kept)); err != nil {
			return err
		}
		return s.recordAudit(txCtx, kept.TenantID, kept.CompanyID, "Invoice", kept.InvoiceID, "einvoice_"+result.State, map[string]any{
			"einvoice_id": kept.ID, "provider": kept.Provider, "provider_reference": result.Reference,
		})
	})
}

func (s *DefaultService) withdrawEInvoice(ctx context.Context, kept *types.EInvoiceRecord, why string) error {
	from, before := kept.State, einvoiceEvent(kept)
	kept.State = einvoice.Withdrawn
	if err := s.financeRepo.MoveEInvoice(ctx, kept, from); err != nil {
		return err
	}
	if err := crud.PublishStatusChange(ctx, einvoiceEntity, kept.ID, before, einvoiceEvent(kept)); err != nil {
		return err
	}
	return s.recordAudit(ctx, kept.TenantID, kept.CompanyID, "Invoice", kept.InvoiceID, "withdraw_einvoice", map[string]any{
		"einvoice_id": kept.ID, "why": why,
	})
}

// withdrawCancelledEInvoice takes back the electronic form of an invoice that
// is being cancelled. One that was submitted is somebody else's record too: the
// invoice then stands, and a credit note corrects it. The caller holds the
// invoice's row lock.
func (s *DefaultService) withdrawCancelledEInvoice(ctx context.Context, resolved tenant.ResolvedScope, invoiceID string) error {
	kept, err := s.financeRepo.CurrentEInvoice(ctx, resolved.TenantID, resolved.CompanyID, invoiceID)
	if err != nil || kept == nil {
		return err
	}
	if kept.State == einvoice.Submitted || kept.State == einvoice.Accepted {
		return apperr.Conflict("The electronic form of this document was submitted, so it cannot be cancelled. Correct it with a credit note.")
	}
	return s.withdrawEInvoice(ctx, kept, "cancelled")
}

// GetEInvoiceFile is the electronic invoice that was made, to download.
func (s *DefaultService) GetEInvoiceFile(ctx context.Context, req types.EInvoiceRequest) (*documents.File, error) {
	invoice, err := s.records.Open(ctx, "Invoice", req.InvoiceID)
	if err != nil {
		return nil, err
	}
	if shown, err := s.showsEInvoice(ctx, invoice); err != nil {
		return nil, err
	} else if !shown {
		return nil, apperr.Forbidden(einvoiceHidden)
	}
	if reason := einvoiceRefusal(invoice); reason != "" {
		return nil, apperr.NotFoundMsg("This document has no electronic invoice. " + reason)
	}
	kept, err := s.financeRepo.CurrentEInvoice(ctx, crud.Stringify(invoice["tenant_id"]), crud.Stringify(invoice["company_id"]), crud.Stringify(invoice["id"]))
	if err != nil {
		return nil, err
	}
	if kept == nil {
		return nil, apperr.NotFoundMsg("no electronic invoice was made of this document")
	}
	file, err := einvoiceFile(kept)
	if err != nil {
		return nil, err
	}
	return &documents.File{Name: file.Name, ContentType: file.ContentType, Content: file.Content}, nil
}

// EInvoiceFile implements plugincaps.EInvoicePort.
func (s *DefaultService) EInvoiceFile(ctx context.Context, invoiceID string, firstTime bool) (*plugincaps.EInvoiceFile, error) {
	want := einvoiceThere
	if firstTime {
		want = einvoiceCurrent
	}
	kept, err := s.keepEInvoice(ctx, strings.TrimSpace(invoiceID), want)
	if err != nil {
		return nil, err
	}
	if kept.State == einvoice.Rejected {
		return nil, apperr.Conflict("The electronic invoice was rejected. Put right what it says and make it again before sending it.")
	}
	return einvoiceFile(kept)
}

func einvoiceFile(kept *types.EInvoiceRecord) (*plugincaps.EInvoiceFile, error) {
	if kept.Content == "" {
		return nil, apperr.NotFoundMsg(einvoiceErased)
	}
	title := "Invoice"
	if kept.DocumentType == "credit_note" {
		title = "Credit note"
	}
	return &plugincaps.EInvoiceFile{
		Name: documents.SafeFileName(title+" "+kept.Number) + ".xml", ContentType: einvoiceContentType, Content: []byte(kept.Content),
	}, nil
}
