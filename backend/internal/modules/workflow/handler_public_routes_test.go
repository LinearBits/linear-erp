package workflow

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func mountedRoutes(t *testing.T, r chi.Router) map[string]bool {
	t.Helper()
	mounted := map[string]bool{}
	if err := chi.Walk(r, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		mounted[method+" "+route] = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return mounted
}

// Every unauthenticated workflow route is registered by the one MountPublic.
func TestWorkflowMountPublic_RegistersEveryPublicRoute(t *testing.T) {
	h := newDelegateTestHandler(t, &delegateWorkflowPool{})
	r := chi.NewRouter()
	h.MountPublic(r)

	mounted := mountedRoutes(t, r)
	for _, route := range []string{
		"POST /trigger/{tenantId}/workflows/{id}",
		"GET /share/{token}",
		"GET /tenants/{tenantId}/ws/{workflowId}",
	} {
		if !mounted[route] {
			t.Fatalf("public route %q is not mounted (mounted: %v)", route, mounted)
		}
	}
}

func TestWorkflowMount_RegistersWebhookSecretRotation(t *testing.T) {
	h := newDelegateTestHandler(t, &delegateWorkflowPool{})
	r := chi.NewRouter()
	h.Mount(r)

	if !mountedRoutes(t, r)["POST /tenants/{tenantId}/workflows/{id}/webhook-secret"] {
		t.Fatal("the webhook secret rotation route is not mounted")
	}
}

// Through the real handler, bridge and service: a public call for a workflow
// that does not exist in the tenant answers with the stable integrator code,
// not with a generic not-found or an internal error.
func TestWorkflowPublicTrigger_UnknownWorkflowIsWorkflowNotFound(t *testing.T) {
	h := newDelegateTestHandler(t, emptyPool{})
	h.pluginEnabled = pluginGate(true, nil)
	r := chi.NewRouter()
	h.MountPublic(r)

	for _, path := range []string{
		"/trigger/3fe04af4-c111-55e1-950d-90b8d9fd3534/workflows/0b0f3f5e-8a3b-4c0e-9a58-6e3f2f1d9c11",
	} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{}`)))
		if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), `"code":"workflow_not_found"`) {
			t.Fatalf("POST %s: status=%d body=%s, want 404 workflow_not_found", path, rec.Code, rec.Body.String())
		}
	}
}

// argRecordingPool is an empty database that remembers every statement
// argument it was sent.
type argRecordingPool struct {
	emptyPool
	mu   sync.Mutex
	args []any
}

func (p *argRecordingPool) record(args []any) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.args = append(p.args, args...)
}

func (p *argRecordingPool) received(value string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, arg := range p.args {
		if s, ok := arg.(string); ok && s == value {
			return true
		}
	}
	return false
}

func (p *argRecordingPool) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	p.record(args)
	return p.emptyPool.Query(ctx, sql, args...)
}

func (p *argRecordingPool) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	p.record(args)
	return p.emptyPool.QueryRow(ctx, sql, args...)
}

func (p *argRecordingPool) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	p.record(args)
	return p.emptyPool.Exec(ctx, sql, args...)
}

// Through the real handler, bridge, service and repository: the tenant segment
// of a public URL is bound to workflows.tenant_id, a uuid column, where
// PostgreSQL fails the statement on a malformed value (that was a 500). A
// segment that is not a tenant id must be answered like an unknown tenant
// without ever becoming a statement argument.
func TestWorkflowPublicTrigger_MalformedTenantNeverReachesTheDatabase(t *testing.T) {
	const tenantID = "3fe04af4-c111-55e1-950d-90b8d9fd3534"
	routes := []struct{ method, path string }{
		{http.MethodPost, "/trigger/%s/workflows/wf-malformed-tenant"},
	}
	segments := map[string]bool{ // segment -> is it looked up?
		"not-a-uuid":                false,
		strings.ToUpper(tenantID):   false,
		"{" + tenantID + "}":        false,
		tenantID:                    true,
		tenantID[:35] + "0":         true,
		"00000000-0000-0000-0000-0": false,
	}
	for _, route := range routes {
		for segment, lookedUp := range segments {
			pool := &argRecordingPool{}
			h := newDelegateTestHandler(t, pool)
			h.pluginEnabled = pluginGate(true, nil)
			r := chi.NewRouter()
			h.MountPublic(r)

			path := fmt.Sprintf(route.path, segment)
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, httptest.NewRequest(route.method, path, strings.NewReader(`{}`)))
			if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), `"code":"workflow_not_found"`) {
				t.Fatalf("%s %s: status=%d body=%s, want 404 workflow_not_found", route.method, path, rec.Code, rec.Body.String())
			}
			if got := pool.received(segment); got != lookedUp {
				t.Fatalf("%s %s: tenant segment sent to the database = %v, want %v", route.method, path, got, lookedUp)
			}
		}
	}
}
