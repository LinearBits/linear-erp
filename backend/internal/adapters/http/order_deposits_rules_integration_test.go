//go:build integration

package http_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	customersmodule "github.com/LinearBits/linear-erp/internal/modules/customers"
	customersservice "github.com/LinearBits/linear-erp/internal/modules/customers/service"
	reportstypes "github.com/LinearBits/linear-erp/internal/modules/reports/types"
	salesservice "github.com/LinearBits/linear-erp/internal/modules/sales/service"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/taxsettings"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// cashierAuthPort is a till role: it takes payments and works the till, opens
// no sales document and refunds nothing. The user "boss" may refund up to 30.
type cashierAuthPort struct{ permissiveIntegrationAuthPort }

func (cashierAuthPort) CheckPermission(_ context.Context, resource, action string) error {
	if slices.Contains([]string{"payment:create", "payment:view", "pos:access"}, resource+":"+action) {
		return nil
	}
	return apperr.Forbidden("not for a cashier")
}

func (p cashierAuthPort) CheckPermissionWithLimits(ctx context.Context, resource, action string) (plugincaps.RoleLimits, error) {
	return plugincaps.RoleLimits{}, p.CheckPermission(ctx, resource, action)
}

func (cashierAuthPort) RoleLimitsForUser(_ context.Context, req plugincaps.AuthorizeRequest) (plugincaps.RoleLimits, error) {
	return plugincaps.RoleLimits{CanRefund: req.UserID == "boss", MaxRefundAmount: 30}, nil
}

// withCustomers is a registry whose customers are looked up by the real module.
type withCustomers struct {
	pluginkit.ServiceRegistry
	lookup plugincaps.CustomerLookupPort
}

func (r withCustomers) Get(ctx context.Context, capability string) (any, error) {
	if capability == plugincaps.CapCustomerLookup {
		return r.lookup, nil
	}
	return r.ServiceRegistry.Get(ctx, capability)
}

// asCashier is the fixture with its sales functions called by a cashier.
func (f *depositFixture) asCashier() *depositFixture {
	f.t.Helper()
	deps := f.deps
	deps.Registry = newIntegrationRegistryAs(f.port, cashierAuthPort{})
	for _, name := range []string{plugincaps.CapOrderDeposits, plugincaps.CapPOSLookup, plugincaps.CapPOSSessionOps, plugincaps.CapTaxCalculation, plugincaps.CapSalesOrderStock} {
		service, err := f.deps.Registry.Get(f.ctx, name)
		f.must(name, err)
		deps.Registry.Register(name, service)
	}
	deps.Registry = withCustomers{deps.Registry, customersmodule.NewCustomerLookupPort(customersservice.NewService(deps))}
	registry := functions.NewRegistry()
	salesservice.RegisterFunctions(registry, salesservice.NewService(deps))
	fh, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{
		Repo: repository.NewPostgresEntityRepository(f.db), Registry: registry, Authz: cashierAuthPort{},
	})
	f.must("function handler", err)
	trade := *f.tradeFixture
	trade.handler = testutil.NewIntegrationScopeMiddleware(f.tenantID, f.companyID, f.cashier, "cashier")(fh.Routes())
	out := *f
	out.tradeFixture = &trade
	return &out
}

// A cashier takes a deposit at their own till and nowhere else, and a refund
// needs somebody whose role allows one.
func TestOrderDepositAtTheTill(t *testing.T) {
	approval.SetSigningSecret("deposit-approvals")
	t.Cleanup(func() { approval.SetSigningSecret("") })
	f := newDepositFixture(t, "Cashier")
	crate := f.product("crate", 3, 40, nil)
	order := f.order(true, nil, orderLine(crate, 10, 10))
	till := f.asCashier()

	till.refused("read the order", "getOrderDeposits", m{"sales_order_id": order}, "not for a cashier")
	till.refused("take it without a till", "takeOrderDeposit", depositCall(order, 40, nil), "not for a cashier")
	till.take("at the till", order, 50, till.till(nil))
	till.refused("keep it", "keepOrderDeposit", m{"sales_order_id": order, "account_id": f.bank, "reason": "x", "idempotency_key": uuid.NewString()}, "not for a cashier")

	refund := func(amount float64, token string) m {
		return m{"sales_order_id": order, "amount": amount, "payment_method": "cash", "register_id": f.register, "session_id": f.session, "approval_token": token, "idempotency_key": uuid.NewString()}
	}
	approve := func(user, resource string, amount float64) string {
		t.Helper()
		token, err := approval.Issue(user, f.tenantID, f.companyID, approval.Binding{Action: approval.ActionRefundDeposit, ResourceID: resource, Amount: &amount}, time.Now())
		f.must("approve", err)
		return token
	}
	till.refused("alone", "refundOrderDeposit", refund(20, ""), "must approve this refund")
	till.refused("another amount", "refundOrderDeposit", refund(20, approve("boss", order, 10)), "amount")
	till.refused("another order", "refundOrderDeposit", refund(20, approve("boss", uuid.NewString(), 20)), "")
	till.refused("approved by themselves", "refundOrderDeposit", refund(20, approve(f.cashier, order, 20)), "your own refund")
	till.refused("approved by a colleague", "refundOrderDeposit", refund(20, approve("colleague", order, 20)), "does not allow refunds")
	till.refused("over the approver's limit", "refundOrderDeposit", refund(40, approve("boss", order, 40)), "over the approving user's limit")
	paid := refund(20, approve("boss", order, 20))
	till.run("approved", "refundOrderDeposit", paid)
	till.run("the same refund again needs no second approval", "refundOrderDeposit", paid)
	f.wantMoney("20 back", order, 30, 0, "partially_paid")
	require.Equal(t, 30.0, f.number(`SELECT SUM(CASE WHEN movement_type = 'pay_in' THEN amount ELSE -amount END)::float8 FROM cash_movements WHERE session_id = $1`, f.session))

	f.exec(`UPDATE cashier_sessions SET status = 'closed', closed_at = now() WHERE id = $1`, f.session)
	till.refused("after the till is closed", "takeOrderDeposit", depositCall(order, 5, f.till(nil)), "")
	f.wantMoney("unchanged", order, 30, 0, "partially_paid")
}

// With VAT on deposits on, the tax in the deposit is owed when the money is
// taken and taken back as the deposit is used, so the invoice's own tax is
// counted once; turning the setting off meanwhile changes nothing of it. A
// deposit taken with it off holds all of its money as a liability.
func TestTaxOnDeposits(t *testing.T) {
	f := newDepositFixture(t, "Vat")
	zone := f.text(`SELECT id FROM tax_zones WHERE company_id = $1 AND is_default`, f.companyID)
	f.exec(`INSERT INTO tax_rules (id, tenant_id, company_id, tax_zone_id, name, rate, priority, is_compound) VALUES ($1, $2, $3, $4, 'VAT', 10, 1, false)`,
		uuid.NewString(), f.tenantID, f.companyID, zone)
	crate := f.product("crate", 3, 40, nil)
	order := f.order(true, nil, orderLine(crate, 10, 10))
	require.Equal(t, 110.0, conv.ToFloat64(f.row("SalesOrder", order)["total"]))
	f.take("off", order, 11, nil)
	tax := func(step string) float64 { return f.byAccount(step)["2200"] }
	// The VAT report's own line for deposits, and the sales it shows tax on.
	report := func(step string, onDeposits, taxableSales float64) {
		t.Helper()
		summary, err := f.reports().GetTaxSummary(f.scope, reportstypes.ReportRequest{TenantID: f.tenantID, CompanyID: f.companyID})
		f.must(step, err)
		require.InDelta(t, -tax(step), summary.OutputTaxCollected, 1e-9, step)
		require.InDelta(t, onDeposits, summary.DepositTax, 1e-9, step)
		require.Zero(t, summary.OtherOutputTax, step)
		require.InDelta(t, taxableSales, summary.TaxableSales, 1e-9, step)
	}
	require.Zero(t, tax("off"))

	setting := f.create("SystemSetting", m{"category": taxsettings.Category, "setting_key": taxsettings.KeyTaxOnDeposits, "setting_value": "true"})
	taken := f.take("on", order, 44, nil)
	require.Equal(t, 4.0, taken["deposit"].(m)["tax_amount"])
	require.InDelta(t, -4, tax("on"), 1e-9)
	report("on", 4, 40)
	require.InDelta(t, -51, f.byAccount("on")["2360"], 1e-9, "11 and 44 less its tax")
	_, err := f.port.Update(f.scope, "SystemSetting", setting, m{"setting_value": "false"})
	f.must("off again", err)

	invoice := f.run("bill 4", "invoiceSalesOrder", m{"sales_order_id": order, "lines": []any{m{"line": 0, "quantity": 4}}})
	_, _, due := f.invoiceState(invoice["invoice_id"])
	require.Zero(t, due)
	require.InDelta(t, -5, tax("44 of the 55 used"), 1e-9, "4 on the invoice, 1 left on the deposit")
	report("44 of the 55 used", 1, 50)
	f.voidInvoice(invoice["invoice_id"])
	require.InDelta(t, -4, tax("voided"), 1e-9)
	report("voided", 4, 40)
	f.run("bill all", "invoiceSalesOrder", m{"sales_order_id": order})
	require.InDelta(t, -10, tax("billed all"), 1e-9)
	report("billed all", 0, 100)
	require.Zero(t, f.byAccount("billed all")["2360"])
	require.InDelta(t, 55, f.byAccount("billed all")["1100"], 1e-9)
}
