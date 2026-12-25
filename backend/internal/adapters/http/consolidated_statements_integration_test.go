//go:build integration

package http_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	authcapabilities "github.com/LinearBits/linear-erp/internal/modules/auth/capabilities"
	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// lateAuthPort is the real authorization, set once the books it reads exist.
type lateAuthPort struct{ plugincaps.AuthorizationPort }

func (p *lateAuthPort) DataScopeType(ctx context.Context, resource string) string {
	return plugincaps.DataScopeType(ctx, p.AuthorizationPort, resource)
}

// company opens the books of another company, in the tenant of b unless
// tenantID names another.
func (b *financeBooks) company(name, currency, tenantID string) *financeBooks {
	b.t.Helper()
	other := *b
	other.companyID, other.tenantID = uuid.NewString(), tenantID
	testutil.SeedIntegrationTenantAndCompany(b.ctx, b.t, b.db, tenantID, other.companyID, name, name)
	b.exec(b.ctx, `UPDATE companies SET currency = $2 WHERE id = $1`, other.companyID, currency)
	other.ctx = tenant.WithScope(b.ctx, tenant.Scope{TenantID: tenantID, CompanyID: other.companyID, UserID: "it-accountant", Role: "tenant_admin"})
	_, err := b.fin.SeedChartOfAccounts(other.ctx, financetypes.SeedChartOfAccountsRequest{})
	b.must("seed chart of "+name, err)
	return &other
}

func companyNames(report map[string]any) []string {
	var names []string
	for _, c := range report["companies"].([]any) {
		names = append(names, c.(map[string]any)["name"].(string))
	}
	return names
}

// Several companies add up line by line, in the active company's currency, for
// a person who may read the statements of each. A company they may not read is
// counted, never named, and refused when asked for.
func TestConsolidatedStatementsAddUpTheCompaniesTheCallerMayRead(t *testing.T) {
	auth := &lateAuthPort{permissiveIntegrationAuthPort{}}
	b := newFinanceBooks(t, auth)
	europe := b.company("Europe Co", "EUR", b.tenantID)
	till := b.company("Till Co", "USD", b.tenantID)
	branch := b.company("Branch Co", "USD", b.tenantID)
	none := b.company("No Role Co", "USD", b.tenantID)
	stranger := b.company("Stranger Co", "USD", uuid.NewString())
	for books, net := range map[*financeBooks]float64{b: 1000, europe: 500, till: 70, branch: 80, none: 90, stranger: 60} {
		books.issue("2025-01-10", net, map[string]any{"customer_id": books.create("Customer", map[string]any{"full_name": "Buyer"})})
	}

	userID := uuid.NewString()
	b.exec(b.ctx, `INSERT INTO workspace_members (id, tenant_id, email, password_hash, full_name, status) VALUES ($1, $2, $3, 'x', 'Group Accountant', 'active')`,
		userID, b.tenantID, userID+"@example.test")
	role := func(books *financeBooks, name string, warehouses []string) {
		b.exec(b.ctx, `INSERT INTO user_roles (id, member_id, tenant_id, company_id, role_type, warehouse_ids, is_active, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, true, NOW(), NOW())`, uuid.NewString(), userID, b.tenantID, books.companyID, name, warehouses)
	}
	role(b, "accountant", []string{})
	role(europe, "accountant", []string{})
	role(till, "cashier", []string{})
	role(branch, "accountant", []string{uuid.NewString()})
	auth.AuthorizationPort = authcapabilities.NewAuthorizationPort(b.crud, authcapabilities.NewAuthcorePermissionEngine())
	b.deps.Registry.Register(plugincaps.CapCompanyActing, authcapabilities.NewCompanyActingPort(b.crud))
	reader := tenant.Scope{TenantID: b.tenantID, CompanyID: b.companyID, UserID: userID, Role: "accountant"}
	ctx := tenant.WithScope(b.ctx, reader)
	period := func(companies ...string) map[string]any {
		return map[string]any{"company_ids": companies, "date_from": "2025-01-01", "date_to": "2025-01-31"}
	}

	missing, err := b.call(ctx, "getConsolidatedStatements", period())
	require.NoError(t, err)
	require.Equal(t, []any{"EUR"}, missing["missing_rates"], "no rate is made up")
	require.Empty(t, missing["trial_balance"])

	b.create("ExchangeRate", map[string]any{"from_currency": "EUR", "to_currency": "USD", "rate": 1.2, "effective_date": "2025-01-15"})
	b.create("ExchangeRate", map[string]any{"from_currency": "EUR", "to_currency": "USD", "rate": 9, "effective_date": "2025-02-15"})
	report, err := b.call(ctx, "getConsolidatedStatements", period())
	require.NoError(t, err)
	require.Equal(t, []string{"Books Co", "Europe Co"}, companyNames(report))
	require.EqualValues(t, 3, report["unreadable"], "the till, the one branch and the company without a role")
	require.Equal(t, "USD", report["currency"])
	require.Equal(t, "2025-01-15", report["companies"].([]any)[1].(map[string]any)["rate_day"])

	require.InDelta(t, 1600, statementFigure(t, report["total_profit_loss"], "total_revenue"), 0.001)
	require.InDelta(t, 600, statementFigure(t, report["profit_loss"].([]any)[1], "total_revenue"), 0.001)
	own, err := b.call(ctx, "getProfitLoss", map[string]any{"date_from": "2025-01-01", "date_to": "2025-01-31"})
	require.NoError(t, err)
	require.InDelta(t, amount(own, "net_profit"), statementFigure(t, report["profit_loss"].([]any)[0], "net_profit"), 0.001)
	require.InDelta(t, amount(report, "total_debit"), amount(report, "total_credit"), 0.001)
	require.InDelta(t, 1740, amount(report, "total_debit"), 0.001, "1,140 with VAT, and 500 euros without")
	for _, raw := range report["trial_balance"].([]any) {
		line := raw.(map[string]any)
		cells := line["amounts"].([]any)
		require.Len(t, cells, 2)
		require.InDelta(t, line["total"].(float64), cells[0].(float64)+cells[1].(float64), 0.001, "%v", line)
	}

	ownRate := period()
	ownRate["rates"] = map[string]any{"EUR": 2}
	report, err = b.call(ctx, "getConsolidatedStatements", ownRate)
	require.NoError(t, err)
	require.InDelta(t, 2000, statementFigure(t, report["total_profit_loss"], "total_revenue"), 0.001)
	ownRate["rates"] = map[string]any{"EUR": -1}
	_, err = b.call(ctx, "getConsolidatedStatements", ownRate)
	require.Equal(t, http.StatusUnprocessableEntity, apperr.HTTPStatus(err), "%v", err)

	report, err = b.call(ctx, "getConsolidatedStatements", period(europe.companyID))
	require.NoError(t, err)
	require.InDelta(t, 600, statementFigure(t, report["total_profit_loss"], "total_revenue"), 0.001, "only the company asked for")

	for name, books := range map[string]*financeBooks{"till": till, "one branch": branch, "no role": none, "another tenant": stranger} {
		_, err = b.call(ctx, "getConsolidatedStatements", period(b.companyID, books.companyID))
		require.Equal(t, http.StatusForbidden, apperr.HTTPStatus(err), "%s: %v", name, err)
	}

	atTill := reader
	atTill.TillRegisterID = uuid.NewString()
	report, err = b.call(tenant.WithScope(b.ctx, atTill), "getConsolidatedStatements", period())
	require.NoError(t, err)
	require.Equal(t, []string{"Books Co"}, companyNames(report), "a till is bound to its company")

	b.exec(b.ctx, `UPDATE user_roles SET is_active = false WHERE member_id = $1 AND company_id = $2`, userID, europe.companyID)
	_, err = b.call(ctx, "getConsolidatedStatements", period(b.companyID, europe.companyID))
	require.Equal(t, http.StatusForbidden, apperr.HTTPStatus(err), "a role taken away counts at once: %v", err)
}
