//go:build integration

package http_test

import (
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	customersrepo "github.com/LinearBits/linear-erp/internal/modules/customers/repository"
	"github.com/LinearBits/linear-erp/internal/modules/customers/service"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type cardJoiner struct {
	*service.Merger
	desk tradeFixture
}

func (f *depositFixture) joiner() cardJoiner {
	f.t.Helper()
	merger := service.NewMerger(f.deps, customersrepo.NewRepository(f.deps.DB), service.NewService(f.deps))
	registry := functions.NewRegistry()
	service.RegisterMergeFunctions(registry, merger)
	handler, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{Repo: repository.NewPostgresEntityRepository(f.db.(*pgxpool.Pool)), Registry: registry, Authz: permissiveIntegrationAuthPort{}})
	f.must("function handler", err)
	desk := *f.tradeFixture
	desk.handler = testutil.NewIntegrationScopeMiddleware(f.tenantID, f.companyID, "it-trade", "tenant_admin")(handler.Routes())
	return cardJoiner{merger, desk}
}

func (j cardJoiner) join(keep, joined string) {
	j.desk.t.Helper()
	j.desk.run("join", "mergeCustomers", m{"keep_id": keep, "join_id": joined})
}

// What a customer put down stays theirs when their card is joined to another:
// it settles the order it was given for, and goods set aside are handed over.
func TestMergeCustomers_DepositsAndGoodsSetAside(t *testing.T) {
	f := newLayawayFixture(t, "Joined money")
	keep := f.create("Customer", m{"full_name": "Kept"})
	order := f.order(true, nil, orderLine(f.lamp, 2, 25))
	f.take("deposit", order, 30, nil)
	aside := f.setAside("set aside", nil)

	f.joiner().join(keep, f.customer)

	require.Equal(t, float64(2), f.number(`SELECT count(*)::float8 FROM payments WHERE customer_id = $1`, keep))
	bill := f.run("bill", "invoiceSalesOrder", m{"sales_order_id": order})
	status, paid, due := f.invoiceState(bill["invoice_id"])
	require.Equal(t, []any{"partially_paid", 30.0, 20.0}, []any{status, paid, due})
	require.Equal(t, keep, f.text(`SELECT customer_id FROM invoices WHERE id = $1`, bill["invoice_id"]))
	f.cashierTill.take("the rest", aside, 80, f.cashierTill.till(nil))
	f.cashierTill.run("hand over", "collectLayaway", f.atTill(aside, nil))
	require.InDelta(t, 0, f.byAccount("nothing held")["2360"], 1e-9)
	statement, err := f.finance.CustomerStatement(f.scope, keep, "", "")
	f.must("statement", err)
	require.Equal(t, 20.0, statement.ClosingBalance)
	require.Equal(t, 20.0, f.number(`SELECT account_balance::float8 FROM customers WHERE id = $1`, keep))
}

// Deposits and invoices made while the cards are joined end with the kept card.
func TestMergeCustomers_WhileMoneyIsTaken(t *testing.T) {
	f := newDepositFixture(t, "Joined at the till")
	crate := f.product("crate", 3, 400, nil)
	keep := f.create("Customer", m{"full_name": "Kept"})
	var orders []string
	for range 8 {
		orders = append(orders, f.order(true, nil, orderLine(crate, 2, 10)))
	}
	cards := f.joiner()
	var wg sync.WaitGroup
	for desk := range 2 {
		wg.Go(func() {
			for i := desk; i < len(orders); i += 2 {
				if i%4 < 2 {
					f.take("deposit", orders[i], 5, nil)
				}
				f.run("bill", "invoiceSalesOrder", m{"sales_order_id": orders[i]})
			}
		})
	}
	cards.join(keep, f.customer)
	wg.Wait()
	f.must("late", cards.CollectLate(f.ctx))
	require.Equal(t, 8.0, f.number(`SELECT count(*)::float8 FROM invoices WHERE customer_id = $1`, keep))
	require.Equal(t, 4.0, f.number(`SELECT count(*)::float8 FROM payments WHERE customer_id = $1`, keep))
	require.Equal(t, 140.0, f.number(`SELECT account_balance::float8 FROM customers WHERE id = $1`, keep))
	require.Zero(t, f.number(`SELECT account_balance::float8 FROM customers WHERE id = $1`, f.customer))
	require.InDelta(t, 140, f.byAccount("owed")["1100"], 1e-9)
}
