//go:build integration

package http_test

import (
	"net/http"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	financemodule "github.com/LinearBits/linear-erp/internal/modules/finance"
	inventorymodule "github.com/LinearBits/linear-erp/internal/modules/inventory"
	rmamodule "github.com/LinearBits/linear-erp/internal/modules/rma"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// rmaFixture is a trading company that also handles return requests: one
// person asks, another approves.
type rmaFixture struct {
	*tradeFixture
	clerk, manager, other http.Handler
	bank                  string
}

func newRmaFixture(t *testing.T, name string) *rmaFixture {
	t.Helper()
	return withReturnRequests(newTradeFixture(t, name), name)
}

func withReturnRequests(trade *tradeFixture, name string) *rmaFixture {
	t := trade.t
	t.Helper()
	f := &rmaFixture{tradeFixture: trade}
	f.deps.Registry.Register(plugincaps.CapInventoryStock, inventorymodule.NewStockPort(f.inventory))
	if !f.deps.Registry.Has(plugincaps.CapFinanceReceivables) {
		f.deps.Registry.Register(plugincaps.CapFinanceReceivables, financemodule.NewFinanceReceivablesPort(f.finance))
	}
	f.deps.Registry.Register(plugincaps.CapReturnSettlement, f.sales.(plugincaps.ReturnSettlementPort))
	registry := functions.NewRegistry()
	module := rmamodule.NewModule(f.deps)
	module.RegisterRoutes(chi.NewRouter())
	module.RegisterFunctions(registry)
	fh, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{
		Repo: repository.NewPostgresEntityRepository(f.db), Registry: registry, Authz: permissiveIntegrationAuthPort{},
	})
	f.must("function handler", err)
	as := func(tenantID, companyID, user string) http.Handler {
		return testutil.NewIntegrationScopeMiddleware(tenantID, companyID, user, "tenant_admin")(fh.Routes())
	}
	f.clerk, f.manager = as(f.tenantID, f.companyID, "it-clerk"), as(f.tenantID, f.companyID, "it-manager")
	otherTenant, otherCompany := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(f.ctx, t, f.db.(*pgxpool.Pool), otherTenant, otherCompany, name+" Other", name+" Other HQ")
	f.other = as(otherTenant, otherCompany, "it-stranger")
	f.must("find the bank account", f.db.QueryRow(f.ctx, `SELECT id FROM chart_of_accounts WHERE tenant_id = $1 AND account_code = '1010' AND is_active`, f.tenantID).Scan(&f.bank))
	return f
}

func (f *rmaFixture) as(who http.Handler) *tradeFixture {
	g := *f.tradeFixture
	g.handler = who
	return &g
}

// invoiceOf sells the lines on an issued invoice, paid when paid is set.
func (f *rmaFixture) invoiceOf(paid bool, lines ...any) string {
	f.t.Helper()
	order := f.order(true, nil, lines...)
	invoice := conv.AsString(f.tradeFixture.run("invoice", "invoiceSalesOrder", m{"sales_order_id": order})["invoice_id"])
	if paid {
		f.pay(invoice)
	}
	return invoice
}

func (f *rmaFixture) pay(invoice string) {
	f.t.Helper()
	row := f.row("Invoice", invoice)
	_, err := f.finance.Payments().Create(f.scope, m{
		"payment_type": "receipt", "customer_id": f.customer, "status": "completed", "amount": row["total"], "payment_account_id": f.bank,
		"payment_method": "bank_transfer", "reference_type": "invoice", "reference_id": invoice,
	})
	f.must("pay the invoice", err)
}

// approved opens a request for lines of an invoice and has it approved.
func (f *rmaFixture) approved(source m, lines ...any) (string, []any) {
	f.t.Helper()
	body := m{"reason": "came broken", "lines": lines}
	for k, v := range source {
		body[k] = v
	}
	clerk := f.as(f.clerk)
	id := conv.AsString(clerk.run("ask for the return", "createRmaFromDocument", body)["id"])
	clerk.run("submit", "submitRmaRequest", m{"id": id})
	f.as(f.manager).run("approve", "approveRmaRequest", m{"id": id})
	return id, f.items(id)
}

func (f *rmaFixture) items(id string) []any {
	f.t.Helper()
	rows, err := f.port.ListData(f.scope, "RmaItem", m{"rma_request_id": id, "__skip_total": true}, 100, 0)
	f.must("read the request's lines", err)
	out := make([]any, len(rows))
	for _, row := range rows {
		out[int(conv.ToFloat64(row["source_line"]))%len(rows)] = row
	}
	return out
}

func rmaPart(quantity float64, condition, disposition string, extra m) m {
	part := m{"quantity": quantity, "condition": condition, "disposition": disposition}
	for k, v := range extra {
		part[k] = v
	}
	return part
}

func arrived(item any, parts ...any) m {
	return m{"item_id": item.(map[string]any)["id"], "parts": parts}
}

// accountNet is what an account moved by.
func (f *tradeFixture) accountNet(code string) float64 {
	f.t.Helper()
	var net float64
	f.must("read account "+code, f.db.QueryRow(f.ctx, `SELECT COALESCE(SUM(l.debit - l.credit), 0)::float8
		FROM transaction_ledgers l JOIN chart_of_accounts a ON a.id = l.account_id WHERE l.tenant_id = $1 AND a.account_code = $2`, f.tenantID, code).Scan(&net))
	return net
}
