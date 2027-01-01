package service

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// paidExpenseAccountTypes maps how an expense was paid to the account it was
// paid from.
var paidExpenseAccountTypes = map[string]string{
	"cash":          "cash",
	"card":          "bank",
	"bank_transfer": "bank",
}

// RecordPaidExpense books an expense that was already paid, in one
// transaction: the Expense (paid, approved by the caller, who holds
// expense:approve) and its journal (Dr expense / Cr cash or bank). There is no
// submit/approve/reimburse round: a shop owner records what they spent. The
// company's own expense policy may still refuse it. A retry with the same
// idempotency_key returns the first recording.
func (s *DefaultService) RecordPaidExpense(ctx context.Context, req types.RecordPaidExpenseRequest) (map[string]any, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.RecordPaidExpense")
	defer span.End()
	ctx = s.ContextWithOp(ctx, "RecordPaidExpense")

	if !(req.Amount > 0) || math.IsInf(req.Amount, 0) {
		return nil, apperr.Validation("amount must be positive")
	}
	description := strings.TrimSpace(req.Description)
	if description == "" {
		return nil, apperr.Validation("description is required")
	}
	category := strings.TrimSpace(req.Category)
	if category == "" {
		category = "General"
	}
	method := strings.ToLower(strings.TrimSpace(req.PaymentMethod))
	if method == "" {
		method = "cash"
	}
	accountType, ok := paidExpenseAccountTypes[method]
	if !ok {
		return nil, apperr.Validation("payment_method must be cash, card or bank_transfer")
	}
	rawDate := strings.TrimSpace(req.ExpenseDate)
	var expenseDate time.Time
	if rawDate != "" {
		d, err := time.Parse("2006-01-02", rawDate)
		if err != nil {
			return nil, apperr.Validation("expense_date must be a YYYY-MM-DD date")
		}
		expenseDate = d
	}
	key := strings.TrimSpace(req.IdempotencyKey)
	if key == "" {
		return nil, apperr.Validation("idempotency_key is required")
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	if resolved.CompanyID == "" {
		return nil, apperr.Validation("select a company to record an expense")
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
	if err := s.checkCostCenters(ctx, resolved.TenantID, resolved.CompanyID, req.CostCenterID); err != nil {
		return nil, err
	}
	supplierID := strings.TrimSpace(req.SupplierID)
	supplierName, err := s.expenseSupplier(ctx, resolved, supplierID, strings.TrimSpace(req.SupplierName), amount, req.TaxAmount, decimals)
	if err != nil {
		return nil, err
	}
	caller := strings.TrimSpace(tenant.FromContext(ctx).UserID)
	now := time.Now().UTC()
	expenseID := uuid.NewSHA1(uuid.NameSpaceOID, []byte(resolved.TenantID+"|"+resolved.CompanyID+"|paid-expense|"+key)).String()

	var out map[string]any
	var budgetWarnings []string
	err = s.withJournalPostingTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		existing, err := s.Repo().Get(txCtx, "Expense", expenseID)
		if err != nil && !apperr.IsNotFound(err) {
			return fmt.Errorf("load expense: %w", err)
		}
		if existing != nil {
			if err := validateExpenseReplay(existing, amount, req.TaxAmount, decimals, category, description, supplierID, map[string]string{
				"payment_method": method, "payment_account_id": strings.TrimSpace(req.PaymentAccountID),
				"reference_number": strings.TrimSpace(req.ReferenceNumber), "notes": strings.TrimSpace(req.Notes),
			}); err != nil {
				return err
			}
			if strings.TrimSpace(req.CostCenterID) != crud.Stringify(existing["cost_center_id"]) ||
				(rawDate != "" && !parseJournalDate(existing["expense_date"]).Equal(expenseDate)) {
				return apperr.Conflict("idempotency_key already belongs to a different expense")
			}
			out = map[string]any{"expense": existing, "status": "paid", "already_recorded": true}
			return nil
		}
		if rawDate == "" {
			expenseDate = localAccountingDay(now, s.companyLocation(txCtx, resolved.CompanyID))
		}
		credit := types.TransactionLedger{AccountType: accountType}
		if ref := strings.TrimSpace(req.PaymentAccountID); ref != "" {
			account, err := s.expensePaymentAccount(txCtx, resolved.TenantID, resolved.CompanyID, ref)
			if err != nil {
				return err
			}
			credit = types.TransactionLedger{AccountID: account}
		}
		expense := map[string]any{
			"id":           expenseID,
			"tenant_id":    resolved.TenantID,
			"company_id":   resolved.CompanyID,
			"amount":       amount,
			"category":     category,
			"description":  description,
			"expense_date": expenseDate,
			"status":       "paid",
			"approved_by":  caller,
			"paid_at":      now,
			"tax_amount":   money.Round(req.TaxAmount, decimals),
			"raw_payload": map[string]any{
				"payment_method":     method,
				"payment_account_id": strings.TrimSpace(req.PaymentAccountID),
				"reference_number":   strings.TrimSpace(req.ReferenceNumber),
				"notes":              strings.TrimSpace(req.Notes),
			},
		}
		setExpenseSupplier(expense, supplierID, supplierName)
		if center := strings.TrimSpace(req.CostCenterID); center != "" {
			expense["cost_center_id"] = center
		}
		receipts := cleanReceiptURLs(req.ReceiptURLs)
		if len(receipts) > 0 {
			expense["raw_payload"].(map[string]any)["receipt_urls"] = receipts
		}
		hasReceipt := req.HasReceipt || len(receipts) > 0 || strings.TrimSpace(req.ReferenceNumber) != ""
		if err := s.checkPaidExpensePolicy(txCtx, resolved, expense, hasReceipt); err != nil {
			return err
		}
		credit.Credit = amount
		created, warnings, err := s.bookPaidExpense(txCtx, resolved, expense, description, credit)
		if err != nil {
			return err
		}
		budgetWarnings = warnings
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

func validateExpenseReplay(existing map[string]any, amount, tax float64, decimals int, category, description, supplierID string, fields map[string]string) error {
	conflict := func() error { return apperr.Conflict("idempotency_key already belongs to a different expense") }
	storedAmount, ok := conv.AsFloat64(existing["amount"])
	if !ok {
		return conflict()
	}
	cmp, ok := money.CompareRounded(storedAmount, amount, decimals)
	taxCmp, taxOK := money.CompareRounded(expenseTax(existing), tax, decimals)
	if !ok || cmp != 0 || !taxOK || taxCmp != 0 || strings.TrimSpace(crud.Stringify(existing["supplier_id"])) != supplierID ||
		!strings.EqualFold(strings.TrimSpace(crud.Stringify(existing["status"])), "paid") ||
		strings.TrimSpace(crud.Stringify(existing["category"])) != category ||
		strings.TrimSpace(crud.Stringify(existing["description"])) != description {
		return conflict()
	}
	raw, err := conv.JSONObject(existing["raw_payload"])
	if err != nil || raw == nil {
		return conflict()
	}
	for field, want := range fields {
		if strings.TrimSpace(crud.Stringify(raw[field])) != want {
			return conflict()
		}
	}
	return nil
}

// bookPaidExpense stores an expense already paid and books it, in the
// caller's transaction: the budget check, the Expense row and its journal
// (Dr expense / credit, the cash or bank line it was paid from). It returns
// the stored row and any budget warnings.
func (s *DefaultService) bookPaidExpense(
	txCtx context.Context,
	resolved tenant.ResolvedScope,
	expense map[string]any,
	description string,
	credit types.TransactionLedger,
) (map[string]any, []string, error) {
	expenseID := fmt.Sprint(expense["id"])
	txCtx, decisions := logicinvoke.WithDecisions(txCtx)
	check := s.expenseBudgetRequest(txCtx, resolved.TenantID, resolved.CompanyID, expenseID, expense)
	if approver := crud.Stringify(expense["approved_by"]); approver != tenant.FromContext(txCtx).UserID && ownRule(txCtx, budgetOverageLogicKey) {
		// Whoever approved a payout at the till answers for its budget too.
		_, err := plugincaps.RoleLimitsForUser(plugincaps.WithSilentPermissionCheck(txCtx), s.authz, plugincaps.AuthorizeRequest{
			UserID: approver, TenantID: resolved.TenantID, CompanyID: resolved.CompanyID,
			Action: plugincaps.ActionApprove, Resource: "budget",
		})
		check.Approved = err == nil
	}
	warnings, err := s.checkBudget(txCtx, check)
	if err != nil {
		return nil, nil, err
	}
	if raw, ok := payloadAfterChecks(expense["raw_payload"], decisions.List(), warnings); ok {
		expense["raw_payload"] = raw
	}
	created, err := s.Repo().Create(txCtx, "Expense", expense)
	if err != nil {
		return nil, nil, fmt.Errorf("create expense: %w", err)
	}
	refNum := expenseReference(created)
	if credit.Notes == "" {
		credit.Notes = "Paid for expense " + refNum
	}
	// The reference is the description unless a receipt number was given.
	debitNote := "Expense " + refNum
	if description != refNum {
		debitNote += ": " + description
	}
	decimals, err := s.ledgerDecimals(txCtx, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return nil, nil, err
	}
	date, _ := expense["expense_date"].(time.Time)
	if _, err := s.postDocumentJournalAs(txCtx, resolved.TenantID, resolved.CompanyID, "expense", expenseID, "Expense", expenseDocumentNumber(created), refNum, date,
		append(s.expenseDebitLines(txCtx, resolved.TenantID, resolved.CompanyID, created, decimals, debitNote), credit)); err != nil {
		return nil, nil, err
	}
	return created, warnings, nil
}

// announcePaidExpense tells of an expense recorded as paid, in the office or at
// a till: the company's rules may refuse it, and workflows can start on it (and
// add an approval step of their own when an owner wants one).
func (s *DefaultService) announcePaidExpense(txCtx context.Context, resolved tenant.ResolvedScope, expense map[string]any) error {
	base, err := s.companyBaseCurrency(txCtx, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return err
	}
	day, _ := expense["expense_date"].(time.Time)
	id := crud.Stringify(expense["id"])
	return s.announce(txCtx, "Expense", id, events.ExpenseRecorded, nil, map[string]any{
		"id": id, "name": expense["description"], "description": expense["description"],
		"amount": expense["amount"], "currency": base, "category": expense["category"],
		"expense_date": day.Format(time.DateOnly), "payment_method": crud.Stringify(expenseRawPayload(expense)["payment_method"]),
		"status": "paid", "recorded_by": strings.TrimSpace(tenant.FromContext(txCtx).UserID),
	})
}

func setExpenseSupplier(expense map[string]any, id, name string) {
	if id != "" {
		expense["supplier_id"] = id
	}
	if name != "" {
		expense["supplier_name"] = name
	}
}

// cleanReceiptURLs keeps the non-blank receipt file URLs, at most ten.
func cleanReceiptURLs(urls []string) []string {
	out := make([]string, 0, len(urls))
	for _, u := range urls {
		if u = strings.TrimSpace(u); u != "" && len(out) < 10 {
			out = append(out, u)
		}
	}
	return out
}
