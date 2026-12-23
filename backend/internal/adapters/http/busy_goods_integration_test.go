//go:build integration

package http_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
)

// Somebody else holds the goods longer than a request waits for them: the
// person reads that they can try again, nothing was booked, and the next try
// goes through.
func TestBusyGoodsAskToTryAgain(t *testing.T) {
	f := newTradeFixture(t, "BusyGoods")
	crate := f.product("crate", 3, 10, nil)
	order := f.order(true, nil, orderLine(crate, 4, 10))
	hold, err := f.db.Begin(f.ctx)
	f.must("hold", err)
	defer func() { _ = hold.Rollback(context.WithoutCancel(f.ctx)) }()
	_, err = hold.Exec(f.ctx, `SELECT 1 FROM stock_levels WHERE product_id = $1 FOR UPDATE`, crate)
	f.must("hold", err)
	code, out := f.post("invoiceSalesOrder", m{"sales_order_id": order})
	if code != http.StatusTooManyRequests || !strings.Contains(conv.AsString(out["error"]), "Please try again") {
		t.Fatalf("busy = %d %v", code, out)
	}
	f.must("let go", hold.Rollback(f.ctx))
	f.wantStock("nothing was booked", crate, 10, 4)
	f.run("again", "invoiceSalesOrder", m{"sales_order_id": order})
	f.wantStock("invoiced", crate, 6, 0)
}
