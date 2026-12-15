package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"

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
	OfflineReturnDiscard = "discard"
	OfflineReturnRetry   = "retry"

	OfflineReturnDiscarded     = "discarded"
	OfflineReturnRetryApproved = "retry_approved"
	OfflineReturnAlreadySynced = "already_synced"
)

// ResolveOfflineReturnRequest is a supervisor's decision on one POS offline
// return the server refused or could not take: retry it, or discard it.
type ResolveOfflineReturnRequest struct {
	Action string `json:"action"`
	// IdempotencyKey is the queued return's processReturn idempotency key.
	IdempotencyKey string `json:"idempotency_key"`
	// ApprovalToken is bound to {resolve_offline_return, idempotency key,
	// amount}.
	ApprovalToken string `json:"approval_token"`
	Reason        string `json:"reason"`
	// Amount is the queued return's refund total; the approver's refund
	// limit applies to it.
	Amount     *float64 `json:"amount"`
	SaleID     string   `json:"sale_id"`
	RegisterID string   `json:"register_id"`
	SessionID  string   `json:"session_id"`
}

type ResolveOfflineReturnResponse struct {
	Success bool   `json:"success"`
	Action  string `json:"action"`
	// Status is discarded, retry_approved, or already_synced (a return with
	// this key exists: the device keeps it as synced and discards nothing).
	Status       string `json:"status"`
	ReturnID     string `json:"return_id,omitempty"`
	ReturnNumber string `json:"return_number,omitempty"`
	ApprovedBy   string `json:"approved_by"`
}

// ResolveOfflineReturn verifies a supervisor's single-use approval for retrying
// or discarding one queued offline return and records the decision. A discard
// leaves a marker under the return's idempotency key, so a later replay of that
// return is refused instead of paying it after all; a discard of a return the
// server already took is answered with that return.
func (s *DefaultService) ResolveOfflineReturn(ctx context.Context, req ResolveOfflineReturnRequest) (*ResolveOfflineReturnResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.ResolveOfflineReturn")
	defer span.End()
	action := strings.ToLower(strings.TrimSpace(req.Action))
	if action != OfflineReturnDiscard && action != OfflineReturnRetry {
		return nil, apperr.Validation("action must be discard or retry")
	}
	key := strings.TrimSpace(req.IdempotencyKey)
	if key == "" {
		return nil, apperr.Validation("idempotency_key is required")
	}
	token := strings.TrimSpace(req.ApprovalToken)
	if token == "" {
		return nil, apperr.Forbidden("a supervisor must approve resolving an offline return").WithDetails(map[string]any{
			"reason": "approval_required", "approval_action": approval.ActionResolveOfflineReturn, "resource_id": key,
		})
	}
	if req.Amount == nil || math.IsNaN(*req.Amount) || math.IsInf(*req.Amount, 0) || *req.Amount < 0 {
		return nil, apperr.Validation("amount (the queued return's refund total) must be a non-negative number")
	}
	amount := *req.Amount
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	tenantID, companyID := resolved.TenantID, resolved.CompanyID
	if strings.TrimSpace(companyID) == "" {
		return nil, apperr.Forbidden("returns require company scope")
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
	idemKey := "process-return:" + key
	out := &ResolveOfflineReturnResponse{Success: true, Action: action}
	refused := func(msg, reason string) error {
		return apperr.Forbidden(msg).WithDetails(map[string]any{
			"reason": reason, "approval_action": approval.ActionResolveOfflineReturn, "resource_id": key,
		})
	}
	txErr := s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		claims, err := approval.Consume(txCtx, token, tenantID, companyID, approval.Binding{
			Action:          approval.ActionResolveOfflineReturn,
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
			return refused("you cannot approve your own offline refund", "approval_refused")
		}
		limits, err := plugincaps.RoleLimitsForUser(txCtx, s.auth, plugincaps.AuthorizeRequest{
			UserID: claims.ApproverUserID, TenantID: tenantID, CompanyID: companyID,
			Action: plugincaps.ActionCreate, Resource: "return",
		})
		if err != nil || !limits.CanRefund {
			return refused("the approving user's role does not allow resolving refunds", "approval_refused")
		}
		if limits.MaxRefundAmount > 0 && exceedsLimit(amount, limits.MaxRefundAmount, decimals) {
			return refused(fmt.Sprintf(
				"%.2f exceeds the approving user's refund limit of %.2f; a manager must approve it",
				amount, limits.MaxRefundAmount,
			), "approver_limit_exceeded")
		}
		if err := s.recordTillApproval(txCtx, claims, "Resolve offline refund"); err != nil {
			return err
		}
		out.ApprovedBy = claims.ApproverUserID

		rec, err := s.findIdempotencyRecord(txCtx, tenantID, companyID, idemKey)
		if err != nil {
			return err
		}
		if rec != nil {
			if err := requireOfflineReturnSale(rec, req.SaleID); err != nil {
				return err
			}
			payload := asObject(rec["response_payload"])
			if payload["discarded"] == true {
				if action == OfflineReturnRetry {
					return apperr.Conflict("this offline return was discarded and cannot be retried")
				}
				out.Status = OfflineReturnDiscarded
			} else {
				out.Status = OfflineReturnAlreadySynced
				out.ReturnID, out.ReturnNumber, err = s.syncedReturn(txCtx, tenantID, companyID, rec)
				if err != nil {
					return err
				}
			}
		} else if action == OfflineReturnDiscard {
			if _, err := repo.Create(txCtx, "IdempotencyRecord", map[string]any{
				"id":         uuid.New().String(),
				"tenant_id":  tenantID,
				"company_id": companyID,
				"key":        idemKey,
				"sale_id":    strings.TrimSpace(req.SaleID),
				"response_payload": map[string]any{
					"discarded":    true,
					"discarded_by": cashierID,
					"approved_by":  claims.ApproverUserID,
				},
			}); err != nil {
				return err
			}
			out.Status = OfflineReturnDiscarded
		} else {
			out.Status = OfflineReturnRetryApproved
		}

		auditPayload := map[string]any{
			"tenant_id":       tenantID,
			"company_id":      companyID,
			"action":          action,
			"outcome":         out.Status,
			"idempotency_key": key,
			"cashier_id":      cashierID,
			"approved_by":     claims.ApproverUserID,
			"reason":          strings.TrimSpace(req.Reason),
			"sale_id":         strings.TrimSpace(req.SaleID),
			"register_id":     strings.TrimSpace(req.RegisterID),
			"session_id":      strings.TrimSpace(req.SessionID),
			"return_id":       out.ReturnID,
			"amount":          amount,
		}
		s.WriteAudit(txCtx, "offline_return_"+action, key, auditPayload)
		return nil
	})
	if txErr != nil {
		if pgerr.IsUniqueViolationOf(txErr, idempotencyRecordKeyConstraint) {
			// processReturn (or another discard) committed this key while the
			// discard ran: answer with what is there now.
			if rec, _ := s.findIdempotencyRecord(ctx, tenantID, companyID, idemKey); rec != nil {
				if err := requireOfflineReturnSale(rec, req.SaleID); err != nil {
					return nil, err
				}
				payload := asObject(rec["response_payload"])
				if id := crud.Stringify(payload["return_id"]); id != "" {
					returnID, number, err := s.syncedReturn(ctx, tenantID, companyID, rec)
					if err != nil {
						return nil, err
					}
					return &ResolveOfflineReturnResponse{Success: true, Action: action, Status: OfflineReturnAlreadySynced, ReturnID: returnID, ReturnNumber: number}, nil
				}
				if payload["discarded"] == true {
					return &ResolveOfflineReturnResponse{Success: true, Action: action, Status: OfflineReturnDiscarded,
						ApprovedBy: crud.Stringify(payload["approved_by"])}, nil
				}
			}
		}
		if apperr.IsClientStatus(txErr) {
			return nil, txErr
		}
		logging.InfraEvent(ctx, slog.LevelError, "sales.offline_return.resolve_failed", logging.ErrorAttr(txErr),
			slog.String("idempotency_key", key), slog.String("action", action))
		return nil, apperr.Wrap("resolve offline return", txErr)
	}
	logging.DomainEvent(ctx, "sales.offline_return.resolved",
		slog.String("action", action),
		slog.String("outcome", out.Status),
		slog.String("idempotency_key", key),
		slog.String("cashier_id", cashierID),
		slog.String("approved_by", out.ApprovedBy),
		slog.String("return_id", out.ReturnID),
	)
	return out, nil
}

func requireOfflineReturnSale(rec map[string]any, requestedSaleID string) error {
	if requestedSaleID = strings.TrimSpace(requestedSaleID); requestedSaleID != "" &&
		strings.TrimSpace(crud.Stringify(rec["sale_id"])) != requestedSaleID {
		return apperr.Conflict("this idempotency_key was already used for a return of another sale")
	}
	return nil
}

func (s *DefaultService) syncedReturn(ctx context.Context, tenantID, companyID string, rec map[string]any) (string, string, error) {
	returnID := crud.Stringify(asObject(rec["response_payload"])["return_id"])
	if returnID == "" {
		return "", "", apperr.Conflict("this offline return has no stored return_id")
	}
	rows, _, err := s.Repo().List(ctx, "Return", map[string]any{
		"id": returnID, "tenant_id": tenantID, "company_id": companyID,
	}, 1, 0)
	if err != nil {
		return "", "", err
	}
	if len(rows) == 0 {
		return "", "", apperr.NotFound("Return", returnID)
	}
	return returnID, crud.Stringify(rows[0]["return_number"]), nil
}
