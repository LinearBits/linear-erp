package service

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/ai/types"
	"github.com/LinearBits/linear-erp/internal/platform/config"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type fakeQuota struct {
	blocked        bool
	calls, tokens  int
	checkedTenants []string
}

func (f *fakeQuota) Reserve(_ context.Context, tenantID string) error {
	f.checkedTenants = append(f.checkedTenants, tenantID)
	if f.blocked {
		return apperr.RateLimited("quota")
	}
	f.calls++
	return nil
}

func (f *fakeQuota) Record(_ context.Context, _ string, calls, tokens int) error {
	f.calls += calls
	f.tokens += tokens
	return nil
}

func openAIStub(calls *int) mockRoundTripper {
	return mockRoundTripper(func(*http.Request) (*http.Response, error) {
		*calls++
		body := `{"choices":[{"message":{"role":"assistant","content":"hi"}}],"usage":{"total_tokens":42}}`
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader([]byte(body)))}, nil
	})
}

func TestMeteredService_RecordsAndBlocks(t *testing.T) {
	q := &fakeQuota{}
	svc := NewService(config.Config{OpenAIAPIKey: "k"}, q).(*defaultService)
	var upstream int
	svc.client.Transport = openAIStub(&upstream)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1"})

	if _, err := svc.GenerateText(ctx, types.GenerateRequest{Prompt: "p"}); err != nil {
		t.Fatal(err)
	}
	if q.calls != 1 || q.tokens != 42 {
		t.Fatalf("usage not recorded: calls=%d tokens=%d", q.calls, q.tokens)
	}

	q.blocked = true
	_, err := svc.Chat(ctx, types.ChatRequest{Messages: []types.ChatMessage{{Role: "user", Content: "x"}}})
	if apperr.ToCode(err) != apperr.CodeRateLimited {
		t.Fatalf("over-quota call: want rate limited, got %v", err)
	}
	if upstream != 1 {
		t.Fatalf("over-quota call reached the provider (%d upstream calls)", upstream)
	}

	// A call with no tenant in scope cannot be metered, so it is refused
	// before it reaches the provider.
	q.blocked = false
	if _, err := svc.GenerateText(context.Background(), types.GenerateRequest{Prompt: "p"}); apperr.ToCode(err) != apperr.CodeForbidden {
		t.Fatalf("tenant-less call: want forbidden, got %v", err)
	}
	if upstream != 1 || q.calls != 1 {
		t.Fatalf("tenant-less call reached the provider or was recorded: upstream=%d calls=%d", upstream, q.calls)
	}
}

type failingQuota struct{ fakeQuota }

func (failingQuota) Reserve(context.Context, string) error { return errors.New("db down") }

// An unreadable budget fails closed.
func TestMeteredService_QuotaCheckFailureRefuses(t *testing.T) {
	svc := NewService(config.Config{OpenAIAPIKey: "k"}, &failingQuota{}).(*defaultService)
	var upstream int
	svc.client.Transport = openAIStub(&upstream)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1"})
	if _, err := svc.GenerateText(ctx, types.GenerateRequest{Prompt: "p"}); err == nil {
		t.Fatal("call ran without a readable budget")
	}
	if upstream != 0 {
		t.Fatalf("provider called %d times", upstream)
	}
}

func TestPgQuotaStore_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, tenant.BypassContext(ctx))
	var tenantID string
	if err := pool.QueryRow(tenant.BypassContext(ctx), `INSERT INTO tenants (id, name) VALUES (gen_random_uuid(), 'Quota integration test') RETURNING id::text`).Scan(&tenantID); err != nil {
		t.Fatalf("create quota tenant: %v", err)
	}
	t.Cleanup(func() {
		c := tenant.BypassContext(context.Background())
		_, _ = pool.Exec(c, `DELETE FROM ai_usage_monthly WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(c, `DELETE FROM ai_tenant_quotas WHERE tenant_id = $1`, tenantID)
		if _, err := pool.Exec(c, `DELETE FROM tenants WHERE id = $1`, tenantID); err != nil {
			t.Errorf("clean up quota tenant: %v", err)
		}
	})
	store := &pgQuotaStore{pool: pool, defaultCalls: 1000, defaultTokens: 1000}
	if err := store.Check(ctx, tenantID); err != nil {
		t.Fatalf("fresh tenant blocked: %v", err)
	}
	if _, err := pool.Exec(tenant.BypassContext(ctx), `INSERT INTO ai_tenant_quotas (tenant_id, monthly_call_limit) VALUES ($1, 2)
		ON CONFLICT (tenant_id) DO UPDATE SET monthly_call_limit = 2`, tenantID); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := store.Record(ctx, tenantID, 1, 10); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.Check(ctx, tenantID); apperr.ToCode(err) != apperr.CodeRateLimited {
		t.Fatalf("per-tenant call limit not enforced: %v", err)
	}
	if err := store.Reserve(ctx, tenantID); apperr.ToCode(err) != apperr.CodeRateLimited {
		t.Fatalf("a reservation past the call limit: want rate limited, got %v", err)
	}

	// Concurrent reservations against the last calls of a budget: exactly
	// the calls left pass.
	if _, err := pool.Exec(tenant.BypassContext(ctx), `DELETE FROM ai_usage_monthly WHERE tenant_id = $1`, tenantID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(tenant.BypassContext(ctx), `UPDATE ai_tenant_quotas SET monthly_call_limit = 3 WHERE tenant_id = $1`, tenantID); err != nil {
		t.Fatal(err)
	}
	var passed atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := store.Reserve(ctx, tenantID); err == nil {
				passed.Add(1)
			} else if apperr.ToCode(err) != apperr.CodeRateLimited {
				t.Errorf("reserve: %v", err)
			}
		}()
	}
	wg.Wait()
	if passed.Load() != 3 {
		t.Fatalf("%d concurrent reservations passed a budget of 3 calls", passed.Load())
	}
	// A reserved call that spent nothing is handed back.
	if err := store.Record(ctx, tenantID, -1, 0); err != nil {
		t.Fatal(err)
	}
	if err := store.Reserve(ctx, tenantID); err != nil {
		t.Fatalf("the call handed back is not available again: %v", err)
	}
}

func TestMeteredService_FailedCallHandsBackItsReservation(t *testing.T) {
	q := &fakeQuota{}
	svc := NewService(config.Config{OpenAIAPIKey: "k"}, q).(*defaultService)
	svc.client.Transport = mockRoundTripper(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("connection refused")
	})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1"})
	if _, err := svc.GenerateText(ctx, types.GenerateRequest{Prompt: "p"}); err == nil {
		t.Fatal("want the transport error")
	}
	if q.calls != 0 || len(q.checkedTenants) != 1 {
		t.Fatalf("a call the provider never answered: calls=%d reservations=%d, want it reserved and handed back", q.calls, len(q.checkedTenants))
	}
}

func TestGenerateImage_IsMetered(t *testing.T) {
	q := &fakeQuota{}
	svc := NewService(config.Config{OpenAIAPIKey: "k"}, q).(*defaultService)
	var upstream int
	svc.client.Transport = mockRoundTripper(func(req *http.Request) (*http.Response, error) {
		upstream++
		if req.URL.Path != "/v1/images/generations" {
			t.Fatalf("unexpected upstream path %s", req.URL.Path)
		}
		body := `{"data":[{"url":"https://img.example/1.png"}]}`
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader([]byte(body)))}, nil
	})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1"})

	url, err := svc.GenerateImage(ctx, "a red chair")
	if err != nil || url != "https://img.example/1.png" {
		t.Fatalf("url=%q err=%v", url, err)
	}
	if q.calls != 1 || len(q.checkedTenants) != 1 || q.checkedTenants[0] != "t1" {
		t.Fatalf("image not metered: calls=%d checked=%v", q.calls, q.checkedTenants)
	}

	q.blocked = true
	if _, err := svc.GenerateImage(ctx, "a blue chair"); apperr.ToCode(err) != apperr.CodeRateLimited {
		t.Fatalf("over-quota image: want rate limited, got %v", err)
	}
	if upstream != 1 {
		t.Fatalf("over-quota image reached the provider (%d upstream calls)", upstream)
	}
}

func TestGenerateImage_NoKeyIsUnavailable(t *testing.T) {
	svc := NewService(config.Config{}, &fakeQuota{}).(*defaultService)
	if _, err := svc.GenerateImage(context.Background(), "x"); apperr.ToCode(err) != apperr.CodeServiceUnavailable {
		t.Fatalf("want service unavailable, got %v", err)
	}
}
