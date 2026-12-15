package service

import (
	"context"
	"slices"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type lockOrderCRUD struct {
	plugincaps.CRUDPort
	locks *[]string
}

func (c lockOrderCRUD) ListForUpdate(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	*c.locks = append(*c.locks, entity)
	return c.CRUDPort.ListForUpdate(ctx, entity, filters, limit, offset)
}

// Paying out exchange credit locks the sale before the return, as a return
// of the same sale does, so the two cannot both pay cash out of one tender.
func TestRefundExchangeCredit_LocksTheSaleBeforeTheReturn(t *testing.T) {
	var locks []string
	h := newReturnHarnessOn(t, permissiveAuthPort{}, testutil.NewMockEntityRepository(), func(p plugincaps.CRUDPort) plugincaps.CRUDPort {
		return lockOrderCRUD{CRUDPort: p, locks: &locks}
	})
	returnID := exchangeReturn(t, h)
	locks = nil
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "admin")
	if _, err := h.svc.RefundExchangeCredit(ctx, RefundExchangeCreditRequest{
		ReturnID: returnID, RefundMethod: "cash", RegisterID: "reg-1", SessionID: "sess-1",
	}); err != nil {
		t.Fatal(err)
	}
	sale, ret := slices.Index(locks, "Sale"), slices.Index(locks, "Return")
	if sale < 0 || ret < 0 || sale > ret {
		t.Fatalf("locks = %v, want Sale locked before Return", locks)
	}
}
