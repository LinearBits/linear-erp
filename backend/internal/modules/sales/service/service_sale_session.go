package service

import (
	"context"
	"log/slog"
	"strings"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/sales/service/sale"
	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/salesperson"
)

// updateSessionTotals adds the sale to its session's running totals. A late
// sale (an offline sale replayed after its session closed) leaves the closed
// session's counted totals alone and shows in its late-sales report.
func (s *DefaultService) updateSessionTotals(
	ctx context.Context,
	_ plugincaps.CRUDPort,
	p saleParams,
) error {
	cashDelta, cardDelta, mobileDelta := sale.CashCardDeltas(p)
	if p.LateSale {
		logging.DomainEvent(ctx, "sales.session.late_sale",
			slog.String("sale_id", p.SaleID),
			slog.String("session_id", p.SessionID),
			slog.Float64("total", p.Total.InexactFloat64()),
			slog.Float64("cash", cashDelta),
		)
		if cashDelta == 0 || strings.TrimSpace(p.RegisterID) == "" || s.posLookup == nil {
			return nil
		}
		if err := s.posLookup.IncrementRegisterBalance(ctx, p.TenantID, p.CompanyID, p.RegisterID, cashDelta); err != nil {
			return logging.LogInfraErrorAndReturn(ctx, "sales.session.late_cash_register_failed", "sales.service", "late_sale_register", err)
		}
		return nil
	}
	if err := s.posLookup.IncrementSessionTotals(ctx, p.TenantID, p.CompanyID, p.SessionID, p.Total.InexactFloat64(), 1, cashDelta, cardDelta, mobileDelta); err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "sales.session.totals_update_failed", "sales.service", "session_totals", err)
	}
	return nil
}

// saleReceiptNumber mirrors the sale's invoice number (INV-000042 is
// receipt RCT-000042), so receipts share its gap-free series.
func saleReceiptNumber(invoiceNumber string) string {
	return "RCT-" + strings.TrimPrefix(invoiceNumber, "INV-")
}

// createSaleReceipt creates the sale's thermal receipt record; a failure fails
// the sale.
func (s *DefaultService) createSaleReceipt(ctx context.Context, repo plugincaps.CRUDPort, p saleParams) error {
	receipt := types.Receipt{
		BaseModel: types.BaseModel{
			ID:        uuid.New().String(),
			TenantID:  p.TenantID,
			CompanyID: p.CompanyID,
			CreatedAt: p.Now,
			UpdatedAt: p.Now,
		},
		SaleID:        p.SaleID,
		ReceiptNumber: saleReceiptNumber(p.InvoiceNumber),
		ReceiptType:   "sale",
		Format:        "thermal",
	}
	receiptMap, err := conv.ToSingleMap(receipt)
	if err != nil {
		return err
	}
	for _, key := range []string{"archived", "archived_at", "archived_by_id", "archive_reason", "version", "deleted_at"} {
		delete(receiptMap, key)
	}
	if _, err := repo.Create(ctx, "receipt", receiptMap); err != nil {
		return err
	}
	return nil
}

// bindSaleSession ties the sale to the cashier session it is rung on. POS
// locks the session and checks the caller may sell on it (its cashier or a
// POS admin; open, or closed after an offline sale was queued); the session's
// register and cashier (not client-sent ids) are the sale's. The cashier earns
// its tips, and its commission unless the till named somebody else as the
// salesperson.
func (s *DefaultService) bindSaleSession(ctx context.Context, p saleParams) (saleParams, error) {
	session, err := s.posLookup.AuthorizeSaleSession(ctx, p.SessionID, p.QueuedAt)
	if err != nil {
		return p, err
	}
	registerID := strings.TrimSpace(session.RegisterID)
	if registerID == "" {
		return p, apperr.Validation("cashier session has no register")
	}
	if r := strings.TrimSpace(p.RegisterID); r != "" && r != registerID {
		return p, apperr.Validation("the cashier session belongs to another register")
	}
	p.SessionID = session.ID
	p.RegisterID = registerID
	p.CashierID = session.CashierID
	if session.CashierName != "" {
		p.CashierName = session.CashierName
	}
	if p.SalesRepID != "" {
		if _, err := salesperson.Check(ctx, s.Repo(), p.TenantID, p.CompanyID, p.SalesRepID); err != nil {
			return p, err
		}
	}
	p.LateSale = session.Late
	// Only a queue time the session accepted keeps the offline leniency.
	p.QueuedAt = session.QueuedAt
	return p, nil
}
