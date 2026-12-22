//go:build integration

package http_test

import (
	"context"
	"encoding/json"
	"math"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	financemodule "github.com/LinearBits/linear-erp/internal/modules/finance"
	finrepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// cashFixture is a company of its own with the standard chart, and finance's
// functions over the real schema.
type cashFixture struct {
	t                   *testing.T
	db                  *pgxpool.Pool
	ctx                 context.Context // the company's accountant
	raw                 context.Context
	tenantID, companyID string
	crud                plugincaps.CRUDPort
	fin                 financeservice.Service
	functions           *functions.Registry
	bus                 *events.Bus
}

func newCashFixture(t *testing.T) *cashFixture {
	t.Helper()
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db, ctx, cancel := openFlowIntegrationDB(t)
	t.Cleanup(cancel)
	f := &cashFixture{t: t, db: db, raw: ctx, tenantID: uuid.NewString(), companyID: uuid.NewString(), bus: events.NewBus()}
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, f.tenantID, f.companyID, "Cash Tenant", "Cash Co")

	entityRepo := repository.NewPostgresEntityRepository(db)
	f.crud = crud.NewCRUDPort(entityRepo)
	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapAuthorization, permissiveIntegrationAuthPort{})
	reg.Register(plugincaps.CapCatalogLookup, plugincaps.NewCRUDCatalogLookup(f.crud))
	reg.Register(plugincaps.CapTaxCalculation, integrationTaxPort(db))
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: f.crud, Config: testutil.Config(), Registry: reg, DB: db, EventBus: f.bus, TxMgr: typedrepo.NewTxManager(db)})
	f.fin = financeservice.NewService(deps, finrepo.NewRepository(db))
	deps.Registry.Register(plugincaps.CapFinancePost, financemodule.NewFinancePostPort(f.fin, f.crud))
	registerIntegrationCorePorts(deps)
	f.functions = functions.NewRegistry()
	financeservice.RegisterFunctions(f.functions, f.fin)

	f.ctx = f.as(f.tenantID, f.companyID, "it-accountant")
	_, err := f.fin.SeedChartOfAccounts(f.ctx, financetypes.SeedChartOfAccountsRequest{})
	f.must("seed chart", err)
	return f
}

func (f *cashFixture) as(tenantID, companyID, userID string) context.Context {
	return tenant.WithScope(f.raw, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: userID, Role: "tenant_admin"})
}

func (f *cashFixture) must(step string, err error) {
	f.t.Helper()
	if err != nil {
		f.t.Fatalf("%s: %v", step, err)
	}
}

// call runs a function as the API does (its payload decoded strictly) and
// decodes what it answers into out.
func (f *cashFixture) call(ctx context.Context, name string, payload, out any) error {
	f.t.Helper()
	body, err := json.Marshal(payload)
	f.must("encode "+name, err)
	result, err := f.functions.Dispatch(ctx, name, body)
	if err != nil || out == nil {
		return err
	}
	answer, err := json.Marshal(result)
	f.must("encode answer of "+name, err)
	f.must("decode answer of "+name, json.Unmarshal(answer, out))
	return nil
}

func (f *cashFixture) create(entity string, row map[string]any) string {
	f.t.Helper()
	id := uuid.NewString()
	row["id"], row["tenant_id"], row["company_id"] = id, f.tenantID, f.companyID
	_, err := f.crud.Create(f.ctx, entity, row)
	f.must("create "+entity, err)
	return id
}

// account is the id of the company's account of a chart code.
func (f *cashFixture) account(code string) string {
	f.t.Helper()
	var id string
	f.must("account "+code, f.db.QueryRow(f.raw, `SELECT id FROM chart_of_accounts
		WHERE tenant_id = $1 AND company_id = $2 AND account_code = $3 AND deleted_at IS NULL`, f.tenantID, f.companyID, code).Scan(&id))
	return id
}

func (f *cashFixture) addAccount(code, name, accountType, subtype string) string {
	f.t.Helper()
	row, err := f.fin.Accounts().Create(f.ctx, map[string]any{
		"account_code": code, "account_name": name, "account_type": accountType, "account_subtype": subtype, "is_active": true,
	})
	f.must("add account "+code, err)
	return crud.Stringify(row["id"])
}

func (f *cashFixture) balance(accountID string) float64 {
	f.t.Helper()
	var net float64
	f.must("balance", f.db.QueryRow(f.raw, `SELECT COALESCE(SUM(l.debit - l.credit), 0)::float8
		FROM transaction_ledgers l JOIN journals j ON j.id = l.journal_id
		WHERE l.tenant_id = $1 AND l.company_id = $2 AND l.account_id = $3 AND j.status IN ('posted', 'reversed')`,
		f.tenantID, f.companyID, accountID).Scan(&net))
	return net
}

func (f *cashFixture) wantBalance(step, code string, want float64) {
	f.t.Helper()
	if got := f.balance(f.account(code)); !nearCash(got, want) {
		f.t.Fatalf("%s: account %s holds %v, want %v", step, code, got, want)
	}
}

func (f *cashFixture) count(query string, args ...any) int {
	f.t.Helper()
	var n int
	f.must("count", f.db.QueryRow(f.raw, query, args...).Scan(&n))
	return n
}

// balanced checks that everything the company posted balances.
func (f *cashFixture) balanced() {
	f.t.Helper()
	if n := f.count(`SELECT COUNT(*) FROM (SELECT journal_id FROM transaction_ledgers WHERE tenant_id = $1
		GROUP BY journal_id HAVING SUM(debit) <> SUM(credit)) x`, f.tenantID); n != 0 {
		f.t.Fatalf("%d journals do not balance", n)
	}
}

func (f *cashFixture) lockPeriod(name, start, end string) {
	f.t.Helper()
	f.create("FiscalPeriod", map[string]any{"name": name, "start_date": start, "end_date": end, "status": "locked"})
}

// atOnce runs fn n times at the same moment.
func (f *cashFixture) atOnce(n int, fn func(i int) error) []error {
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = fn(i)
		}()
	}
	wg.Wait()
	return errs
}

// receive records money received into an account and returns its ledger line
// there. A refund of a card sale is a negative card line: pass one to spend.
func (f *cashFixture) receive(account string, amount float64, day string) string {
	f.t.Helper()
	from, to := "4000", account
	if amount < 0 {
		from, to, amount = to, from, -amount
	}
	return f.journal(day, to, from, amount, account)
}

// journal posts a two-line journal and returns its ledger line on account.
func (f *cashFixture) journal(day, debit, credit string, amount float64, account string) string {
	f.t.Helper()
	draft, err := f.fin.Journals().Create(f.ctx, map[string]any{
		"journal_date": day, "description": "Test journal", "entries": []any{
			map[string]any{"account_id": f.account(debit), "debit": amount, "credit": 0},
			map[string]any{"account_id": f.account(credit), "debit": 0, "credit": amount},
		},
	})
	f.must("draft journal", err)
	f.must("post journal", f.call(f.ctx, "postJournal", map[string]any{"journal_id": draft["id"]}, nil))
	return f.ledgerLine(crud.Stringify(draft["id"]), account)
}

func (f *cashFixture) ledgerLine(journalID, account string) string {
	f.t.Helper()
	var id string
	f.must("ledger line", f.db.QueryRow(f.raw, `SELECT id FROM transaction_ledgers WHERE tenant_id = $1 AND journal_id = $2 AND account_id = $3`,
		f.tenantID, journalID, f.account(account)).Scan(&id))
	return id
}

// statement imports one line into an account and returns its id.
func (f *cashFixture) statement(account, day, description string, amount float64) string {
	f.t.Helper()
	f.must("import statement", f.call(f.ctx, "importBankStatement", map[string]any{"account_id": f.account(account),
		"lines": []any{map[string]any{"date": day, "description": description, "reference": "", "amount": amount}}}, nil))
	var id string
	f.must("statement line", f.db.QueryRow(f.raw, `SELECT id FROM bank_statement_lines
		WHERE tenant_id = $1 AND company_id = $2 AND statement_date = $3 AND description = $4 AND amount = $5::numeric`,
		f.tenantID, f.companyID, day, description, amount).Scan(&id))
	return id
}

func (f *cashFixture) reconciliation(account, from, to string) financetypes.BankReconciliation {
	f.t.Helper()
	var out financetypes.BankReconciliation
	f.must("reconciliation", f.call(f.ctx, "getBankReconciliation", map[string]any{"account_id": f.account(account), "from": from, "to": to}, &out))
	return out
}

func nearCash(a, b float64) bool { return math.Abs(a-b) < 0.005 }
