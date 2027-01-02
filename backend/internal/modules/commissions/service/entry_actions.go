package service

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Commission entry lifecycle. Approving accrues the commission
// (Dr commission_expense / Cr commissions_payable), marking it paid settles
// it (Dr commissions_payable / Cr cash or bank) and voiding an approved
// entry reverses the accrual. A negative entry (clawback) posts the mirror
// image. Each entry runs in its own transaction: row locked, transition
// checked, journal posted, row stamped.

const (
	acctCommissionExpense  = "commission_expense"
	acctCommissionsPayable = "commissions_payable"
	acctPOSCash            = "cash"
	acctBank               = "bank"

	maxEntriesPerAction = 200
)

// CommissionEntriesInput selects the entries an action applies to: the one ID
// names, the ones in IDs, or both. What refuses an entry named alone by ID is
// the answer of the call; otherwise each entry has a result of its own. Reason
// is required only when the company's sole approver approves a manual
// adjustment they entered themselves.
type CommissionEntriesInput struct {
	ID     string   `json:"id,omitempty"`
	IDs    []string `json:"ids"`
	Reason string   `json:"reason,omitempty"`
}

// MarkCommissionEntriesPaidInput is the payload of markCommissionEntriesPaid.
type MarkCommissionEntriesPaidInput struct {
	ID            string   `json:"id,omitempty"`
	IDs           []string `json:"ids"`
	PaymentMethod string   `json:"payment_method"`
	Reference     string   `json:"reference"`
	RegisterID    string   `json:"register_id,omitempty"`
	SessionID     string   `json:"session_id,omitempty"`
}

// VoidCommissionEntriesInput is the payload of voidCommissionEntries.
type VoidCommissionEntriesInput struct {
	ID     string   `json:"id,omitempty"`
	IDs    []string `json:"ids"`
	Reason string   `json:"reason"`
}

// CommissionEntryActionResult is one entry's outcome.
type CommissionEntryActionResult struct {
	ID          string `json:"id"`
	OK          bool   `json:"ok"`
	Status      string `json:"status,omitempty"`
	AlreadyDone bool   `json:"already_done,omitempty"`
	Error       string `json:"error,omitempty"`
	// Code is the machine-readable refusal (e.g. self_approval_reason_required).
	Code string `json:"code,omitempty"`

	refusal error
}

// CommissionEntriesActionResult reports every requested entry.
type CommissionEntriesActionResult struct {
	Results   []CommissionEntryActionResult `json:"results"`
	Succeeded int                           `json:"succeeded"`
	Failed    int                           `json:"failed"`
}

// alone is what refused the entry a call named by its id and nothing else. A
// workflow step and the page of a record have no list to show it in.
func (r CommissionEntriesActionResult) alone(ids []string) error {
	if len(ids) == 0 && len(r.Results) == 1 {
		return r.Results[0].refusal
	}
	return nil
}

type entryTransition struct {
	patch      map[string]any
	journals   []plugincaps.JournalEntryRequest
	drawerReqs []plugincaps.AdjustRegisterCashOpsRequest
	done       bool
}

// ApproveCommissionEntries moves pending entries to approved and accrues them.
// A manual adjustment needs an approver other than its author, unless the
// author is an owner/tenant admin and the company's only approver: they may
// approve it with a reason (at least 3 characters), kept on the entry.
func (s *Service) ApproveCommissionEntries(ctx context.Context, in CommissionEntriesInput) (CommissionEntriesActionResult, error) {
	ids, err := s.prepareEntryAction(ctx, append([]string{in.ID}, in.IDs...), "approving")
	if err != nil {
		return CommissionEntriesActionResult{}, err
	}
	decimals, err := s.companyDecimals(ctx)
	if err != nil {
		return CommissionEntriesActionResult{}, err
	}
	reason := strings.TrimSpace(in.Reason)
	selfApproval := &selfApprovalCheck{svc: s}
	selfApproved := map[string]bool{}
	out, err := s.runEntryAction(ctx, "approve", ids, func(ctx context.Context, e entryView, row map[string]any, now time.Time) (entryTransition, error) {
		switch {
		case e.Status == "approved":
			return entryTransition{done: true}, nil
		case !isPendingStatus(e.Status):
			return entryTransition{}, apperr.Conflict("only a pending commission entry can be approved (status: " + e.Status + ")")
		}
		if err := s.ensureNotOwnCommission(ctx, row); err != nil {
			return entryTransition{}, err
		}
		t := entryTransition{patch: map[string]any{
			"status":      "approved",
			"approved_by": tenant.FromContext(ctx).UserID,
			"approved_at": now,
		}}
		if isOwnManualAdjustment(ctx, row) {
			if err := selfApproval.allow(ctx, reason); err != nil {
				return entryTransition{}, err
			}
			t.patch["self_approval_reason"] = reason
			selfApproved[e.ID] = true
		}
		if j := accrualJournal(ctx, e, now, decimals); j != nil {
			t.journals = append(t.journals, *j)
		}
		return t, nil
	})
	if err != nil {
		return out, err
	}
	for _, r := range out.Results {
		if r.OK && !r.AlreadyDone && selfApproved[r.ID] {
			s.auditSelfApproval(ctx, r.ID, reason)
		}
	}
	return out, out.alone(in.IDs)
}

// MarkCommissionEntriesPaid settles approved entries from the cash drawer or
// bank. A negative manual adjustment is settled in the same payout as the
// employee's commission that covers it: the request pays everything else
// first, then each adjustment out of what it paid that employee. Paid on its
// own it would book money coming back from the employee (a negative
// payment); refused, it stays approved for a later payout.
func (s *Service) MarkCommissionEntriesPaid(ctx context.Context, in MarkCommissionEntriesPaidInput) (CommissionEntriesActionResult, error) {
	method := strings.ToLower(strings.TrimSpace(in.PaymentMethod))
	var cashAccount string
	switch method {
	case "cash":
		cashAccount = acctPOSCash
	case "bank":
		cashAccount = acctBank
	default:
		return CommissionEntriesActionResult{}, apperr.Validation("payment_method must be cash or bank")
	}
	reference := strings.TrimSpace(in.Reference)
	registerID := strings.TrimSpace(in.RegisterID)
	sessionID := strings.TrimSpace(in.SessionID)
	if method == "cash" && (registerID == "") != (sessionID == "") {
		return CommissionEntriesActionResult{}, apperr.Validation("register_id and session_id must both be provided when paying commissions from a POS drawer")
	}
	if method == "cash" && registerID != "" && sessionID != "" && s.posOps == nil {
		return CommissionEntriesActionResult{}, apperr.Validation("POS register drawer integration is unavailable")
	}
	ids, err := s.prepareEntryAction(ctx, append([]string{in.ID}, in.IDs...), "paying")
	if err != nil {
		return CommissionEntriesActionResult{}, err
	}
	decimals, err := s.companyDecimals(ctx)
	if err != nil {
		return CommissionEntriesActionResult{}, err
	}
	// paid is what this request has paid each employee so far.
	paid := map[string]float64{}
	pay := func(ctx context.Context, e entryView, row map[string]any, now time.Time) (entryTransition, error) {
		switch {
		case e.Status == "paid":
			return entryTransition{done: true}, nil
		case e.Status != "approved":
			return entryTransition{}, apperr.Conflict("only an approved commission entry can be marked paid (status: " + e.Status + ")")
		}
		if err := s.paidWithPayroll(ctx, e); err != nil {
			return entryTransition{}, err
		}
		if err := s.ensureNotOwnCommission(ctx, row); err != nil {
			return entryTransition{}, err
		}
		if negativeAdjustment(e, decimals) {
			if short := money.Round(paid[e.EmployeeID]+e.Amount, decimals); short < 0 {
				return entryTransition{}, apperr.Conflict(fmt.Sprintf("this adjustment takes back more than the commission paid with it (%.*f short); pay it together with the employee's approved commission", decimals, -short))
			}
			// Taken off now: should this entry's write fail, later
			// adjustments are held to less, never to more.
			paid[e.EmployeeID] += e.Amount
		}
		t := entryTransition{patch: map[string]any{
			"status":         "paid",
			"paid_by":        tenant.FromContext(ctx).UserID,
			"paid_at":        now,
			"payment_method": method,
		}}
		if reference != "" {
			t.patch["payment_reference"] = reference
		}
		if j := commissionJournal(ctx, e, now, decimals, "commission-pay:", "Commission paid", acctCommissionsPayable, cashAccount); j != nil {
			j.ReferenceNumber = reference
			t.journals = append(t.journals, *j)
		}
		if amount := money.Round(e.Amount, decimals); method == "cash" && registerID != "" && sessionID != "" && amount != 0 && s.posOps != nil {
			req := drawerPayout(ctx, e.ID, amount)
			req.RegisterID, req.SessionID, req.ReferenceNumber = registerID, sessionID, reference
			t.drawerReqs = append(t.drawerReqs, req)
		}
		return t, nil
	}

	entries, err := s.requestedEntries(ctx, ids)
	if err != nil {
		return CommissionEntriesActionResult{}, err
	}
	var others, adjustments []string
	for _, id := range ids {
		if e, ok := entries[id]; ok && negativeAdjustment(e, decimals) {
			adjustments = append(adjustments, id)
		} else {
			others = append(others, id)
		}
	}
	first, err := s.runEntryAction(ctx, "pay", others, pay)
	if err != nil {
		return first, err
	}
	for _, res := range first.Results {
		if e, ok := entries[res.ID]; ok && res.OK && !res.AlreadyDone {
			paid[e.EmployeeID] += e.Amount
		}
	}
	second, err := s.runEntryAction(ctx, "pay", adjustments, pay)
	if err != nil {
		return second, err
	}
	byID := make(map[string]CommissionEntryActionResult, len(ids))
	for _, res := range append(first.Results, second.Results...) {
		byID[res.ID] = res
	}
	out := CommissionEntriesActionResult{Results: make([]CommissionEntryActionResult, 0, len(ids)),
		Succeeded: first.Succeeded + second.Succeeded, Failed: first.Failed + second.Failed}
	for _, id := range ids {
		out.Results = append(out.Results, byID[id])
	}
	return out, out.alone(in.IDs)
}

// VoidCommissionEntries voids pending or approved entries; an approved
// entry's accrual is reversed. Paid entries are corrected with a (negative)
// manual adjustment.
func (s *Service) VoidCommissionEntries(ctx context.Context, in VoidCommissionEntriesInput) (CommissionEntriesActionResult, error) {
	reason := strings.TrimSpace(in.Reason)
	if reason == "" {
		return CommissionEntriesActionResult{}, apperr.Validation("reason is required to void a commission entry")
	}
	ids, err := s.prepareEntryAction(ctx, append([]string{in.ID}, in.IDs...), "voiding")
	if err != nil {
		return CommissionEntriesActionResult{}, err
	}
	decimals, err := s.companyDecimals(ctx)
	if err != nil {
		return CommissionEntriesActionResult{}, err
	}
	out, err := s.runEntryAction(ctx, "void", ids, func(ctx context.Context, e entryView, row map[string]any, now time.Time) (entryTransition, error) {
		switch {
		case e.Status == "voided":
			return entryTransition{done: true}, nil
		case e.Status == "paid":
			return entryTransition{}, apperr.Conflict("a paid commission entry cannot be voided; enter a negative manual adjustment to take it back instead")
		case e.PayrollItemID != "":
			return entryTransition{}, apperr.Conflict("payroll is paying this commission: it is on a pay item. Cancel that pay item first, or enter a negative manual adjustment to take it back from a later payroll run")
		case e.Status != "approved" && !isPendingStatus(e.Status):
			return entryTransition{}, apperr.Conflict("commission entry cannot be voided (status: " + e.Status + ")")
		}
		if err := s.ensureNotOwnCommissionAction(ctx, e.EmployeeID, "you cannot void your own commission"); err != nil {
			return entryTransition{}, err
		}
		if err := s.voidClawbacksOf(ctx, e, now, decimals, reason); err != nil {
			return entryTransition{}, err
		}
		t := entryTransition{patch: voidPatch(now, tenant.FromContext(ctx).UserID, reason)}
		if j := accrualReversalJournal(ctx, e, now, decimals); j != nil {
			t.journals = append(t.journals, *j)
		}
		return t, nil
	})
	if err != nil {
		return out, err
	}
	return out, out.alone(in.IDs)
}

func voidPatch(now time.Time, userID, reason string) map[string]any {
	patch := map[string]any{
		"status":      "voided",
		"voided":      true,
		"voided_at":   now,
		"void_reason": reason,
	}
	if userID != "" {
		patch["voided_by_id"] = userID
	}
	return patch
}

// prepareEntryAction validates ids, company context and that the caller is
// a manager (a role that may approve orders).
func (s *Service) prepareEntryAction(ctx context.Context, rawIDs []string, verb string) ([]string, error) {
	seen := make(map[string]struct{}, len(rawIDs))
	ids := make([]string, 0, len(rawIDs))
	for _, raw := range rawIDs {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil, apperr.Validation("ids is required")
	}
	if len(ids) > maxEntriesPerAction {
		return nil, apperr.Validation("at most 200 commission entries per request")
	}
	scope := tenant.FromContext(ctx)
	if strings.TrimSpace(scope.TenantID) == "" || strings.TrimSpace(scope.CompanyID) == "" {
		return nil, apperr.Validation("a company is required")
	}
	if strings.TrimSpace(scope.UserID) == "" {
		return nil, apperr.Forbidden(verb + " commission entries requires a signed-in manager")
	}
	limits, err := s.authz.CheckPermissionWithLimits(ctx, "commission_entries", plugincaps.ActionEdit)
	if err != nil {
		return nil, err
	}
	if !limits.CanApproveOrders {
		return nil, apperr.Forbidden(verb + " commission entries requires a manager")
	}
	return ids, nil
}

type entryActionFn func(ctx context.Context, e entryView, row map[string]any, now time.Time) (entryTransition, error)

// runEntryAction applies the action to each id in its own transaction and
// returns a per-id result. One failure does not roll back the others: each
// entry posts its own journal, so the batch is best-effort. Approve, pay, and
// void are idempotent (AlreadyDone when the entry is already in the target
// state), so a caller retries only the ids that failed.
func (s *Service) runEntryAction(ctx context.Context, action string, ids []string, fn entryActionFn) (CommissionEntriesActionResult, error) {
	crudPort := s.deps.CRUD
	scope := tenant.FromContext(ctx)
	out := CommissionEntriesActionResult{Results: make([]CommissionEntryActionResult, 0, len(ids))}
	for _, id := range ids {
		res := CommissionEntryActionResult{ID: id}
		err := s.withTx(ctx, func(txCtx context.Context) error {
			rows, _, listErr := crudPort.ListForUpdate(txCtx, entityCommissionEntry, map[string]any{
				"tenant_id":  scope.TenantID,
				"company_id": scope.CompanyID,
				"id":         id,
			}, 1, 0)
			if listErr != nil {
				return listErr
			}
			if len(rows) == 0 || strings.TrimSpace(conv.AsString(rows[0]["deleted_at"])) != "" {
				return apperr.NotFound(entityCommissionEntry, id)
			}
			row := rows[0]
			e := entryFields(row)
			t, fnErr := fn(txCtx, e, row, s.deps.Now(txCtx))
			if fnErr != nil {
				return fnErr
			}
			if t.done {
				res.AlreadyDone, res.Status = true, e.Status
				return nil
			}
			for _, j := range t.journals {
				if postErr := s.postJournal(txCtx, j); postErr != nil {
					return postErr
				}
			}
			for _, req := range t.drawerReqs {
				if _, cashErr := s.posOps.AdjustRegisterCash(txCtx, req); cashErr != nil {
					return cashErr
				}
			}
			before := maps.Clone(row)
			updated, updErr := crudPort.Update(txCtx, entityCommissionEntry, id, t.patch)
			if updErr != nil {
				return updErr
			}
			// The entry is written past its service: publish the status move
			// as its record change (entity.status_changed), so a workflow on
			// "commission entry → approved" starts.
			if updated == nil {
				updated = t.patch
			}
			if err := crud.PublishStatusChange(txCtx, entityCommissionEntry, id, before, updated); err != nil {
				return err
			}
			res.Status = conv.AsString(t.patch["status"])
			return nil
		})
		if err != nil {
			res = CommissionEntryActionResult{ID: id, Error: errorMessage(err), Code: errorCode(err), refusal: err}
			out.Failed++
		} else {
			res.OK = true
			out.Succeeded++
			if !res.AlreadyDone {
				logging.DomainEvent(ctx, "commissions.entry_"+action,
					slog.String("commission_entry_id", id),
					slog.String("status", res.Status),
				)
			}
		}
		out.Results = append(out.Results, res)
	}
	return out, nil
}
