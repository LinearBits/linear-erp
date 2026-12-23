package service

import (
	"context"
	"fmt"
	"maps"
	"math"
	"strings"

	commissionstypes "github.com/LinearBits/linear-erp/internal/modules/commissions/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// systemEntryFields are written only by the sale and invoice subscribers and
// the approve/pay/void actions.
var systemEntryFields = []string{
	"entry_type", "source_entry_id", "return_id", "commission_rule_id",
	"commission_base", "logic_tier", "logic_rule_id",
	"invoice_id", "credit_note_id", "earn_on", "earned_date", "event_key", "payroll_item_id",
	"approved_by", "approved_at", "paid_by", "paid_at", "payment_method", "payment_reference",
	"self_approval_reason",
	// Set by voidCommissionEntries with the status, the reason and the
	// accrual reversal; a bare flag would make the entry read as voided
	// while it stays approved and payable.
	"voided", "voided_at", "voided_by_id", "void_reason",
}

// systemEntryLockedFields may not change on a system-generated entry.
var systemEntryLockedFields = []string{"employee_id", "sale_id", "commission_amount"}

// PrepareManualEntryCreate applies to generic (API/UI/workflow) creates:
// system entries come only from the sale subscribers, so anything created
// here is a pending manual adjustment with a reason, never for oneself.
func (s *Service) PrepareManualEntryCreate(ctx context.Context, data map[string]any) error {
	if status := strings.ToLower(strings.TrimSpace(conv.AsString(data["status"]))); status != "" && status != "pending" {
		return apperr.Validation("a manual commission entry must start as pending")
	}
	data["status"] = "pending"
	for _, f := range systemEntryFields {
		delete(data, f)
	}
	data["entry_type"] = commissionstypes.EntryTypeManual
	data["earned_date"] = s.companyDay(ctx, s.deps.Now(ctx))
	reason := strings.TrimSpace(conv.AsString(data["adjustment_reason"]))
	if reason == "" {
		return apperr.Validation("adjustment_reason is required for a manual commission entry")
	}
	data["adjustment_reason"] = reason
	if err := s.checkManualAmount(ctx, data); err != nil {
		return err
	}
	return s.ensureNotOwnEntry(ctx, strings.TrimSpace(conv.AsString(data["employee_id"])))
}

// maxManualCommission is the largest amount, either way, commission_amount
// (numeric(14,4)) holds.
const maxManualCommission = 9_999_999_999.9999

// checkManualAmount refuses a manual amount the company's currency cannot
// pay (more decimals than its minor units: the journals post the rounded
// amount, so the entry and the ledger would disagree) or the column cannot
// hold.
func (s *Service) checkManualAmount(ctx context.Context, data map[string]any) error {
	amount, ok := conv.AsFloat64(data["commission_amount"])
	if !ok {
		return nil
	}
	if math.Abs(amount) > maxManualCommission {
		return apperr.Validation("commission_amount is too large")
	}
	decimals, err := s.companyDecimals(ctx)
	if err != nil {
		return err
	}
	if money.ToMinor(amount, 4) != money.ToMinor(money.Round(amount, decimals), 4) {
		return apperr.Validation(fmt.Sprintf("commission_amount can have at most %d decimal places in the company's currency", decimals))
	}
	return nil
}

// GuardEntryUpdate applies to generic updates of a CommissionEntry. doc is the
// merged stored+patch document the CRUD update hook receives; only patch keys
// are persisted from it afterwards.
func (s *Service) GuardEntryUpdate(ctx context.Context, id string, doc map[string]any) error {
	crudPort := s.deps.CRUD
	existing, err := crudPort.Get(ctx, entityCommissionEntry, id)
	if err != nil {
		return err
	}
	if err := s.checkEntryUpdate(ctx, existing, doc); err != nil {
		return err
	}
	// Validate the amount only when it changes: an unrelated edit
	// (description, void) does not re-check what a sale, void or return wrote.
	check := maps.Clone(doc)
	if !fieldChanged(existing, doc, "commission_amount") {
		delete(check, "commission_amount")
	}
	if err := NormalizeCommissionEntryUpdate(ctx, check); err != nil {
		return err
	}
	// A changed amount is held to what a new manual entry is: no more
	// decimals than the currency pays, or the entry and its journal disagree.
	if _, changed := check["commission_amount"]; changed {
		if err := s.checkManualAmount(ctx, check); err != nil {
			return err
		}
	}
	maps.Copy(doc, check)
	return nil
}

func (s *Service) checkEntryUpdate(ctx context.Context, existing, patch map[string]any) error {
	for _, f := range systemEntryFields {
		patch[f] = existing[f]
	}
	entryType := strings.ToLower(strings.TrimSpace(conv.AsString(existing["entry_type"])))
	if entryType != "" && entryType != commissionstypes.EntryTypeManual {
		for _, f := range systemEntryLockedFields {
			if fieldChanged(existing, patch, f) {
				return apperr.Forbidden(f + " of a system-generated commission entry cannot be edited; post a manual adjustment instead")
			}
		}
	}
	// Required on create (PrepareManualEntryCreate); a save cannot blank it.
	if entryType == commissionstypes.EntryTypeManual && fieldChanged(existing, patch, "adjustment_reason") &&
		strings.TrimSpace(conv.AsString(patch["adjustment_reason"])) == "" {
		return apperr.Validation("adjustment_reason is required for a manual commission entry")
	}
	current := strings.ToLower(strings.TrimSpace(conv.AsString(existing["status"])))
	if raw, ok := patch["status"]; ok {
		next := strings.ToLower(strings.TrimSpace(conv.AsString(raw)))
		switch {
		case next == current || next == "":
		default:
			return apperr.Forbidden("commission entry status changes go through approve, mark paid or void")
		}
	}
	if !isPendingStatus(current) {
		for _, f := range []string{"employee_id", "sale_id", "commission_amount"} {
			if fieldChanged(existing, patch, f) {
				return apperr.Forbidden(f + " of an approved, paid or voided commission entry cannot be edited")
			}
		}
	}
	touchesMoney := fieldChanged(existing, patch, "commission_amount") ||
		fieldChanged(existing, patch, "employee_id") ||
		fieldChanged(existing, patch, "sale_id") ||
		fieldChanged(existing, patch, "status")
	if !touchesMoney {
		return nil
	}
	if err := refuseOthersManualMoneyEdit(ctx, entryType, existing, patch); err != nil {
		return err
	}
	if err := s.ensureNotOwnEntry(ctx, strings.TrimSpace(conv.AsString(existing["employee_id"]))); err != nil {
		return err
	}
	if next, ok := patch["employee_id"]; ok {
		return s.ensureNotOwnEntry(ctx, strings.TrimSpace(conv.AsString(next)))
	}
	return nil
}

// GuardEntryDelete lets only a pending manual adjustment be deleted, and not
// by the employee it is for. Approved and paid entries have posted journals;
// an entry a sale, void or return created is cancelled by voiding it, which
// asks for a manager and a reason (deleting a pending clawback would quietly
// cancel it).
func (s *Service) GuardEntryDelete(ctx context.Context, id string) error {
	crudPort := s.deps.CRUD
	existing, err := crudPort.Get(ctx, entityCommissionEntry, id)
	if err != nil {
		return err
	}
	switch strings.ToLower(strings.TrimSpace(conv.AsString(existing["status"]))) {
	case "approved", "paid":
		return apperr.Forbidden("an approved or paid commission entry cannot be deleted; void it or enter an adjustment")
	}
	if err := s.ensureNotOwnEntry(ctx, strings.TrimSpace(conv.AsString(existing["employee_id"]))); err != nil {
		return err
	}
	if entryType := strings.ToLower(strings.TrimSpace(conv.AsString(existing["entry_type"]))); entryType != "" && entryType != commissionstypes.EntryTypeManual {
		return apperr.Conflict("a commission entry created by a sale, void or return cannot be deleted; void it with a reason instead")
	}
	return nil
}

func fieldChanged(existing, patch map[string]any, field string) bool {
	next, ok := patch[field]
	if !ok {
		return false
	}
	if field == "commission_amount" {
		// Compared at the stored precision, numeric(14,4).
		return money.ToMinor(conv.ToFloat64(next), 4) != money.ToMinor(conv.ToFloat64(existing[field]), 4)
	}
	return !strings.EqualFold(strings.TrimSpace(conv.AsString(next)), strings.TrimSpace(conv.AsString(existing[field])))
}

// ensureNotOwnEntry rejects writes to the acting user's own commission, by
// user id or via the Employee record linked to that user.
func (s *Service) ensureNotOwnEntry(ctx context.Context, employeeID string) error {
	userID := strings.TrimSpace(tenant.FromContext(ctx).UserID)
	if userID == "" || employeeID == "" {
		return nil
	}
	if employeeID == userID {
		return apperr.Forbidden("you cannot create or change your own commission entry")
	}
	crudPort := s.deps.CRUD
	emp, err := crudPort.Get(ctx, "Employee", employeeID)
	if err != nil {
		if apperr.IsNotFound(err) {
			return nil
		}
		return err
	}
	if strings.TrimSpace(conv.AsString(emp["user_id"])) == userID {
		return apperr.Forbidden("you cannot create or change your own commission entry")
	}
	return nil
}
