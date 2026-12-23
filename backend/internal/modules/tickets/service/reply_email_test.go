package service

import (
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// Who may still change a comment once it was emailed, and which way it may be
// turned: a note never becomes a reply, and a sent reply keeps its words.
func TestEmailedRepliesAndNotesKeepTheirKind(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	comment := func(id string, internal bool, status string) map[string]any {
		return map[string]any{"id": id, "ticket_id": "t", "body": "Hello", "internal": internal, "author_id": "u", "email_status": status, "email_error": "x"}
	}
	repo.Seed("TicketComment", comment("note", true, ""), comment("queued", false, "queued"), comment("sent", false, "sent"), comment("failed", false, "failed"))
	svc := New(depstest.New(crud.NewCRUDPort(repo)))
	for _, tc := range []struct {
		id      string
		patch   map[string]any
		wantErr string
	}{
		{"note", map[string]any{"internal": false}, "stays internal"},
		{"note", map[string]any{"body": "Better words"}, ""},
		{"queued", map[string]any{"body": "Other words"}, "was emailed"},
		{"sent", map[string]any{"internal": true}, "was emailed"},
		{"sent", map[string]any{"body": "Hello", "internal": false}, ""},
		{"sent", map[string]any{"status": "archived"}, ""},
		{"failed", map[string]any{"body": "Other words"}, ""},
	} {
		err := svc.NormalizeTicketCommentChange(asUser("u"), tc.id, tc.patch)
		if tc.wantErr == "" && err != nil || tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)) {
			t.Fatalf("%s %v: err = %v, want %q", tc.id, tc.patch, err, tc.wantErr)
		}
	}
	patch := map[string]any{"internal": true}
	if err := svc.NormalizeTicketCommentChange(asUser("u"), "failed", patch); err != nil {
		t.Fatal(err)
	}
	if patch["email_status"] != "" || patch["email_error"] != "" {
		t.Fatalf("a reply turned into a note still shows a delivery: %v", patch)
	}
}

// Without a mail queue a reply is stored with the reason it was not emailed,
// and a note carries no delivery at all.
func TestReplyWithoutAMailQueueIsStoredWithTheReason(t *testing.T) {
	svc := commentService(t)
	reply := map[string]any{"ticket_id": "t-open", "body": "Any news?"}
	if err := svc.NormalizeNewTicketComment(asUser("u"), reply); err != nil {
		t.Fatal(err)
	}
	if reply["email_status"] != "not_sent" || reply["email_error"] == "" {
		t.Fatalf("reply = %v", reply)
	}
	note := map[string]any{"ticket_id": "t-open", "body": "Watch out", "internal": true}
	if err := svc.NormalizeNewTicketComment(asUser("u"), note); err != nil {
		t.Fatal(err)
	}
	if status, _ := note["email_status"].(string); status != "" {
		t.Fatalf("note = %v", note)
	}
}

func TestNormalizeContactEmail(t *testing.T) {
	for in, want := range map[string]string{" mona@example.com ": "mona@example.com", "": "", "mona@example.com\r\nBcc: x@example.com": "refused", "nobody": "refused"} {
		data := map[string]any{"contact_email": in}
		err := normalizeContactEmail(data)
		if want == "refused" {
			if err == nil {
				t.Fatalf("%q was accepted", in)
			}
			continue
		}
		got, _ := data["contact_email"].(string)
		if err != nil || got != want {
			t.Fatalf("%q: %q, %v", in, got, err)
		}
	}
}
