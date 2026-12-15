package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	platformaudit "github.com/LinearBits/linear-erp/internal/platform/audit"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type sessionAuditRecord struct {
	action, tenantID, companyID string
}

type sessionAuditWriter struct {
	records []sessionAuditRecord
}

func (w *sessionAuditWriter) Write(ctx context.Context, _, _, action string, _ map[string]any) {
	w.records = append(w.records, sessionAuditRecord{
		action: action, tenantID: logging.TenantIDFromContext(ctx), companyID: logging.CompanyIDFromContext(ctx),
	})
}

func (*sessionAuditWriter) WriteEntry(context.Context, platformaudit.Entry)             {}
func (*sessionAuditWriter) WriteCreate(context.Context, string, string, map[string]any) {}
func (*sessionAuditWriter) WriteUpdate(context.Context, string, string, map[string]any, map[string]any) {
}
func (*sessionAuditWriter) WriteDelete(context.Context, string, string, map[string]any) {}

func TestRevokeUserSessions_AtomicallyRejectsCrossCompanySet(t *testing.T) {
	repo := newStubEntityRepo()
	repo.data["UserSession"] = map[string]map[string]any{
		"session-c1": {
			"id": "session-c1", "tenant_id": "t1", "company_id": "c1", "status": "active", "is_active": true,
		},
		"session-c2": {
			"id": "session-c2", "tenant_id": "t1", "company_id": "c2", "status": "active", "is_active": true,
		},
	}
	userRepo := &stubUserRepo{}
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "company-admin", Role: "company_admin",
	})

	_, err := svc.Session.RevokeUserSessions(ctx, types.RevokeUserSessionsRequest{
		SessionIDs: []string{"session-c1", "session-c2"},
	})
	if err == nil {
		t.Fatal("expected cross-company session set to be rejected")
	}
	if repo.rowField("UserSession", "session-c1", "status") != "active" {
		t.Fatal("first session changed before the complete set was authorized")
	}
}

func TestRevokeUserSessions_TenantAdminClosesAuthorizedRowsAndAuditsTargetScope(t *testing.T) {
	repo := newStubEntityRepo()
	repo.data["UserSession"] = map[string]map[string]any{
		"session-c1": {
			"id": "session-c1", "tenant_id": "t1", "company_id": "c1", "status": "active", "is_active": true,
			"session_token": "must-not-be-returned", "raw_payload": map[string]any{"secret": "must-not-be-returned"},
		},
		"session-c2": {
			"id": "session-c2", "tenant_id": "t1", "company_id": "c2", "status": "active", "is_active": true,
		},
	}
	audits := &sessionAuditWriter{}
	userRepo := &stubUserRepo{}
	deps := testDeps(repo, userRepo, nil)
	deps.Audit = audits
	svc := NewServices(deps, userRepo)
	ctx := logging.WithCompanyID(tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "tenant-admin", Role: "tenant_admin",
	}), "c1")

	result, err := svc.Session.RevokeUserSessions(ctx, types.RevokeUserSessionsRequest{
		SessionIDs: []string{"session-c1", "session-c2"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Data["count"] != 2 {
		t.Fatalf("count=%v, want 2", result.Data["count"])
	}
	items := result.Data["items"].([]map[string]any)
	if _, exposed := items[0]["session_token"]; exposed {
		t.Fatal("session response exposed a persisted token")
	}
	if _, exposed := items[0]["raw_payload"]; exposed {
		t.Fatal("session response exposed internal raw payload")
	}
	for _, id := range []string{"session-c1", "session-c2"} {
		if repo.rowField("UserSession", id, "status") != "logged_out" || repo.rowField("UserSession", id, "is_active") != false {
			t.Fatalf("session %s was not closed", id)
		}
		if _, ok := repo.rowField("UserSession", id, "ended_at").(time.Time); !ok {
			t.Fatalf("session %s missing ended_at", id)
		}
	}
	if len(audits.records) != 2 || audits.records[1].tenantID != "t1" || audits.records[1].companyID != "c2" {
		t.Fatalf("audit records=%#v", audits.records)
	}
}

func TestRevokeUserSessions_IsIdempotentForEndedRows(t *testing.T) {
	repo := newStubEntityRepo()
	endedAt := time.Now().Add(-time.Hour).UTC()
	repo.data["UserSession"] = map[string]map[string]any{
		"ended": {
			"id": "ended", "tenant_id": "t1", "company_id": "c1",
			"status": "logged_out", "is_active": false, "ended_at": endedAt,
		},
	}
	userRepo := &stubUserRepo{}
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "admin", Role: "company_admin",
	})

	result, err := svc.Session.RevokeUserSessions(ctx, types.RevokeUserSessionsRequest{SessionIDs: []string{"ended"}})
	if err != nil {
		t.Fatal(err)
	}
	if result.Data["count"] != 0 || repo.rowField("UserSession", "ended", "ended_at") != endedAt {
		t.Fatalf("idempotent result=%#v ended_at=%v", result.Data, repo.rowField("UserSession", "ended", "ended_at"))
	}
}

func TestRevokeUserSessions_RequiresPermissionAndDistinctIDs(t *testing.T) {
	repo := newStubEntityRepo()
	repo.data["UserSession"] = map[string]map[string]any{
		"session": {
			"id": "session", "tenant_id": "t1", "company_id": "c1", "status": "active", "is_active": true,
		},
	}
	userRepo := &stubUserRepo{}
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)
	cashierCtx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "cashier", Role: "cashier",
	})
	if _, err := svc.Session.RevokeUserSessions(cashierCtx, types.RevokeUserSessionsRequest{SessionIDs: []string{"session"}}); err == nil {
		t.Fatal("expected accesscontrol.manage denial")
	}
	adminCtx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "admin", Role: "company_admin",
	})
	if _, err := svc.Session.RevokeUserSessions(adminCtx, types.RevokeUserSessionsRequest{
		SessionIDs: []string{"session", "session"},
	}); err == nil {
		t.Fatal("expected duplicate IDs to be rejected")
	}
}

func TestRevokeUserSessions_RevokesRefreshTokensAndRetriesAfterFailure(t *testing.T) {
	repo := newStubEntityRepo()
	repo.data["UserSession"] = map[string]map[string]any{
		"live": {
			"id": "live", "tenant_id": "t1", "company_id": "c1", "status": "active", "is_active": true,
			"raw_payload": map[string]any{"auth_user_id": "auth-1", "sid": "fam-1"},
		},
		"ended": {
			"id": "ended", "tenant_id": "t1", "company_id": "c1", "status": "logged_out", "is_active": false,
			"ended_at": time.Now().UTC(), "raw_payload": map[string]any{"auth_user_id": "auth-2", "sid": "fam-2"},
		},
	}
	refresh := newStubRefreshStore(nil)
	refresh.revokeErr = errors.New("refresh store unavailable")
	userRepo := &stubUserRepo{}
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo, WithRefreshStore(refresh))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "admin", Role: "company_admin",
	})
	req := types.RevokeUserSessionsRequest{SessionIDs: []string{"live", "ended"}}
	if _, err := svc.Session.RevokeUserSessions(ctx, req); err == nil {
		t.Fatal("expected the credential revoke to fail the request")
	}
	if repo.rowField("UserSession", "live", "status") != "logged_out" {
		t.Fatal("sessions must be closed even when the token revoke fails")
	}
	refresh.revokeErr = nil
	if _, err := svc.Session.RevokeUserSessions(ctx, req); err != nil {
		t.Fatal(err)
	}
	seen := map[string]int{}
	for _, id := range refresh.revokedFamilies {
		seen[id]++
	}
	if seen["fam-1"] == 0 || seen["fam-2"] == 0 {
		t.Fatalf("revoked sign-ins = %#v", refresh.revokedFamilies)
	}
	// Only the chosen sessions end: the users' other sign-ins stay.
	if len(refresh.revokedUsers) != 0 {
		t.Fatalf("terminating a session revoked every session of %v", refresh.revokedUsers)
	}
}

// A row that names no sign-in cannot be ended alone: its user is signed out
// everywhere rather than left signed in behind a row marked logged out.
func TestRevokeUserSessions_RowWithoutSignInRevokesTheUser(t *testing.T) {
	repo := newStubEntityRepo()
	repo.data["UserSession"] = map[string]map[string]any{
		"unnamed": {
			"id": "unnamed", "tenant_id": "t1", "company_id": "c1", "status": "active", "is_active": true,
			"raw_payload": map[string]any{"auth_user_id": "auth-9"},
		},
	}
	refresh := newStubRefreshStore(nil)
	userRepo := &stubUserRepo{}
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo, WithRefreshStore(refresh))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "admin", Role: "tenant_admin"})
	if _, err := svc.Session.RevokeUserSessions(ctx, types.RevokeUserSessionsRequest{SessionIDs: []string{"unnamed"}}); err != nil {
		t.Fatal(err)
	}
	if len(refresh.revokedUsers) != 1 || refresh.revokedUsers[0] != "auth-9" {
		t.Fatalf("revoked users = %v, want auth-9", refresh.revokedUsers)
	}
}

func TestRevokeUserSessions_AnyoneMayEndTheirOwnSession(t *testing.T) {
	repo := newStubEntityRepo()
	repo.data["UserSession"] = map[string]map[string]any{
		"mine": {
			"id": "mine", "tenant_id": "t1", "company_id": "c1", "status": "active", "is_active": true,
			"raw_payload": map[string]any{"auth_user_id": "cashier", "sid": "fam-mine"},
		},
		"theirs": {
			"id": "theirs", "tenant_id": "t1", "company_id": "c1", "status": "active", "is_active": true,
			"raw_payload": map[string]any{"auth_user_id": "someone", "sid": "fam-theirs"},
		},
	}
	refresh := newStubRefreshStore(nil)
	userRepo := &stubUserRepo{}
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo, WithRefreshStore(refresh))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "cashier", Role: "cashier"})
	if _, err := svc.Session.RevokeUserSessions(ctx, types.RevokeUserSessionsRequest{SessionIDs: []string{"theirs"}}); err == nil {
		t.Fatal("a cashier ended another user's session")
	}
	if _, err := svc.Session.RevokeUserSessions(ctx, types.RevokeUserSessionsRequest{SessionIDs: []string{"mine"}}); err != nil {
		t.Fatalf("ending your own session: %v", err)
	}
	if repo.rowField("UserSession", "mine", "status") != "logged_out" || len(refresh.revokedFamilies) != 1 || refresh.revokedFamilies[0] != "fam-mine" {
		t.Fatalf("own session not ended: status=%v families=%v", repo.rowField("UserSession", "mine", "status"), refresh.revokedFamilies)
	}
}

// The own-sessions list shows each live sign-in once, marks the caller's, and
// closes a sign-in whose refresh tokens are gone instead of listing it active.
func TestMySessions_ListsLiveSignInsAndClosesEndedOnes(t *testing.T) {
	ownRow := func(id, sid string) map[string]any {
		payload := map[string]any{"auth_user_id": "user-1"}
		if sid != "" {
			payload["sid"] = sid
		}
		return map[string]any{
			"id": id, "tenant_id": "t1", "company_id": "c1", "status": "active", "is_active": true,
			"raw_payload": payload, "raw_payload->>'auth_user_id'": "user-1",
		}
	}
	repo := newStubEntityRepo()
	repo.data["UserSession"] = map[string]map[string]any{
		"sess-fam-here":  ownRow("sess-fam-here", "fam-here"),
		"sess-fam-other": ownRow("sess-fam-other", "fam-other"),
		"sess-fam-gone":  ownRow("sess-fam-gone", "fam-gone"),
		"legacy":         ownRow("legacy", ""),
	}
	refresh := newStubRefreshStore(nil)
	for _, fam := range []string{"fam-here", "fam-other"} {
		if err := refresh.Store(context.Background(), "token-"+fam, platformauth.RefreshTokenRecord{
			FamilyID: fam, UserID: "user-1", TenantID: "t1", FamilyStartedAt: time.Now(), ExpiresAt: time.Now().Add(time.Hour),
		}); err != nil {
			t.Fatal(err)
		}
	}
	userRepo := &stubUserRepo{}
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo, WithRefreshStore(refresh))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "user-1", Role: "viewer"})
	ctx = context.WithValue(ctx, platformauth.ClaimsContextKey, &platformauth.Claims{UserID: "user-1", SessionID: "fam-here"})

	res, err := svc.Session.MySessions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	items, _ := res.Data["items"].([]map[string]any)
	current := map[string]bool{}
	for _, item := range items {
		current[item["id"].(string)] = item["current"].(bool)
	}
	if len(current) != 2 || !current["sess-fam-here"] || current["sess-fam-other"] {
		t.Fatalf("listed sessions = %v, want the two live sign-ins with this one current", current)
	}
	if got := repo.rowField("UserSession", "sess-fam-gone", "status"); got != "expired" {
		t.Fatalf("ended sign-in status = %v, want expired", got)
	}
}
