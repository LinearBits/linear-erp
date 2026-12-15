package service

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/pos/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// saleIsRefund reports whether a sale row is a refund/return that should be
// excluded from the drawer-cash ledger. It uses explicit signals (transaction
// type, is_refund flag, negative total) rather than fuzzy substring matching on
// payment_method, so tenders like "card-refund" or "refundable-deposit" are not
// misclassified.
func saleIsRefund(sale map[string]any) bool {
	if conv.ToBool(sale["is_refund"]) {
		return true
	}
	txType := strings.ToLower(strings.TrimSpace(crud.Stringify(sale["transaction_type"])))
	if txType == "refund" || txType == "return" {
		return true
	}
	if conv.ToFloat64(sale["total"]) < 0 {
		return true
	}
	return false
}

func saleCountsForSessionLedger(sale map[string]any) bool {
	status := strings.ToLower(strings.TrimSpace(crud.Stringify(sale["status"])))
	if status == "" {
		return true
	}
	// A voided sale is a reversed transaction and must not inflate the drawer
	// balance.
	return status != "cancelled" && status != "pending" && status != "voided"
}

// maxSalesPerSession caps how many sales are loaded per session for balance/snapshot
// calculations. Pages at InternalScanBatch.
const maxSalesPerSession = 5000

// salesForSession loads a session's sales; an error means the list is
// unknown, never empty.
func salesForSession(ctx context.Context, crudPort plugincaps.CRUDPort, sessionID string) ([]map[string]any, error) {
	if sessionID == "" {
		return nil, nil
	}
	if crudPort == nil {
		return nil, fmt.Errorf("sale store unavailable")
	}
	return listSessionRowsPaged(ctx, crudPort, "Sale", map[string]any{"session_id": sessionID}, maxSalesPerSession)
}

// lateSalesForSession loads a closed session's sales dated after its close.
func lateSalesForSession(ctx context.Context, crudPort plugincaps.CRUDPort, sessionID string, closedAt time.Time) ([]map[string]any, error) {
	if sessionID == "" || closedAt.IsZero() {
		return nil, nil
	}
	if crudPort == nil {
		return nil, fmt.Errorf("sale store unavailable")
	}
	after := closedAt.UTC().Format(time.RFC3339Nano)
	// A sale's event time is sale_date, or created_at when that is unset:
	// read both and let splitLateSales decide by the same rule.
	seen := map[string]struct{}{}
	var out []map[string]any
	for _, column := range []string{"sale_date", "created_at"} {
		rows, err := listSessionRowsPaged(ctx, crudPort, "Sale", map[string]any{
			"session_id": sessionID,
			column:       map[string]any{"$gt": after},
		}, maxSalesPerSession)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			id := strings.TrimSpace(crud.Stringify(row["id"]))
			if _, dup := seen[id]; dup && id != "" {
				continue
			}
			seen[id] = struct{}{}
			out = append(out, row)
		}
	}
	return out, nil
}

// sessionCashLedger is a session's drawer cash: the cash takings of its sales
// (recorded up to its close), cash in and cash out (the close's own variance
// movement excluded), and the expected drawer cash they add up to.
type sessionCashLedger struct {
	CashSales, CashIn, CashOut, Expected float64
}

// sessionCashLedgerFor computes the one expected-drawer formula: opening
// float + cash takings + cash in − cash out. The close, the session summary
// and list, and the reconciliation job all use it.
func sessionCashLedgerFor(ctx context.Context, repo types.POSRepository, tenantID, companyID, sessionID string, opening float64) (sessionCashLedger, error) {
	ids := []string{sessionID}
	cash, err := repo.SumSessionsCashSales(ctx, tenantID, companyID, ids)
	if err != nil {
		return sessionCashLedger{}, fmt.Errorf("sum session cash sales: %w", err)
	}
	cashIn, cashOut, err := repo.SumSessionsCashMovements(ctx, tenantID, companyID, ids)
	if err != nil {
		return sessionCashLedger{}, fmt.Errorf("sum session cash movements: %w", err)
	}
	return sessionCashLedger{
		CashSales: roundSnapshotMoney(cash[sessionID]),
		CashIn:    roundSnapshotMoney(cashIn[sessionID]),
		CashOut:   roundSnapshotMoney(cashOut[sessionID]),
		Expected:  expectedCashFromLedger(opening, cash[sessionID], cashIn[sessionID], cashOut[sessionID]),
	}, nil
}

// sessionExpectedCash is the expected drawer cash of sessionCashLedgerFor.
func sessionExpectedCash(ctx context.Context, repo types.POSRepository, tenantID, companyID, sessionID string, opening float64) (float64, error) {
	ledger, err := sessionCashLedgerFor(ctx, repo, tenantID, companyID, sessionID, opening)
	return ledger.Expected, err
}

func expectedCashFromLedger(opening, cash, cashIn, cashOut float64) float64 {
	return roundSnapshotMoney(opening + cash + cashIn - cashOut)
}

// computeSessionExpectedCash returns the expected drawer cash of a session row.
func (s *DefaultService) computeSessionExpectedCash(ctx context.Context, session map[string]any) (float64, error) {
	if !sessionIsOpen(session) && session["expected_balance"] != nil {
		expected, ok := conv.AsFloat64(session["expected_balance"])
		if !ok {
			return 0, fmt.Errorf("session %s has an invalid saved expected balance", crud.Stringify(session["id"]))
		}
		return expected, nil
	}
	return sessionExpectedCash(ctx, s.posRepo,
		crud.Stringify(session["tenant_id"]), crud.Stringify(session["company_id"]), crud.Stringify(session["id"]),
		conv.ToFloat64(session["opening_balance"]))
}

func listSessionRowsPaged(
	ctx context.Context,
	crudPort plugincaps.CRUDPort,
	entity string,
	filters map[string]any,
	cap int,
) ([]map[string]any, error) {
	if crudPort == nil || cap <= 0 {
		return nil, nil
	}
	filters = pagination.SkipTotal(filters)
	return scanSessionRowsCapped(cap, entity, func(limit, offset int32) ([]map[string]any, error) {
		page, _, err := crudPort.List(ctx, entity, filters, limit, offset)
		return page, err
	})
}

func scanSessionRowsCapped[T any](cap int, entity string, list func(limit, offset int32) ([]T, error)) ([]T, error) {
	rows, err := pagination.ScanCapped(cap+1, list)
	if err != nil {
		return rows, err
	}
	if len(rows) > cap {
		return rows[:cap], fmt.Errorf("%s rows exceed the %d-row scan cap; totals would be truncated", entity, cap)
	}
	return rows, nil
}

func (s *DefaultService) listSessionMovementsPaged(ctx context.Context, sessionID string) ([]types.CashMovement, error) {
	if sessionID == "" || s.cashMovements == nil {
		return nil, nil
	}
	filters := pagination.SkipTotal(map[string]any{"session_id": sessionID})
	all, err := scanSessionRowsCapped(maxSalesPerSession, "CashMovement", func(limit, offset int32) ([]types.CashMovement, error) {
		page, _, listErr := s.cashMovements.ListTyped(ctx, filters, limit, offset)
		return page, listErr
	})
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "pos.session.movements_fetch_failed",
			slog.String("session_id", sessionID),
			logging.ErrorAttr(err),
		)
	}
	return all, err
}

// sessionIsOpen reports whether a session row is open.
func sessionIsOpen(m map[string]any) bool {
	return strings.EqualFold(strings.TrimSpace(crud.Stringify(m["status"])), sessionStatusOpen)
}
