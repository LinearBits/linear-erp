package jobs

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestCleanExpiredSessions_PublishesRowTenantAfterDelete(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	const total = 620
	for i := 0; i < total; i++ {
		repo.Seed("UserSession", map[string]any{
			"id": fmt.Sprintf("s-%04d", i), "tenant_id": "t1", "company_id": "c1",
			"status": "expired", "auth_user_id": "u1",
		})
	}
	bus := events.NewBus()
	var (
		mu  sync.Mutex
		got []events.Event
	)
	bus.Subscribe(events.AuthSessionTimeout, "test", func(_ context.Context, e events.Event) error {
		mu.Lock()
		got = append(got, e)
		mu.Unlock()
		return nil
	})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	if failed := cleanExpiredSessions(ctx, repo, slog.Default(), &DomainEventPublisher{Bus: bus}); failed {
		t.Fatal("cleanExpiredSessions reported failure")
	}
	left, _, _ := repo.List(ctx, "UserSession", map[string]any{"status": "expired"}, 1000, 0)
	if len(left) != 0 {
		t.Fatalf("%d expired sessions left", len(left))
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		mu.Lock()
		n := len(got)
		mu.Unlock()
		if n >= total || time.Now().After(deadline) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(got) != total {
		t.Fatalf("published %d events, want %d", len(got), total)
	}
	for _, e := range got {
		if e.TenantID != "t1" || e.CompanyID != "c1" {
			t.Fatalf("event scope %q/%q", e.TenantID, e.CompanyID)
		}
	}
}

func TestSessionOwnerUserIDPrefersCanonicalColumnsAndPayload(t *testing.T) {
	for name, tc := range map[string]struct {
		row  map[string]any
		want string
	}{
		"user_id":            {map[string]any{"user_id": "u-canon", "auth_user_id": "u-legacy"}, "u-canon"},
		"raw_payload map":    {map[string]any{"raw_payload": map[string]any{"auth_user_id": "u-map"}}, "u-map"},
		"raw_payload string": {map[string]any{"raw_payload": `{"auth_user_id":"u-json"}`}, "u-json"},
		"legacy fallback":    {map[string]any{"auth_user_id": "u-legacy"}, "u-legacy"},
	} {
		if got := sessionOwnerUserID(tc.row); got != tc.want {
			t.Errorf("%s: got %q, want %q", name, got, tc.want)
		}
	}
}
