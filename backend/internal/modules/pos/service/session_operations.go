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
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *DefaultService) OpenSession(ctx context.Context, req types.OpenSessionRequest) (*types.OpenSessionResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.OpenSession")
	defer span.End()
	ctx = s.ContextWithOp(ctx, "OpenSession")
	session, err := s.openSession(ctx, req)
	if err != nil {
		return nil, err
	}
	resp := types.ToSessionResponse(session)
	// Re-opening returns the cashier's live session, running figures included.
	if err := s.blindSessionResponse(ctx, resp); err != nil {
		return nil, err
	}
	return &types.OpenSessionResponse{Session: resp}, nil
}

// registerOpenBlocker explains why a register cannot take a new session, or
// returns "" when it can.
func registerOpenBlocker(reg map[string]any) string {
	switch {
	case reg == nil:
		return "register not found"
	case truthy(reg["archived"]):
		return "register is archived"
	case reg["is_active"] == false:
		return "register is inactive"
	case truthy(reg["is_locked"]):
		return "register is locked"
	}
	return ""
}

func truthy(v any) bool {
	b, ok := v.(bool)
	return ok && b
}

func (s *DefaultService) openSession(ctx context.Context, req types.OpenSessionRequest) (map[string]any, error) {
	registerID := req.RegisterID
	if registerID == "" {
		return nil, apperr.Validation("register_id is required")
	}
	var err error
	ctx, err = s.sessionScopeContext(ctx, map[string]any{"register_id": registerID})
	if err != nil {
		return nil, err
	}
	cashierRole := tenant.FromContext(ctx).Role
	openingBalance := req.OpeningBalance
	if math.IsNaN(openingBalance) || math.IsInf(openingBalance, 0) {
		return nil, apperr.Validation("opening_balance must be a finite number")
	}
	if openingBalance < 0 {
		return nil, apperr.Validation("opening_balance cannot be negative")
	}
	if !validate.NumericFitsScale(openingBalance, 10, 4) {
		return nil, apperr.Validation("opening_balance must have at most four decimal places and fit numeric(14,4)")
	}
	openingBalance = roundSnapshotMoney(openingBalance)
	if !validate.NumericFitsScale(openingBalance, 10, 4) {
		return nil, apperr.Validation("opening_balance must have at most four decimal places and fit numeric(14,4)")
	}
	openID := uuid.New().String()
	scope := tenant.FromContext(ctx)
	var session map[string]any
	var retired *sessionCloseResult
	var retiredID string
	txErr := s.withSerializableTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		session = nil
		retired = nil
		retiredID = ""
		// A till signs in on one register; it may not open a shift on another.
		if till := scope.TillRegisterID; till != "" && till != registerID {
			return apperr.Forbidden("this till is set up for another register").
				WithDetails(map[string]any{"reason": "till_register_mismatch"})
		}
		reg, err := s.Registers().Get(txCtx, registerID)
		if err != nil {
			if apperr.IsNotFound(err) {
				return apperr.NotFound("register", registerID)
			}
			return err
		}
		if blocker := registerOpenBlocker(reg); blocker != "" {
			return apperr.Conflict(blocker + "; it cannot open a session").WithDetails(map[string]any{"reason": "register_unavailable"})
		}
		priorBalance := 0.0
		if raw := reg["current_balance"]; raw != nil {
			var ok bool
			priorBalance, ok = conv.AsFloat64(raw)
			if !ok || !validate.NumericFitsScale(priorBalance, 10, 4) {
				return apperr.Conflict("register current balance is invalid; reconcile the register before opening a session")
			}
		}
		cashierID, err := s.resolveOpenCashier(txCtx, req.CashierID)
		if err != nil {
			return err
		}
		existing, _, err := s.List(txCtx, map[string]any{
			"register_id": registerID,
			"status":      sessionStatusOpen,
		}, 1, 0)
		if err != nil {
			return err
		}
		// One cashier, one drawer: a second open shift elsewhere would split
		// their cash and sales across tills nobody counts together.
		elsewhere, _, err := s.List(txCtx, map[string]any{
			"cashier_id": cashierID,
			"status":     sessionStatusOpen,
		}, 10, 0)
		if err != nil {
			return err
		}
		for _, other := range elsewhere {
			if crud.Stringify(other["register_id"]) != registerID {
				return apperr.Conflict("this cashier already has an open session on " + sessionRegisterLabel(other) + "; close it first").
					WithDetails(map[string]any{"reason": "cashier_has_open_session", "session_id": crud.Stringify(other["id"])})
			}
		}
		// The manager approval is consumed in this transaction, so an open that
		// fails afterwards leaves the approval usable for the retry.
		approve := func(float float64) func() (string, error) {
			return func() (string, error) {
				return s.verifySessionApproval(txCtx, req.ApprovalToken, cashierID, approval.Binding{
					Action:         approval.ActionOpenSession,
					ResourceID:     registerID,
					Amount:         &float,
					AmountRequired: true,
				})
			}
		}
		// The cashier's own open session is the shift. Re-opening returns it and,
		// when the register was closed, opens the register again. A second call
		// is the same session, not a conflict.
		if len(existing) > 0 && strings.EqualFold(crud.Stringify(existing[0]["cashier_id"]), cashierID) {
			if !registerShiftActive(reg) {
				openRules, err := s.posSettingsFor(txCtx, scope.CompanyID)
				if err != nil {
					return s.LogInfraError(txCtx, "session.open.settings", err)
				}
				float := roundSnapshotMoney(conv.ToFloat64(existing[0]["opening_balance"]))
				if err := enforcePOSSessionReopenPolicy(txCtx, registerID, cashierID, cashierRole, float, openRules, approve(float)); err != nil {
					return err
				}
			}
			if err := markRegisterOpen(txCtx, s, registerID, reg); err != nil {
				return err
			}
			session, err = s.Get(txCtx, crud.Stringify(existing[0]["id"]))
			return err
		}
		// Someone else still has a live shift. A closed register retires that
		// leftover session in this transaction so a failed open cannot drop it.
		if len(existing) > 0 && registerShiftActive(reg) {
			return errRegisterHasOpenSession()
		}
		if openingBalance != math.Trunc(openingBalance) {
			baseCurrency, err := s.companyBaseCurrency(txCtx)
			if err != nil {
				return err
			}
			if err := requireCashMinorUnits(openingBalance, baseCurrency, "opening_balance"); err != nil {
				return err
			}
		}
		openRules, err := s.posSettingsFor(txCtx, scope.CompanyID)
		if err != nil {
			return s.LogInfraError(txCtx, "session.open.settings", err)
		}
		policyCtx, decisions := logicinvoke.WithDecisions(txCtx)
		if err := enforcePOSSessionOpenPolicy(policyCtx, registerID, cashierID, cashierRole, openingBalance, openRules, s.canApproveSessions(txCtx), approve(openingBalance)); err != nil {
			return err
		}
		if len(existing) > 0 {
			retiredID = crud.Stringify(existing[0]["id"])
			retired, err = s.closeSession(withDeferredSessionCloseEffects(txCtx), retiredID, sessionCloseInput{supersedeClosedShift: true})
			if err != nil {
				if !sessionAlreadyClosed(err) {
					return err
				}
				retired = nil
				retiredID = ""
			} else if reg, err = s.Registers().Get(txCtx, registerID); err != nil {
				return err
			} else if priorBalance, err = registerDrawerBalance(reg); err != nil {
				return err
			}
		}
		now := time.Now().UTC()
		// Descriptive fields only: sale rollups, cash in/out and variance start at
		// zero and are server-maintained.
		record := map[string]any{
			"id":              openID,
			"tenant_id":       scope.TenantID,
			"company_id":      scope.CompanyID,
			"register_id":     registerID,
			"cashier_id":      cashierID,
			"opening_balance": openingBalance,
			"status":          sessionStatusOpen,
			"opened_at":       now,
			"updated_at":      now,
			// Who and which till are the server's: the number, register and
			// cashier names shown on every report are never client text.
			"session_number": newSessionNumber(now),
			"device_id":      req.SessionData.DeviceID,
			"register_name":  strings.TrimSpace(crud.Stringify(reg["name"])),
			"cashier_name":   s.employeeName(txCtx, cashierID),
			"notes":          req.SessionData.Notes,
		}
		if req.SessionData.DenominationBreakdown != nil {
			record["denomination_breakdown"] = req.SessionData.DenominationBreakdown
		}
		// The open rule that decided this session, stored with it.
		if raw, ok := logicinvoke.PayloadWithDecisions(nil, decisions.List()); ok {
			record["raw_payload"] = raw
		}
		logging.InfraEvent(
			txCtx, slog.LevelInfo, "pos.session.open.requested",
			slog.String("session_id", openID),
			slog.String("register_id", registerID),
			slog.String("cashier_id", cashierID),
			slog.Float64("opening_balance", openingBalance),
		)
		// pos.session.opened below is the create's record event.
		if session, err = s.Create(crud.WithOwnRecordEvent(withSessionDomainWrite(txCtx)), record); err != nil {
			return err
		}
		if _, err := s.Registers().Update(withRegisterDomainWrite(txCtx), registerID, map[string]any{
			"status":          "open",
			"current_balance": openingBalance,
			"opened_at":       now,
			"updated_at":      now,
		}); err != nil {
			return err
		}
		if err := s.postSessionFloat(txCtx, scope.CompanyID, openID, registerID, openingBalance, priorBalance, now); err != nil {
			return err
		}
		if err := s.PublishEventTx(txCtx, events.POSessionOpened, scope.TenantID, scope.CompanyID, openID, events.MarkRecordChange(map[string]any{
			"session_number":  record["session_number"],
			"register_id":     registerID,
			"register_name":   record["register_name"],
			"cashier_id":      cashierID,
			"cashier_name":    record["cashier_name"],
			"opening_balance": openingBalance,
			"opened_at":       now,
			"notes":           record["notes"],
			"status":          sessionStatusOpen,
		}, events.RecordCreated, "", sessionStatusOpen)); err != nil {
			return fmt.Errorf("publish session opened event: %w", err)
		}
		return nil
	})
	if txErr != nil {
		if pgerr.IsUniqueViolationOf(txErr, "uq_cashier_sessions_one_open_per_register") {
			return nil, errRegisterHasOpenSession()
		}
		if apperr.IsClientStatus(txErr) {
			return nil, txErr
		}
		return nil, s.LogInfraError(ctx, "session.open", txErr)
	}
	if retired != nil {
		s.afterSessionClosed(ctx, retiredID, retired)
	}
	return session, nil
}

// newSessionNumber is a session's display number: SES-<last 8 digits of the
// open time in ms>-<4 random characters>.
func newSessionNumber(now time.Time) string {
	ms := fmt.Sprintf("%d", now.UnixMilli())
	if len(ms) > 8 {
		ms = ms[len(ms)-8:]
	}
	suffix := strings.ToUpper(strings.ReplaceAll(uuid.New().String(), "-", "")[:4])
	return "SES-" + ms + "-" + suffix
}

func errRegisterHasOpenSession() error {
	return apperr.Conflict("register already has an open cashier session").WithDetails(map[string]any{"reason": "register_has_open_session"})
}

func sessionRegisterLabel(session map[string]any) string {
	if name := strings.TrimSpace(crud.Stringify(session["register_name"])); name != "" {
		return name
	}
	return "another register"
}
