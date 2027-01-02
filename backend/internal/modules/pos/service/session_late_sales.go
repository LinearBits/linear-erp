package service

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
)

// lateSaleStatuses are the sale states that took money. A voided, cancelled or
// pending sale dated after the close did not.
var lateSaleStatuses = map[string]struct{}{
	"completed": {}, "refunded": {}, "partially_refunded": {},
}

// sessionClosedAt returns when the session closed, or zero while it is open.
func sessionClosedAt(session map[string]any) time.Time {
	if strings.EqualFold(strings.TrimSpace(crud.Stringify(session["status"])), sessionStatusOpen) {
		return time.Time{}
	}
	return conv.ToTime(session["closed_at"])
}

func saleBelongsToSession(sale, session map[string]any) bool {
	id := strings.TrimSpace(crud.Stringify(session["id"]))
	tenantID := strings.TrimSpace(crud.Stringify(session["tenant_id"]))
	companyID := strings.TrimSpace(crud.Stringify(session["company_id"]))
	return id != "" && tenantID != "" && companyID != "" &&
		strings.TrimSpace(crud.Stringify(sale["session_id"])) == id &&
		strings.TrimSpace(crud.Stringify(sale["tenant_id"])) == tenantID &&
		strings.TrimSpace(crud.Stringify(sale["company_id"])) == companyID
}

func saleSessionEventAt(sale map[string]any) time.Time {
	occurred := conv.ToTime(sale["sale_date"])
	if occurred.IsZero() {
		occurred = conv.ToTime(sale["created_at"])
	}
	return occurred
}

func saleOccurredAfterSessionClose(sale map[string]any, closedAt time.Time) bool {
	if closedAt.IsZero() {
		return false
	}
	occurred := saleSessionEventAt(sale)
	return !occurred.IsZero() && occurred.After(closedAt)
}

// splitLateSales separates a closed session's sales by business event time.
// Tenant/company mismatches are
// dropped from both.
func splitLateSales(session map[string]any, sales []map[string]any) (reconciled, late []map[string]any) {
	closedAt := sessionClosedAt(session)
	for _, sale := range sales {
		if !saleBelongsToSession(sale, session) {
			continue
		}
		if saleOccurredAfterSessionClose(sale, closedAt) {
			status := strings.ToLower(strings.TrimSpace(crud.Stringify(sale["status"])))
			if _, ok := lateSaleStatuses[status]; ok {
				late = append(late, sale)
			}
			continue
		}
		reconciled = append(reconciled, sale)
	}
	return reconciled, late
}

// sessionLateSalesReport lists sales dated after a closed session's close,
// with per-sale tenders and totals (count, total, by_tender). The
// closed session's expected cash never includes them (SumSessionCashSales
// stops at closed_at).
func sessionLateSalesReport(ctx context.Context, crudPort rowLister, late []map[string]any) (list []map[string]any, totals map[string]any, err error) {
	list = make([]map[string]any, 0, len(late))
	byTender := map[string]float64{}
	var total float64
	if len(late) > 0 {
		payments, err := salePaymentsBySale(ctx, crudPort, late)
		if err != nil {
			return nil, nil, fmt.Errorf("load late sale payments: %w", err)
		}
		sort.SliceStable(late, func(i, j int) bool {
			return saleSessionEventAt(late[i]).Before(saleSessionEventAt(late[j]))
		})
		for _, sale := range late {
			id := crud.Stringify(sale["id"])
			saleTotal, ok := conv.AsFloat64(sale["total"])
			if !ok || math.IsNaN(saleTotal) || math.IsInf(saleTotal, 0) || saleTotal < 0 {
				return nil, nil, fmt.Errorf("late sale %s has an invalid total", id)
			}
			tenders := map[string]float64{}
			amounts, err := saleTenderAmounts(payments[id])
			if err != nil {
				return nil, nil, fmt.Errorf("late sale %s tender totals: %w", id, err)
			}
			if len(payments[id]) == 0 {
				if method := strings.TrimSpace(crud.Stringify(sale["payment_method"])); method != "" {
					amounts[normalizeTenderKey(method)] += saleTotal
				}
			}
			for k, v := range amounts {
				tenders[k] = roundSnapshotMoney(v)
				byTender[k] += v
			}
			total += saleTotal
			number := crud.Stringify(sale["sale_number"])
			if number == "" {
				number = crud.Stringify(sale["invoice_number"])
			}
			list = append(list, map[string]any{
				"id":             id,
				"sale_number":    number,
				"sale_date":      sale["sale_date"],
				"created_at":     sale["created_at"],
				"status":         crud.Stringify(sale["status"]),
				"total":          roundSnapshotMoney(saleTotal),
				"payment_method": crud.Stringify(sale["payment_method"]),
				"tenders":        tenders,
			})
		}
	}
	for k, v := range byTender {
		byTender[k] = roundSnapshotMoney(v)
	}
	return list, map[string]any{
		"count":     len(list),
		"total":     roundSnapshotMoney(total),
		"by_tender": byTender,
	}, nil
}
