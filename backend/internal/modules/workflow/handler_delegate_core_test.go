package workflow

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	workflowrepo "github.com/LinearBits/linear-erp/internal/modules/workflow/repository"
	authclaims "github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/features"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type delegateStubJWT struct{}

func (delegateStubJWT) ValidateToken(context.Context, string) (*authclaims.Claims, error) {
	return &authclaims.Claims{}, nil
}

type sliceRows struct {
	scan func(dest ...any) error
	done bool
	err  error
}

func (s *sliceRows) Close()                                       {}
func (s *sliceRows) Err() error                                   { return s.err }
func (s *sliceRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (s *sliceRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (s *sliceRows) Next() bool {
	if s.done {
		return false
	}
	s.done = true
	return true
}
func (s *sliceRows) Scan(dest ...any) error {
	if s.scan == nil {
		return nil
	}
	return s.scan(dest...)
}
func (s *sliceRows) Values() ([]any, error) { return nil, nil }
func (s *sliceRows) RawValues() [][]byte    { return nil }
func (s *sliceRows) Conn() *pgx.Conn        { return nil }
func (s *sliceRows) TypeMap() *pgtype.Map   { return pgtype.NewMap() }

type delegateWorkflowPool struct {
	count int
}

func (p *delegateWorkflowPool) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	if strings.Contains(sql, "FROM workflows") && strings.Contains(sql, "LIMIT") {
		return &sliceRows{scan: seedWorkflowScan}, nil
	}
	return &sliceRows{}, nil
}

func (p *delegateWorkflowPool) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	if strings.Contains(sql, "SELECT COUNT(*) FROM") {
		return mockRow{scanFunc: func(dest ...any) error {
			*(dest[0].(*int)) = p.count
			return nil
		}}
	}
	if strings.Contains(sql, "FROM workflows") {
		return mockRow{scanFunc: seedWorkflowScan}
	}
	return mockRow{scanFunc: func(dest ...any) error { return pgx.ErrNoRows }}
}

func (p *delegateWorkflowPool) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}

func (p *delegateWorkflowPool) Begin(context.Context) (pgx.Tx, error) { return nil, nil }

func (p *delegateWorkflowPool) BeginTx(ctx context.Context, _ pgx.TxOptions) (pgx.Tx, error) {
	return p.Begin(ctx)
}

func seedWorkflowScan(dest ...any) error {
	now := time.Now()
	*(dest[0].(*string)) = "wf-1"
	*(dest[1].(*string)) = "Demo Flow"
	*(dest[2].(*string)) = ""
	*(dest[3].(*string)) = "manual"
	*(dest[4].(*string)) = ""
	*(dest[5].(*bool)) = true
	*(dest[6].(*[]byte)) = []byte(`{"nodes":[],"edges":[]}`)
	*(dest[7].(*time.Time)) = now
	*(dest[8].(*time.Time)) = now
	*(dest[9].(*string)) = "automation"
	*(dest[10].(*string)) = ""
	*(dest[11].(*string)) = "draft"
	*(dest[12].(*string)) = ""
	*(dest[13].(*string)) = "u1"
	return nil
}

func newDelegateTestHandler(t *testing.T, pool db.Pool) *Handler {
	t.Helper()
	crypto := NewSecretCrypto(testAppKey)
	repo := NewRepository(pool)
	entityRepo := testutil.NewMockEntityRepository()
	svc := NewService(ServiceDeps{
		Repo:       repo,
		CRUD:       crud.NewCRUDPort(entityRepo),
		Flags:      features.NewService(entityRepo),
		Tax:        pluginkit.TaxCalculationFromRegistry(pluginkit.NewServiceRegistry()),
		Loyalty:    pluginkit.SalesLoyaltyFromRegistry(pluginkit.NewServiceRegistry()),
		Pricing:    pluginkit.SalesPricingFromRegistry(pluginkit.NewServiceRegistry()),
		Promotions: pluginkit.SalesPromotionsFromRegistry(pluginkit.NewServiceRegistry()),
		Crypto:     crypto,
		TxMgr:      testutil.NoOpTxManager{},
	})
	return NewHandler(svc, delegateStubJWT{}, nil)
}

func delegateAdminRequest(method, path, body string) *http.Request {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req = req.WithContext(tenant.WithScope(req.Context(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin",
	}))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	return req
}

func withDelegateParams(req *http.Request, pairs ...string) *http.Request {
	rctx := chi.NewRouteContext()
	for i := 0; i+1 < len(pairs); i += 2 {
		rctx.URLParams.Add(pairs[i], pairs[i+1])
	}
	return req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
}

func TestHandlerDelegate_ListWorkflows_HTTP(t *testing.T) {
	h := newDelegateTestHandler(t, &delegateWorkflowPool{count: 2})
	rec := httptest.NewRecorder()
	req := withDelegateParams(delegateAdminRequest(http.MethodGet, "/tenants/t1/workflows?page=1&size=10", ""), "tenantId", "t1")
	h.ListWorkflows(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var wrapper struct {
		Data struct {
			Meta struct {
				Total int `json:"total"`
			} `json:"meta"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &wrapper); err != nil {
		t.Fatal(err)
	}
	if wrapper.Data.Meta.Total != 2 {
		t.Fatalf("total=%d", wrapper.Data.Meta.Total)
	}
}

func TestHandlerDelegate_GetWorkflow_HTTP(t *testing.T) {
	h := newDelegateTestHandler(t, &delegateWorkflowPool{count: 1})
	rec := httptest.NewRecorder()
	req := withDelegateParams(
		delegateAdminRequest(http.MethodGet, "/tenants/t1/workflows/wf-1", ""),
		"tenantId", "t1", "id", "wf-1",
	)
	h.GetWorkflow(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestHandlerDelegate_PreviewExpression_HTTP(t *testing.T) {
	h := newDelegateTestHandler(t, &delegateWorkflowPool{})
	rec := httptest.NewRecorder()
	req := withDelegateParams(
		delegateAdminRequest(http.MethodPost, "/tenants/t1/expression/preview", `{"expression":"1+1","context":{}}`),
		"tenantId", "t1",
	)
	h.PreviewExpression(rec, req)
	if rec.Code != http.StatusOK && rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestConvertWorkflowTriggerRow(t *testing.T) {
	row := convertWorkflowTriggerRow(&workflowrepo.TriggerRow{
		WorkflowID: "wf-1", EndpointID: "ep-1", Active: true,
	})
	if row == nil || row.EndpointID != "ep-1" || !row.Active {
		t.Fatalf("got %#v", row)
	}
	if convertWorkflowTriggerRow(nil) != nil {
		t.Fatal("nil input should return nil")
	}
}

func TestCoreServiceBridge_CountWorkflows(t *testing.T) {
	pool := &delegateWorkflowPool{count: 5}
	h := newDelegateTestHandler(t, pool)
	bridge := &coreServiceBridge{svc: h.svc()}
	n, err := bridge.CountWorkflows(extendedDelegateCtx())
	if err != nil || n != 5 {
		t.Fatalf("count=%d err=%v", n, err)
	}
}

func extendedDelegateCtx() context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin",
	})
}
