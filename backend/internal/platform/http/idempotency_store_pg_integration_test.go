//go:build integration

package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// openKeyStore is the store as the server builds it: a role bound by row-level
// security behind the tenant-setting pool.
func openKeyStore(ctx context.Context, t *testing.T) (dbpkg.Pool, *pgxpool.Pool) {
	t.Helper()
	admin := testutil.OpenIntegrationPool(t, ctx)
	return dbpkg.NewRLSPool(testutil.OpenIntegrationRLSPool(t, ctx)), admin
}

func keyedRequest(tenantID, key, body string) *http.Request {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/entities/Payment", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(IdempotencyKeyHeader, key)
	return req.WithContext(tenant.WithScope(context.Background(), tenant.Scope{TenantID: tenantID, CompanyID: "c1", UserID: "u1"}))
}

func countingHandler(runs *atomic.Int32, wait time.Duration) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		runs.Add(1)
		time.Sleep(wait)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"p1","pin":"4821"}`))
	})
}

func serve(h http.Handler, req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestKeyedWriteReplaysAfterARestart(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool, admin := openKeyStore(ctx, t)
	tenantID, key := uuid.NewString(), uuid.NewString()
	var runs atomic.Int32
	first := serve(IdempotencyMiddleware(nil, pool)(countingHandler(&runs, 0)), keyedRequest(tenantID, key, `{"amount":5}`))
	restarted := IdempotencyMiddleware(nil, pool)(countingHandler(&runs, 0))
	again := serve(restarted, keyedRequest(tenantID, key, `{"amount":5}`))
	if first.Code != http.StatusCreated || again.Code != http.StatusCreated || runs.Load() != 1 {
		t.Fatalf("first %d again %d runs %d", first.Code, again.Code, runs.Load())
	}
	if other := serve(restarted, keyedRequest(tenantID, key, `{"amount":6}`)); other.Code != http.StatusUnprocessableEntity {
		t.Fatalf("a different body under the key answered %d", other.Code)
	}

	var stored string
	var left time.Duration
	if err := admin.QueryRow(ctx, `SELECT convert_from(value, 'UTF8'), expires_at - now() FROM http_idempotency_keys WHERE tenant_id = $1`, tenantID).Scan(&stored, &left); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stored, "4821") {
		t.Fatal("the stored response kept a PIN")
	}
	if left > idempotencyResultTTL || left < idempotencyResultTTL-time.Minute {
		t.Fatalf("expires in %v", left)
	}

	if _, err := admin.Exec(ctx, `UPDATE http_idempotency_keys SET expires_at = now() - interval '1 second' WHERE tenant_id = $1`, tenantID); err != nil {
		t.Fatal(err)
	}
	if late := serve(restarted, keyedRequest(tenantID, key, `{"amount":6}`)); late.Code != http.StatusCreated || runs.Load() != 2 {
		t.Fatalf("an expired key answered %d, runs %d", late.Code, runs.Load())
	}
}

func TestKeyedWriteRunsOnceAcrossReplicas(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool, _ := openKeyStore(ctx, t)
	tenantID := uuid.NewString()
	for range 10 {
		key := uuid.NewString()
		var runs atomic.Int32
		var wg sync.WaitGroup
		codes := make([]int, 6)
		for i := range codes {
			replica := IdempotencyMiddleware(nil, pool)(countingHandler(&runs, 20*time.Millisecond))
			wg.Go(func() { codes[i] = serve(replica, keyedRequest(tenantID, key, `{"amount":5}`)).Code })
		}
		wg.Wait()
		for _, code := range codes {
			if code != http.StatusCreated && code != http.StatusConflict {
				t.Fatalf("answers %v", codes)
			}
		}
		if runs.Load() != 1 {
			t.Fatalf("the write ran %d times, answers %v", runs.Load(), codes)
		}
	}
}

func TestIdempotencyRowsStayInTheirWorkspace(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool, _ := openKeyStore(ctx, t)
	mine, other := uuid.NewString(), uuid.NewString()
	var runs atomic.Int32
	h := IdempotencyMiddleware(nil, pool)(countingHandler(&runs, 0))
	key := uuid.NewString()
	for _, tenantID := range []string{mine, other, ""} {
		if rec := serve(h, keyedRequest(tenantID, key, `{}`)); rec.Code != http.StatusCreated {
			t.Fatalf("tenant %q answered %d", tenantID, rec.Code)
		}
	}
	if runs.Load() != 3 {
		t.Fatalf("workspaces share a key: %d runs", runs.Load())
	}
	for _, tenantID := range []string{mine, other, ""} {
		scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID})
		var foreign, own int
		if err := pool.QueryRow(scoped, `
			SELECT count(*) FILTER (WHERE coalesce(tenant_id::text, '') <> $1), count(*) FILTER (WHERE coalesce(tenant_id::text, '') = $1)
			FROM http_idempotency_keys`, tenantID).Scan(&foreign, &own); err != nil {
			t.Fatal(err)
		}
		if foreign != 0 || own == 0 {
			t.Fatalf("tenant %q sees %d foreign rows and %d of its own", tenantID, foreign, own)
		}
	}
}

func TestReleasedKeyRunsAgain(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool, _ := openKeyStore(ctx, t)
	tenantID, key := uuid.NewString(), uuid.NewString()
	fail := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) })
	if rec := serve(IdempotencyMiddleware(nil, pool)(fail), keyedRequest(tenantID, key, `{}`)); rec.Code != http.StatusInternalServerError {
		t.Fatalf("answered %d", rec.Code)
	}
	var runs atomic.Int32
	if rec := serve(IdempotencyMiddleware(nil, pool)(countingHandler(&runs, 0)), keyedRequest(tenantID, key, `{}`)); rec.Code != http.StatusCreated || runs.Load() != 1 {
		t.Fatalf("the retry answered %d after %d runs", rec.Code, runs.Load())
	}
}
