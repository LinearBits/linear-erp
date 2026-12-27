//go:build integration

package http_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/pos/online"
	"github.com/LinearBits/linear-erp/internal/platform/companytext"
	"github.com/LinearBits/linear-erp/internal/platform/sms"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/textqueue"
)

// messaged is a restaurant whose mail and texts start empty: the workers serve
// every tenant.
func messaged(t *testing.T, orderTexts bool) (*restaurant, string) {
	t.Helper()
	r := newRestaurant(t)
	r.exec(`DELETE FROM outbound_emails`)
	r.exec(`DELETE FROM outbound_texts`)
	// The till fixture's company is the same in every test.
	forget := func() {
		for _, table := range []string{"text_stops", "company_text_days", "company_text_accounts"} {
			if _, err := r.db.Exec(context.Background(), `DELETE FROM `+table+` WHERE tenant_id = $1`, r.tenantID); err != nil {
				t.Error(err)
			}
		}
	}
	forget()
	t.Cleanup(forget)
	r.exec(`UPDATE companies SET timezone = 'Africa/Cairo' WHERE id = $1`, r.companyID)
	r.textAccount(orderTexts)
	return r, r.text(`SELECT name FROM companies WHERE id = $1`, r.companyID)
}

// reachable is a basket of a guest who left an email address and a phone.
func (r *restaurant) reachable(orderType, email string) map[string]any {
	r.t.Helper()
	body := r.basket(orderType, dish(r.soup, 1))
	body["email"], body["phone"] = email, "010 0123 4567"
	return body
}

func TestOnlineOrderGuestIsEmailedAndTexted(t *testing.T) {
	r, company := messaged(t, true)
	code, page, raw := r.visit("10.3.0.1", http.MethodGet, "/order-pages/"+r.link, nil)
	if code != http.StatusOK || page["emails"] != true || page["texts"] != true {
		t.Fatalf("the page: %d %s", code, raw)
	}
	order := r.place(r.reachable("takeaway", "nour@example.com"))
	if got := r.guest(order.token); got["emailed"] != true || got["texted"] != true {
		t.Fatalf("the guest sees %v", got)
	}
	link := "https://shop.example.com/erp/order/status#" + order.token
	received := "We got your order " + order.number
	r.wantMails("nour@example.com", received)
	first := r.box.To("nour@example.com")[0]
	if first.FromName != company || !strings.Contains(first.Text, link) || !strings.Contains(first.Text, "Collection") ||
		strings.Contains(first.Text+first.HTML, "Nour Private") || strings.Contains(first.Text+first.HTML, "Third floor") {
		t.Fatalf("mail = %+v", first)
	}
	// A new order is not worth a text: the guest is still on the page.
	r.wantTexts(monaPhone)

	body := r.at(order)
	body["minutes"] = 25
	r.do("acceptOnlineOrder", body)
	cairo, _ := time.LoadLocation("Africa/Cairo")
	now := r.now.In(cairo)
	readyAt := now.Add(25 * time.Minute)
	ready := readyAt.Format("15:04")
	if readyAt.Day() != now.Day() {
		ready = readyAt.Format("Mon 2 Jan, 15:04")
	}
	accepted := "Your order " + order.number + " is accepted"
	r.wantMails("nour@example.com", received, accepted)
	if m := r.box.To("nour@example.com")[1]; !strings.Contains(m.Text, "Ready about") || !strings.Contains(m.Text, ready) || !strings.Contains(m.Text, link) {
		t.Fatalf("mail = %s", m.Text)
	}
	acceptedText := company + ": Order " + order.number + " is accepted. Ready about " + ready + ". Follow it: " + link
	r.wantTexts(monaPhone, acceptedText)

	// A second till that is too late tells the guest nothing again.
	if _, err := r.ask(r.till.scoped, "acceptOnlineOrder", body); err == nil {
		t.Fatal("accepted twice")
	}
	r.do("markOnlineOrderReady", r.at(order))
	isReady := "Your order " + order.number + " is ready"
	r.wantMails("nour@example.com", received, accepted, isReady)
	readyText := company + ": Order " + order.number + " is ready to collect. Details: " + link
	r.wantTexts(monaPhone, acceptedText, readyText)

	gone := r.at(order)
	gone["reason"] = "Nobody came for it"
	r.do("declineOnlineOrder", gone)
	declined := "We cannot make your order " + order.number
	r.wantMails("nour@example.com", received, accepted, isReady, declined)
	if m := r.box.To("nour@example.com")[3]; !strings.Contains(m.Text, "Nobody came for it") {
		t.Fatalf("mail = %s", m.Text)
	}
	r.wantTexts(monaPhone, acceptedText, readyText, company+": Sorry, we cannot make order "+order.number+". Details: "+link)

	// The link is a key: no sent message keeps it.
	if kept := r.text(`SELECT concat((SELECT string_agg(text_body || html_body, '') FROM outbound_emails WHERE tenant_id = $1),
		(SELECT string_agg(body, '') FROM outbound_texts WHERE tenant_id = $1 AND kind LIKE 'online_order%')) `, r.tenantID); kept != "" {
		t.Fatalf("sent messages keep their words: %q", kept)
	}
	if sealed := r.text(`SELECT link_token_sealed FROM online_orders WHERE id = $1`, order.id); sealed == "" || strings.Contains(sealed, order.token) {
		t.Fatalf("the order's link is kept as %q", sealed)
	}
}

func TestOnlineOrderDeliveryIsToldItIsOnItsWay(t *testing.T) {
	r, company := messaged(t, true)
	order := r.place(r.reachable("delivery", "nour@example.com"))
	r.accept(order)
	r.deliver()
	r.do("markOnlineOrderReady", r.at(order))
	r.deliver()
	subjects := strings.Join(r.mailed("nour@example.com"), "\n")
	if !strings.Contains(subjects, "Your order "+order.number+" is on its way") {
		t.Fatalf("mails: %s", subjects)
	}
	texts := r.texted(monaPhone)
	if len(texts) != 2 || !strings.HasPrefix(texts[1], company+": Order "+order.number+" is on its way.") {
		t.Fatalf("texts: %q", texts)
	}

	// News that waited while the order moved on is not sent after the fact.
	late := r.place(r.reachable("delivery", "late@example.com"))
	r.accept(late)
	r.do("markOnlineOrderReady", r.at(late))
	r.wantMails("late@example.com", "Your order "+late.number+" is on its way")
	if texts := r.texted(monaPhone); len(texts) != 3 || !strings.Contains(texts[2], late.number+" is on its way") {
		t.Fatalf("texts: %q", texts)
	}
}

func TestOnlineOrderMessagesNeedAnAddressAndTheSwitch(t *testing.T) {
	r, _ := messaged(t, false)
	// No address and texts about orders off: the order is taken and nobody is told.
	quiet := r.reachable("takeaway", "")
	order := r.place(quiet)
	if got := r.guest(order.token); got["emailed"] != nil || got["texted"] != nil {
		t.Fatalf("the guest sees %v", got)
	}
	r.accept(order)
	r.deliver()
	if n := r.text(`SELECT (SELECT count(*) FROM outbound_emails WHERE tenant_id = $1) + (SELECT count(*) FROM outbound_texts WHERE tenant_id = $1 AND kind LIKE 'online_order%')`, r.tenantID); n != "0" {
		t.Fatalf("%s messages queued for a guest nobody can write to", n)
	}

	wrong := r.reachable("takeaway", "nour at example")
	if code, _, raw := r.send("10.3.1.1", wrong); code == http.StatusOK || !strings.Contains(raw, "Check your email address") {
		t.Fatalf("an address nobody can write to: %d %s", code, raw)
	}

	// With an address the guest is emailed and still not texted.
	r.exec(`UPDATE online_orders SET status = 'cancelled', finished_at = now() WHERE tenant_id = $1`, r.tenantID)
	mailed := r.place(r.reachable("takeaway", "nour@example.com"))
	r.deliver()
	r.accept(mailed)
	r.wantMails("nour@example.com", "We got your order "+mailed.number, "Your order "+mailed.number+" is accepted")
	r.wantTexts(monaPhone)
}

func TestOnlineOrderTextsHonorStop(t *testing.T) {
	r, _ := messaged(t, true)
	if err := r.deps.CompanyText.Stop(r.scope(itCommsUserID), monaPhone, companytext.StopByReply); err != nil {
		t.Fatal(err)
	}
	calls := r.twilio.Calls()
	order := r.place(r.reachable("takeaway", ""))
	r.accept(order)
	r.wantTexts(monaPhone)
	if got := r.text(`SELECT status || '/' || error FROM outbound_texts WHERE tenant_id = $1 AND kind = 'online_order_accepted'`, r.tenantID); got != textqueue.StatusFailed+"/"+sms.ReasonStopped || r.twilio.Calls() != calls {
		t.Fatalf("a stopped number: %s after %d calls", got, r.twilio.Calls()-calls)
	}
}

// Whoever orders types the address: one address is not written to without end.
func TestOnlineOrderMailCannotFillSomebodysMailbox(t *testing.T) {
	r, _ := messaged(t, false)
	for i := range 9 {
		body := r.basket("takeaway", dish(r.soup, 1))
		body["email"] = "victim@example.com"
		r.place(body)
		r.deliver()
		if i%3 == 2 {
			// The page takes three open orders a phone; these are other phones.
			r.exec(`UPDATE online_orders SET status = 'cancelled', finished_at = now() WHERE tenant_id = $1 AND status = 'new'`, r.tenantID)
		}
	}
	if n := len(r.box.To("victim@example.com")); n != 6 {
		t.Fatalf("one address got %d mails", n)
	}
}

func TestOnlineOrdersForgetTheGuestsAddressAndLink(t *testing.T) {
	r, _ := messaged(t, true)
	old, fresh := r.place(r.reachable("takeaway", "nour@example.com")), r.place(r.reachable("takeaway", "nour@example.com"))
	for _, o := range []placed{old, fresh} {
		r.accept(o)
		if _, err := r.sell(r.sale(o)); err != nil {
			t.Fatal(err)
		}
	}
	r.deliver()
	r.exec(`UPDATE online_orders SET finished_at = now() - interval '91 days' WHERE id = $1`, old.id)
	if err := online.ForgetGuests(tenant.BypassContext(r.ctx), r.app); err != nil {
		t.Fatal(err)
	}
	reach := func(o placed) string {
		return r.text(`SELECT email || '|' || (link_token_sealed <> '')::text FROM online_orders WHERE id = $1`, o.id)
	}
	if reach(old) != "|false" || reach(fresh) != "nour@example.com|true" {
		t.Fatalf("old %q, fresh %q", reach(old), reach(fresh))
	}
	// A message still waiting for a guest who was forgotten does not leave.
	r.exec(`UPDATE outbound_emails SET status = 'queued', sent_at = NULL, send_at = now(), expires_at = now() + interval '1 hour' WHERE tenant_id = $1 AND entity_id = $2`, r.tenantID, old.id)
	before := len(r.box.To("nour@example.com"))
	r.deliver()
	if after := len(r.box.To("nour@example.com")); after != before {
		t.Fatalf("%d mails left for a forgotten guest", after-before)
	}
}
