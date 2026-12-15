package core

import (
	"context"
	"encoding/json"
	"sync/atomic"
	"testing"
	"time"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// revocableWorkflowSvc serves one workflow until it is taken away (deleted,
// or turned private for the caller).
type revocableWorkflowSvc struct {
	stubWorkflowCoreSvc
	gone atomic.Bool
}

func (s *revocableWorkflowSvc) GetWorkflow(context.Context, string) (*wftypes.Workflow, error) {
	if s.gone.Load() {
		return nil, apperr.NotFoundMsg("workflow not found")
	}
	return &wftypes.Workflow{ID: "wf-1", CompanyID: "c1"}, nil
}

func watchedSession(t *testing.T, svc *revocableWorkflowSvc, view func(context.Context) error, expiresAt time.Time) *wsSession {
	t.Helper()
	h := &HTTP{deps: HTTPDeps{Svc: svc, CheckViewByCtx: view}}
	s := newWSSession(nil, "alice", "s-1", "alice@example.com")
	t.Cleanup(s.close)
	go h.wsWatchAccess(context.Background(), s, "wf-1", "c1", "editor", expiresAt, 5*time.Millisecond)
	return s
}

func awaitClosed(t *testing.T, s *wsSession) {
	t.Helper()
	select {
	case <-s.done:
	case <-time.After(3 * time.Second):
		t.Fatal("the session stayed open")
	}
}

// A session authorized at the handshake is not authorized for good: once the
// caller can no longer open the workflow, or lost the right to view
// workflows, it is told why and closed, instead of going on receiving run
// updates.
func TestWSWatchAccess_ClosesASessionThatLostItsAccess(t *testing.T) {
	allow := func(context.Context) error { return nil }
	for name, revoke := range map[string]func(*revocableWorkflowSvc, *atomic.Bool){
		"workflow_not_found": func(svc *revocableWorkflowSvc, _ *atomic.Bool) { svc.gone.Store(true) },
		"permission_denied":  func(_ *revocableWorkflowSvc, denied *atomic.Bool) { denied.Store(true) },
	} {
		svc := &revocableWorkflowSvc{}
		var denied atomic.Bool
		s := watchedSession(t, svc, func(ctx context.Context) error {
			if denied.Load() {
				return apperr.Forbidden("view access required")
			}
			return allow(ctx)
		}, time.Time{})
		// While access holds, the session stays open and is sent nothing.
		time.Sleep(40 * time.Millisecond)
		if s.closed.Load() || len(s.send) != 0 {
			t.Fatalf("%s: a session with access was closed or messaged", name)
		}
		revoke(svc, &denied)
		awaitClosed(t, s)
		var refusal wsErrorMessage
		select {
		case frame := <-s.send:
			if err := json.Unmarshal(frame, &refusal); err != nil {
				t.Fatal(err)
			}
		default:
			t.Fatalf("%s: the session was closed without being told why", name)
		}
		if refusal.Type != "error" || refusal.Code != name {
			t.Fatalf("refusal = %+v, want error %s", refusal, name)
		}
	}
}

// The session ends with the sign-in it was opened with; the studio then asks
// for a new ticket, so no error is sent.
func TestWSWatchAccess_ClosesASessionWhenItsTokenExpires(t *testing.T) {
	s := watchedSession(t, &revocableWorkflowSvc{}, func(context.Context) error { return nil }, time.Now().Add(30*time.Millisecond))
	awaitClosed(t, s)
	if len(s.send) != 0 {
		t.Fatal("an expired session was sent an error; the studio would stop reconnecting")
	}
}

type atomicUserStatusChecker struct {
	active atomic.Bool
}

func (c *atomicUserStatusChecker) IsUserActive(context.Context, string, string) (bool, error) {
	return c.active.Load(), nil
}

func TestWorkflowWS_ChecksUserActiveOnHandshakeAndPeriodically(t *testing.T) {
	saved := platformauth.GetUserStatusChecker()
	t.Cleanup(func() { platformauth.SetUserStatusChecker(saved) })

	checker := &atomicUserStatusChecker{}
	checker.active.Store(false)
	platformauth.SetUserStatusChecker(checker)

	if err := workflowWSAccountActive(context.Background(), "alice", "t1"); apperr.HTTPStatus(err) != 401 {
		t.Fatalf("inactive handshake check: got %v, want 401", err)
	}

	checker.active.Store(true)
	if err := workflowWSAccountActive(context.Background(), "alice", "t1"); err != nil {
		t.Fatalf("active handshake check: %v", err)
	}

	h := &HTTP{deps: HTTPDeps{Svc: &revocableWorkflowSvc{}, CheckViewByCtx: func(context.Context) error { return nil }}}
	s := newWSSession(nil, "alice", "s-2", "alice@example.com")
	t.Cleanup(s.close)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "alice", Role: "editor"})
	go h.wsWatchAccess(ctx, s, "wf-1", "c1", "editor", time.Time{}, 5*time.Millisecond)

	time.Sleep(25 * time.Millisecond)
	if s.closed.Load() {
		t.Fatal("active user session closed prematurely")
	}
	checker.active.Store(false)
	awaitClosed(t, s)

	var refusal wsErrorMessage
	select {
	case frame := <-s.send:
		if err := json.Unmarshal(frame, &refusal); err != nil {
			t.Fatal(err)
		}
	default:
		t.Fatal("expected access_denied frame when user deactivated")
	}
	if refusal.Code != "access_denied" {
		t.Fatalf("refusal = %+v, want access_denied", refusal)
	}
}
