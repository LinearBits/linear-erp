package service

import (
	"fmt"
	"sort"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/pos/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
)

func returnSessionEventAt(ret map[string]any) time.Time {
	occurred := conv.ToTime(ret["return_date"])
	if occurred.IsZero() {
		occurred = conv.ToTime(ret["created_at"])
	}
	return occurred
}

// splitLateReturns separates a closed session's returns by when they were
// booked: a late return (an offline return its terminal queued while the
// session was open, booked after a force-close) is reported beside the
// reconciliation, like a late sale, and never in the closed session's
// refunds.
func splitLateReturns(session map[string]any, returns []map[string]any) (reconciled, late []map[string]any) {
	closedAt := sessionClosedAt(session)
	for _, ret := range returns {
		if occurred := returnSessionEventAt(ret); !closedAt.IsZero() && occurred.After(closedAt) {
			late = append(late, ret)
			continue
		}
		reconciled = append(reconciled, ret)
	}
	return reconciled, late
}

// movementAfterClose reports whether a cash movement was recorded on the
// session after it closed (a late return's cash refund). The closed session's
// expected cash never counts it: SumSessionCashMovements stops at closed_at
// by COALESCE(timestamp, created_at), and so does this.
func movementAfterClose(movement types.CashMovement, closedAt time.Time) bool {
	at := movement.CreatedAt
	if movement.Timestamp != nil && !movement.Timestamp.IsZero() {
		at = *movement.Timestamp
	}
	return !closedAt.IsZero() && at.After(closedAt)
}

// sessionLateReturnsReport lists late returns with their refund tenders and
// totals (count, total, by_tender).
func sessionLateReturnsReport(sessionID string, late []map[string]any) (list []map[string]any, totals map[string]any, err error) {
	list = make([]map[string]any, 0, len(late))
	sort.SliceStable(late, func(i, j int) bool {
		return returnSessionEventAt(late[i]).Before(returnSessionEventAt(late[j]))
	})
	total, byTender, err := sessionReturnRefunds(sessionID, late)
	if err != nil {
		return nil, nil, fmt.Errorf("late return refunds: %w", err)
	}
	for _, ret := range late {
		_, tenders, err := sessionReturnRefunds(sessionID, []map[string]any{ret})
		if err != nil {
			return nil, nil, fmt.Errorf("late return refunds: %w", err)
		}
		list = append(list, map[string]any{
			"id":            crud.Stringify(ret["id"]),
			"return_number": crud.Stringify(ret["return_number"]),
			"return_date":   ret["return_date"],
			"created_at":    ret["created_at"],
			"total":         roundSnapshotMoney(conv.ToFloat64(ret["total"])),
			"tenders":       tenders,
		})
	}
	return list, map[string]any{
		"count":     len(list),
		"total":     roundSnapshotMoney(total),
		"by_tender": byTender,
	}, nil
}
