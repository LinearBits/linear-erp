//go:build integration

package http_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	customersservice "github.com/LinearBits/linear-erp/internal/modules/customers/service"
	financerepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	posrepo "github.com/LinearBits/linear-erp/internal/modules/pos/repository"
	posservice "github.com/LinearBits/linear-erp/internal/modules/pos/service"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// The card machine's total for a shift is the shift's card sales and what it
// took by card besides them: a deposit, less what was given back, a payment on
// account and money put on a customer's credit. Cash of these is in the
// drawer's own figures, so it is not told twice.
func TestSessionSummaryShowsCardMoneyBesidesSales(t *testing.T) {
	f := newDepositFixture(t, "Card machine")
	pool := f.db.(*pgxpool.Pool)
	deps := httpTestDepsWith(f.port, pluginkit.ServiceDeps{Config: testutil.Config(), DB: pool, TxMgr: typedrepo.NewTxManager(pool)})
	f.deps.Registry.Register(plugincaps.CapCustomerCredit, customersservice.NewService(deps))
	order := f.order(true, nil, orderLine(f.product("crate", 3, 40, nil), 10, 10))
	f.take("by card at the till", order, 60, f.till(m{"payment_method": "card"}))
	f.take("in cash at the till", order, 10, f.till(nil))
	f.take("by transfer in the office", order, 5, nil)
	f.run("part goes back on the card", "refundOrderDeposit", m{
		"sales_order_id": order, "amount": 20, "reason": "smaller order", "payment_method": "card",
		"register_id": f.register, "session_id": f.session, "idempotency_key": uuid.NewString(),
	})
	f.run("card money on the customer's credit", "depositStoreCredit", m{
		"customer_id": f.customer, "amount": 12, "payment_method": "card",
		"register_id": f.register, "session_id": f.session, "idempotency_key": uuid.NewString(),
	})

	deps.Registry.Register(plugincaps.CapFinanceDocuments, financerepo.NewDocumentsPort(pool))
	out, err := posservice.NewService(deps, posrepo.NewRepository(pool)).GetSessionSummaryFromPayload(f.scope, f.session)
	f.must("summary", err)
	summary := out.(map[string]any)["summary"].(map[string]any)
	require.Equal(t, map[string]float64{"card": 52}, summary["other_payments_by_tender"])
	require.Equal(t, []any{0.0, 0.0}, []any{summary["total_card"], summary["total_sales"]}, "none of it is a sale")
	require.Equal(t, []any{10.0, 110.0}, []any{summary["cash_in"], summary["expected_cash"]}, "the drawer counts only the cash")
}
