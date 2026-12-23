//go:build integration

package http_test

import (
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	ticketsmodule "github.com/LinearBits/linear-erp/internal/modules/tickets"
	"github.com/LinearBits/linear-erp/internal/platform/email"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func ticketsWorld(t *testing.T) *commsWorld {
	return newCommsWorld(t, func(d pluginkit.ServiceDeps) pluginkit.Module { return ticketsmodule.NewModule(d) })
}

func (w *commsWorld) ticket(fields map[string]any) string {
	w.t.Helper()
	body := map[string]any{"subject": "Till drawer jams"}
	for k, v := range fields {
		body[k] = v
	}
	return w.must(http.MethodPost, "/entities/Ticket", body)["id"].(string)
}

func (w *commsWorld) comment(ticketID, body string, internal bool) map[string]any {
	w.t.Helper()
	return w.must(http.MethodPost, "/entities/TicketComment", map[string]any{"ticket_id": ticketID, "body": body, "internal": internal})
}

func (w *commsWorld) replyState(id string) string {
	return w.text(`SELECT email_status || '|' || email_to || '|' || email_error || '|' || (email_sent_at IS NOT NULL) FROM ticket_comments WHERE id = $1`, id)
}

func TestTicketReplyReachesTheCustomerOnce(t *testing.T) {
	w := ticketsWorld(t)
	w.exec(`UPDATE companies SET email = 'help@nile.example.com', phone = '555 0100' WHERE id = $1`, w.companyID)
	id := w.ticket(map[string]any{"contact_email": " mona@example.com "})

	if target := w.call("getTicketReplyTarget", map[string]any{"ticket_id": id}); target["to"] != "mona@example.com" || target["emails"] != true {
		t.Fatalf("target = %v", target)
	}
	reply := w.comment(id, "We ordered the part.\n<b>Friday</b>", false)
	replyID := reply["id"].(string)
	if got := w.replyState(replyID); got != "queued|mona@example.com||false" {
		t.Fatalf("before the send: %s", got)
	}
	// Two workers at once, and again later: one mail.
	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() { _, _ = w.deps.Mail.DeliverDue(w.ctx) })
	}
	wg.Wait()
	w.now = w.now.Add(time.Hour)
	w.deliver()
	sent := w.box.Sent()
	if len(sent) != 1 {
		t.Fatalf("sent %d mails, want 1", len(sent))
	}
	m := sent[0]
	if m.To[0] != "mona@example.com" || m.ReplyTo != "help@nile.example.com" || m.FromName != "Nile Repairs" ||
		m.Subject != "Re: Till drawer jams (TKT-000001)" || !strings.Contains(m.Text, "We ordered the part.\n<b>Friday</b>") ||
		!strings.Contains(m.HTML, "&lt;b&gt;Friday&lt;/b&gt;") {
		t.Fatalf("mail = %+v", m)
	}
	if got := w.replyState(replyID); got != "sent|mona@example.com||true" {
		t.Fatalf("after the send: %s", got)
	}
	if body := w.refuse(http.MethodPost, "/functions/resendTicketReply", map[string]any{"id": replyID}); !strings.Contains(body, "already sent") {
		t.Fatalf("resend of a sent reply: %s", body)
	}
	if body := w.refuse(http.MethodPut, "/entities/TicketComment/"+replyID, map[string]any{"body": "Monday instead"}); !strings.Contains(body, "emailed") {
		t.Fatalf("rewording a sent reply: %s", body)
	}
}

// Internal notes never leave: not when written, not by a flag the client sends,
// not by turning one into a reply, and not by the resend function.
func TestInternalNotesNeverLeave(t *testing.T) {
	w := ticketsWorld(t)
	id := w.ticket(map[string]any{"contact_email": "mona@example.com"})
	rec := w.must(http.MethodPost, "/entities/TicketComment", map[string]any{
		"ticket_id": id, "body": "She is a difficult customer", "internal": true,
		"email_status": "queued", "email_to": "mona@example.com", "author_role": "reporter",
	})
	noteID := rec["id"].(string)
	if got := w.replyState(noteID); got != "|||false" {
		t.Fatalf("note state = %s", got)
	}
	if role := w.text(`SELECT author_role FROM ticket_comments WHERE id = $1`, noteID); role != "operator" {
		t.Fatalf("author_role = %s: a client wrote in the customer's name", role)
	}
	w.refuse(http.MethodPut, "/entities/TicketComment/"+noteID, map[string]any{"internal": false})
	w.refuse(http.MethodPost, "/functions/resendTicketReply", map[string]any{"id": noteID})
	w.deliver()
	if n := len(w.box.Sent()); n != 0 {
		t.Fatalf("%d mails left for a note", n)
	}
	if n := w.text(`SELECT count(*)::text FROM outbound_emails WHERE company_id = $1`, w.companyID); n != "0" {
		t.Fatalf("%s mails are queued for a note", n)
	}
	if got := w.text(`SELECT first_response_at::text FROM tickets WHERE id = $1`, id); got != "" {
		t.Fatalf("a note counted as the first response: %s", got)
	}
}

func TestFirstResponseIsRecordedOnce(t *testing.T) {
	w := ticketsWorld(t)
	id := w.ticket(map[string]any{"contact_email": "mona@example.com", "first_response_at": "2020-01-01T00:00:00Z", "reply_count": 9})
	state := `SELECT (first_response_at IS NOT NULL) || '|' || reply_count || '|' || last_reply_role FROM tickets WHERE id = $1`
	if got := w.text(state, id); got != "false|0|" {
		t.Fatalf("a client wrote the reply figures: %s", got)
	}
	before := w.text(`SELECT updated_at::text FROM tickets WHERE id = $1`, id)
	w.comment(id, "Looking into it", true)
	first := w.comment(id, "We are on it", false)
	at := w.text(`SELECT first_response_at::text FROM tickets WHERE id = $1`, id)
	if want := w.text(`SELECT created_at::text FROM ticket_comments WHERE id = $1`, first["id"]); at == "" || at != want {
		t.Fatalf("first response %q, want the reply's time %q", at, want)
	}
	w.comment(id, "Fixed", false)
	if again := w.text(`SELECT first_response_at::text FROM tickets WHERE id = $1`, id); again != at {
		t.Fatalf("the second reply moved the first response from %s to %s", at, again)
	}
	if got := w.text(state, id); got != "true|2|operator" {
		t.Fatalf("figures = %s", got)
	}
	if after := w.text(`SELECT updated_at::text FROM tickets WHERE id = $1`, id); after != before {
		t.Fatal("a reply changed the ticket's edit time, so an open edit form would be refused")
	}
}

func TestReplyWithoutAnAddressOrMailServerSaysSo(t *testing.T) {
	w := ticketsWorld(t)
	customer := uuid.NewString()
	w.exec(`INSERT INTO customers (id, tenant_id, company_id, full_name) VALUES ($1, $2, $3, 'Mona')`, customer, w.tenantID, w.companyID)
	id := w.ticket(map[string]any{"customer_id": customer})
	reply := w.comment(id, "Hello", false)["id"].(string)
	if got := w.replyState(reply); !strings.HasPrefix(got, "not_sent||There is no email address") {
		t.Fatalf("state = %s", got)
	}
	w.refuse(http.MethodPost, "/functions/resendTicketReply", map[string]any{"id": reply})

	// The address is added to the customer later: the reply can be sent then.
	w.exec(`UPDATE customers SET email = 'mona@example.com' WHERE id = $1`, customer)
	if out := w.call("resendTicketReply", map[string]any{"id": reply}); out["email_status"] != "queued" || out["email_to"] != "mona@example.com" {
		t.Fatalf("resend = %v", out)
	}
	w.refuse(http.MethodPost, "/functions/resendTicketReply", map[string]any{"id": reply})
	w.deliver()
	if got := w.replyState(reply); got != "sent|mona@example.com||true" || len(w.box.Sent()) != 1 {
		t.Fatalf("state = %s, sent = %d", got, len(w.box.Sent()))
	}

	w.box.Off(true)
	offline := w.comment(id, "Second", false)["id"].(string)
	if got := w.replyState(offline); !strings.HasPrefix(got, "not_sent|mona@example.com|Email is not set up") {
		t.Fatalf("state = %s", got)
	}
}

func TestRefusedReplyIsShownAndSentAgain(t *testing.T) {
	w := ticketsWorld(t)
	id := w.ticket(map[string]any{"contact_email": "typo@example.com"})
	w.box.Fail(func(email.Message) error { return email.Permanent(errors.New("550 no such mailbox")) })
	reply := w.comment(id, "Hello", false)["id"].(string)
	w.deliver()
	if got := w.replyState(reply); !strings.HasPrefix(got, "failed|typo@example.com|The mail server refused") || strings.Contains(got, "550") {
		t.Fatalf("state = %s", got)
	}
	w.box.Fail(nil)
	w.must(http.MethodPut, "/entities/Ticket/"+id, map[string]any{"contact_email": "mona@example.com"})
	w.must(http.MethodPut, "/entities/TicketComment/"+reply, map[string]any{"body": "Hello Mona"})
	// Pressed twice at once: one mail.
	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() { w.send(http.MethodPost, "/functions/resendTicketReply", map[string]any{"id": reply}) })
	}
	wg.Wait()
	w.deliver()
	if got := w.replyState(reply); got != "sent|mona@example.com||true" || len(w.box.Sent()) != 1 {
		t.Fatalf("state = %s, sent = %d", got, len(w.box.Sent()))
	}
	if m := w.box.Sent()[0]; !strings.Contains(m.Text, "Hello Mona") || !strings.Contains(m.HTML, "Hello Mona") {
		t.Fatalf("the reply was corrected and the old words went: %s", m.Text)
	}
	w.refuse(http.MethodPut, "/entities/Ticket/"+id, map[string]any{"contact_email": "not an address"})
}

func TestReplyArchivedBeforeItLeavesIsNotSent(t *testing.T) {
	w := ticketsWorld(t)
	id := w.ticket(map[string]any{"contact_email": "mona@example.com"})
	reply := w.comment(id, "Wrong customer", false)["id"].(string)
	w.must(http.MethodPut, "/entities/TicketComment/"+reply, map[string]any{"status": "archived"})
	w.deliver()
	if got := w.replyState(reply); !strings.HasPrefix(got, "not_sent|") || len(w.box.Sent()) != 0 {
		t.Fatalf("state = %s, sent = %d", got, len(w.box.Sent()))
	}
}

// A support or product feedback ticket is answered by the host app; another
// company cannot read a reply's address or send it.
func TestReplyMailStaysWithinItsCompanyAndOrigin(t *testing.T) {
	w := ticketsWorld(t)
	id := w.ticket(map[string]any{"contact_email": "mona@example.com"})
	w.box.Fail(func(email.Message) error { return email.Permanent(errors.New("refused")) })
	reply := w.comment(id, "Hello", false)["id"].(string)
	w.deliver()
	w.box.Fail(nil)

	other := uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(w.ctx, t, w.db, w.tenantID, other, "IT Comms", "Other Shop")
	for _, call := range []struct {
		fn   string
		body map[string]any
	}{{"resendTicketReply", map[string]any{"id": reply}}, {"getTicketReplyTarget", map[string]any{"ticket_id": id}}} {
		rec := w.sendAs("it-other", other, http.MethodPost, "/functions/"+call.fn, call.body)
		if rec.Code < 400 || strings.Contains(rec.Body.String(), "mona@example.com") {
			t.Fatalf("%s from another company: %d %s", call.fn, rec.Code, rec.Body.String())
		}
	}

	w.exec(`UPDATE tickets SET ticket_origin = 'support' WHERE id = $1`, id)
	hosted := w.comment(id, "Answered elsewhere", false)["id"].(string)
	w.deliver()
	if got := w.replyState(hosted); !strings.HasPrefix(got, "not_sent||This ticket is answered from") || len(w.box.Sent()) != 0 {
		t.Fatalf("state = %s, sent = %d", got, len(w.box.Sent()))
	}
}
