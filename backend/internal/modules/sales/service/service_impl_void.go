package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/possettings"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *DefaultService) VoidSale(ctx context.Context, req types.VoidSaleRequest) (*types.VoidSaleResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.VoidSale")
	defer span.End()
	ctx = logging.WithOperation(ctx, "sales", "VoidSale")

	id := strings.TrimSpace(req.SaleID)
	if id == "" {
		return nil, apperr.Validation("sale_id is required")
	}
	req.SaleID = id
	// A role that holds sale:void with the void role limit voids on its own;
	// anyone else (a cashier at the till) needs a supervisor's approval token.
	limits, limErr := s.auth.CheckPermissionWithLimits(ctx, "sale", plugincaps.ActionVoid)
	if limErr != nil && !apperr.IsForbidden(limErr) {
		// Not "may not void": the authorization check itself failed.
		return nil, limErr
	}
	callerMayVoid := limErr == nil && limits.CanVoidSale

	repo := s.Repo()
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	tenantID := resolved.TenantID
	companyID := resolved.CompanyID
	now := time.Now()
	reason := req.Reason

	var saleTotal float64
	var sessionID, customerID string
	alreadyVoided := false

	err = s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		res1 := pagination.Resolve(1, 1)
		locked, _, err := repo.ListForUpdate(txCtx, "Sale", map[string]any{
			"id":         id,
			"tenant_id":  tenantID,
			"company_id": companyID,
		}, res1.Size, res1.Offset)
		if err != nil {
			return logging.LogInfraErrorAndReturn(txCtx, "sales.void.sale_lock_failed", "sales.service", "void", err)
		}
		if len(locked) == 0 {
			return apperr.NotFound("sale", id)
		}
		existing := locked[0]
		status := strings.ToLower(strings.TrimSpace(crud.Stringify(existing["status"])))
		if status != "voided" {
			// Refused before a supervisor is asked to approve a void that
			// cannot happen anyway.
			if err := refuseVoidOutsideOpenSession(txCtx, repo, crud.Stringify(existing["session_id"])); err != nil {
				return err
			}
		}
		var approverVerified bool
		if status == "voided" {
			approverVerified, err = s.checkVoidReplayApprover(txCtx, req)
		} else {
			// A failed void rolls back the approval claim with its transaction.
			approverVerified, err = s.checkVoidApprover(txCtx, req)
		}
		if err != nil {
			return err
		}
		if !callerMayVoid && !approverVerified {
			return apperr.Forbidden("a supervisor must approve voiding this sale").WithDetails(map[string]any{
				"reason": "approval_required", "approval_action": approval.ActionVoidSale, "resource_id": id,
			})
		}
		if status == "voided" {
			// A retried void (the first response was lost) is a success.
			alreadyVoided = true
			return nil
		}
		if err := checkSaleVoidable(status); err != nil {
			return err
		}
		// Block voiding a sale that already has active returns. A void restores ALL
		// stock and refunds the FULL sale total; if items were already returned
		// (stock restored + refunded once via the return), voiding double-restores
		// inventory and double-refunds the customer. Reject and require the prior
		// return(s) be reversed first.
		hasReturns, retErr := s.saleHasActiveReturns(txCtx, repo, tenantID, companyID, id)
		if retErr != nil {
			return retErr
		}
		if hasReturns {
			return apperr.Conflict("cannot void a sale that has returns; process a return for the remaining lines")
		}

		saleTotal = conv.ToFloat64(existing["total"])
		// Over-ring policy runs on the locked row, and fails closed.
		voidRules, err := s.companyPosSettings(txCtx, tenantID, companyID)
		if err != nil {
			return err
		}
		policyCtx, decisions := logicinvoke.WithDecisions(possettings.WithContext(txCtx, voidRules))
		if err := validateVoidOverringPolicy(policyCtx, saleTotal, approverVerified); err != nil {
			return err
		}
		sessionID = crud.Stringify(existing["session_id"])
		customerID = crud.Stringify(existing["customer_id"])

		// Reverse what checkout recorded: one Payment row per tender (net of
		// change).
		tenders, txErr := loadSalePaymentTenders(txCtx, repo, tenantID, companyID, id)
		if txErr != nil {
			return txErr
		}
		if txErr := refuseVoidOfSettledInvoice(txCtx, repo, tenantID, companyID, id, saleRowDecimals(existing)); txErr != nil {
			return txErr
		}

		// The reversals below follow from the void, which the company's rules
		// judge as a whole.
		txCtx = audit.OnlyCommitted(txCtx)
		undo := rulehooks.Settled(txCtx)
		// Gift cards this sale sold give their value back first: a card already
		// spent below it blocks the void.
		if txErr := s.voidSaleGiftCards(undo, repo, existing, tenantID, companyID, id); txErr != nil {
			return txErr
		}
		// Its event tickets and bookings go back: a ticket used at the door
		// blocks the void.
		if txErr := s.unbillVoidedSale(undo, existing, id, reason); txErr != nil {
			return txErr
		}
		if txErr := s.reopenOnlineOrder(undo, id); txErr != nil {
			return txErr
		}
		if txErr := s.restoreVoidStock(undo, repo, existing, tenantID, companyID, id, reason, now); txErr != nil {
			return txErr
		}
		if txErr := s.createVoidReversalPayments(undo, repo, tenantID, companyID, id, customerID, existing, tenders, reason, now); txErr != nil {
			return txErr
		}
		if txErr := s.restoreStoreCredit(undo, repo, tenantID, companyID, id, customerID, tenders, now); txErr != nil {
			return txErr
		}
		if txErr := s.voidSaleInvoices(undo, repo, tenantID, companyID, id, reason, now); txErr != nil {
			return txErr
		}
		if txErr := s.reverseCustomerCredit(undo, repo, tenantID, companyID, id, customerID, now); txErr != nil {
			return txErr
		}
		if txErr := s.voidSaleTaxEntries(undo, id, reason); txErr != nil {
			return txErr
		}
		if txErr := s.reverseSaleJournal(undo, repo, tenantID, companyID, id, crud.Stringify(existing["sale_number"])); txErr != nil {
			return txErr
		}
		if txErr := s.restoreVoidGiftCards(undo, tenantID, companyID, id, existing, tenders); txErr != nil {
			return txErr
		}
		if txErr := s.reverseVoidLoyaltyPoints(undo, tenantID, companyID, id, customerID, existing, tenders); txErr != nil {
			return txErr
		}
		if txErr := releaseSaleDiscountUses(undo, repo, tenantID, companyID, id); txErr != nil {
			return txErr
		}
		if txErr := releaseExchangeCredit(undo, repo, tenantID, companyID, id, existing, now); txErr != nil {
			return txErr
		}
		if txErr := s.voidSaleTips(undo, repo, tenantID, companyID, id, tenant.FromContext(undo).UserID, reason); txErr != nil {
			return txErr
		}
		if txErr := s.reverseSessionTotals(undo, tenantID, companyID, sessionID, saleTotal, tenders); txErr != nil {
			return txErr
		}
		voided, txErr := s.markSaleVoided(txCtx, repo, tenantID, companyID, id, reason, saleTotal, now, existing["raw_payload"], decisions.List())
		if txErr != nil {
			return txErr
		}
		payload := events.MarkRecordChange(saleVoidedPayload(voided, reason, saleTotal, companyID), events.RecordUpdated, status, saleStatusVoided)
		if err := s.PublishEventTx(rulehooks.WithBefore(txCtx, existing), events.SaleVoided, tenantID, companyID, id, payload); err != nil {
			return err
		}
		if err := s.PublishEventTx(txCtx, events.TransactionVoided, tenantID, companyID, id, map[string]any{"transaction_type": "sale", "reason": reason}); err != nil {
			return fmt.Errorf("publish transaction voided event: %w", err)
		}
		return nil
	})
	if err != nil {
		if st := apperr.HTTPStatus(err); st >= 400 && st < 500 {
			return nil, err
		}
		logging.InfraEvent(
			ctx, slog.LevelError, "sales.void.failed",
			slog.String("sale_id", id),
			logging.ErrorAttr(err),
		)
		return nil, apperr.Wrap("void sale", err)
	}

	if alreadyVoided {
		return &types.VoidSaleResponse{Success: true, SaleID: id, AlreadyVoided: true}, nil
	}
	logging.DomainEvent(
		ctx, "sales.void.completed",
		slog.String("sale_id", id),
	)

	return &types.VoidSaleResponse{Success: true, SaleID: id}, nil
}

// saleHasActiveReturns reports whether the sale has any non-voided/non-cancelled
// Return record. Used to block a void that would otherwise double-refund and
// double-restore stock for a sale whose items were already (partially) returned.
func (s *DefaultService) saleHasActiveReturns(
	ctx context.Context,
	repo plugincaps.CRUDPort,
	tenantID, companyID, saleID string,
) (bool, error) {
	const pageSize int32 = 100
	filters := pagination.SkipTotal(map[string]any{
		"sale_id":    saleID,
		"tenant_id":  tenantID,
		"company_id": companyID,
		"__fields":   []string{"status", "voided_at", "voided"},
	})
	for offset := int32(0); ; offset += pageSize {
		returns, _, err := repo.List(ctx, "Return", filters, pageSize, offset)
		if err != nil {
			return false, logging.LogInfraErrorAndReturn(ctx, "sales.void.returns_check_failed", "sales.service", "void", err)
		}
		for _, ret := range returns {
			status := strings.ToLower(crud.Stringify(ret["status"]))
			if status != "voided" && status != "cancelled" && ret["voided_at"] == nil && !conv.ToBool(ret["voided"]) {
				return true, nil
			}
		}
		if len(returns) < int(pageSize) {
			return false, nil
		}
	}
}

// checkSaleVoidable allows a void only for a completed sale. Parked/pending
// sales never took money or stock, cancelled/voided ones are already reversed,
// and refunded ones go through their returns.
func checkSaleVoidable(status string) error {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "completed":
		return nil
	case "voided":
		return apperr.Conflict("sale is already voided")
	default:
		return apperr.Conflict("only completed sales can be voided (status: " + status + ")")
	}
}

// voidSaleInvoices voids the invoice checkout issued for the sale, so a voided
// on-account sale no longer shows as receivable. What was due stays on the
// voided invoice: an aging as of a date before the void still shows it.
func (s *DefaultService) voidSaleInvoices(
	ctx context.Context,
	repo plugincaps.CRUDPort,
	tenantID, companyID, saleID, reason string,
	now time.Time,
) error {
	invoices, _, err := repo.ListForUpdate(ctx, "Invoice", map[string]any{
		"tenant_id":    tenantID,
		"company_id":   companyID,
		"sale_id":      saleID,
		"__skip_total": true,
	}, 50, 0)
	if err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "sales.void.invoice_lock_failed", "sales.service", "void_invoice", err)
	}
	for _, inv := range invoices {
		switch strings.ToLower(strings.TrimSpace(crud.Stringify(inv["status"]))) {
		case "voided", "cancelled":
			continue
		}
		invoiceID := crud.Stringify(inv["id"])
		update := map[string]any{
			"status":     "voided",
			"voided":     true,
			"voided_at":  now,
			"updated_at": now,
		}
		if reason != "" {
			update["notes"] = strings.TrimSpace(crud.Stringify(inv["notes"]) + "\nVoided with sale: " + reason)
		}
		written, err := repo.Update(ctx, "Invoice", invoiceID, update)
		if err != nil {
			return logging.LogInfraErrorAndReturn(ctx, "sales.void.invoice_update_failed", "sales.service", "void_invoice", err)
		}
		if written == nil {
			written = update
		}
		// The Invoice service's status event for voided (invoice.voided).
		if err := crud.PublishStatusChange(ctx, "Invoice", invoiceID, inv, written); err != nil {
			return err
		}
	}
	return nil
}

// checkVoidApprover consumes the void's approval token, when one is sent, and
// reports whether its approver may approve voids: sale:void plus pos:approve
// (supervisors) or pos:admin (managers). A token that is refused is an error
// saying why, never a silent "not approved".
func (s *DefaultService) checkVoidApprover(ctx context.Context, req types.VoidSaleRequest) (bool, error) {
	var spent approval.Claims
	ok, err := s.checkVoidApproval(ctx, req, func(ctx context.Context, token, tenantID, companyID string, want approval.Binding, now time.Time) (approval.Claims, error) {
		claims, err := approval.Consume(ctx, token, tenantID, companyID, want, now)
		spent = claims
		return claims, err
	})
	if err != nil || !ok {
		return ok, err
	}
	// The approval rolls back with the void if the void fails.
	return true, s.recordTillApproval(ctx, spent, "Void sale")
}

// A replay only needs to authenticate the original approval; claiming its
// already-used nonce would turn a successful void into an error on retry.
func (s *DefaultService) checkVoidReplayApprover(ctx context.Context, req types.VoidSaleRequest) (bool, error) {
	return s.checkVoidApproval(ctx, req, approval.VerifyFor)
}

func (s *DefaultService) checkVoidApproval(
	ctx context.Context,
	req types.VoidSaleRequest,
	verify func(context.Context, string, string, string, approval.Binding, time.Time) (approval.Claims, error),
) (bool, error) {
	token := strings.TrimSpace(req.ApprovalToken)
	if token == "" {
		return false, nil
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return false, err
	}
	claims, err := verify(ctx, token, resolved.TenantID, resolved.CompanyID,
		approval.Binding{Action: approval.ActionVoidSale, ResourceID: req.SaleID}, time.Now())
	if errors.Is(err, approval.ErrNonceClaim) {
		return false, err
	}
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "sales.void.approval_token_rejected",
			logging.ErrorAttr(err),
			slog.String("sale_id", req.SaleID),
		)
		return false, apperr.Forbidden(approval.RefusalMessage(err))
	}
	if claims.ApproverUserID == resolved.UserID || claims.AuthorityUserID() == resolved.UserID {
		return false, apperr.Forbidden("you cannot approve your own void")
	}
	allowed := func(resource, action string) bool {
		return s.auth.Authorize(ctx, plugincaps.AuthorizeRequest{
			UserID:    claims.AuthorityUserID(),
			TenantID:  resolved.TenantID,
			CompanyID: resolved.CompanyID,
			Action:    action,
			Resource:  resource,
		}).Allowed
	}
	if !allowed("Sale", plugincaps.ActionVoid) ||
		!(allowed("pos", plugincaps.ActionApprove) || allowed("pos", plugincaps.ActionAdmin)) {
		return false, apperr.Forbidden("the approving supervisor's role does not allow approving voids")
	}
	return true, nil
}

func (s *DefaultService) markSaleVoided(
	ctx context.Context,
	repo plugincaps.CRUDPort,
	tenantID, companyID, saleID, reason string,
	saleTotal float64,
	now time.Time,
	rawPayload any,
	decided []logicinvoke.Decision,
) (map[string]any, error) {
	// The same marks a generic void leaves on a voidable record.
	update := map[string]any{
		"status":      saleStatusVoided,
		"voided":      true,
		"voided_at":   now,
		"void_reason": reason,
		"updated_at":  now,
	}
	if userID := strings.TrimSpace(tenant.FromContext(ctx).UserID); userID != "" {
		update["voided_by_id"] = userID
	}
	// The over-ring rule that decided the void joins the checkout's rules.
	if raw, ok := logicinvoke.PayloadWithDecisions(rawPayload, decided); ok {
		update["raw_payload"] = raw
	}
	voided, err := repo.Update(ctx, "Sale", saleID, update)
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(
			ctx,
			"sales.op.failed",
			"sales.service",
			"op",
			fmt.Errorf("mark sale voided: %w", err),
		)
	}

	s.WriteAudit(ctx, "void", saleID, map[string]any{
		"tenant_id":  tenantID,
		"company_id": companyID,
		"reason":     reason,
		"total":      saleTotal,
		"at":         now,
	})
	return voided, nil
}

// saleVoidedPayload is what sale.voided carries: enough for a workflow to say
// which sale was voided, by whom, for how much and why, and for a rule of the
// company to judge it.
func saleVoidedPayload(sale map[string]any, reason string, total float64, companyID string) map[string]any {
	number := crud.Stringify(sale["sale_number"])
	if number == "" {
		number = crud.Stringify(sale["invoice_number"])
	}
	return map[string]any{
		"id":             crud.Stringify(sale["id"]),
		"status":         saleStatusVoided,
		"voided":         true,
		"voided_at":      sale["voided_at"],
		"voided_by_id":   sale["voided_by_id"],
		"void_reason":    reason,
		"reason":         reason,
		"sale_number":    number,
		"invoice_number": number,
		"total":          total,
		"currency":       crud.Stringify(sale["currency"]),
		"customer_id":    crud.Stringify(sale["customer_id"]),
		"customer_name":  crud.Stringify(sale["customer_name"]),
		"cashier_name":   crud.Stringify(sale["cashier_name"]),
		"session_id":     crud.Stringify(sale["session_id"]),
		"register_id":    crud.Stringify(sale["register_id"]),
		"company_id":     companyID,
	}
}
