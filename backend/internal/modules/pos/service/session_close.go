package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/validate"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// closeSession is the single POS session close. Both entry points
// (sessionOperations close_session and force_close_session) call it,
// so every close locks the session, requires a drawer count (optional only for
// a force-close), applies the variance policy, closes the register, posts the
// variance movement, writes the end-of-day snapshot and publishes
// pos.session.closed — atomically.
//
// Callers must have checked session ownership.
func (s *DefaultService) closeSession(ctx context.Context, sessionID string, in sessionCloseInput) (*sessionCloseResult, error) {
	if in.supersedeClosedShift {
		in.force = true
	}
	if in.counted != nil && *in.counted < 0 {
		return nil, apperr.Validation("closing_balance cannot be negative")
	}
	if in.counted != nil {
		if !validate.NumericFitsScale(*in.counted, 10, 4) {
			return nil, apperr.Validation("closing_balance must have at most four decimal places and fit numeric(14,4)")
		}
		counted := roundSnapshotMoney(*in.counted)
		if !validate.NumericFitsScale(counted, 10, 4) {
			return nil, apperr.Validation("closing_balance must have at most four decimal places and fit numeric(14,4)")
		}
		in.counted = &counted
	}
	scope := tenant.FromContext(ctx)
	baseCurrency, err := s.companyBaseCurrency(ctx)
	if err != nil {
		return nil, err
	}
	if in.counted != nil {
		if err := requireCashMinorUnits(*in.counted, baseCurrency, "closing_balance"); err != nil {
			return nil, err
		}
	}
	minorUnit := currencyMinorUnit(baseCurrency)
	if in.counted != nil && !in.force {
		if err := s.keepBlindCount(ctx, sessionID, *in.counted, minorUnit); err != nil {
			return nil, err
		}
	}

	res := &sessionCloseResult{}
	// Opening the next session retires a leftover one inside its own transaction
	// and runs these effects only after that transaction commits.
	deferEffects, _ := ctx.Value(deferSessionCloseEffectsKey{}).(bool)
	txErr := s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		closerID := strings.TrimSpace(scope.UserID)
		res = &sessionCloseResult{}
		// Lock the row and re-check status under the lock: concurrent closes (and
		// cash adjustments / voids against this session) serialize here, so the
		// totals read below cannot change before the close commits.
		status, err := s.posRepo.LockSessionStatus(txCtx, "", "", sessionID)
		if err != nil {
			return err
		}
		if !strings.EqualFold(strings.TrimSpace(status), sessionStatusOpen) {
			return apperr.Conflict("only open sessions can be closed")
		}
		// Taken under the lock: every sale counted into this session was created
		// before it, so a sale created after closed_at is a late (post-close) sale.
		now := time.Now().UTC()
		var closeDecisions []logicinvoke.Decision
		current, err := s.freshSession(txCtx, sessionID)
		if err != nil {
			return err
		}
		if !in.force && !s.canManageSessions(txCtx) {
			if err := s.verifyAssignedCashier(txCtx, current.CashierID); err != nil {
				return err
			}
		}
		currentMap, err := conv.ToSingleMap(current)
		if err != nil {
			return fmt.Errorf("map cashier session: %w", err)
		}
		rules, err := s.posSettingsFor(txCtx, current.CompanyID)
		if err != nil {
			return s.LogInfraError(txCtx, "session.close.settings", err)
		}
		if in.counted != nil && !in.force && rules.BlindClose && !s.canApproveSessions(txCtx) && !s.canManageSessions(txCtx) {
			if err := s.holdBlindCount(txCtx, sessionID, *in.counted, minorUnit); err != nil {
				return err
			}
		}
		res.registerID = current.RegisterID
		res.previousVariance = current.Variance
		ledger, err := sessionCashLedgerFor(txCtx, s.posRepo, current.TenantID, current.CompanyID, sessionID, current.OpeningBalance)
		if err != nil {
			return err
		}
		expected := ledger.Expected
		if !validate.NumericFitsScale(expected, 10, 4) {
			return apperr.Validation("expected cash exceeds the supported range for session close")
		}

		// Blind close: the cashier must count the drawer whenever there is cash
		// to account for. Substituting the expected figure made every uncounted
		// close balance exactly and hid shortages from the variance policies.
		// A force-close may leave the drawer uncounted; it is then recorded as not
		// counted (no closing balance, no variance), never as a count of 0.
		hasSales := current.TotalTransactions > 0 || current.TotalSales != 0
		if in.counted == nil {
			if !in.force && (math.Abs(expected) >= minorUnit/2 || hasSales) {
				return apperr.Validation("closing_balance (the counted drawer cash) is required to close the session")
			}
			res.drawerUncounted = true
		} else {
			res.counted = roundSnapshotMoney(*in.counted)
			res.variance = roundSnapshotMoney(res.counted - expected)
			if !validate.NumericFitsScale(res.variance, 10, 4) {
				return apperr.Validation("cash variance exceeds the supported range for session close")
			}
		}
		res.expected = expected
		// Close notes add to the notes the session opened with; they never replace them.
		updates := filterPOSSessionCloseUpdate(in.fields)
		prevNotes := strings.TrimSpace(conv.AsString(currentMap["notes"]))
		closeNote := strings.TrimSpace(conv.AsString(updates["notes"]))
		if closeNote == "" {
			delete(updates, "notes")
		} else if prevNotes != "" {
			updates["notes"] = prevNotes + "\n" + closeNote
		}
		if in.supersedeClosedShift {
			note := "Register shift was already closed. Session closed so a new session could open the register."
			if prevNotes != "" {
				note = prevNotes + "\n" + note
			}
			updates["notes"] = note
			updates["close_reason"] = "register_shift_closed"
		}
		// An approval, when given, must be for this session and the variance the
		// approver was shown. The screen and the server both derive it from the
		// server's expected cash, but may round a cent apart, so one minor unit of
		// drift is accepted; a recount that changes the variance by more needs a
		// fresh approval.
		absVariance := math.Abs(res.variance)
		if res.approverID, err = s.verifySessionApproval(txCtx, in.approvalToken, current.CashierID, approval.Binding{
			Action:          approval.ActionCloseSession,
			ResourceID:      sessionID,
			Amount:          &absVariance,
			AmountTolerance: minorUnit,
			AmountRequired:  true,
		}); err != nil {
			return err
		}
		attempt := posSessionCloseAttempt{recountConfirmed: in.recountConfirmed, forced: in.force, drawerUncounted: res.drawerUncounted}
		// The force-closing manager or supervisor holds the authority an
		// approval carries: they are recorded as the approver, and the till-close
		// limits of Settings → POS record but do not block. A close rule of the
		// company's own is asked.
		if in.force && in.supersedeClosedShift {
			if closerID == "" {
				return apperr.Unauthorized("authenticated user is required to open a cashier session")
			}
		} else if in.force {
			callerCanForce := s.canManageSessions(txCtx) || s.canApproveSessions(txCtx)
			// A counted force close by someone who may not force-close, or by
			// the session's own cashier, keeps the till-close rules: the
			// approval must be bound to the counted difference once it needs
			// one. A manager or supervisor closing someone else's till does not.
			forceBinding := approval.Binding{Action: approval.ActionForceCloseSession, ResourceID: sessionID}
			differenceNeedsApproval := false
			if in.counted != nil {
				ownSession := false
				if callerCanForce {
					cashierUser, err := s.employeeUserID(txCtx, current.CashierID)
					if err != nil {
						return err
					}
					ownSession = cashierUser != "" && cashierUser == closerID
				}
				// A force-close approval does not let a blind closer replace
				// the count on record: only a manager or supervisor closing in
				// their own name counts afresh.
				if !callerCanForce && rules.BlindClose {
					if err := s.holdBlindCount(txCtx, sessionID, *in.counted, minorUnit); err != nil {
						return err
					}
				}
				if !callerCanForce || ownSession {
					var err error
					if forceBinding, differenceNeedsApproval, err = forceCloseVarianceBinding(rules, sessionID, res.variance, minorUnit, closeNote); err != nil {
						return err
					}
				}
			}
			anotherManagerApproved := false
			// A verified approval records its approver as the closer. That is
			// how "Clear cashier sessions" closes the signed-in cashier's own
			// drawer: the approver is someone else. A caller who already has
			// pos:admin or pos:approve keeps that authority when the token is
			// missing or does not verify (their own PIN, a stale token).
			if tok := strings.TrimSpace(in.forceApprovalToken); tok != "" {
				if differenceNeedsApproval {
					if _, verr := approval.VerifyFor(txCtx, tok, current.TenantID, current.CompanyID, forceBinding, now); errors.Is(verr, approval.ErrBinding) {
						return forceCloseVarianceApprovalRequired(sessionID, *forceBinding.Amount)
					}
				}
				approver, verr := s.verifySessionApproval(txCtx, tok, current.CashierID, forceBinding)
				if verr != nil && !apperr.IsClientStatus(verr) {
					// A nonce claim or approval record failed: the transaction
					// is no longer usable.
					return verr
				}
				if verr != nil || approver == "" {
					if !callerCanForce {
						if verr != nil {
							return verr
						}
						return apperr.Forbidden("a verified force-close approval is required")
					}
				} else {
					closerID, anotherManagerApproved = approver, true
				}
			} else if !callerCanForce {
				return apperr.Forbidden("a verified force-close approval is required")
			}
			// A force-close skips the count, so the recorded closer cannot be
			// the session's cashier. The signed-in cashier closes their own
			// drawer with a count, unless a different manager approved.
			cashierUser, err := s.employeeUserID(txCtx, current.CashierID)
			if err != nil {
				return err
			}
			if closerID == "" || (cashierUser != "" && cashierUser == closerID) {
				return apperr.Forbidden("you cannot force close your own session; close it with a drawer count")
			}
			res.approverID = closerID
			policyCtx, decisions := logicinvoke.WithDecisions(txCtx)
			if res.warning, err = enforcePOSSessionCloseAmounts(policyCtx, sessionID, rules, attempt, anotherManagerApproved, res.counted, expected); err != nil {
				return err
			}
			closeDecisions = decisions.List()
		} else {
			policyCtx, decisions := logicinvoke.WithDecisions(txCtx)
			if res.warning, err = enforcePOSSessionCloseAmounts(policyCtx, sessionID, rules, attempt, res.approverID != "", res.counted, expected); err != nil {
				return err
			}
			closeDecisions = decisions.List()
			if err := s.enforceSessionVariance(txCtx, rules, sessionID, current.CashierID, res.variance, res.approverID != "", closeNote); err != nil {
				return err
			}
		}
		if res.warning != "" {
			notes := prevNotes
			if existing, ok := updates["notes"]; ok {
				notes = conv.AsString(existing)
			}
			updates["notes"] = strings.TrimSpace(notes + "\nWarning at the close: " + res.warning)
		}
		res.status = "closed"
		if in.force {
			res.status = sessionStatusForceClosed
		}
		var countedValue, varianceValue any = res.counted, res.variance
		registerBalance := res.counted
		if res.drawerUncounted {
			countedValue, varianceValue = nil, nil
			registerBalance = expected
		}

		// The close rule that decided this close joins the open rule's.
		if len(closeDecisions) > 0 {
			row, err := s.sessions.Get(txCtx, sessionID)
			if err != nil {
				return err
			}
			if raw, ok := logicinvoke.PayloadWithDecisions(row["raw_payload"], closeDecisions); ok {
				updates["raw_payload"] = raw
			}
		}
		updates["status"] = res.status
		updates["closed_at"] = now
		updates["updated_at"] = now
		updates["closing_balance"] = countedValue
		updates["expected_balance"] = expected
		updates["variance"] = varianceValue
		updates["cash_in"] = ledger.CashIn
		updates["cash_out"] = ledger.CashOut
		// The sale counters keep cash, card and mobile; the other tenders are
		// rolled up here, so the day's report adds up to its sales.
		tenders, err := s.sessionTenderTotalsForSession(txCtx, s.deps.CRUD, currentMap, sessionID)
		if err != nil {
			return s.LogInfraError(txCtx, "session.close.tenders", err)
		}
		updates["total_other"] = roundSnapshotMoney(otherTakings(tenders))
		if closerID != "" {
			updates["closed_by"] = closerID
			if name := s.userEmployeeName(txCtx, closerID); name != "" {
				updates["closed_by_name"] = name
			}
		}
		// pos.session.closed below is the close's record event.
		if _, err := s.Update(crud.WithOwnRecordEvent(withSessionDomainWrite(txCtx)), sessionID, updates); err != nil {
			logging.InfraEvent(
				txCtx, slog.LevelError, "pos.session.close.failed",
				logging.ErrorAttr(err),
				slog.String("session_id", sessionID),
				slog.String(logging.FieldFailureLocation, "pos.service.closeSession"),
				slog.String(logging.FieldFailureStep, "update_cashier_session"),
				slog.String(logging.FieldErrorKind, string(logging.ClassifyDBError(err))),
			)
			return err
		}

		// Always close the session's own register — never a client register_id.
		if res.registerID != "" {
			if _, err := s.Registers().Update(withRegisterDomainWrite(txCtx), res.registerID, map[string]any{
				"status":          "closed",
				"closed_at":       now,
				"current_balance": registerBalance,
				"updated_at":      now,
			}); err != nil {
				logging.InfraEvent(
					txCtx, slog.LevelWarn, "pos.session.close.register_update_failed",
					logging.ErrorAttr(err),
					slog.String("session_id", sessionID),
					slog.String("register_id", res.registerID),
					slog.String(logging.FieldFailureLocation, "pos.service.closeSession"),
					slog.String(logging.FieldFailureStep, "update_register"),
					slog.String(logging.FieldErrorKind, string(logging.ClassifyDBError(err))),
				)
				return err
			}
		}

		if movementData := buildSessionVarianceMovement(currentMap, in.movementText, expected, res.counted, res.variance, minorUnit, res.approverID, now); movementData != nil {
			movement, err := s.cashMovements.Create(crud.WithOwnRecordEvent(withCashMovementDomainWrite(txCtx)), movementData)
			if err != nil {
				return fmt.Errorf("create cash movement: %w", err)
			}
			if err := s.postSessionVariance(txCtx, current.CompanyID, sessionID, res.registerID, res.variance, now); err != nil {
				return err
			}
			movementID := crud.Stringify(movement["id"])
			// What the drawer was counted short or over is a fact: the close itself
			// is what a rule may refuse.
			if err := s.cashMovements.PublishEventTx(rulehooks.Settled(txCtx), events.POSCashAdjusted, current.TenantID, current.CompanyID, movementID,
				events.MarkRecordChange(movement, events.RecordCreated, "", "")); err != nil {
				return fmt.Errorf("publish cash adjustment event: %w", err)
			}
			logging.DomainEvent(
				txCtx, "pos.cash_movement.created",
				slog.String("session_id", sessionID),
				slog.String("movement_id", movementID),
			)
		}

		closed, err := s.freshSession(txCtx, sessionID)
		if err != nil {
			return err
		}
		if err := s.createEndOfDaySnapshot(txCtx, &closed, now, res.drawerUncounted); err != nil {
			return fmt.Errorf("create end-of-day snapshot: %w", err)
		}
		res.session, err = conv.ToSingleMap(closed)
		if err != nil {
			return fmt.Errorf("map cashier session: %w", err)
		}
		// The typed row reads an uncounted drawer as 0; the response says not counted.
		if res.drawerUncounted {
			res.session["closing_balance"], res.session["variance"] = nil, nil
		}

		// Publish inside the tx so the outbox row commits atomically with the
		// close.
		if err := s.PublishEventTx(txCtx, events.POSessionClosed, current.TenantID, current.CompanyID, sessionID, events.MarkRecordChange(map[string]any{
			"register_id":        res.registerID,
			"cashier_id":         closed.CashierID,
			"cashier_name":       crud.Stringify(res.session["cashier_name"]),
			"session_number":     crud.Stringify(res.session["session_number"]),
			"status":             res.status,
			"opening_balance":    closed.OpeningBalance,
			"closing_balance":    countedValue,
			"expected_balance":   expected,
			"variance":           varianceValue,
			"total_sales":        closed.TotalSales,
			"total_refunds":      closed.TotalRefunds,
			"total_cash":         closed.TotalCash,
			"cash_in":            ledger.CashIn,
			"cash_out":           ledger.CashOut,
			"total_card":         closed.TotalCard,
			"total_transactions": closed.TotalTransactions,
			"drawer_uncounted":   res.drawerUncounted,
			"force_closed":       in.force,
			"closed_by":          closerID,
			"approved_by":        res.approverID,
		}, events.RecordUpdated, sessionStatusOpen, res.status)); err != nil {
			return fmt.Errorf("publish session closed event: %w", err)
		}
		if err := s.publishSessionCloseExceptions(txCtx, current.TenantID, current.CompanyID, sessionID, res, rules, closerID, in.force); err != nil {
			return err
		}
		return nil
	})
	if txErr != nil {
		return nil, txErr
	}
	if !deferEffects {
		s.afterSessionClosed(ctx, sessionID, res)
	}
	return res, nil
}

// CloseSession closes a session from the sessionOperations close_session
// operation.
func (s *DefaultService) CloseSession(ctx context.Context, sessionID string, data map[string]any) (any, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.CloseSession")
	defer span.End()
	if sessionID == "" {
		return nil, apperr.BadRequest("session_id is required")
	}
	if err := s.verifySessionOwnership(ctx, sessionID); err != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "pos.session.close.denied",
			logging.ErrorAttr(err),
			slog.String("session_id", sessionID),
			slog.String(logging.FieldFailureLocation, "function.pos_session.close"),
			slog.String(logging.FieldFailureStep, "verify_ownership"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindClient)),
		)
		return nil, err
	}
	in, err := closeInputFromPayload(data)
	if err != nil {
		return nil, err
	}
	res, err := s.closeSession(ctx, sessionID, in)
	if err != nil {
		return nil, err
	}
	return res.answer(), nil
}
