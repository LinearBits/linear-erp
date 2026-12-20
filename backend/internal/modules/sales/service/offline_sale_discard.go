package service

import (
	"context"
	"log/slog"
	"math"
	"strings"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/sales/service/sale"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/pgerr"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	OfflineSaleDiscarded     = "discarded"
	OfflineSaleAlreadySynced = "already_synced"
)

// DiscardOfflineSaleRequest is a supervisor's decision to drop one POS
// offline sale the server refuses to book (its price, promotion or stock
// changed since it was rung up), so the till's session can close.
type DiscardOfflineSaleRequest struct {
	// IdempotencyKey is the queued sale's processSaleTransaction key.
	IdempotencyKey string `json:"idempotency_key"`
	// ApprovalToken is bound to {discard_offline_sale, idempotency key, amount}.
	ApprovalToken string   `json:"approval_token"`
	Amount        *float64 `json:"amount"`
	Reason        string   `json:"reason"`
	RegisterID    string   `json:"register_id"`
	SessionID     string   `json:"session_id"`
}

type DiscardOfflineSaleResponse struct {
	Success bool `json:"success"`
	// Status is discarded, or already_synced when a sale with this key was
	// booked after all (the device then keeps it as synced).
	Status     string `json:"status"`
	SaleID     string `json:"sale_id,omitempty"`
	SaleNumber string `json:"sale_number,omitempty"`
	ApprovedBy string `json:"approved_by,omitempty"`
}

// offlineSaleDiscardKey is the IdempotencyRecord key that marks a queued
// sale as discarded; processSaleTransaction refuses to book that sale later.
func offlineSaleDiscardKey(idempotencyKey string) string {
	return "discard-offline-sale:" + idempotencyKey
}

// DiscardOfflineSale records a supervisor's single-use approval to discard
// one queued offline sale. The discard leaves a marker under the sale's
// idempotency key, so a later replay of it is refused instead of booking it;
// a sale the server already booked is answered with that sale.
func (s *DefaultService) DiscardOfflineSale(ctx context.Context, req DiscardOfflineSaleRequest) (*DiscardOfflineSaleResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.DiscardOfflineSale")
	defer span.End()
	key := strings.TrimSpace(req.IdempotencyKey)
	if key == "" {
		return nil, apperr.Validation("idempotency_key is required")
	}
	refused := func(msg, reason string) error {
		return apperr.Forbidden(msg).WithDetails(map[string]any{
			"reason": reason, "approval_action": approval.ActionDiscardOfflineSale, "resource_id": key,
		})
	}
	token := strings.TrimSpace(req.ApprovalToken)
	if token == "" {
		return nil, refused("a supervisor must approve discarding an offline sale", "approval_required")
	}
	if req.Amount == nil || math.IsNaN(*req.Amount) || math.IsInf(*req.Amount, 0) || *req.Amount < 0 {
		return nil, apperr.Validation("amount (the queued sale's total) must be a non-negative number")
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	tenantID, companyID := resolved.TenantID, resolved.CompanyID
	if strings.TrimSpace(companyID) == "" {
		return nil, apperr.Forbidden("sales require company scope")
	}
	cashierID := strings.TrimSpace(tenant.FromContext(ctx).UserID)
	if cashierID == "" {
		return nil, apperr.Unauthorized("a signed-in user is required")
	}

	// The queued amount is in the company currency (sales are priced in it).
	pricing, err := s.companySalePricing(ctx, tenantID, companyID)
	if err != nil {
		return nil, err
	}
	decimals := money.Decimals(pricing.Currency)
	repo := s.Repo()
	out := &DiscardOfflineSaleResponse{Success: true}
	// Read committed: a discard that waited for a replay of the same sale must
	// see whether that replay booked it.
	txErr := db.WithReadCommittedTx(ctx, s.txMgr, func(txCtx context.Context, _ db.Tx) error {
		// Serializes with a replay of the same sale.
		if err := sale.LockIdempotencyKey(txCtx, tenantID, companyID, key); err != nil {
			return err
		}
		const denied = "the approving user's role does not allow voiding sales"
		claims, err := s.approveTillAction(txCtx, token, tenantID, companyID, approval.Binding{
			Action:          approval.ActionDiscardOfflineSale,
			ResourceID:      key,
			Amount:          req.Amount,
			AmountTolerance: money.FromMinor(1, decimals),
			AmountRequired:  true,
		}, tillApprovalPolicy{
			resource: "sale", action: plugincaps.ActionVoid, reference: "Discard offline sale",
			selfMessage: "you cannot approve your own offline sale discard", deniedMessage: denied,
			refuse: func(msg string) error { return refused(msg, "approval_refused") },
			check: func(limits plugincaps.RoleLimits) error {
				if !limits.CanVoidSale {
					return refused(denied, "approval_refused")
				}
				return nil
			},
		})
		if err != nil {
			return err
		}
		out.ApprovedBy = claims.ApproverUserID

		rows, _, err := repo.List(txCtx, "Sale", map[string]any{
			"id": saleID(tenantID, companyID, key), "tenant_id": tenantID, "company_id": companyID,
		}, 1, 0)
		if err != nil {
			return err
		}
		if len(rows) > 0 {
			out.Status = OfflineSaleAlreadySynced
			out.SaleID = crud.Stringify(rows[0]["id"])
			out.SaleNumber = crud.Stringify(rows[0]["invoice_number"])
			return nil
		}
		marker, err := s.findIdempotencyRecord(txCtx, tenantID, companyID, offlineSaleDiscardKey(key))
		if err != nil {
			return err
		}
		if marker == nil {
			if _, err := repo.Create(txCtx, "IdempotencyRecord", map[string]any{
				"id":         uuid.New().String(),
				"tenant_id":  tenantID,
				"company_id": companyID,
				"key":        offlineSaleDiscardKey(key),
				"response_payload": map[string]any{
					"discarded":    true,
					"discarded_by": cashierID,
					"approved_by":  claims.ApproverUserID,
				},
			}); err != nil {
				return err
			}
		}
		out.Status = OfflineSaleDiscarded
		s.WriteAudit(txCtx, "offline_sale_discard", key, map[string]any{
			"tenant_id":       tenantID,
			"company_id":      companyID,
			"idempotency_key": key,
			"cashier_id":      cashierID,
			"approved_by":     claims.ApproverUserID,
			"reason":          strings.TrimSpace(req.Reason),
			"register_id":     strings.TrimSpace(req.RegisterID),
			"session_id":      strings.TrimSpace(req.SessionID),
			"amount":          *req.Amount,
		})
		return nil
	})
	if txErr != nil {
		if pgerr.IsUniqueViolationOf(txErr, idempotencyRecordKeyConstraint) {
			// Another discard of this sale committed first.
			return &DiscardOfflineSaleResponse{Success: true, Status: OfflineSaleDiscarded}, nil
		}
		if apperr.IsClientStatus(txErr) {
			return nil, txErr
		}
		logging.InfraEvent(ctx, slog.LevelError, "sales.offline_sale.discard_failed", logging.ErrorAttr(txErr),
			slog.String("idempotency_key", key))
		return nil, apperr.Wrap("discard offline sale", txErr)
	}
	logging.DomainEvent(ctx, "sales.offline_sale.resolved",
		slog.String("outcome", out.Status),
		slog.String("idempotency_key", key),
		slog.String("cashier_id", cashierID),
		slog.String("approved_by", out.ApprovedBy),
		slog.String("sale_id", out.SaleID),
	)
	return out, nil
}

// refuseDiscardedOfflineSale stops a replay of an offline sale a supervisor
// discarded from booking it after all. A marker of a booked sale
// (markSaleBooked) refuses nothing.
func (s *DefaultService) refuseDiscardedOfflineSale(ctx context.Context, tenantID, companyID, key string) error {
	marker, err := s.findIdempotencyRecord(ctx, tenantID, companyID, offlineSaleDiscardKey(key))
	if err != nil || marker == nil {
		return err
	}
	if payload, ok := marker["response_payload"].(map[string]any); ok && payload["sale_id"] != nil {
		return nil
	}
	return apperr.Conflict("a supervisor discarded this offline sale; it cannot be booked")
}

// markSaleBooked takes the discard marker's key for a sale being booked. The
// checkout's snapshot predates its idempotency lock, so a discard it waited for
// is invisible to refuseDiscardedOfflineSale; the two markers collide instead,
// and withSaleNumberTx runs the checkout again, which then sees the discard.
func (s *DefaultService) markSaleBooked(ctx context.Context, p saleParams) error {
	_, err := s.Repo().Create(ctx, "IdempotencyRecord", map[string]any{
		"id":               uuid.New().String(),
		"tenant_id":        p.TenantID,
		"company_id":       p.CompanyID,
		"key":              offlineSaleDiscardKey(p.IdempotencyKey),
		"response_payload": map[string]any{"sale_id": p.SaleID},
	})
	return err
}
