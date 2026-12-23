package service

import (
	"context"
	"log/slog"
	"math"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/pos/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func unwrapPayloadUpdates(payload map[string]any) map[string]any {
	if nested, ok := payload["updates"].(map[string]any); ok {
		return nested
	}
	return payload
}

func parsePayloadPageSize(payload map[string]any, defaultPage, defaultSize, maxSize int) (int, int, error) {
	page, size := defaultPage, defaultSize
	if payload == nil {
		return page, size, nil
	}
	parse := func(key string) (int, bool, error) {
		raw, present := payload[key]
		if !present || raw == nil {
			return 0, false, nil
		}
		value, ok := conv.AsFloat64(raw)
		if !ok || value < 1 || math.Trunc(value) != value || value > float64(1<<31-1) {
			return 0, true, apperr.Validation(key + " must be a positive integer")
		}
		return int(value), true, nil
	}
	if value, present, parseErr := parse("page"); parseErr != nil {
		return 0, 0, parseErr
	} else if present {
		page = value
	}
	if value, present, parseErr := parse("size"); parseErr != nil {
		return 0, 0, parseErr
	} else if present {
		size = value
	} else if value, present, parseErr := parse("limit"); parseErr != nil {
		return 0, 0, parseErr
	} else if present {
		size = value
	}
	if maxSize > 0 && size > maxSize {
		size = maxSize
	}
	if page-1 > (1<<31-1)/size {
		return 0, 0, apperr.Validation("page and size exceed the supported offset")
	}
	return page, size, nil
}

func (s *DefaultService) loadOwnedSession(ctx context.Context, sessionID, logOp string) (map[string]any, error) {
	if sessionID == "" {
		return nil, apperr.BadRequest("session_id is required")
	}
	if err := s.verifySessionOwnership(ctx, sessionID); err != nil {
		return nil, err
	}
	session, err := s.Get(ctx, sessionID)
	if err != nil {
		return nil, s.LogInfraError(ctx, logOp, err)
	}
	return session, nil
}

// loadReadableSession loads a session for reading: the caller's own, any
// session for a manager (pos:admin), and any session of their own company for
// a supervisor (pos:approve), who reviews other cashiers' tills. Reading never
// grants managing: closing and adjusting keep loadOwnedSession's rule.
func (s *DefaultService) loadReadableSession(ctx context.Context, sessionID, logOp string) (map[string]any, error) {
	companyID := strings.TrimSpace(tenant.FromContext(ctx).CompanyID)
	if sessionID == "" || companyID == "" || s.canManageSessions(ctx) || !s.canApproveSessions(ctx) {
		return s.loadOwnedSession(ctx, sessionID, logOp)
	}
	session, err := s.Get(ctx, sessionID)
	if err != nil {
		return nil, s.LogInfraError(ctx, logOp, err)
	}
	if strings.TrimSpace(crud.Stringify(session["company_id"])) != companyID {
		return nil, apperr.Forbidden("not authorized to read this session")
	}
	return session, nil
}

// HeartbeatSessionFromPayload touches an open session the caller owns. A
// session that is no longer open is reported inactive with its real status,
// never reopened or rewritten.
func (s *DefaultService) HeartbeatSessionFromPayload(ctx context.Context, sessionID string) (any, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.HeartbeatSessionFromPayload")
	defer span.End()
	if sessionID == "" {
		return nil, apperr.BadRequest("session_id is required")
	}
	if err := s.verifySessionOwnership(ctx, sessionID); err != nil {
		return nil, err
	}
	status, err := s.posRepo.TouchOpenSession(ctx, "", "", sessionID)
	if err != nil {
		return nil, err
	}
	active := strings.EqualFold(status, sessionStatusOpen)
	return map[string]any{"active": active, "session_status": status}, nil
}

const sessionStatusForceClosed = "force_closed"

func (s *DefaultService) UpdateSessionFromPayload(
	ctx context.Context,
	sessionID string,
	payload map[string]any,
) (any, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.UpdateSessionFromPayload")
	defer span.End()
	if sessionID == "" {
		return nil, apperr.BadRequest("session_id is required")
	}
	source := unwrapPayloadUpdates(payload)
	if _, ok := source["status"]; ok {
		// Closing goes through close_session; a force close through
		// force_close_session. An update never changes the status.
		return nil, apperr.Validation("a session update cannot change its status; close it with close_session or force_close_session")
	}
	var session map[string]any
	err := s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		status, err := s.posRepo.LockSessionStatus(txCtx, "", "", sessionID)
		if err != nil {
			return err
		}
		if err := s.verifySessionOwnership(txCtx, sessionID); err != nil {
			return err
		}
		updates, err := s.sessionFieldUpdates(txCtx, source, s.canManageSessions(txCtx), status)
		if err != nil {
			return err
		}
		session, err = s.Update(withSessionDomainWrite(txCtx), sessionID, updates)
		return err
	})
	if err != nil {
		if apperr.IsClientStatus(err) {
			return nil, err
		}
		return nil, s.LogInfraError(ctx, "session.update", err)
	}
	return map[string]any{"session": session}, nil
}

// sessionFieldUpdates builds the descriptive update of a session. Money
// figures are server-owned (checkout, void and the close maintain them), and
// so is the cashier's name: it names the till's owner on every report, so a
// handoff (cashier_id, a manager action on an open session, to an active
// employee of the company) is the only write that changes it.
func (s *DefaultService) sessionFieldUpdates(ctx context.Context, source map[string]any, manager bool, status string) (map[string]any, error) {
	updates := map[string]any{"updated_at": time.Now().UTC()}
	if v, ok := source["notes"]; ok {
		// A closed session's notes carry its close and variance reasons, part
		// of the drawer's audit trail; only an open session's notes change.
		if !strings.EqualFold(strings.TrimSpace(status), sessionStatusOpen) {
			return nil, apperr.Conflict("a closed session's notes cannot be changed").
				WithDetails(map[string]any{"reason": "session_not_open"})
		}
		updates["notes"] = v
	}
	raw, ok := source["cashier_id"]
	if !ok {
		return updates, nil
	}
	if !manager {
		return nil, apperr.Forbidden("only a POS manager may hand a session to another cashier")
	}
	cashierID := strings.TrimSpace(crud.Stringify(raw))
	if cashierID == "" {
		return nil, apperr.Validation("cashier_id is required")
	}
	if !strings.EqualFold(strings.TrimSpace(status), sessionStatusOpen) {
		return nil, apperr.Conflict("only an open session can be handed to another cashier")
	}
	emp, err := s.activeEmployee(ctx, cashierID)
	if err != nil {
		return nil, err
	}
	updates["cashier_id"] = cashierID
	if name := plugincaps.EmployeeDisplayName(emp); name != "" {
		updates["cashier_name"] = name
	}
	return updates, nil
}

// forceCloseSession is the manager or supervisor force-close
// (force_close_session). It runs the normal close — row lock, expected cash from the
// server totals, register close, variance movement, snapshot and one
// pos.session.closed event — with the count optional. The close time and the
// closer are server-owned. approvalToken, when set, is a force_close_session
// approval for this session; its approver is recorded as the closer.
func (s *DefaultService) forceCloseSession(ctx context.Context, sessionID string, source map[string]any, approvalToken string) (any, error) {
	counted, err := countedClosingBalance(source)
	if err != nil {
		return nil, err
	}
	res, err := s.closeSession(ctx, sessionID, sessionCloseInput{
		counted:            counted,
		fields:             filterPOSSessionCloseUpdate(source),
		force:              true,
		forceApprovalToken: approvalToken,
	})
	if err != nil {
		if apperr.IsClientStatus(err) {
			return nil, err
		}
		return nil, s.LogInfraError(ctx, "session.force_close", err)
	}
	return map[string]any{"session": res.session}, nil
}

func (s *DefaultService) ListOpenSessionsFromPayload(ctx context.Context, payload map[string]any) (any, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.ListOpenSessionsFromPayload")
	defer span.End()
	var err error
	ctx, err = s.sessionScopeContext(ctx, payload)
	if err != nil {
		return nil, err
	}

	page, size, err := parsePayloadPageSize(payload, 1, 50, 500)
	if err != nil {
		return nil, err
	}
	offset := int32ClampedFunc((page - 1) * size)

	if !s.canManageSessions(ctx) {
		if posSessionPayloadString(payload, "register_id") == "" {
			return nil, apperr.BadRequest("register_id is required")
		}
	}

	// A list counts its rows only on request.
	filters := map[string]any{"status": "open", "include_total": true}
	if regID := posSessionPayloadString(payload, "register_id"); regID != "" {
		filters["register_id"] = regID
	}
	if companyID := posSessionPayloadString(payload, "company_id"); companyID != "" {
		filters["company_id"] = companyID
	}

	sessions, total, err := s.List(ctx, filters, int32ClampedFunc(size), offset)
	if err != nil {
		logging.InfraEvent(
			ctx, slog.LevelError, "pos.session.list_open.failed",
			logging.ErrorAttr(err),
			slog.Int("page", page),
			slog.Int("size", size),
			slog.String(logging.FieldFailureLocation, "function.pos_session.get_open_sessions"),
			slog.String(logging.FieldFailureStep, "list_cashier_session"),
			slog.String(logging.FieldErrorKind, string(logging.ClassifyDBError(err))),
		)
		return nil, err
	}
	for i, row := range sessions {
		if sessions[i], err = s.blindSessionView(ctx, row); err != nil {
			return nil, err
		}
	}
	return map[string]any{
		"sessions": sessions,
		"total":    total,
		"page":     page,
		"size":     size,
	}, nil
}

func (s *DefaultService) GetSessionFromPayload(ctx context.Context, sessionID string) (any, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.GetSessionFromPayload")
	defer span.End()
	session, err := s.loadReadableSession(ctx, sessionID, "session.get")
	if err != nil {
		return nil, err
	}
	if session, err = s.blindSessionView(ctx, session); err != nil {
		return nil, err
	}
	return map[string]any{"session": session}, nil
}

func (s *DefaultService) GetSessionSummaryFromPayload(ctx context.Context, sessionID string) (any, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.GetSessionSummaryFromPayload")
	defer span.End()
	session, err := s.loadReadableSession(ctx, sessionID, "session.summary.get")
	if err != nil {
		return nil, err
	}
	sessionMap := session
	if sessionMap == nil {
		sessionMap = map[string]any{"id": sessionID}
	}
	closeRules, err := s.posSettingsFor(ctx, crud.Stringify(sessionMap["company_id"]))
	if err != nil {
		return nil, s.LogInfraError(ctx, "session.summary.close_settings", err)
	}
	crudPort := s.deps.CRUD
	// Sales dated after close are listed beside the reconciliation.
	// Open-session summaries skip the sale scan and use SQL
	// aggregates for takings, tax, and tenders.
	var late []map[string]any
	if closedAt := sessionClosedAt(sessionMap); !closedAt.IsZero() {
		// Only sales dated after the close are read: scanning every sale
		// of a busy till to find them failed past the session scan cap.
		afterClose, listErr := lateSalesForSession(ctx, crudPort, sessionID, closedAt)
		if listErr != nil {
			return nil, s.LogInfraError(ctx, "session.summary.list_sales", listErr)
		}
		_, late = splitLateSales(sessionMap, afterClose)
	}
	lateSales, lateTotals, err := sessionLateSalesReport(ctx, crudPort, late)
	if err != nil {
		return nil, s.LogInfraError(ctx, "session.summary.late_sales", err)
	}
	movements, err := s.listSessionMovementsPaged(ctx, sessionID)
	if err != nil {
		return nil, s.LogInfraError(ctx, "session.summary.list_movements", err)
	}
	expected, err := s.computeSessionExpectedCash(ctx, sessionMap)
	if err != nil {
		return nil, s.LogInfraError(ctx, "session.summary.expected_cash", err)
	}
	expectedCashSource := "current_ledger"
	if !sessionIsOpen(sessionMap) && sessionMap["expected_balance"] != nil {
		expectedCashSource = "saved_close"
	}
	tenders, err := s.sessionTenderTotalsForSession(ctx, crudPort, sessionMap, sessionID)
	if err != nil {
		return nil, s.LogInfraError(ctx, "session.summary.tenders", err)
	}
	// raw_payload carries each return's refund tenders; a Return list leaves
	// it out unless asked, and every refund would read as tender "unknown".
	returns, err := listSessionRowsPaged(ctx, crudPort, "Return", map[string]any{
		"session_id": sessionID,
		"__fields":   []string{"id", "status", "total", "raw_payload", "return_number", "return_date", "created_at"},
	}, maxSalesPerSession)
	if err != nil {
		return nil, s.LogInfraError(ctx, "session.summary.list_returns", err)
	}
	// Returns booked after a force-close are listed beside the
	// reconciliation, like late sales.
	returns, lateReturnRows := splitLateReturns(sessionMap, completedSessionReturns(returns))
	lateReturns, lateReturnTotals, err := sessionLateReturnsReport(sessionID, lateReturnRows)
	if err != nil {
		return nil, s.LogInfraError(ctx, "session.summary.late_returns", err)
	}
	totalSales, totalTax, txnCount, err := s.sessionSalesLedgerForSession(ctx, crudPort, sessionMap, sessionID)
	if err != nil {
		return nil, s.LogInfraError(ctx, "session.summary.sales_ledger", err)
	}
	otherPayments, err := s.sessionOtherPayments(ctx, sessionMap, sessionID)
	if err != nil {
		return nil, s.LogInfraError(ctx, "session.summary.other_payments", err)
	}
	var totalCash, totalCard, totalMobile, totalOther, totalUnallocated, cashIn, cashOut float64
	totalRefunds, refundTenders, err := sessionReturnRefunds(sessionID, returns)
	if err != nil {
		return nil, s.LogInfraError(ctx, "session.summary.return_refunds", err)
	}
	for tender, amount := range tenders {
		switch tender {
		case tenderCash:
			totalCash += amount
		case tenderCard:
			totalCard += amount
		case tenderMobile:
			totalMobile += amount
		case tenderUnallocated:
			totalUnallocated += amount
		}
	}
	totalOther = otherTakings(tenders)
	movementTotals := map[string]float64{}
	closedAt := sessionClosedAt(sessionMap)
	reconciledMovements := movements[:0:0]
	for _, movement := range movements {
		// A late return's cash refund left the drawer before the close but
		// was recorded after it: its return is listed under late_returns.
		if movementAfterClose(movement, closedAt) {
			continue
		}
		reconciledMovements = append(reconciledMovements, movement)
		if strings.EqualFold(strings.TrimSpace(movement.ReferenceType), types.SessionVarianceReferenceType) {
			continue
		}
		signed := types.CashMovementSignedAmount(movement.MovementType, movement.Amount)
		if signed >= 0 {
			cashIn += signed
		} else {
			cashOut -= signed
		}
		movementTotals[movement.MovementType] += math.Abs(movement.Amount)
	}
	for k, v := range movementTotals {
		movementTotals[k] = roundSnapshotMoney(v)
	}
	// The printed X/Z report and the session details read this summary as
	// is: sales net of voids, returns refunded on the session, and every
	// drawer movement type.
	summary := map[string]any{
		"session_id":             sessionID,
		"source":                 "backend_ledger",
		"opening_balance":        roundSnapshotMoney(conv.ToFloat64(sessionMap["opening_balance"])),
		"total_sales":            roundSnapshotMoney(totalSales),
		"total_tax":              roundSnapshotMoney(totalTax),
		"total_refunds":          roundSnapshotMoney(totalRefunds),
		"net_sales":              roundSnapshotMoney(totalSales - totalRefunds),
		"refunds_by_tender":      refundTenders,
		"returns_count":          len(returns),
		"total_transactions":     int(txnCount),
		"total_cash":             roundSnapshotMoney(totalCash),
		"total_card":             roundSnapshotMoney(totalCard),
		"total_mobile":           roundSnapshotMoney(totalMobile),
		"total_other":            roundSnapshotMoney(totalOther),
		"total_unallocated":      roundSnapshotMoney(totalUnallocated),
		"takings_by_tender":      roundedTenders(tenders),
		// What the card machine and the bank also saw of this shift: deposits,
		// payments on account and money put on a customer's credit, less what
		// was given back. Its cash is in cash_in and cash_out.
		"other_payments_by_tender": roundedTenders(otherPayments),
		"cash_in":                roundSnapshotMoney(cashIn),
		"cash_out":               roundSnapshotMoney(cashOut),
		"cash_movements_by_type": movementTotals,
		"cash_movements":         reconciledMovements,
		// expected_cash is the drawer figure the close reconciles against
		// (opening + cash takings + cash in − cash out). Clients display this
		// instead of re-deriving it from totals that mix tenders and voids.
		"expected_cash":        expected,
		"expected_cash_source": expectedCashSource,
		// The company's close rules (Settings → POS), shown before the close.
		"variance_reason_threshold":   closeRules.ReasonThreshold,
		"variance_approval_threshold": closeRules.ApprovalThreshold,
		"blind_close":                 closeRules.BlindClose,
		"cash_out_approval_threshold": closeRules.CashOutApprovalThreshold,
		"late_sales":                  lateSales,
		"late_sales_summary":          lateTotals,
		"late_returns":                lateReturns,
		"late_returns_summary":        lateReturnTotals,
	}
	if s.readsBlind(ctx, closeRules, sessionMap) {
		return map[string]any{
			"session": withoutKeys(sessionMap, blindSessionFigures),
			"summary": withoutKeys(summary, blindSummaryFigures),
		}, nil
	}
	return map[string]any{"session": session, "summary": summary}, nil
}

func (s *DefaultService) GetRegisterFromPayload(ctx context.Context, payload map[string]any) (any, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.GetRegisterFromPayload")
	defer span.End()
	registerID, _ := payload["register_id"].(string)
	if registerID == "" {
		return nil, apperr.BadRequest("register_id is required")
	}
	register, err := s.Registers().Get(ctx, registerID)
	if err != nil {
		return nil, s.LogInfraError(ctx, "register.get", err)
	}
	scope := tenant.FromContext(ctx)
	if sc := strings.TrimSpace(scope.CompanyID); sc != "" {
		regCompany := strings.TrimSpace(crud.Stringify(register["company_id"]))
		if regCompany != "" && regCompany != sc && !tenant.IsPlatformAdminRole(scope.Role) {
			return nil, apperr.Forbidden("register is not accessible in the current company scope")
		}
	}
	if register, err = s.blindRegisterRow(ctx, register); err != nil {
		return nil, err
	}
	return map[string]any{"register": register}, nil
}
