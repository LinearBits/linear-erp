package auth

import (
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/crud"

	"context"
	"errors"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/auth/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func testDepsWithEvents(
	repo *testutil.MockEntityRepository,
	userRepo *stubUserRepo,
	jwtMgr pluginkit.JWTManager,
	rec *testutil.EventRecorder,
) pluginkit.ServiceDeps {
	deps := testDeps(crud.NewCRUDPort(repo), userRepo, jwtMgr)
	deps.EventBus = rec.Bus
	deps.Outbox = testutil.BusOutbox{Bus: rec.Bus}
	return deps
}

func eventTypes(rec *testutil.EventRecorder) []events.Type {
	evs := rec.Events()
	out := make([]events.Type, len(evs))
	for i, e := range evs {
		out[i] = e.Type
	}
	return out
}

func hasEventType(rec *testutil.EventRecorder, want events.Type) bool {
	for _, e := range rec.Events() {
		if e.Type == want {
			return true
		}
	}
	return false
}

func TestServices_Login_PublishesAuthEvents(t *testing.T) {
	ctx := context.Background()
	hash, _ := bcrypt.GenerateFromPassword([]byte("pass123"), bcrypt.DefaultCost)
	user := &types.User{
		ID:           "user-1",
		TenantID:     "tenant-1",
		Email:        "u@example.com",
		PasswordHash: string(hash),
		Status:       "active",
	}
	userRepo := &stubUserRepo{
		usersByID:     map[string]*types.User{"user-1": user},
		usersByEmail:  map[string]*types.User{"u@example.com": user},
		rolesByUserID: map[string]string{"user-1": "manager"},
	}
	rec := testutil.NewEventRecorder()
	svc := NewServices(testDepsWithEvents(testutil.NewMockEntityRepository(), userRepo, platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", 0), rec), userRepo)

	if _, err := svc.Session.Login(ctx, "u@example.com", "pass123", "", "tenant-1"); err != nil {
		t.Fatalf("Login: %v", err)
	}
	if !hasEventType(rec, events.AuthLoginSucceeded) {
		t.Fatalf("expected AuthLoginSucceeded, got %v", eventTypes(rec))
	}
	for _, e := range rec.Events() {
		if e.Type == events.AuthLoginSucceeded && e.ActorID != "user-1" {
			t.Fatalf("expected ActorID=user-1 on login succeeded, got %q", e.ActorID)
		}
	}

	rec.Reset()
	if _, err := svc.Session.Login(ctx, "u@example.com", "wrong", "", "tenant-1"); !errors.Is(err, types.ErrInvalidCredentials) {
		t.Fatalf("expected types.ErrInvalidCredentials, got %v", err)
	}
	if !hasEventType(rec, events.AuthLoginFailed) {
		t.Fatalf("expected AuthLoginFailed, got %v", eventTypes(rec))
	}

	// The right password on another workspace's address is refused with a
	// clear reason, and no session.
	rec.Reset()
	if res, err := svc.Session.Login(ctx, "u@example.com", "pass123", "", "tenant-2"); !errors.Is(err, types.ErrWrongWorkspace) || res != nil {
		t.Fatalf("expected types.ErrWrongWorkspace and no session, got %v, %v", res, err)
	}
	if !hasEventType(rec, events.AuthLoginFailed) {
		t.Fatalf("expected AuthLoginFailed for the wrong workspace, got %v", eventTypes(rec))
	}
}

func TestServices_CreateUser_PublishesUserCreated(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-1", UserID: "admin-1", Role: "tenant_admin",
	})
	repo := testutil.NewMockEntityRepository()
	userRepo := &stubUserRepo{usersByEmail: map[string]*types.User{}}
	rec := testutil.NewEventRecorder()
	svc := NewServices(testDepsWithEvents(repo, userRepo, platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", 0), rec), userRepo)

	user, err := svc.Users.CreateUser(ctx, types.CreateUserInput{
		Email:    "new@example.com",
		Password: "Pass1word!2026",
		TenantID: "tenant-1",
	})
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if !hasEventType(rec, events.UserCreated) {
		t.Fatalf("expected UserCreated, got %v", eventTypes(rec))
	}
	evs := rec.Events()
	if evs[0].EntityID != user.ID {
		t.Fatalf("expected entity_id %q, got %q", user.ID, evs[0].EntityID)
	}
}

func TestServices_TrackSession_PublishesSessionOpenedOnCreate(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-1", CompanyID: "company-1", UserID: "user-1", Role: "manager",
	})
	repo := testutil.NewMockEntityRepository()
	userRepo := &stubUserRepo{
		usersByID: map[string]*types.User{
			"user-1": {ID: "user-1", TenantID: "tenant-1", EmployeeID: "emp-1", Status: "active"},
		},
	}
	rec := testutil.NewEventRecorder()
	svc := NewServices(testDepsWithEvents(repo, userRepo, platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", 0), rec), userRepo)

	if _, err := svc.Session.TrackSession(ctx, types.TrackSessionRequest{
		SessionID: "sess-new",
		Action:    "login",
	}); err != nil {
		t.Fatalf("TrackSession: %v", err)
	}
	if !hasEventType(rec, events.SessionOpened) {
		t.Fatalf("expected SessionOpened, got %v", eventTypes(rec))
	}

	rec.Reset()
	if _, err := svc.Session.TrackSession(ctx, types.TrackSessionRequest{
		SessionID: "sess-new",
		Action:    "heartbeat",
	}); err != nil {
		t.Fatalf("TrackSession update: %v", err)
	}
	if hasEventType(rec, events.SessionOpened) {
		t.Fatalf("expected no SessionOpened on heartbeat update, got %v", eventTypes(rec))
	}
}

func TestServices_Logout_PublishesAuthAndSessionClosed(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-1", CompanyID: "company-1", UserID: "user-1", Role: "manager",
	})
	repo := testutil.NewMockEntityRepository()
	repo.Seed("UserSession", map[string]any{
		"id": "sess-fam-1", "user_id": "user-1", "tenant_id": "tenant-1", "company_id": "company-1", "status": "active",
	})
	repo.Seed("UserSession", map[string]any{
		"id": "sess-fam-2", "user_id": "user-1", "tenant_id": "tenant-1", "company_id": "company-1", "status": "active",
	})
	userRepo := &stubUserRepo{
		usersByID: map[string]*types.User{
			"user-1": {ID: "user-1", EmployeeID: "user-1", Status: "active"},
		},
	}
	rec := testutil.NewEventRecorder()
	svc := NewServices(testDepsWithEvents(repo, userRepo, platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", 0), rec), userRepo)

	if err := svc.Session.Logout(ctx, "user-1", "fam-1", ""); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	waitForAsyncLogout(t, func() bool { return hasEventType(rec, events.AuthLogout) })
	if !hasEventType(rec, events.AuthLogout) {
		t.Fatalf("expected AuthLogout, got %v", eventTypes(rec))
	}
	closed := 0
	for _, e := range rec.Events() {
		if e.Type == events.SessionClosed {
			closed++
		}
	}
	if closed != 1 {
		t.Fatalf("expected 1 SessionClosed event (the current session), got %d (%v)", closed, eventTypes(rec))
	}
}
