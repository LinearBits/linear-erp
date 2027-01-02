package service

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func commentService(t *testing.T) *Service {
	t.Helper()
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Ticket",
		map[string]any{"id": "t-open", "subject": "Login", "status": "open"},
		map[string]any{"id": "t-closed", "subject": "Refund", "status": "closed"},
	)
	repo.Seed("TicketComment", map[string]any{
		"id": "c-1", "ticket_id": "t-open", "body": "We are on it", "internal": false,
		"author_id": "u-author", "status": "active",
	})
	return New(depstest.New(crud.NewCRUDPort(repo)))
}

func asUser(id string) context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: id})
}

// A closed ticket takes no more replies or notes, as the ticket page says.
func TestNormalizeNewTicketCommentRefusesClosedTicket(t *testing.T) {
	svc := commentService(t)
	for ticket, wantErr := range map[string]string{
		"t-open": "", "t-closed": "closed", "t-missing": "not found",
	} {
		data := map[string]any{"ticket_id": ticket, "body": "Any news?"}
		err := svc.NormalizeNewTicketComment(asUser("u-1"), data)
		if wantErr == "" {
			if err != nil || data["author_id"] != "u-1" {
				t.Fatalf("%s: err=%v data=%#v", ticket, err, data)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), wantErr) {
			t.Fatalf("%s: err = %v, want %q", ticket, err, wantErr)
		}
	}
}

// With no signed-in user the comment names no author, never the one sent.
func TestNormalizeTicketCommentCreateDropsClientAuthor(t *testing.T) {
	data := map[string]any{"ticket_id": "t-open", "body": "Hi", "author_id": "u-someone-else"}
	if err := NormalizeTicketCommentCreate(context.Background(), data); err != nil {
		t.Fatal(err)
	}
	if _, ok := data["author_id"]; ok {
		t.Fatalf("author_id kept: %#v", data)
	}
}

// Only the author rewrites a comment or changes who sees it; a comment stays
// on its ticket; anyone with edit may archive it, and the edit form's echo of
// the stored values is not a change.
func TestNormalizeTicketCommentChange(t *testing.T) {
	svc := commentService(t)
	for _, tc := range []struct {
		name    string
		user    string
		patch   map[string]any
		wantErr string
	}{
		{"author rewrites", "u-author", map[string]any{"body": "Fixed now"}, ""},
		{"other rewrites", "u-other", map[string]any{"body": "Fixed now"}, "only the author"},
		{"other makes it a note", "u-other", map[string]any{"internal": true}, "only the author"},
		{"other archives with echo", "u-other", map[string]any{
			"ticket_id": "t-open", "body": " We are on it ", "internal": false, "status": "archived",
		}, ""},
		{"moved to another ticket", "u-author", map[string]any{"ticket_id": "t-closed"}, "stays on the ticket"},
		{"no user", "", map[string]any{"body": "Edited"}, "only the author"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := svc.NormalizeTicketCommentChange(asUser(tc.user), "c-1", tc.patch)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if _, ok := tc.patch["ticket_id"]; ok {
					t.Fatalf("unchanged ticket_id left in patch: %#v", tc.patch)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("err = %v, want %q", err, tc.wantErr)
			}
		})
	}
}

// opened_at never falls after the time the ticket was logged, so an edit
// cannot restart its service clocks; an earlier time stands.
func TestClampOpenedAt(t *testing.T) {
	logged := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		opened any
		want   any
	}{
		{"2026-12-01T13:30:00Z", "2026-12-01T09:00:00Z"},
		{"2026-12-01T10:30:00+02:00", "2026-12-01T10:30:00+02:00"},
		{"2026-11-30T18:00:00Z", "2026-11-30T18:00:00Z"},
		{nil, nil},
	} {
		data := map[string]any{"created_at": logged, "opened_at": tc.opened}
		if err := OpenedAtBeforeUpdate(context.Background(), "t-1", data); err != nil {
			t.Fatal(err)
		}
		if data["opened_at"] != tc.want {
			t.Fatalf("opened %v: got %v, want %v", tc.opened, data["opened_at"], tc.want)
		}
	}
}

// Closing a resolved ticket keeps how it was resolved and adds the closing
// note after it.
func TestCloseTicketKeepsResolution(t *testing.T) {
	deps, repo := depstest.Stored(t, "Ticket", map[string]any{
		"id": "t-1", "subject": "Till", "status": "resolved", "resolved_at": "2026-12-01T09:00:00Z",
		"resolution": "Replaced the card reader",
	})
	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(deps))
	raw, _ := json.Marshal(closeTicketPayload{ID: "t-1", Resolution: "Customer confirmed it works"})
	if _, err := reg.Dispatch(context.Background(), "closeTicket", raw); err != nil {
		t.Fatalf("close: %v", err)
	}
	row, _ := repo.Get(context.Background(), "Ticket", "t-1")
	if row["resolution"] != "Replaced the card reader\n\nCustomer confirmed it works" {
		t.Fatalf("resolution = %q", row["resolution"])
	}
}

func TestNormalizeNewTicketCommentRefusesArchivedAndVoidedTicket(t *testing.T) {
	svc := commentService(t)
	deps, repo := depstest.Stored(t, "Ticket",
		map[string]any{"id": "t-arch", "subject": "Archived", "status": "open", "archived": true},
		map[string]any{"id": "t-void", "subject": "Voided", "status": "voided", "voided": true},
	)
	_ = repo
	svc = New(deps)
	for _, id := range []string{"t-arch", "t-void"} {
		err := svc.NormalizeNewTicketComment(asUser("u-1"), map[string]any{"ticket_id": id, "body": "Follow up"})
		if err == nil {
			t.Fatalf("%s: expected error commenting on archived/voided ticket", id)
		}
	}
}

func TestSyncReplyOnCommentHooksIgnoreNilDB(t *testing.T) {
	svc := commentService(t)
	if err := svc.SyncReplyOnCommentUpdate(asUser("u-1"), "c-1", map[string]any{"internal": true}); err != nil {
		t.Fatalf("SyncReplyOnCommentUpdate nil DB: %v", err)
	}
	if err := svc.SyncReplyOnCommentLifecycle(asUser("u-1"), "c-1", "archive", map[string]any{"ticket_id": "t-open"}); err != nil {
		t.Fatalf("SyncReplyOnCommentLifecycle nil DB: %v", err)
	}
}

func TestOpenedAtBeforeUpdateRespectsOwnRuleOnly(t *testing.T) {
	logged := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	deps, repo := depstest.Stored(t, "Ticket",
		map[string]any{
			"id": "t-plat", "status": "open", "priority": "normal", "subject": "Receipt",
			"opened_at": logged.Format(time.RFC3339),
			"raw_payload": map[string]any{
				"sla_policy": map[string]any{"first_response_hours": 12.0, "first_response_due_at": "2026-12-16T21:00:00Z"},
			},
		},
		map[string]any{
			"id": "t-own", "status": "open", "priority": "normal", "subject": "Own",
			"opened_at": logged.Format(time.RFC3339),
			"raw_payload": map[string]any{
				"sla_policy": map[string]any{"own_rule": true, "first_response_hours": 24.0, "first_response_due_at": "2026-12-17T09:00:00Z"},
			},
		},
	)
	_ = repo
	svc := New(deps)
	publishSLA(t, "platform", byUrgency)

	platData := map[string]any{
		"id": "t-plat", "created_at": logged, "opened_at": "2026-12-16T08:00:00Z", "priority": "normal",
		"raw_payload": map[string]any{"sla_policy": map[string]any{"first_response_hours": 12.0, "first_response_due_at": "2026-12-16T21:00:00Z"}},
	}
	if err := svc.OpenedAtBeforeUpdate(context.Background(), "t-plat", platData); err != nil {
		t.Fatal(err)
	}
	platSLA := platData["raw_payload"].(map[string]any)["sla_policy"].(map[string]any)
	if platSLA["first_response_due_at"] != "2026-12-16T21:00:00Z" {
		t.Fatalf("expected non-own-rule SLA target unchanged, got %+v", platSLA)
	}

	publishSLA(t, "company", byUrgency)
	ownData := map[string]any{
		"id": "t-own", "created_at": logged, "opened_at": "2026-12-16T08:00:00Z", "priority": "urgent",
		"raw_payload": map[string]any{"sla_policy": map[string]any{"own_rule": true}},
	}
	if err := svc.OpenedAtBeforeUpdate(context.Background(), "t-own", ownData); err != nil {
		t.Fatal(err)
	}
	ownSLA := ownData["raw_payload"].(map[string]any)["sla_policy"].(map[string]any)
	if ownSLA["resolution_due_at"] != "2026-12-16T12:00:00Z" || ownSLA["own_rule"] != true {
		t.Fatalf("expected own-rule SLA targets recomputed on opened_at change, got %+v", ownSLA)
	}
	_ = crud.NewCRUDPort(repo)
}

