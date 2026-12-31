package receiving

import (
	"math"
	"testing"

	receivingtypes "github.com/LinearBits/linear-erp/internal/modules/receiving/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func TestQuickReceiveReplayValidatesPostedTotal(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		total    float64
		conflict bool
	}{
		{name: "saved zero", total: 0},
		{name: "negative", total: -1, conflict: true},
		{name: "not a number", total: math.NaN(), conflict: true},
		{name: "infinite", total: math.Inf(1), conflict: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newReceivingFixture("approved")
			req := receivingtypes.QuickReceiveRequest{
				ReceiptID: "q-1", SupplierID: "supplier-1", WarehouseID: "wh-1",
				Lines: []receivingtypes.QuickReceiveLine{{ProductID: "tea", Quantity: 2, UnitCost: 5}},
			}
			first, err := f.port.QuickReceive(f.ctx, req)
			if err != nil {
				t.Fatal(err)
			}
			f.store.quick.PostedTotal = &tc.total
			replay, err := f.port.QuickReceive(f.ctx, req)
			if tc.conflict {
				if !apperr.IsConflict(err) {
					t.Fatalf("replay error = %v, want a conflict", err)
				}
			} else if err != nil || !replay.AlreadyReceived || replay.Total != tc.total || replay.BillID != first.BillID {
				t.Fatalf("replay = %+v, error = %v, want posted total %v and bill %s", replay, err, tc.total, first.BillID)
			}
			if f.inv.calls != 1 || len(f.fin.entries) != 1 || len(f.store.bills) != 1 {
				t.Fatalf("stock posts = %d, journals = %d, bills = %d", f.inv.calls, len(f.fin.entries), len(f.store.bills))
			}
		})
	}
}
