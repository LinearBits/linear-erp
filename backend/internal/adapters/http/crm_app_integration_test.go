//go:build integration

package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/adapters/outbox"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/customers"
	customersservice "github.com/LinearBits/linear-erp/internal/modules/customers/service"
	"github.com/LinearBits/linear-erp/internal/modules/finance"
	financerepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	salesrepo "github.com/LinearBits/linear-erp/internal/modules/sales/repository"
	salesservice "github.com/LinearBits/linear-erp/internal/modules/sales/service"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/companymail"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/mailqueue"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// someReadOnly is the real authorization, except that nobody may change the
// records of the entity it names.
type someReadOnly struct {
	plugincaps.AuthorizationPort
	readOnly string
}

func (s *someReadOnly) PassesDataScope(ctx context.Context, entity string, row map[string]any) bool {
	if entity == s.readOnly && plugincaps.RecordAction(ctx) == plugincaps.ActionEdit {
		return false
	}
	return s.AuthorizationPort.PassesDataScope(ctx, entity, row)
}

func (s *someReadOnly) BranchLimit(ctx context.Context, resource, action string) ([]string, bool) {
	return plugincaps.StrictBranchLimit(ctx, s.AuthorizationPort, resource, action)
}

func (s *someReadOnly) RoleRecordFilters(ctx context.Context, entity string, filters map[string]any) map[string]any {
	return plugincaps.RoleRecordFilters(ctx, s.AuthorizationPort, entity, filters)
}

// crmApp is a company's customers with their sales and their books, reached the
// way a browser reaches them, with the real permissions and under row level
// security.
type crmApp struct {
	auth                *someReadOnly
	t                   *testing.T
	ctx                 context.Context
	owner               *pgxpool.Pool
	deps                pluginkit.ServiceDeps
	tenantID, companyID string
	mail                *pdfMailbox
	log                 *crmLog
	module              *customers.CustomersModule
	customers           customersservice.Service
	fns                 http.Handler
}

// crmLog keeps the audit log in memory.
type crmLog struct {
	recordedAudit
	sync.Mutex
}

func (l *crmLog) Submit(item audit.WorkItem) bool {
	l.Lock()
	defer l.Unlock()
	return l.recordedAudit.Submit(item)
}

// said are the entries about a record with one of the actions.
func (l *crmLog) said(id string, actions ...string) (out []audit.WorkItem) {
	l.Lock()
	defer l.Unlock()
	for _, item := range l.items {
		if item.Payload["entity_id"] == id && slices.Contains(actions, fmt.Sprint(item.Payload["action"])) {
			out = append(out, item)
		}
	}
	return out
}

func newCRMApp(t *testing.T) *crmApp {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	t.Cleanup(cancel)
	a := &crmApp{t: t, ctx: ctx, owner: testutil.OpenIntegrationPool(t, ctx), tenantID: uuid.NewString(), companyID: uuid.NewString(), mail: &pdfMailbox{}, log: &crmLog{}}
	testutil.SeedIntegrationTenantAndCompany(ctx, t, a.owner, a.tenantID, a.companyID, "Nile", "Nile")
	a.exec(`UPDATE companies SET currency = 'EGP', timezone = 'UTC', email = 'hello@nile.example' WHERE id = $1`, a.companyID)

	pool := testutil.OpenIntegrationRLSDBPool(t, ctx)
	repo := repository.NewPostgresEntityRepository(pool)
	port, tx, registry := crud.NewCRUDPort(repo), typedrepo.NewTxManager(pool), pluginkit.NewServiceRegistry()
	auth := &someReadOnly{AuthorizationPort: authztest.RealAuthorizationPort()}
	a.auth = auth
	registry.Register(plugincaps.CapAuthorization, auth)
	cfg := testutil.Config()
	cfg.StorageProvider, cfg.FileUploadDir = "local", t.TempDir()
	cfg.AppBaseURL = "https://nile.example/erp"
	servers := companymail.New(cfg, pool, audit.NewWriterWithSink(a.log))
	mailer := a.mail.service().WithOwnServers(servers)
	a.deps = depstest.Complete(pluginkit.ServiceDeps{
		Config: cfg, CRUD: port, Registry: registry, TxMgr: tx, DB: pool, Outbox: outbox.NewPostgresOutbox(pool),
		Audit:    audit.NewWriterWithSink(a.log),
		EmailSvc: mailer, Mail: mailqueue.New(pool, tx, mailer, nil), CompanyMail: servers,
	})
	prior := crud.DefaultRegistry()
	crud.SetDefaultRegistryForTest(crud.NewServiceRegistry())
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(prior) })

	fns := functions.NewRegistry()
	a.customers = customersservice.NewService(a.deps)
	a.module = customers.NewModule(a.deps, a.customers)
	a.module.RegisterCapabilities(registry, nil)
	a.module.RegisterFunctions(fns)
	books := financeservice.NewService(a.deps, financerepo.NewRepository(pool))
	registry.Register(plugincaps.CapFinanceReceivables, finance.NewFinanceReceivablesPort(books))
	financeservice.RegisterFunctions(fns, books)
	registry.Register(plugincaps.CapSalesReporting, salesrepo.NewReportingPort(pool))
	salesservice.RegisterFunctions(fns, salesservice.NewService(a.deps))
	handler, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{Repo: repo, Registry: fns, Authz: auth})
	require.NoError(t, err)
	a.fns = handler.Routes()
	return a
}

func (a *crmApp) exec(sql string, args ...any) {
	a.t.Helper()
	_, err := a.owner.Exec(a.ctx, sql, args...)
	require.NoError(a.t, err, sql)
}

func (a *crmApp) number(sql string, args ...any) float64 {
	a.t.Helper()
	var out float64
	require.NoError(a.t, a.owner.QueryRow(a.ctx, sql, args...).Scan(&out), sql)
	return out
}

func (a *crmApp) text(sql string, args ...any) string {
	a.t.Helper()
	var out string
	require.NoError(a.t, a.owner.QueryRow(a.ctx, sql, args...).Scan(&out), sql)
	return out
}

func (a *crmApp) scope(user, role string) tenant.Scope {
	return tenant.Scope{TenantID: a.tenantID, CompanyID: a.companyID, UserID: user, Role: role}
}

func (a *crmApp) as(sc tenant.Scope) context.Context {
	return platformhttp.WithClaimsForTest(tenant.WithScope(a.ctx, sc), &platformauth.Claims{UserID: sc.UserID, TenantID: sc.TenantID, Role: sc.Role})
}

// call runs a function as the browser does and returns the status and the answer.
func (a *crmApp) call(sc tenant.Scope, fn string, payload map[string]any) (int, map[string]any) {
	a.t.Helper()
	raw, err := json.Marshal(payload)
	require.NoError(a.t, err)
	rec := httptest.NewRecorder()
	a.fns.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/"+fn, bytes.NewReader(raw)).WithContext(a.as(sc)))
	var out struct {
		Data map[string]any `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if out.Data == nil {
		out.Data = map[string]any{"body": rec.Body.String()}
	}
	return rec.Code, out.Data
}

// boss calls as the manager and needs the call to work.
func (a *crmApp) boss(fn string, payload map[string]any) map[string]any {
	a.t.Helper()
	code, out := a.call(a.scope("boss", "manager"), fn, payload)
	require.Equal(a.t, http.StatusOK, code, "%s: %v", fn, out)
	return out
}

// refused calls as the manager and returns why the call was refused.
func (a *crmApp) refused(want int, fn string, payload map[string]any) string {
	a.t.Helper()
	code, out := a.call(a.scope("boss", "manager"), fn, payload)
	require.Equal(a.t, want, code, "%s: %v", fn, out)
	return answers(a.t, out, nil)
}

func (a *crmApp) customer(name, email string) string {
	a.t.Helper()
	id := uuid.NewString()
	a.exec(`INSERT INTO customers (id, tenant_id, company_id, full_name, email, created_by_id) VALUES ($1, $2, $3, $4, NULLIF($5, ''), 'boss')`, id, a.tenantID, a.companyID, name, email)
	return id
}
