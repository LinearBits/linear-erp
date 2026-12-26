//go:build integration

package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	authcap "github.com/LinearBits/linear-erp/internal/modules/auth/capabilities"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/companytext"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/mailqueue"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/textqueue"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/mailbox"
	"github.com/LinearBits/linear-erp/internal/testutil/twiliofake"
)

// commsWorld is one company with the modules under test behind the entity and
// function routes, a mail queue, and a mailbox in place of a mail server.
type commsWorld struct {
	t *testing.T
	// db is the administrator's connection, for seeding and checking; app is
	// what the modules run on: production's roles, held to row security.
	db                  *pgxpool.Pool
	app                 *db.RLSPool
	ctx                 context.Context
	tenantID, companyID string
	deps                pluginkit.ServiceDeps
	bus                 *events.Bus
	registry            *functions.Registry
	box                 *mailbox.Box
	twilio              *twiliofake.Twilio
	api                 http.Handler
	public              http.Handler
	now                 time.Time
	bookingsOff         bool // the bookings app is switched off for the workspace
}

type commsClock struct{ world *commsWorld }

func (c commsClock) Now(context.Context) time.Time { return c.world.now }

func newCommsWorld(t *testing.T, build ...func(pluginkit.ServiceDeps) pluginkit.Module) *commsWorld {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	w := &commsWorld{
		t: t, db: testutil.OpenIntegrationPool(t, ctx), ctx: ctx, bus: events.NewBus(), box: &mailbox.Box{}, twilio: &twiliofake.Twilio{},
		tenantID: uuid.NewString(), companyID: uuid.NewString(), now: time.Now().UTC().Truncate(time.Second),
	}
	testutil.SeedIntegrationTenantAndCompany(ctx, t, w.db, w.tenantID, w.companyID, "IT Comms", "Nile Repairs")
	w.app = testutil.OpenIntegrationRLSDBPool(t, ctx)
	// The mail worker serves every tenant: start without other tests' mail.
	w.exec(`DELETE FROM outbound_emails`)
	w.exec(`DELETE FROM outbound_texts`)
	previous := crud.DefaultRegistry()
	crud.SetDefaultRegistryForTest(crud.NewServiceRegistry())
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(previous) })

	config := testutil.Config()
	config.AppBaseURL = "https://shop.example.com"
	tx := typedrepo.NewTxManager(w.app)
	crudPort := crud.NewCRUDPort(repository.NewPostgresEntityRepository(w.app))
	clock := func() time.Time { return w.now }
	texts := companytext.New(config, w.app, audit.NullWriter{}, w.twilio).WithClock(clock)
	w.deps = httpTestDepsWith(crudPort, pluginkit.ServiceDeps{
		EntityCRUD: crud.DefaultRegistry().Binder(),
		Config:     config, EventBus: w.bus, TxMgr: tx, DB: w.app, Clock: commsClock{w},
		Mail:  mailqueue.New(w.app, tx, w.box, clock),
		Texts: textqueue.New(w.app, tx, texts, clock), CompanyText: texts,
	})
	// Who may see and do what follows the roles seeded with member.
	w.deps.Registry = newIntegrationRegistryAs(crudPort, authcap.NewAuthorizationPort(crudPort, authcap.NewAuthcorePermissionEngine()))
	registry := functions.NewRegistry()
	w.registry = registry
	open := chi.NewRouter()
	for _, b := range build {
		module := b(w.deps)
		module.RegisterRoutes(chi.NewRouter())
		module.RegisterFunctions(registry)
		module.RegisterSubscribers(w.bus)
		module.RegisterPublicRoutes(open)
	}
	w.public = open
	fh, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{
		Repo: repository.NewPostgresEntityRepository(w.app), Registry: registry, Authz: permissiveIntegrationAuthPort{},
	})
	if err != nil {
		t.Fatalf("function handler: %v", err)
	}
	r := chi.NewRouter()
	r.Mount("/functions", fh.Routes())
	r.Mount("/entities", adaptershttp.NewEntityHandler(crudPort, tx, nil, testutil.BusOutbox{Bus: w.bus}, testPlatformAuthPort{}).
		WithRegistry(crud.DefaultRegistry()).Routes())
	w.api = r
	return w
}

// member adds a user with role in the world's company, held to branches when
// some are named.
func (w *commsWorld) member(role string, branches ...string) string {
	w.t.Helper()
	id := uuid.NewString()
	w.exec(`INSERT INTO workspace_members (id, tenant_id, email, full_name, password_hash, status) VALUES ($1, $2, $3, $4, 'x', 'active')`,
		id, w.tenantID, id[:8]+"@staff.example.com", role+" "+id[:4])
	w.exec(`INSERT INTO user_roles (id, tenant_id, company_id, member_id, role_type, is_active, status, warehouse_ids)
		VALUES ($1, $2, $3, $4, $5, true, 'active', COALESCE($6::text[], '{}'))`, uuid.NewString(), w.tenantID, w.companyID, id, role, branches)
	return id
}

// scope is ctx as user of the world's company.
func (w *commsWorld) scope(user string) context.Context {
	return tenant.WithScope(w.ctx, tenant.Scope{TenantID: w.tenantID, CompanyID: w.companyID, UserID: user, Role: "tenant_admin"})
}

func (w *commsWorld) sendAs(user, companyID, method, path string, body any) *httptest.ResponseRecorder {
	w.t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		w.t.Fatal(err)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	testutil.NewIntegrationScopeMiddleware(w.tenantID, companyID, user, "tenant_admin")(w.api).ServeHTTP(rec, req)
	return rec
}

const itCommsUserID = "00000000-0000-4000-8000-000000000301"

func (w *commsWorld) send(method, path string, body any) *httptest.ResponseRecorder {
	w.t.Helper()
	return w.sendAs(itCommsUserID, w.companyID, method, path, body)
}

// must sends and returns the record in the answer.
func (w *commsWorld) must(method, path string, body any) map[string]any {
	w.t.Helper()
	rec := w.send(method, path, body)
	if rec.Code >= 300 {
		w.t.Fatalf("%s %s: %d %s", method, path, rec.Code, rec.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		w.t.Fatalf("%s %s: %v", method, path, err)
	}
	if data, ok := out["data"].(map[string]any); ok {
		return data
	}
	return out
}

func (w *commsWorld) call(function string, body any) map[string]any {
	w.t.Helper()
	return w.must(http.MethodPost, "/functions/"+function, body)
}

func (w *commsWorld) refuse(method, path string, body any) string {
	w.t.Helper()
	rec := w.send(method, path, body)
	if rec.Code < 400 || rec.Code >= 500 {
		w.t.Fatalf("%s %s: %d %s, want it refused", method, path, rec.Code, rec.Body.String())
	}
	return rec.Body.String()
}

// deliver runs the mail worker and the text worker once.
func (w *commsWorld) deliver() {
	w.t.Helper()
	if _, err := w.deps.Mail.DeliverDue(w.ctx); err != nil {
		w.t.Fatalf("deliver mail: %v", err)
	}
	if _, err := w.deps.Texts.DeliverDue(w.ctx); err != nil {
		w.t.Fatalf("deliver texts: %v", err)
	}
}

// textAccount gives the company, which is in Egypt, its own Twilio account.
func (w *commsWorld) textAccount(orderTexts bool) {
	w.t.Helper()
	w.exec(`UPDATE companies SET country = 'Egypt' WHERE id = $1`, w.companyID)
	name := w.text(`SELECT name FROM companies WHERE id = $1`, w.companyID)
	if _, err := w.deps.CompanyText.Save(w.scope(itCommsUserID), name, "Egypt", companytext.Change{
		AccountSID: "AC" + strings.Repeat("a", 32), AuthToken: "0123456789abcdef0123456789abcdef",
		Sender: "+201000000001", OrderTexts: orderTexts, TestTo: "+201000000002",
	}); err != nil {
		w.t.Fatalf("text account: %v", err)
	}
}

// texted returns what was sent to a number so far.
func (w *commsWorld) texted(to string) []string {
	w.t.Helper()
	w.deliver()
	var out []string
	for _, text := range w.twilio.Texts() {
		if text.To == to {
			out = append(out, text.Body)
		}
	}
	return out
}

func (w *commsWorld) wantTexts(to string, bodies ...string) {
	w.t.Helper()
	got := w.texted(to)
	if strings.Join(got, "\n") != strings.Join(bodies, "\n") {
		w.t.Fatalf("texts to %s:\n%s\nwant\n%s", to, strings.Join(got, "\n"), strings.Join(bodies, "\n"))
	}
}

func (w *commsWorld) exec(sql string, args ...any) {
	w.t.Helper()
	if _, err := w.db.Exec(w.ctx, sql, args...); err != nil {
		w.t.Fatalf("%s: %v", sql, err)
	}
}

func (w *commsWorld) text(sql string, args ...any) string {
	w.t.Helper()
	var out *string
	if err := w.db.QueryRow(w.ctx, sql, args...).Scan(&out); err != nil {
		w.t.Fatalf("%s: %v", sql, err)
	}
	if out == nil {
		return ""
	}
	return *out
}
