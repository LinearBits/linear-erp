package service

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/pos/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/pgerr"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// sessionStatusOpen is the persisted status of a live cashier session. Only a
// session in this state may be closed.
const sessionStatusOpen = "open"

// roundSnapshotMoney rounds to 4 decimal places, matching the NUMERIC(14,4)
// snapshot columns.
func roundSnapshotMoney(v float64) float64 {
	return math.Round(v*10000) / 10000
}

// sessionTaxAndTenderBreakdown derives the tax total and per-tender breakdown for a
// closed session from its sales, so the snapshot's raw_payload carries a complete
// tax summary and payment breakdown. Tenders come from each sale's payment rows
// (a split sale is spread over its tenders); refunds and non-ledger sales
// (cancelled/pending/voided) are excluded, mirroring the session cash ledger.
func sessionTaxAndTenderBreakdown(
	ctx context.Context,
	crudPort plugincaps.CRUDPort,
	sales []map[string]any,
) (totalTax float64, tenders map[string]float64, err error) {
	for _, sale := range ledgerSales(sales) {
		totalTax += conv.ToFloat64(sale["tax"])
	}
	if tenders, err = sessionTenderTotals(ctx, crudPort, sales); err != nil {
		return 0, nil, err
	}
	for k, v := range tenders {
		tenders[k] = roundSnapshotMoney(v)
	}
	return roundSnapshotMoney(totalTax), tenders, nil
}

func (s *DefaultService) sessionTaxAndTenderBreakdownForSession(
	ctx context.Context,
	crudPort plugincaps.CRUDPort,
	session *types.CashierSession,
	sales []map[string]any,
) (float64, map[string]float64, error) {
	if s != nil && s.posRepo != nil && session != nil && strings.TrimSpace(session.ID) != "" {
		_, tax, _, err := s.posRepo.SumSessionSalesLedger(ctx, session.TenantID, session.CompanyID, session.ID)
		if err != nil {
			return 0, nil, err
		}
		tenders, err := s.posRepo.SumSessionTenders(ctx, session.TenantID, session.CompanyID, session.ID)
		if err != nil {
			return 0, nil, err
		}
		for k, v := range tenders {
			tenders[k] = roundSnapshotMoney(v)
		}
		return roundSnapshotMoney(tax), tenders, nil
	}
	if sales == nil {
		var err error
		sales, err = salesForSession(ctx, crudPort, session.ID)
		if err != nil {
			return 0, nil, fmt.Errorf("load session sales: %w", err)
		}
	}
	sessionMap := map[string]any{
		"id": session.ID, "tenant_id": session.TenantID, "company_id": session.CompanyID, "status": session.Status,
	}
	if session.ClosedAt != nil {
		sessionMap["closed_at"] = *session.ClosedAt
	}
	reconciled, _ := splitLateSales(sessionMap, sales)
	return sessionTaxAndTenderBreakdown(ctx, crudPort, reconciled)
}

func (s *DefaultService) sessionTenderTotalsForSession(
	ctx context.Context,
	crudPort plugincaps.CRUDPort,
	session map[string]any,
	sessionID string,
) (map[string]float64, error) {
	if s != nil && s.posRepo != nil && sessionID != "" {
		return s.posRepo.SumSessionTenders(ctx,
			crud.Stringify(session["tenant_id"]), crud.Stringify(session["company_id"]), sessionID)
	}
	sales, err := salesForSession(ctx, crudPort, sessionID)
	if err != nil {
		return nil, err
	}
	reconciled, _ := splitLateSales(session, sales)
	return sessionTenderTotals(ctx, crudPort, reconciled)
}

func (s *DefaultService) sessionSalesLedgerForSession(
	ctx context.Context,
	crudPort plugincaps.CRUDPort,
	session map[string]any,
	sessionID string,
) (total, tax float64, count int64, err error) {
	if s != nil && s.posRepo != nil && sessionID != "" {
		return s.posRepo.SumSessionSalesLedger(ctx,
			crud.Stringify(session["tenant_id"]), crud.Stringify(session["company_id"]), sessionID)
	}
	sales, err := salesForSession(ctx, crudPort, sessionID)
	if err != nil {
		return 0, 0, 0, err
	}
	reconciled, _ := splitLateSales(session, sales)
	for _, sale := range ledgerSales(reconciled) {
		total += conv.ToFloat64(sale["total"])
		tax += conv.ToFloat64(sale["tax"])
		count++
	}
	return total, tax, count, nil
}

// snapshotExistsForSession reports whether an end-of-day snapshot already exists
// for the session in the current scope.
func (s *DefaultService) snapshotExistsForSession(ctx context.Context, crudPort plugincaps.CRUDPort, sessionID string) (bool, error) {
	rows, _, err := crudPort.List(ctx, "endofdaysnapshot", map[string]any{
		"session_id": sessionID,
	}, 1, 0)
	if err != nil {
		return false, err
	}
	return len(rows) > 0, nil
}

// createEndOfDaySnapshot materializes exactly one end_of_day_snapshots row for a
// just-closed cashier session (B-007). It runs inside the close transaction,
// after the session row was locked and seen "open", so the snapshot and the
// session's closed status commit atomically and concurrent closes serialize on
// the row lock: the existence check below is race-free. A unique violation on
// insert therefore means a genuine conflict and is returned — it has already
// aborted the Postgres transaction, so it must never be reported as success.
//
// The snapshot is sourced from the persisted types.CashierSession (session totals,
// payment breakdown, variance) plus a tax summary derived from the session's
// sales. It only records the variance; it does not compute it.
func (s *DefaultService) createEndOfDaySnapshot(
	ctx context.Context,
	session *types.CashierSession,
	now time.Time,
	drawerUncounted bool,
) error {
	if session == nil || strings.TrimSpace(session.ID) == "" {
		return nil
	}
	crudPort := s.deps.CRUD
	exists, err := s.snapshotExistsForSession(ctx, crudPort, session.ID)
	if err != nil {
		return err
	}
	if exists {
		return apperr.Conflict("an end-of-day snapshot already exists for this session")
	}

	totalTax, tenderBreakdown, err := s.sessionTaxAndTenderBreakdownForSession(ctx, crudPort, session, nil)
	if err != nil {
		return err
	}

	rawPayload := map[string]any{
		"session_number":   session.SessionNumber,
		"cashier_id":       session.CashierID,
		"cashier_name":     session.CashierName,
		"register_name":    session.RegisterName,
		"opening_balance":  roundSnapshotMoney(session.OpeningBalance),
		"closing_balance":  roundSnapshotMoney(session.ClosingBalance),
		"expected_balance": roundSnapshotMoney(session.ExpectedBalance),
		"variance":         roundSnapshotMoney(session.Variance),
		// Flags closes where the cashier did not physically count the drawer.
		// For these the closing balance and variance remain absent, so consumers
		// must not read the missing count as a verified reconciliation.
		"drawer_uncounted":   drawerUncounted,
		"total_transactions": session.TotalTransactions,
		"payment_breakdown": map[string]any{
			"cash":    roundSnapshotMoney(session.TotalCash),
			"card":    roundSnapshotMoney(session.TotalCard),
			"tenders": tenderBreakdown,
		},
		"tax_summary": map[string]any{
			"total_tax": totalTax,
		},
		"opened_at": session.OpenedAt,
		"closed_at": now,
	}
	if drawerUncounted {
		// Not counted is not a count of 0: a reader computing counted minus
		// expected must not see the whole drawer as short.
		rawPayload["closing_balance"] = nil
		rawPayload["variance"] = nil
	}
	rawPayloadJSON, err := json.Marshal(rawPayload)
	if err != nil {
		return err
	}

	snapshot := map[string]any{
		"id":            uuid.New().String(),
		"tenant_id":     session.TenantID,
		"company_id":    session.CompanyID,
		"register_id":   session.RegisterID,
		"session_id":    session.ID,
		"snapshot_date": companyday.TodayString(ctx, crudPort, session.CompanyID, now),
		"total_sales":   roundSnapshotMoney(session.TotalSales),
		"total_refunds": roundSnapshotMoney(session.TotalRefunds),
		"total_cash":    roundSnapshotMoney(session.TotalCash),
		"total_card":    roundSnapshotMoney(session.TotalCard),
		"status":        "completed",
		"raw_payload":   json.RawMessage(rawPayloadJSON),
		"created_at":    now,
		"updated_at":    now,
	}

	if _, err := crudPort.Create(ctx, "endofdaysnapshot", snapshot); err != nil {
		if pgerr.IsUniqueConflict(err) {
			return apperr.Conflict("an end-of-day snapshot already exists for this session")
		}
		return err
	}
	return nil
}
