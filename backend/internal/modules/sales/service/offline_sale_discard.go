package service

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"strings"
	"time"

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
	txErr := s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		// Serializes with a replay of the same sale.
		if err := sale.LockIdempotencyKey(txCtx, tenantID, companyID, key); err != nil {
			return err
		}
		claims, err := approval.Consume(txCtx, token, tenantID, companyID, approval.Binding{
			Action:          approval.ActionDiscardOfflineSale,
			ResourceID:      key,
			Amount:          req.Amount,
			AmountTolerance: money.FromMinor(1, decimals),
			AmountRequired:  true,
		}, time.Now())
		if errors.Is(err, approval.ErrNonceClaim) {
			return err
		}
		if err != nil {
			return refused(approval.RefusalMessage(err), "approval_refused")
		}
		// A second person approves: as for voids and refunds, a supervisor
		// cannot settle their own offline sale with their own PIN.
		if claims.ApproverUserID == tenant.FromContext(txCtx).UserID {
			return refused("you cannot approve your own offline sale discard", "approval_refused")
		}
		limits, err := plugincaps.RoleLimitsForUser(txCtx, s.auth, plugincaps.AuthorizeRequest{
			UserID: claims.ApproverUserID, TenantID: tenantID, CompanyID: companyID,
			Action: plugincaps.ActionVoid, Resource: "sale",
		})
		if err != nil || !limits.CanVoidSale {
			return refused("the approving user's role does not allow voiding sales", "approval_refused")
		}
		if err := s.recordTillApproval(txCtx, claims, "Discard offline sale"); err != nil {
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
// discarded from booking it after all.
func (s *DefaultService) refuseDiscardedOfflineSale(ctx context.Context, tenantID, companyID, key string) error {
	marker, err := s.findIdempotencyRecord(ctx, tenantID, companyID, offlineSaleDiscardKey(key))
	if err != nil || marker == nil {
		return err
	}
	return apperr.Conflict("a supervisor discarded this offline sale; it cannot be booked")
}
