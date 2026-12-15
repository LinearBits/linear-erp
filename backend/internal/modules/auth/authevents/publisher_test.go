package authevents

import (
	"context"
	"slices"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type recordingOutbox struct {
	events []events.Event
	// scopes holds the tenant scope each event was enqueued under.
	scopes []tenant.Scope
}

func (o *recordingOutbox) Enqueue(ctx context.Context, event events.Event) error {
	o.events = append(o.events, event)
	o.scopes = append(o.scopes, tenant.FromContext(ctx))
	return nil
}

func types(rec *testutil.EventRecorder) []events.Type {
	var out []events.Type
	for _, e := range rec.Events() {
		out = append(out, e.Type)
	}
	return out
}

func TestPublisher_EventsReachTheBus(t *testing.T) {
	rec := testutil.NewEventRecorder()
	p := NewPublisher(rec.Bus, nil)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1"})

	p.MFARequired(ctx, "t1", "u1", "user@example.com")
	p.RefreshReuse(ctx, "t1", "u1", "family-abc")
	p.SessionOpened(ctx, "t1", "c1", "sess-1", "u1", "e1", map[string]any{"register_id": "reg-1"})
	p.SessionClosed(ctx, "t1", "c1", "sess-2", "u1", nil)

	got := types(rec)
	for _, want := range []events.Type{events.AuthMFARequired, events.AuthRefreshReuse, events.SessionOpened, events.SessionClosed} {
		if !slices.Contains(got, want) {
			t.Fatalf("missing %s in %v", want, got)
		}
	}
}

func TestPublisher_TenantlessUsesBusInsteadOfOutbox(t *testing.T) {
	rec := testutil.NewEventRecorder()
	outbox := &recordingOutbox{}
	p := NewPublisher(rec.Bus, outbox)

	p.LoginSucceeded(context.Background(), "", "", "platform_admin", "", "platform-user", "admin@example.com")

	if len(outbox.events) != 0 {
		t.Fatalf("tenantless event must not enter tenant outbox: %+v", outbox.events)
	}
	if !slices.Contains(types(rec), events.AuthLoginSucceeded) {
		t.Fatalf("tenantless event was not published to the in-process bus: %v", types(rec))
	}
}

// A sign-in runs on a public route: the request has no tenant scope, and the
// outbox table's row-level security refuses a row written outside its tenant.
func TestPublisher_SignInEventIsEnqueuedUnderItsOwnTenant(t *testing.T) {
	outbox := &recordingOutbox{}
	p := NewPublisher(nil, outbox)

	p.LoginSucceeded(context.Background(), "tenant-1", "company-1", "manager", "", "user-1", "user@example.com")

	if len(outbox.scopes) != 1 {
		t.Fatalf("sign-in event was not enqueued: %+v", outbox.events)
	}
	got := outbox.scopes[0]
	if got.TenantID != "tenant-1" || got.CompanyID != "company-1" || got.UserID != "user-1" {
		t.Fatalf("enqueued under scope %+v, want the event's tenant, company and actor", got)
	}
}

func TestPublisher_KeepsTheCallersTenantScope(t *testing.T) {
	outbox := &recordingOutbox{}
	p := NewPublisher(nil, outbox)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1", CompanyID: "company-9", UserID: "admin-1", Role: "tenant_admin"})

	p.SessionClosed(ctx, "tenant-1", "company-1", "session-1", "user-1", nil)

	if len(outbox.scopes) != 1 || outbox.scopes[0].CompanyID != "company-9" || outbox.scopes[0].Role != "tenant_admin" {
		t.Fatalf("caller scope was replaced: %+v", outbox.scopes)
	}
}

func TestPublisher_TenantScopedUsesOutbox(t *testing.T) {
	rec := testutil.NewEventRecorder()
	outbox := &recordingOutbox{}
	p := NewPublisher(rec.Bus, outbox)

	p.LoginSucceeded(context.Background(), "tenant-1", "", "manager", "", "user-1", "user@example.com")

	if len(outbox.events) != 1 || outbox.events[0].TenantID != "tenant-1" {
		t.Fatalf("tenant event was not enqueued with its scope: %+v", outbox.events)
	}
	if len(rec.Events()) != 0 {
		t.Fatalf("tenant event should be delivered by the outbox poller, got direct events: %v", types(rec))
	}
}
