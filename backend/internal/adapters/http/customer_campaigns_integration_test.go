//go:build integration

package http_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/quotedprintable"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/platform/companymail"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/mailbox"
)

// campaignApp is a company with its own mail server, on this machine, and a
// segment of everybody who never bought.
type campaignApp struct {
	*segmentApp
	server  *mailbox.Server
	public  http.Handler
	segment string
	bossID  string
}

func newCampaignApp(t *testing.T) *campaignApp {
	t.Helper()
	t.Setenv("ALLOW_PRIVATE_IPS", "true")
	s := newSegmentApp(t)
	s.exec(`DELETE FROM outbound_emails`)
	s.exec(`DELETE FROM workspace_members WHERE email = 'boss@nile.example'`)
	bossID := uuid.NewString()
	s.exec(`INSERT INTO workspace_members (id, tenant_id, email, full_name, password_hash, status) VALUES ($1, $2, 'boss@nile.example', 'Boss', 'x', 'active')`, bossID, s.tenantID)
	t.Cleanup(func() { s.exec(`DELETE FROM workspace_members WHERE id = $1`, bossID) })
	c := &campaignApp{segmentApp: s, server: mailbox.Serve(t, "secret"), bossID: bossID}
	open := chi.NewRouter()
	s.module.RegisterPublicRoutes(open)
	c.public = open
	c.segment = s.segment("EVERYBODY")
	s.rules(c.segment, "all", map[string]any{"field": "last_purchase", "op": "never"})
	return c
}

func (c *campaignApp) manager() tenant.Scope { return c.scope(c.bossID, "manager") }

func (c *campaignApp) boss(fn string, payload map[string]any) map[string]any {
	c.t.Helper()
	code, out := c.call(c.manager(), fn, payload)
	require.Equal(c.t, http.StatusOK, code, "%s: %v", fn, out)
	return out
}

func (c *campaignApp) refused(want int, fn string, payload map[string]any) string {
	c.t.Helper()
	code, out := c.call(c.manager(), fn, payload)
	require.Equal(c.t, want, code, "%s: %v", fn, out)
	return answers(c.t, out, nil)
}

func (c *campaignApp) ownMail(perDay int) {
	c.t.Helper()
	_, err := c.deps.CompanyMail.Save(c.as(c.manager()), "Nile", companymail.Change{
		Host: "127.0.0.1", Port: c.server.Port, Username: "nile", Password: "secret", From: "offers@nile.example", CampaignPerDay: perDay,
	})
	require.NoError(c.t, err)
}

// reader is a customer with an address who said yes or no to marketing.
func (c *campaignApp) reader(name, email string, agreed bool) string {
	c.t.Helper()
	id := c.shopper(name, "")
	c.exec(`UPDATE customers SET email = $2, consent_marketing = $3 WHERE id = $1`, id, email, agreed)
	c.exec(`INSERT INTO customer_consents (tenant_id, company_id, customer_id, kind, granted, source) VALUES ($1, $2, $3, 'marketing', $4, 'paper')`, c.tenantID, c.companyID, id, agreed)
	return id
}

func (c *campaignApp) campaign(fields map[string]any) string {
	c.t.Helper()
	data := map[string]any{"name": "Spring", "segment_id": c.segment, "subject": "Spring for {name}", "message": "Dear {name},\n<b>new</b> offers."}
	for k, v := range fields {
		data[k] = v
	}
	row, err := c.records.Create(c.as(c.manager()), "CustomerCampaign", data)
	require.NoError(c.t, err)
	return row["id"].(string)
}

// tick runs the job and then the mail worker once.
func (c *campaignApp) tick() {
	c.t.Helper()
	require.NoError(c.t, c.module.Campaigns().SendDue(c.ctx))
	_, err := c.deps.Mail.DeliverDue(c.ctx)
	require.NoError(c.t, err)
}

func (c *campaignApp) state(campaign string) string {
	c.t.Helper()
	return c.text(`SELECT concat_ws('|', status, people_count, sent_count, waiting_for) FROM customer_campaigns WHERE id = $1`, campaign)
}

// to lists the campaign mails the server took for address.
func (c *campaignApp) to(address string) []mailbox.Received {
	var out []mailbox.Received
	for _, m := range c.server.Received() {
		if m.To == address && !strings.Contains(m.Data, "Test of your mail server") {
			out = append(out, m)
		}
	}
	return out
}

func (c *campaignApp) post(path, body string) (int, map[string]any) {
	c.t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body))
	c.public.ServeHTTP(rec, req.WithContext(c.ctx))
	var out map[string]any
	require.NoError(c.t, json.Unmarshal(rec.Body.Bytes(), &out), rec.Body.String())
	if page, ok := out["data"].(map[string]any); ok {
		return rec.Code, page
	}
	return rec.Code, out
}

func body(t *testing.T, m mailbox.Received) string {
	t.Helper()
	raw, err := io.ReadAll(quotedprintable.NewReader(strings.NewReader(m.Data)))
	require.NoError(t, err)
	return string(raw)
}

var stopLink = regexp.MustCompile(`https://nile\.example/erp/stop-emails#([A-Za-z0-9_-]{43})`)

// Only people who said yes get the mail, each address once, and only once the
// company sends from its own address.
func TestCampaign_GoesOnceToWhoAgreed(t *testing.T) {
	c := newCampaignApp(t)
	c.reader("Amal", "Amal@example.com", true)
	c.reader("Amal again", "amal@example.com ", true)
	c.reader("Basil", "basil@example.com", false)
	c.reader("Chris", "", true)
	c.reader("Dina", "dina@example.com", true)
	// One person with two cards who said no on the older one.
	c.reader("Emad", "emad@example.com", false)
	c.reader("Emad new", "emad@example.com", true)
	id := c.campaign(map[string]any{"button_label": "See them", "button_url": "https://nile.example/spring"})

	preview := c.boss("previewCampaign", map[string]any{"segment_id": c.segment})
	require.Equal(t, false, preview["mail_ready"])
	require.Contains(t, c.refused(http.StatusConflict, "startCampaign", map[string]any{"campaign_id": id}), "mail server")
	require.Contains(t, c.refused(http.StatusConflict, "sendCampaignTest", map[string]any{"campaign_id": id}), "mail server")

	c.ownMail(0)
	c.rules(c.segment, "all", map[string]any{"field": "last_purchase", "op": "never"})
	require.Equal(t, map[string]any{
		"members": 7.0, "will_get": 2.0, "no_consent": 3.0, "no_email": 1.0, "doubles": 1.0, "mail_ready": true, "per_day": 400.0,
	}, c.boss("previewCampaign", map[string]any{"segment_id": c.segment}))

	require.Equal(t, "boss@nile.example", c.boss("sendCampaignTest", map[string]any{"campaign_id": id})["to"])
	c.tick()
	require.Len(t, c.to("boss@nile.example"), 1)
	require.Equal(t, "draft|0|0|", c.state(id))

	// Two people press Start at once: the campaign starts once.
	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i := range codes {
		wg.Go(func() { codes[i], _ = c.call(c.manager(), "startCampaign", map[string]any{"campaign_id": id}) })
	}
	wg.Wait()
	require.ElementsMatch(t, []int{http.StatusOK, http.StatusConflict}, codes)
	require.Equal(t, "sending|2|0|", c.state(id))

	c.tick()
	c.tick()
	require.Equal(t, "sent|2|2|", c.state(id))
	require.Len(t, c.to("dina@example.com"), 1)
	require.Len(t, append(c.to("Amal@example.com"), c.to("amal@example.com")...), 1)
	for _, nobody := range []string{"basil@example.com", "emad@example.com"} {
		require.Empty(t, c.to(nobody), nobody)
	}
	mail := c.to("dina@example.com")[0]
	text := body(t, mail)
	require.Contains(t, mail.Data, `From: "Nile" <offers@nile.example>`)
	require.Contains(t, mail.Data, "List-Unsubscribe: <https://nile.example/api/v1/public/stop-emails/")
	require.Contains(t, text, "Subject: Spring for Dina")
	require.Contains(t, text, "Dear Dina,")
	require.Contains(t, text, "&lt;b&gt;new&lt;/b&gt;")
	require.Contains(t, text, `href="https://nile.example/spring"`)
	require.Regexp(t, stopLink, text)

	people := c.boss("listCampaignPeople", map[string]any{"campaign_id": id, "status": "sent"})
	require.Equal(t, 2.0, people["total"])
	_, err := c.records.Update(c.as(c.manager()), "CustomerCampaign", id, map[string]any{"subject": "Other"})
	require.ErrorContains(t, err, "has started")
}

// The link in the mail stops the next one for every card with that address,
// without signing in, and tells nothing about the reader.
func TestCampaign_TheReaderStopsIt(t *testing.T) {
	c := newCampaignApp(t)
	c.ownMail(0)
	dina := c.reader("Dina", "dina@example.com", true)
	twin := c.reader("Dina at work", "DINA@example.com", true)
	c.reader("Amal", "amal@example.com", true)
	id := c.campaign(nil)
	c.boss("startCampaign", map[string]any{"campaign_id": id})
	c.tick()
	sent := append(c.to("dina@example.com"), c.to("DINA@example.com")...)
	require.Len(t, sent, 1)
	secret := stopLink.FindStringSubmatch(body(t, sent[0]))[1]

	code, page := c.post("/stop-emails/view", `{"token":"`+secret+`"}`)
	require.Equal(t, http.StatusOK, code)
	require.Equal(t, map[string]any{"company": "Nile", "stopped": false}, page)
	require.Equal(t, "true", c.text(`SELECT consent_marketing::text FROM customers WHERE id = $1`, dina), "looking changes nothing")
	for _, bad := range []string{"", "example", strings.Repeat("x", 43)} {
		code, _ := c.post("/stop-emails", `{"token":"`+bad+`"}`)
		require.Equal(t, http.StatusNotFound, code, bad)
	}

	// The mail program's button posts a form to the address in the header.
	code, page = c.post("/stop-emails/"+secret, "List-Unsubscribe=One-Click")
	require.Equal(t, http.StatusOK, code)
	require.Equal(t, true, page["stopped"])
	code, page = c.post("/stop-emails", `{"token":"`+secret+`"}`)
	require.Equal(t, http.StatusOK, code)
	require.Equal(t, true, page["stopped"])
	for _, card := range []string{dina, twin} {
		require.Equal(t, "false|1", c.text(`SELECT c.consent_marketing::text || '|' || (SELECT count(*) FROM customer_consents k WHERE k.customer_id = c.id AND k.source = 'email' AND NOT k.granted) FROM customers c WHERE c.id = $1`, card))
	}
	require.Equal(t, 1.0, c.boss("getCampaignProgress", map[string]any{"campaign_id": id})["unsubscribed"])

	again := c.campaign(map[string]any{"name": "Summer"})
	require.Equal(t, 1.0, c.boss("startCampaign", map[string]any{"campaign_id": again})["people"].(map[string]any)["waiting"])
	c.tick()
	require.Len(t, append(c.to("dina@example.com"), c.to("DINA@example.com")...), 1, "no second mail")
	require.Len(t, c.to("amal@example.com"), 2)

	rec := httptest.NewRecorder()
	c.public.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/stop-emails/"+secret, nil))
	require.Equal(t, http.StatusSeeOther, rec.Code)
	require.Equal(t, "https://nile.example/erp/stop-emails#"+secret, rec.Header().Get("Location"))

	// The link of a workspace that is closed answers nobody.
	c.exec(`UPDATE companies SET is_active = false WHERE id = $1`, c.companyID)
	code, _ = c.post("/stop-emails/view", `{"token":"`+secret+`"}`)
	require.Equal(t, http.StatusNotFound, code)
}

// A no between writing the mail and sending it still counts, a day's limit
// holds the rest back, and a stopped campaign writes to nobody else.
func TestCampaign_WaitsAndStops(t *testing.T) {
	c := newCampaignApp(t)
	c.ownMail(2)
	for _, name := range []string{"a", "b", "c", "d"} {
		c.reader(name, name+"@example.com", true)
	}
	id := c.campaign(nil)
	c.boss("startCampaign", map[string]any{"campaign_id": id})

	require.NoError(t, c.module.Campaigns().SendDue(c.ctx))
	first := c.text(`SELECT customer_id FROM customer_campaign_people WHERE campaign_id = $1 AND status = 'queued' ORDER BY created_at, id LIMIT 1`, id)
	c.boss("recordCustomerConsent", map[string]any{"customer_id": first, "kind": "marketing", "granted": false, "source": "phone"})
	_, err := c.deps.Mail.DeliverDue(c.ctx)
	require.NoError(t, err)
	require.Equal(t, "skipped|They no longer want marketing mail.", c.text(`SELECT status || '|' || reason FROM customer_campaign_people WHERE campaign_id = $1 AND customer_id = $2`, id, first))
	require.Contains(t, c.state(id), "sending|4|1|")
	c.tick()
	require.Contains(t, c.state(id), "allow in a day is reached")
	require.Equal(t, 1.0, c.number(`SELECT count(*) FROM customer_campaign_people WHERE campaign_id = $1 AND status = 'sent'`, id))

	// The next day goes on, until the server's password no longer works.
	c.exec(`UPDATE customer_campaign_people SET queued_at = queued_at - interval '25 hours' WHERE queued_at IS NOT NULL`)
	c.server.SetPassword("other")
	c.tick()
	c.tick()
	require.Contains(t, c.state(id), "did not accept the user name and password")
	c.server.SetPassword("secret")
	c.exec(`UPDATE outbound_emails SET send_at = now() - interval '1 second' WHERE status = 'queued'`)
	c.tick()
	c.tick()
	require.Equal(t, "sent|4|3|", c.state(id))

	c.exec(`UPDATE customer_campaign_people SET queued_at = queued_at - interval '25 hours' WHERE queued_at IS NOT NULL`)
	next := c.campaign(map[string]any{"name": "Second"})
	c.boss("startCampaign", map[string]any{"campaign_id": next})
	require.NoError(t, c.module.Campaigns().SendDue(c.ctx))
	_, err = c.records.Open(c.as(c.manager()), "CustomerCampaign", next)
	require.NoError(t, err)
	require.Equal(t, "stopped", c.boss("stopCampaign", map[string]any{"campaign_id": next})["status"])
	require.Equal(t, "stopped", c.boss("stopCampaign", map[string]any{"campaign_id": next})["status"])
	before := len(c.server.Received())
	c.tick()
	require.Len(t, c.server.Received(), before, "nothing leaves after the stop")
	require.Equal(t, 3.0, c.number(`SELECT count(*) FROM customer_campaign_people WHERE campaign_id = $1 AND status = 'skipped' AND reason = 'The campaign was stopped.'`, next))
}

// Many mails settle at the same moment and each is counted.
func TestCampaign_CountsEveryMail(t *testing.T) {
	c := newCampaignApp(t)
	c.ownMail(0)
	for i := range 70 {
		c.reader(fmt.Sprintf("Reader %d", i), fmt.Sprintf("reader%d@example.com", i), true)
	}
	id := c.campaign(nil)
	c.boss("startCampaign", map[string]any{"campaign_id": id})
	c.tick()
	require.Equal(t, "sending|70|50|", c.state(id))
	c.tick()
	c.tick()
	require.Equal(t, "sent|70|70|", c.state(id))
	require.Equal(t, 70.0, c.number(`SELECT count(*) FROM customer_campaign_people WHERE campaign_id = $1 AND status = 'sent'`, id))
}

// Two cards of one person get one mail between them, whichever was written to.
func TestCampaign_SurvivesAMerge(t *testing.T) {
	c := newCampaignApp(t)
	c.ownMail(1)
	first := c.reader("Amal", "amal@example.com", true)
	second := c.reader("Amal S", "amal@work.example", true)
	id := c.campaign(nil)
	c.boss("startCampaign", map[string]any{"campaign_id": id})
	c.tick()
	wrote := c.text(`SELECT customer_id FROM customer_campaign_people WHERE campaign_id = $1 AND status = 'sent'`, id)
	keep, join := first, second
	if wrote == first {
		keep, join = second, first
	}
	c.boss("mergeCustomers", map[string]any{"keep_id": keep, "join_id": join})
	require.Equal(t, keep+"|sent", c.text(`SELECT string_agg(customer_id || '|' || status, ',') FROM customer_campaign_people WHERE campaign_id = $1`, id))
	c.tick()
	require.Equal(t, "sent", strings.Split(c.state(id), "|")[0])
	require.Len(t, append(c.to("amal@example.com"), c.to("amal@work.example")...), 1)
}

func TestCampaign_WhoMayAndWhat(t *testing.T) {
	c := newCampaignApp(t)
	c.ownMail(0)
	c.reader("Amal", "amal@example.com", true)
	id := c.campaign(nil)

	stranger := tenant.Scope{TenantID: uuid.NewString(), CompanyID: uuid.NewString(), UserID: "boss", Role: "manager"}
	for _, fn := range []string{"startCampaign", "stopCampaign", "getCampaignProgress", "sendCampaignTest", "listCampaignPeople"} {
		code, _ := c.call(stranger, fn, map[string]any{"campaign_id": id})
		require.Equal(t, http.StatusNotFound, code, fn)
		code, _ = c.call(c.scope("clerk", "cashier"), fn, map[string]any{"campaign_id": id})
		require.Equal(t, http.StatusForbidden, code, fn)
	}
	require.Contains(t, c.refused(http.StatusConflict, "stopCampaign", map[string]any{"campaign_id": id}), "not going out")

	for field, bad := range map[string]map[string]any{
		"subject":    {"subject": ""},
		"message":    {"message": " "},
		"button_url": {"button_label": "Go"},
		"segment_id": {"segment_id": nil},
	} {
		draft := c.campaign(bad)
		code, answer := c.call(c.manager(), "startCampaign", map[string]any{"campaign_id": draft})
		require.Equal(t, http.StatusUnprocessableEntity, code, field)
		require.Contains(t, mustJSON(t, answer), field)
	}
	for _, bad := range []map[string]any{{"button_url": "javascript:alert(1)"}, {"segment_id": uuid.NewString()}, {"name": " "}} {
		_, err := c.records.Create(c.as(c.manager()), "CustomerCampaign", merge(map[string]any{"name": "X"}, bad))
		require.Error(t, err, bad)
	}
	row, err := c.records.Create(c.as(c.manager()), "CustomerCampaign", map[string]any{"name": "X", "status": "sent", "sent_count": 9})
	if err == nil {
		require.Equal(t, "draft|0|0|", c.state(row["id"].(string)))
	}

	empty := c.segmentApp.segment("NOBODY")
	c.rules(empty, "all", map[string]any{"field": "spent", "op": "at_least", "value": 999999})
	require.Contains(t, c.refused(http.StatusConflict, "startCampaign", map[string]any{"campaign_id": c.campaign(map[string]any{"segment_id": empty})}), "nobody in this segment")

	c.boss("startCampaign", map[string]any{"campaign_id": id})
	require.ErrorContains(t, c.records.Delete(c.as(c.manager()), "CustomerCampaign", id), "cannot be deleted")
}

func merge(a, b map[string]any) map[string]any {
	out := map[string]any{}
	for _, m := range []map[string]any{a, b} {
		for k, v := range m {
			out[k] = v
		}
	}
	return out
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	require.NoError(t, err)
	return string(raw)
}

// Both cards of one person were written to before anybody knew they are one.
// Either mail's link still stops the next one.
func TestCampaign_EveryStopLinkWorksAfterAMerge(t *testing.T) {
	c := newCampaignApp(t)
	c.ownMail(0)
	keep := c.reader("Amal", "amal@example.com", true)
	joined := c.reader("Amal S", "amal@work.example", true)
	id := c.campaign(nil)
	c.boss("startCampaign", map[string]any{"campaign_id": id})
	c.tick()
	secret := stopLink.FindStringSubmatch(body(t, c.to("amal@work.example")[0]))[1]
	c.boss("mergeCustomers", map[string]any{"keep_id": keep, "join_id": joined})

	code, page := c.post("/stop-emails", `{"token":"`+secret+`"}`)
	require.Equal(t, http.StatusOK, code, page)
	require.Equal(t, "false", c.text(`SELECT consent_marketing::text FROM customers WHERE id = $1`, keep))
	require.Equal(t, 2.0, c.boss("getCampaignProgress", map[string]any{"campaign_id": id})["people"].(map[string]any)["sent"], "what went out does not change")
}

// The card has another address by the time its reader stops the mail. The no
// still holds for the address that was written to.
func TestCampaign_AStopCountsForTheAddressThatWasMailed(t *testing.T) {
	c := newCampaignApp(t)
	c.ownMail(0)
	c.reader("Mona", "family@example.com", true)
	c.reader("Omar", "family@example.com", true)
	c.reader("Dina", "dina@example.com", true)
	id := c.campaign(nil)
	c.boss("startCampaign", map[string]any{"campaign_id": id})
	c.tick()
	require.Len(t, c.to("family@example.com"), 1)
	c.exec(`UPDATE customers SET email = 'moved@example.com' WHERE email = 'family@example.com' AND id IN (SELECT customer_id FROM customer_campaign_people WHERE campaign_id = $1)`, id)

	secret := stopLink.FindStringSubmatch(body(t, c.to("family@example.com")[0]))[1]
	code, page := c.post("/stop-emails", `{"token":"`+secret+`"}`)
	require.Equal(t, http.StatusOK, code, page)
	next := c.campaign(nil)
	c.boss("startCampaign", map[string]any{"campaign_id": next})
	c.tick()
	require.Len(t, c.to("dina@example.com"), 2)
	require.Len(t, c.to("family@example.com"), 1)
	require.Zero(t, len(c.to("moved@example.com")))
}

// Whoever reads an address said no on a card that was joined to another since.
// A third card with that address is still not written to.
func TestCampaign_ANoOfAJoinedCardStillCounts(t *testing.T) {
	c := newCampaignApp(t)
	c.ownMail(0)
	keep := c.reader("Emad", "emad@example.com", true)
	joined := c.reader("Emad at work", "emad@work.example", false)
	c.reader("Emad's shop", "emad@work.example", true)
	c.reader("Dina", "dina@example.com", true)
	c.boss("mergeCustomers", map[string]any{"keep_id": keep, "join_id": joined})
	id := c.campaign(nil)
	c.boss("startCampaign", map[string]any{"campaign_id": id})
	c.tick()
	require.Len(t, c.to("dina@example.com"), 1)
	require.Zero(t, len(c.to("emad@work.example")))
}

// A no on another card with the same address counts while a campaign goes out
// too, before the mail is written and before it leaves.
func TestCampaign_ANoOnAnotherCardWhileItGoesOut(t *testing.T) {
	c := newCampaignApp(t)
	c.ownMail(0)
	c.reader("Dina", "dina@example.com", true)
	c.reader("Dina at work", "DINA@example.com", true)
	c.reader("Amal", "amal@example.com", true)
	c.reader("Amal at work", "amal@example.com", true)
	id := c.campaign(nil)
	c.boss("startCampaign", map[string]any{"campaign_id": id})
	other := func(address string) string {
		return c.text(`SELECT id FROM customers WHERE company_id = $1 AND lower(email) = $2
			AND id NOT IN (SELECT customer_id FROM customer_campaign_people WHERE campaign_id = $3)`, c.companyID, address, id)
	}
	no := func(address string) {
		c.boss("recordCustomerConsent", map[string]any{"customer_id": other(address), "kind": "marketing", "granted": false, "source": "phone"})
	}
	no("dina@example.com")
	require.NoError(t, c.module.Campaigns().SendDue(c.ctx))
	no("amal@example.com")
	_, err := c.deps.Mail.DeliverDue(c.ctx)
	require.NoError(t, err)
	require.Zero(t, len(c.to("dina@example.com"))+len(c.to("DINA@example.com")))
	require.Zero(t, len(c.to("amal@example.com")))
	require.Equal(t, 2.0, c.number(`SELECT count(*) FROM customer_campaign_people WHERE campaign_id = $1 AND status = 'skipped' AND reason = 'They no longer want marketing mail.'`, id))
}

// Both mails are written and neither has left when the cards are joined: one
// leaves.
func TestCampaign_OneOfTwoWrittenMailsLeavesAfterAMerge(t *testing.T) {
	c := newCampaignApp(t)
	c.ownMail(0)
	keep := c.reader("Amal", "amal@example.com", true)
	joined := c.reader("Amal S", "amal@work.example", true)
	id := c.campaign(nil)
	c.boss("startCampaign", map[string]any{"campaign_id": id})
	require.NoError(t, c.module.Campaigns().SendDue(c.ctx))
	c.boss("mergeCustomers", map[string]any{"keep_id": keep, "join_id": joined})
	c.tick()
	c.tick()
	require.Equal(t, []int{1, 0}, []int{len(c.to("amal@example.com")), len(c.to("amal@work.example"))})
	require.Equal(t, "sent|2|1|", c.state(id))
}
