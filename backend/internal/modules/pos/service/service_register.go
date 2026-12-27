package service

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/pos/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/pgerr"
	"github.com/LinearBits/linear-erp/internal/pkg/validate"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *DefaultService) findCashMovementByIdempotencyKey(
	ctx context.Context,
	req plugincaps.AdjustRegisterCashOpsRequest,
	idempotencyKey string,
) (*types.AdjustCashResponse, error) {
	if idempotencyKey == "" {
		return nil, nil
	}
	filters := map[string]any{
		"tenant_id": req.TenantID, "company_id": req.CompanyID,
		"idempotency_key": idempotencyKey,
	}
	if !documentCashTypes[req.Type] {
		filters["register_id"] = req.RegisterID
	}
	existing, _, listErr := s.cashMovements.ListTyped(ctx, filters, 2, 0)
	if listErr != nil {
		return nil, listErr
	}
	if len(existing) == 0 {
		return nil, nil
	}
	if len(existing) > 1 {
		return nil, apperr.Conflict("idempotency_key is already used by multiple cash movements")
	}
	movement := existing[0]
	if movement.RegisterID != req.RegisterID || movement.SessionID != req.SessionID ||
		movement.MovementType != req.Type || movement.Amount != req.Amount ||
		movement.Reason != req.Reason || movement.Notes != req.Notes ||
		movement.ReferenceType != req.ReferenceType || movement.ReferenceID != req.ReferenceID {
		return nil, apperr.Conflict("idempotency_key is already used for a different cash movement")
	}
	m, _ := conv.ToSingleMap(movement)
	return types.ToAdjustCashResponse(m), nil
}

// drawerCashTypes are the movements a terminal records itself: a float from
// the safe and a drop to it. They move cash between the drawer and the safe,
// and are journaled here.
var drawerCashTypes = map[string]bool{types.CashMovementCashIn: true, types.CashMovementDrop: true}

// documentCashTypes are the drawer side of another module's document (a
// customer settlement or gift card paid in cash, a cash refund, a petty-cash
// expense, a tip or commission paid out); that document's journal already books
// the cash.
var documentCashTypes = map[string]bool{
	types.CashMovementPayIn: true, types.CashMovementRefund: true,
	types.CashMovementExpense: true, types.CashMovementTipPayout: true,
	types.CashMovementCommissionPayout: true,
}

// RecordDrawerCashRequest records a float from the safe (cash_in) or a drop
// to it (drop) on the caller's open session.
type RecordDrawerCashRequest struct {
	RegisterID     string  `json:"register_id"`
	SessionID      string  `json:"session_id"`
	MovementType   string  `json:"movement_type"`
	Amount         float64 `json:"amount"`
	Reason         string  `json:"reason"`
	Notes          string  `json:"notes"`
	IdempotencyKey string  `json:"idempotency_key"`
	// ApprovalToken is a supervisor's cash_out approval of this drop (bound to
	// the session and amount), needed past the company's cash-out limit.
	ApprovalToken string `json:"approval_token,omitempty"`
}

// cashOutApprovalRequiredReason marks the refusal so the POS can ask a
// supervisor (on the till or remotely) and retry with the approval.
const cashOutApprovalRequiredReason = "cash_out_approval_required"

// requireCashOutApproval applies the company's cash-out limit to the
// session's drops together: once this drop takes the drops on the session past
// it (so splitting one drop into several does not avoid it), a caller who may
// not approve sessions (pos:approve or pos:admin) needs a supervisor's
// cash_out approval bound to this session and this drop's amount. It runs
// under the session row lock (recordCashMovement), so two drops cannot both
// count the session's drops before either. It returns the approver, or ""
// when none was needed.
func (s *DefaultService) requireCashOutApproval(ctx context.Context, req RecordDrawerCashRequest) (string, error) {
	sessionID := strings.TrimSpace(req.SessionID)
	if req.MovementType != types.CashMovementDrop || sessionID == "" {
		return "", nil
	}
	rules, err := s.posSettingsFor(ctx, "")
	if err != nil {
		return "", s.LogInfraError(ctx, "cash.out.settings", err)
	}
	amount := roundSnapshotMoney(req.Amount)
	if rules.CashOutApprovalThreshold <= 0 {
		return "", nil
	}
	if s.canManageSessions(ctx) || s.canApproveSessions(ctx) {
		return "", nil
	}
	earlier, err := s.sessionDropTotal(ctx, sessionID)
	if err != nil {
		return "", s.LogInfraError(ctx, "cash.out.session_drops", err)
	}
	if !exceedsThreshold(roundSnapshotMoney(earlier+amount), rules.CashOutApprovalThreshold) {
		return "", nil
	}
	if strings.TrimSpace(req.ApprovalToken) == "" {
		// Forbidden like the till's other approval refusals: a 4xx the
		// idempotency store keeps would make the approved retry (same key,
		// token added) fail as a reused key.
		return "", apperr.Forbidden("A supervisor must approve taking this much cash out of the drawer.").WithDetails(map[string]any{
			"reason":          cashOutApprovalRequiredReason,
			"approval_action": approval.ActionCashOut,
			"resource_id":     sessionID,
			"amount":          amount,
			"threshold":       rules.CashOutApprovalThreshold,
			"session_drops":   earlier,
		})
	}
	session, err := s.Get(ctx, sessionID)
	if err != nil {
		return "", err
	}
	baseCurrency, err := s.companyBaseCurrency(ctx)
	if err != nil {
		return "", err
	}
	return s.verifySessionApproval(ctx, req.ApprovalToken, crud.Stringify(session["cashier_id"]), approval.Binding{
		Action:          approval.ActionCashOut,
		ResourceID:      sessionID,
		Amount:          &amount,
		AmountRequired:  true,
		AmountTolerance: currencyMinorUnit(baseCurrency),
	})
}

const drawerOverdrawnReason = "drawer_overdrawn"

func drawerOverdrawn(amount, held float64) bool {
	return roundSnapshotMoney(amount) > roundSnapshotMoney(held)
}

// drawerOverdrawnError never states what the drawer should hold: a cashier on
// a blind close must not learn the expected cash from a refused drop.
func drawerOverdrawnError() error {
	return apperr.Validation("The drawer does not hold that much cash. Check the amount, and let any offline sales sync first.").
		WithDetails(map[string]any{"reason": drawerOverdrawnReason})
}

// refuseSessionOverdraw refuses a drop larger than the cash the session's
// drawer should hold. It runs under the session row lock.
func (s *DefaultService) refuseSessionOverdraw(ctx context.Context, req RecordDrawerCashRequest) error {
	sessionID := strings.TrimSpace(req.SessionID)
	if req.MovementType != types.CashMovementDrop || sessionID == "" {
		return nil
	}
	session, err := s.Get(ctx, sessionID)
	if err != nil {
		return err
	}
	held, err := s.computeSessionExpectedCash(ctx, session)
	if err != nil {
		return s.LogInfraError(ctx, "cash.out.expected_cash", err)
	}
	if drawerOverdrawn(req.Amount, held) {
		return drawerOverdrawnError()
	}
	return nil
}

// sessionDropTotal is what the session's drops have taken to the safe so far.
func (s *DefaultService) sessionDropTotal(ctx context.Context, sessionID string) (float64, error) {
	movements, err := s.listSessionMovementsPaged(ctx, sessionID)
	if err != nil {
		return 0, err
	}
	var total float64
	for _, m := range movements {
		if m.MovementType == types.CashMovementDrop {
			total += m.Amount
		}
	}
	return roundSnapshotMoney(total), nil
}

// cashMovementCashier returns the session's cashier (id and name), who owns
// a movement recorded on that session.
func (s *DefaultService) cashMovementCashier(ctx context.Context, sessionID, registerID string, elevated bool) (string, string, error) {
	session, err := s.Get(ctx, sessionID)
	if err != nil {
		return "", "", err
	}
	if crud.Stringify(session["register_id"]) != registerID {
		return "", "", apperr.Forbidden("session is not bound to this register")
	}
	cashierID := crud.Stringify(session["cashier_id"])
	if !elevated {
		if err := s.verifyAssignedCashier(ctx, cashierID); err != nil {
			return "", "", err
		}
	}
	if crud.Stringify(session["status"]) == sessionStatusOpen {
		if err := s.refuseLeaverSession(ctx, cashierID); err != nil {
			return "", "", err
		}
	}
	return cashierID, strings.TrimSpace(crud.Stringify(session["cashier_name"])), nil
}

// lateRefundCash reports whether a refund's cash on a closed session is a late
// return's: an offline return its terminal queued while the force-closed
// session was open. It is recorded on the session after the close, so the
// closed session's reconciled cash leaves it out, and it moves the register
// like a late sale's cash does.
func (s *DefaultService) lateRefundCash(ctx context.Context, req plugincaps.AdjustRegisterCashOpsRequest) (bool, error) {
	if req.QueuedAt == nil || req.Type != "refund" {
		return false, nil
	}
	session, err := s.Get(ctx, req.SessionID)
	if err != nil {
		return false, err
	}
	return queuedWhileOpen(session, req.QueuedAt), nil
}

// RecordDrawerCash records a terminal's float or drop and journals it
// against the safe, in one transaction.
func (s *DefaultService) RecordDrawerCash(ctx context.Context, req RecordDrawerCashRequest) (*types.AdjustCashResponse, error) {
	if !drawerCashTypes[req.MovementType] {
		return nil, apperr.Validation("movement_type must be cash_in (a float from the safe) or drop (cash to the safe)")
	}
	if strings.TrimSpace(req.IdempotencyKey) == "" {
		return nil, apperr.Validation("idempotency_key is required")
	}
	// The approval is spent in the movement's transaction, after the replay
	// check: a movement that fails leaves it usable for the retry, and a retry
	// of a booked movement returns it without spending another approval.
	var approverID string
	res, err := s.recordCashMovement(ctx, plugincaps.AdjustRegisterCashOpsRequest{
		RegisterID: strings.TrimSpace(req.RegisterID), SessionID: strings.TrimSpace(req.SessionID),
		Type: req.MovementType, Amount: req.Amount, Reason: req.Reason, Notes: req.Notes,
		IdempotencyKey: req.IdempotencyKey,
	}, true, func(txCtx context.Context) error {
		if err := s.refuseSessionOverdraw(txCtx, req); err != nil {
			return err
		}
		var err error
		approverID, err = s.requireCashOutApproval(txCtx, req)
		return err
	})
	if err == nil && approverID != "" {
		logging.DomainEvent(ctx, "pos.cash_out.approved",
			slog.String("session_id", req.SessionID),
			slog.String("approved_by", approverID),
		)
	}
	return res, err
}

// AdjustRegisterCash records the drawer side of another module's document
// (settlement, gift card, refund, expense, tip or commission payout); that
// module journals the document.
func (s *DefaultService) AdjustRegisterCash(
	ctx context.Context,
	req plugincaps.AdjustRegisterCashOpsRequest,
) (*types.AdjustCashResponse, error) {
	if !documentCashTypes[req.Type] {
		return nil, apperr.Validation(fmt.Sprintf("movement_type %q is not a document cash movement", req.Type))
	}
	return s.recordCashMovement(ctx, req, false, nil)
}

// recordCashMovement records one drawer cash movement on a register (and its
// open session), moves the register balance and, for the terminal's own
// movements, journals it. approve, when set, authorizes a new movement in its
// transaction; a replayed one is returned without it.
func (s *DefaultService) recordCashMovement(
	ctx context.Context,
	req plugincaps.AdjustRegisterCashOpsRequest,
	journal bool,
	approve func(txCtx context.Context) error,
) (*types.AdjustCashResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.recordCashMovement")
	defer span.End()
	if req.RegisterID == "" {
		return nil, apperr.Validation("register_id is required")
	}

	resolved, err := tenant.ResolveScope(ctx, req.TenantID, req.CompanyID)
	if err != nil {
		return nil, err
	}
	req.TenantID, req.CompanyID = resolved.TenantID, resolved.CompanyID

	// Cash movements mutate the register balance and feed end-of-day
	// reconciliation. Non-elevated callers may only adjust a register through
	// their own session, and that session must be bound to this register —
	// otherwise any same-company user could inject cash-in/out against
	// arbitrary tills. For everyone, a referenced session must be open and bound
	// to this register: a movement on a closed session moves the register but
	// never reaches that session's (already reconciled) expected cash.
	movementType, amount := req.Type, req.Amount
	if math.IsNaN(amount) || math.IsInf(amount, 0) || amount <= 0 {
		return nil, apperr.Validation("amount must be a positive number")
	}
	if !validate.NumericFitsScale(amount, 10, 4) {
		return nil, apperr.Validation("amount supports at most four decimal places and must fit the supported range")
	}
	amount = roundSnapshotMoney(amount)
	req.Amount = amount
	if amount != math.Trunc(amount) {
		baseCurrency, err := s.companyBaseCurrency(ctx)
		if err != nil {
			return nil, err
		}
		if err := requireCashMinorUnits(amount, baseCurrency, "amount"); err != nil {
			return nil, err
		}
	}
	elevated := s.canManageSessions(ctx)
	if req.SessionID == "" && !elevated {
		return nil, apperr.Forbidden("cash adjustments require your open session or a manager role")
	}
	// Attributed to the session's cashier, else the caller's own employee
	// record; never a client-supplied id.
	cashierID, cashierName := strings.TrimSpace(resolved.EmployeeID), ""
	if req.SessionID != "" {
		cashierID, cashierName, err = s.cashMovementCashier(ctx, req.SessionID, req.RegisterID, elevated)
		if err != nil {
			return nil, err
		}
	}

	// Idempotency dedupe keys off the dedicated IdempotencyKey column only. The
	// business ReferenceID (e.g. the Return a refund belongs to) is stored as-is
	// and is not unique: two genuine movements may share it.
	idempotencyRef := strings.TrimSpace(req.IdempotencyKey)

	cashNow := time.Now().UTC()
	movement := &types.CashMovement{
		BaseModel: types.BaseModel{
			ID:        uuid.New().String(),
			TenantID:  resolved.TenantID,
			CompanyID: resolved.CompanyID,
			CreatedAt: cashNow,
		},
		SessionID:      req.SessionID,
		RegisterID:     req.RegisterID,
		CashierID:      cashierID,
		CashierName:    cashierName,
		MovementType:   movementType,
		Amount:         amount,
		Reason:         req.Reason,
		ReferenceType:  req.ReferenceType,
		ReferenceID:    req.ReferenceID,
		Notes:          req.Notes,
		IdempotencyKey: idempotencyRef,
	}

	var idempotentResult *types.AdjustCashResponse
	err = s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		if idempotencyRef != "" {
			existing, findErr := s.findCashMovementByIdempotencyKey(txCtx, req, idempotencyRef)
			if findErr != nil {
				return findErr
			}
			if existing != nil {
				idempotentResult = existing
				return nil
			}
		}

		// Serialize with the session close: re-check under the session row lock
		// so a movement cannot land after the close has read the session's
		// expected cash (it would move the register but never be reconciled).
		if req.SessionID != "" {
			status, err := s.posRepo.LockSessionStatus(txCtx, resolved.TenantID, resolved.CompanyID, req.SessionID)
			if err != nil {
				return err
			}
			if !strings.EqualFold(strings.TrimSpace(status), sessionStatusOpen) {
				late, err := s.lateRefundCash(txCtx, req)
				if err != nil {
					return err
				}
				if !late {
					return apperr.Conflict("cash adjustments require an open session").WithDetails(map[string]any{"reason": "session_not_open"})
				}
			}
			// The session can be handed to another cashier or register after the
			// initial check. Read both bindings again while holding its row lock.
			cashierID, cashierName, err := s.cashMovementCashier(txCtx, req.SessionID, req.RegisterID, elevated)
			if err != nil {
				return err
			}
			movement.CashierID, movement.CashierName = cashierID, cashierName
			if approve != nil {
				if err := approve(txCtx); err != nil {
					return err
				}
			}
		} else {
			// Opening a session writes the register row. Lock it before checking
			// for an open session so the two transactions cannot pass each other.
			registers, _, err := s.deps.CRUD.ListForUpdate(txCtx, "Register", map[string]any{
				"id": req.RegisterID, "tenant_id": resolved.TenantID, "company_id": resolved.CompanyID,
			}, 1, 0)
			if err != nil {
				return err
			}
			if len(registers) == 0 {
				return apperr.NotFound("register", req.RegisterID)
			}
			open, _, err := s.deps.CRUD.List(txCtx, "CashierSession", map[string]any{
				"register_id": req.RegisterID, "tenant_id": resolved.TenantID,
				"company_id": resolved.CompanyID, "status": sessionStatusOpen,
			}, 1, 0)
			if err != nil {
				return err
			}
			if len(open) > 0 {
				return apperr.Conflict("the register has an open session; adjust cash through that session").
					WithDetails(map[string]any{"reason": "register_has_open_session", "session_id": crud.Stringify(open[0]["id"])})
			}
			if movement.MovementType == types.CashMovementDrop &&
				drawerOverdrawn(amount, conv.ToFloat64(registers[0]["current_balance"])) {
				return drawerOverdrawnError()
			}
		}
		row, err := conv.ToSingleMap(movement)
		if err != nil {
			return fmt.Errorf("map cash movement: %w", err)
		}
		// session_id and cashier_id reference other rows: absent is NULL, not "".
		for _, fk := range []string{"session_id", "cashier_id"} {
			if crud.Stringify(row[fk]) == "" {
				delete(row, fk)
			}
		}
		// pos.cash.adjusted below is the create's record event.
		stored, err := s.cashMovements.Create(crud.WithOwnRecordEvent(withCashMovementDomainWrite(txCtx)), row)
		if err != nil {
			return err
		}
		delta := cashMovementRegisterDelta(movement.MovementType, movement.Amount)
		if err := s.syncRegisterBalanceDelta(txCtx, resolved.TenantID, resolved.CompanyID, req.RegisterID, delta); err != nil {
			return err
		}
		if journal {
			if err := s.postDrawerTransfer(txCtx, resolved.CompanyID, movement); err != nil {
				return err
			}
		}

		if err := s.cashMovements.PublishEventTx(txCtx, events.POSCashAdjusted, resolved.TenantID, resolved.CompanyID, movement.ID,
			events.MarkRecordChange(stored, events.RecordCreated, "", "")); err != nil {
			return fmt.Errorf("publish cash adjustment event: %w", err)
		}
		return nil
	})
	if err != nil {
		if idempotencyRef != "" && (pgerr.IsUniqueViolationOf(err, "idx_cash_movements_register_idempotency") ||
			pgerr.IsUniqueViolationOf(err, "idx_cash_movements_company_document_idempotency")) {
			if existing, findErr := s.findCashMovementByIdempotencyKey(ctx, req, idempotencyRef); findErr == nil && existing != nil {
				return existing, nil
			} else if findErr != nil {
				err = findErr
			}
		}
		if apperr.IsClientStatus(err) {
			return nil, err
		}
		return nil, s.LogInfraError(ctx, "cash.adjustment", err)
	}
	if idempotentResult != nil {
		return idempotentResult, nil
	}

	resultMap, _ := conv.ToSingleMap(movement)
	s.InvalidateList(ctx, "CashMovement")
	s.InvalidateList(ctx, "Register")
	return types.ToAdjustCashResponse(resultMap), nil
}
