package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// RecordPettyCashExpense books an expense paid in cash from an open POS
// drawer, in one transaction: the Expense (paid), its journal (Dr expense /
// Cr cash on hand) and the drawer pay-out. The drawer must be the caller's own
// open session (enforced by the POS drawer), and the payout is approved by
// someone who may approve expenses: the caller, or another user through a
// single-use approval token bound to the session and amount. The company's own
// expense policy may refuse it. A retry with the same idempotency_key returns
// the first recording.
func (s *DefaultService) RecordPettyCashExpense(ctx context.Context, req types.RecordPettyCashExpenseRequest) (map[string]any, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.RecordPettyCashExpense")
	defer span.End()
	ctx = s.ContextWithOp(ctx, "RecordPettyCashExpense")

	sessionID := strings.TrimSpace(req.SessionID)
	if sessionID == "" {
		return nil, apperr.Validation("session_id is required: petty cash is paid from an open POS drawer")
	}
	if !(req.Amount > 0) || math.IsInf(req.Amount, 0) {
		return nil, apperr.Validation("amount must be positive")
	}
	description := strings.TrimSpace(req.Description)
	if description == "" {
		return nil, apperr.Validation("description is required")
	}
	category := strings.TrimSpace(req.Category)
	if category == "" {
		category = "Petty Cash"
	}
	key := strings.TrimSpace(req.IdempotencyKey)
	if key == "" {
		return nil, apperr.Validation("idempotency_key is required")
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	decimals, err := s.ledgerDecimals(ctx, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return nil, err
	}
	// 10.555 EGP is not an amount of money: rounding it would book a figure
	// the user never entered.
	if _, whole := ledgerMinor(req.Amount, decimals); !whole {
		return nil, apperr.Validation(fmt.Sprintf("amount must be a whole number of the currency's minor units (%d decimals)", decimals))
	}
	amount := money.Round(req.Amount, decimals)
	if !(amount > 0) {
		return nil, apperr.Validation("amount must be positive")
	}
	supplierID := strings.TrimSpace(req.SupplierID)
	supplierName, err := s.expenseSupplier(ctx, resolved, supplierID, strings.TrimSpace(req.SupplierName), amount, req.TaxAmount, decimals)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	expenseID := uuid.NewSHA1(uuid.NameSpaceOID, []byte(resolved.TenantID+"|"+resolved.CompanyID+"|petty-cash|"+key)).String()

	var out map[string]any
	var budgetWarnings []string
	err = s.withJournalPostingTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		existing, err := s.Repo().Get(txCtx, "Expense", expenseID)
		if err != nil && !apperr.IsNotFound(err) {
			return fmt.Errorf("load petty cash expense: %w", err)
		}
		if existing != nil {
			if err := validateExpenseReplay(existing, amount, req.TaxAmount, decimals, category, description, supplierID, map[string]string{
				"payment_method": "cash", "session_id": sessionID,
				"reference_number": strings.TrimSpace(req.ReferenceNumber), "notes": strings.TrimSpace(req.Notes),
			}); err != nil {
				return err
			}
			out = map[string]any{"expense": existing, "status": "paid", "already_recorded": true}
			return nil
		}
		sess, err := s.Repo().Get(txCtx, "CashierSession", sessionID)
		if err != nil && !apperr.IsNotFound(err) {
			return err
		}
		if sess == nil || crud.Stringify(sess["company_id"]) != resolved.CompanyID {
			return apperr.NotFound("CashierSession", sessionID)
		}
		registerID := strings.TrimSpace(crud.Stringify(sess["register_id"]))
		if registerID == "" {
			return apperr.Validation("the POS session has no register to pay the cash from")
		}
		expense := map[string]any{
			"id":           expenseID,
			"tenant_id":    resolved.TenantID,
			"company_id":   resolved.CompanyID,
			"amount":       amount,
			"category":     category,
			"description":  description,
			"expense_date": localAccountingDay(now, s.companyLocation(txCtx, resolved.CompanyID)),
			"status":       "paid",
			"paid_at":      now,
			"paid_by":      crud.Stringify(sess["cashier_id"]),
			"tax_amount":   money.Round(req.TaxAmount, decimals),
			"raw_payload": map[string]any{
				"payment_method": "cash", "session_id": sessionID, "register_id": registerID,
				"reference_number": strings.TrimSpace(req.ReferenceNumber), "notes": strings.TrimSpace(req.Notes),
			},
		}
		setExpenseSupplier(expense, supplierID, supplierName)
		// The company's own policy first: nobody is asked to approve a payout
		// that it refuses.
		if err := s.checkPaidExpensePolicy(txCtx, resolved, expense, req.HasReceipt || strings.TrimSpace(req.ReferenceNumber) != ""); err != nil {
			return err
		}
		approver, err := s.approvePettyCash(txCtx, resolved, sessionID, strings.TrimSpace(req.ApprovalToken), amount, decimals)
		if err != nil {
			return err
		}
		expense["approved_by"] = approver
		created, warnings, err := s.bookPaidExpense(txCtx, resolved, expense, description, types.TransactionLedger{
			AccountType: "cash", Credit: amount, Notes: "Paid from the POS drawer for " + expenseReference(expense),
		})
		if err != nil {
			return err
		}
		budgetWarnings = warnings
		// A rule of the company may still refuse the expense: then the audit
		// trail names no cash that left the drawer.
		_, err = s.posOps.AdjustRegisterCash(audit.OnlyCommitted(txCtx), plugincaps.AdjustRegisterCashOpsRequest{
			RegisterID:     registerID,
			SessionID:      sessionID,
			Type:           "expense",
			Amount:         amount,
			Reason:         "expense",
			TenantID:       resolved.TenantID,
			CompanyID:      resolved.CompanyID,
			ReferenceType:  "expense",
			ReferenceID:    expenseID,
			Notes:          description,
			IdempotencyKey: "petty-cash:" + expenseID,
		})
		if err != nil {
			return err
		}
		if err := s.announcePaidExpense(txCtx, resolved, expense); err != nil {
			return err
		}
		out = map[string]any{"expense": created, "status": "paid", "amount": amount}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(budgetWarnings) > 0 {
		out["budget_warnings"] = budgetWarnings
	}
	return out, nil
}

// approvePettyCash returns who approves a petty cash payout: the caller when
// they may approve expenses, else the approver behind token (action
// petty_cash, bound to the session and amount), who must hold expense:approve
// and be someone other than the caller.
func (s *DefaultService) approvePettyCash(ctx context.Context, resolved tenant.ResolvedScope, sessionID, token string, amount float64, decimals int) (string, error) {
	caller := strings.TrimSpace(tenant.FromContext(ctx).UserID)
	if s.authz != nil && s.authz.CheckPermission(ctx, "expense", string(plugincaps.ActionApprove)) == nil {
		return caller, nil
	}
	details := map[string]any{"approval_action": approval.ActionPettyCash, "resource_id": sessionID, "amount": amount}
	refuse := func(reason, msg string) error {
		out := map[string]any{"reason": reason}
		for k, v := range details {
			out[k] = v
		}
		return apperr.Forbidden(msg).WithDetails(out)
	}
	if token == "" {
		return "", refuse("approval_required", "a manager must approve paying an expense from the drawer")
	}
	claims, err := approval.Consume(ctx, token, resolved.TenantID, resolved.CompanyID, approval.Binding{
		Action: approval.ActionPettyCash, ResourceID: sessionID, Amount: &amount, AmountRequired: true, AmountTolerance: money.FromMinor(1, decimals),
	}, time.Now())
	if errors.Is(err, approval.ErrNonceClaim) {
		return "", err
	}
	if err != nil {
		return "", refuse("approval_refused", approval.RefusalMessage(err))
	}
	if claims.ApproverUserID == caller || claims.AuthorityUserID() == caller {
		return "", refuse("approval_refused", "you cannot approve your own petty cash payout")
	}
	if _, err := plugincaps.RoleLimitsForUser(ctx, s.authz, plugincaps.AuthorizeRequest{
		UserID: claims.AuthorityUserID(), TenantID: resolved.TenantID, CompanyID: resolved.CompanyID,
		Action: plugincaps.ActionApprove, Resource: "expense",
	}); err != nil {
		return "", refuse("approval_refused", "the approving user may not approve expenses")
	}
	return claims.ApproverUserID, nil
}
