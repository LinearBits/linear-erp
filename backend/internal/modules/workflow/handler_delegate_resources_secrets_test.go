package workflow

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// secretIndexPool stands in for workflow_secrets and its unique index on
// (tenant, company, name): a create or rename that would give two live
// secrets the same name fails with the unique violation Postgres raises, and
// only an upsert may replace the value stored under a name. Background
// workers of the service share the pool, so its state is locked.
type secretIndexPool struct {
	emptyPool
	mu     sync.Mutex
	values map[string]string // name -> stored ciphertext
}

func (p *secretIndexPool) stored(name string) (string, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	value, ok := p.values[name]
	return value, ok
}

func (p *secretIndexPool) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	taken := &pgconn.PgError{Code: "23505", ConstraintName: "idx_workflow_secrets_name"}
	switch {
	case strings.Contains(sql, "INSERT INTO workflow_secrets"):
		name, ciphertext := args[3].(string), args[4].(string)
		if _, exists := p.values[name]; exists && !strings.Contains(sql, "ON CONFLICT") {
			return pgconn.CommandTag{}, taken
		}
		p.values[name] = ciphertext
		return pgconn.NewCommandTag("INSERT 0 1"), nil
	case strings.Contains(sql, "UPDATE workflow_secrets"):
		if name := args[3].(string); name != "" {
			if _, exists := p.values[name]; exists {
				return pgconn.CommandTag{}, taken
			}
		}
		return pgconn.NewCommandTag("UPDATE 1"), nil
	}
	return pgconn.NewCommandTag("UPDATE 0"), nil
}

// The secret endpoints over the real handler, service and store. A second
// secret under a name in use used to overwrite the stored value and answer
// 201 with an id that did not exist; a rename onto a name in use was a 500.
func TestSecretEndpoints_ANameInUseIsAConflictAndNothingIsOverwritten(t *testing.T) {
	pool := &secretIndexPool{values: map[string]string{}}
	h := newDelegateTestHandler(t, pool)
	router := chi.NewRouter()
	h.mountResourceRoutes(router)
	serve := func(method, path, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, delegateAdminRequest(method, path, body))
		return rec
	}

	if rec := serve(http.MethodPost, "/tenants/t1/secrets", `{"name":"api_key","value":"first-value"}`); rec.Code != http.StatusCreated {
		t.Fatalf("first create: status=%d body=%s", rec.Code, rec.Body.String())
	}
	first, _ := pool.stored("api_key")

	for _, call := range []struct{ name, method, path, body string }{
		{"create under the name in use", http.MethodPost, "/tenants/t1/secrets", `{"name":"api_key","value":"second-value"}`},
		{"rename onto the name in use", http.MethodPut, "/tenants/t1/secrets/s2", `{"name":"api_key"}`},
	} {
		rec := serve(call.method, call.path, call.body)
		body := rec.Body.String()
		if rec.Code != http.StatusConflict || !strings.Contains(body, `"code":"conflict"`) || !strings.Contains(body, `a secret named \"api_key\" already exists`) {
			t.Fatalf("%s: status=%d body=%s", call.name, rec.Code, body)
		}
	}
	if now, _ := pool.stored("api_key"); now != first || first == "" {
		t.Fatalf("the stored secret was replaced: before=%q after=%q", first, now)
	}
}
