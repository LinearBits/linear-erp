package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	commissionstypes "github.com/LinearBits/linear-erp/internal/modules/commissions/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const selfApprovalMinReason = 3

// selfApprovalCheck decides, once per request, whether the caller may approve
// their own manual adjustment: an owner or tenant admin who is the company's
// only user able to approve commission entries.
type selfApprovalCheck struct {
	svc     *Service
	checked bool
	err     error
}

func (c *selfApprovalCheck) allow(ctx context.Context, reason string) error {
	if !c.checked {
		c.checked = true
		c.err = c.svc.soleApproverError(ctx)
	}
	if c.err != nil {
		return c.err
	}
	if len([]rune(reason)) < selfApprovalMinReason {
		return apperr.Validation("you are this company's only approver: give a reason (at least 3 characters) to approve your own commission adjustment").
			WithDetails(map[string]any{"reason": "self_approval_reason_required"})
	}
	return nil
}

func (s *Service) soleApproverError(ctx context.Context) error {
	refused := apperr.Forbidden("a manual commission adjustment must be approved by someone other than its author")
	scope := tenant.FromContext(ctx)
	if !isOwnerOrTenantAdmin(scope.Role) && !isOwnerOrTenantAdmin(scope.BaseRoleType) {
		return refused
	}
	others, err := plugincaps.CountCompanyApprovers(ctx, s.authz, plugincaps.AuthorizeRequest{
		UserID: scope.UserID, TenantID: scope.TenantID, CompanyID: scope.CompanyID,
		Resource: "commission_entries", Action: plugincaps.ActionEdit,
	}, 1)
	if err != nil {
		if errors.Is(err, plugincaps.ErrApproverCountUnavailable) {
			return refused
		}
		return err
	}
	if others > 0 || strings.TrimSpace(scope.UserID) == "" {
		return refused
	}
	return nil
}

func isOwnerOrTenantAdmin(role string) bool {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "owner", "tenant_admin":
		return true
	}
	return false
}

func (s *Service) auditSelfApproval(ctx context.Context, id, reason string) {
	scope := tenant.FromContext(ctx)
	logging.DomainEvent(ctx, "commissions.entry_self_approved",
		slog.String("commission_entry_id", id),
		slog.String("approved_by", scope.UserID),
		slog.String("reason", reason),
	)
	s.deps.Audit.Write(ctx, entityCommissionEntry, id, "self_approve", map[string]any{
		"approved_by":          scope.UserID,
		"role":                 scope.Role,
		"self_approval_reason": reason,
	})
}

// entryFields reads an entry row regardless of status (viewEntry skips voided rows).
func entryFields(row map[string]any) entryView {
	e, _ := viewEntry(row)
	if e.Status == "" {
		e.Status = "pending"
	}
	return e
}

// isPendingStatus reports an entry awaiting approval (every writer sets
// "pending"; the view maps a blank status to it).
func isPendingStatus(status string) bool {
	return status == "pending"
}

func accrualJournal(ctx context.Context, e entryView, now time.Time, decimals int) *plugincaps.JournalEntryRequest {
	return commissionJournal(ctx, e, now, decimals, "commission-approve:", "Commission accrued", acctCommissionExpense, acctCommissionsPayable)
}

// accrualReversalJournal reverses the approval journal of an approved entry.
func accrualReversalJournal(ctx context.Context, e entryView, now time.Time, decimals int) *plugincaps.JournalEntryRequest {
	if e.Status != "approved" {
		return nil
	}
	reversal := commissionJournal(ctx, e, now, decimals, "commission-void:", "Commission accrual reversed", acctCommissionsPayable, acctCommissionExpense)
	if reversal != nil {
		reversal.CostSource.Reverses = "commission-approve:" + e.ID
	}
	return reversal
}

// commissionJournal moves the entry amount, rounded to the currency's
// decimals, from credit to debit; a negative amount swaps the sides. A zero
// amount posts nothing.
func commissionJournal(ctx context.Context, e entryView, now time.Time, decimals int, dedupePrefix, description, debit, credit string) *plugincaps.JournalEntryRequest {
	amount := money.Round(e.Amount, decimals)
	if amount == 0 {
		return nil
	}
	if amount < 0 {
		debit, credit, amount = credit, debit, -amount
	}
	return &plugincaps.JournalEntryRequest{
		CompanyID:   tenant.FromContext(ctx).CompanyID,
		Date:        now,
		Description: description,
		Lines: []plugincaps.JournalLine{
			{AccountID: debit, Debit: amount, Description: description},
			{AccountID: credit, Credit: amount, Description: description},
		},
		ReferenceType: "commission_entry",
		ReferenceID:   e.ID,
		JournalType:   "commission",
		DedupeKey:     dedupePrefix + e.ID,
		CostSource:    plugincaps.CostSource{EmployeeID: e.EmployeeID},
	}
}

func (s *Service) postJournal(ctx context.Context, req plugincaps.JournalEntryRequest) error {
	res, err := s.financePost.PostJournalEntry(ctx, req)
	if err != nil {
		return err
	}
	if !res.Posted {
		return apperr.Validation("journal was not posted: " + strings.Join(res.ValidationErrors, "; "))
	}
	return nil
}

// drawerPayout is the cash of one entry paid from a drawer: out for the
// employee, or back in for an entry that takes commission back. A drawer counts
// an amount by the type of its movement, so those are two types, and together
// they take out what the journals of the payout take out of cash.
func drawerPayout(ctx context.Context, entryID string, amount float64) plugincaps.AdjustRegisterCashOpsRequest {
	scope := tenant.FromContext(ctx)
	req := plugincaps.AdjustRegisterCashOpsRequest{
		Type: "commission_payout", Amount: amount, Reason: "commission_payout",
		TenantID: scope.TenantID, CompanyID: scope.CompanyID,
		ReferenceType: "commission_payout", ReferenceID: entryID,
		Notes: "Commission payout " + entryID, IdempotencyKey: "commission-payout-cash:" + entryID,
	}
	if amount < 0 {
		req.Type, req.Amount, req.Notes = "pay_in", -amount, "Commission taken back "+entryID
	}
	return req
}

// ensureNotOwnCommission refuses approving or paying one's own commission (by
// user, linked employee or session employee).
func (s *Service) ensureNotOwnCommission(ctx context.Context, row map[string]any) error {
	return s.ensureNotOwnCommissionAction(ctx, strings.TrimSpace(conv.AsString(row["employee_id"])), "you cannot approve or pay your own commission")
}

func (s *Service) ensureNotOwnCommissionAction(ctx context.Context, employeeID, msg string) error {
	scope := tenant.FromContext(ctx)
	employeeID = strings.TrimSpace(employeeID)
	if scope.EmployeeID != "" && employeeID == strings.TrimSpace(scope.EmployeeID) {
		return apperr.Forbidden(msg)
	}
	if err := s.ensureNotOwnEntry(ctx, employeeID); err != nil {
		if apperr.IsForbidden(err) {
			return apperr.Forbidden(msg)
		}
		return err
	}
	return nil
}

// negativeAdjustment reports whether e is a manual adjustment taking
// commission back.
func negativeAdjustment(e entryView, decimals int) bool {
	return e.Type == commissionstypes.EntryTypeManual && money.Round(e.Amount, decimals) < 0
}

// requestedEntries reads the entries a request names, by id, to tell its
// negative adjustments from the rest before any is paid. Each entry is read
// again, locked, when it is paid.
func (s *Service) requestedEntries(ctx context.Context, ids []string) (map[string]entryView, error) {
	refs := make([]plugincaps.EntityRef, len(ids))
	for i, id := range ids {
		refs[i] = plugincaps.EntityRef{Entity: entityCommissionEntry, ID: id}
	}
	rows, err := plugincaps.GetEach(ctx, s.deps.CRUD, refs)
	if err != nil {
		return nil, fmt.Errorf("read the commission entries to pay: %w", err)
	}
	out := make(map[string]entryView, len(rows))
	for ref, row := range rows {
		out[ref.ID] = entryFields(row)
	}
	return out, nil
}

// isOwnManualAdjustment reports a manual adjustment the caller entered.
func isOwnManualAdjustment(ctx context.Context, row map[string]any) bool {
	userID := strings.TrimSpace(tenant.FromContext(ctx).UserID)
	entryType := strings.ToLower(strings.TrimSpace(conv.AsString(row["entry_type"])))
	return entryType == "manual" && userID != "" &&
		strings.TrimSpace(conv.AsString(row["created_by_id"])) == userID
}

// errorMessage is what the user is told about an entry that failed: the
// refusal's own message, without the transaction and error-code wrapping.
func errorMessage(err error) string {
	var appErr *apperr.AppError
	if errors.As(err, &appErr) && appErr.Message != "" {
		return appErr.Message
	}
	return err.Error()
}

// errorCode is the "reason" detail of an application error, if any.
func errorCode(err error) string {
	var appErr *apperr.AppError
	if errors.As(err, &appErr) {
		if d, ok := appErr.Details.(map[string]any); ok {
			return conv.AsString(d["reason"])
		}
	}
	return ""
}
