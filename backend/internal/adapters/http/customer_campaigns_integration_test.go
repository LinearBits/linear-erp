//go:build integration

package http_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image/gif"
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
	"github.com/LinearBits/linear-erp/internal/platform/personaldata"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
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
	require.Contains(t, text, "See them: https://nile.example/spring")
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

var (
	openImage   = regexp.MustCompile(`<img src="https://nile\.example/api/v1/public/campaign-mail/o/([A-Za-z0-9_-]{43})" width="1" height="1"`)
	countedLink = regexp.MustCompile(`href="https://nile\.example/api/v1/public/campaign-mail/l/([A-Za-z0-9_-]{22})/([A-Za-z0-9_-]{43})"`)
)

// parts are the text and the HTML of a mail.
func parts(t *testing.T, m mailbox.Received) (text, html string) {
	t.Helper()
	whole := body(t, m)
	cut := strings.Index(whole, "Content-Type: text/html")
	require.Positive(t, cut, whole)
	return whole[:cut], whole[cut:]
}

// get asks for an address of a mail as a mail program or a browser does.
func (c *campaignApp) get(path string) *httptest.ResponseRecorder {
	c.t.Helper()
	rec := httptest.NewRecorder()
	c.public.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil).WithContext(c.ctx))
	return rec
}

// read is how many readers of a campaign opened its mail and followed a link.
func (c *campaignApp) read(campaign string) string {
	c.t.Helper()
	return c.text(`SELECT concat_ws('|', opened_count, clicked_count) FROM customer_campaigns WHERE id = $1`, campaign)
}

// reader's opens, clicks and how many links they followed.
func (c *campaignApp) did(campaign, customer string) string {
	c.t.Helper()
	return c.text(`SELECT concat_ws('|', open_count, click_count, cardinality(clicked_link_ids)) FROM customer_campaign_people WHERE campaign_id = $1 AND customer_id = $2`, campaign, customer)
}

func (c *campaignApp) link(campaign, address string) string {
	c.t.Helper()
	return c.text(`SELECT concat_ws('|', link_key, people_count, click_count) FROM customer_campaign_links WHERE campaign_id = $1 AND url = $2`, campaign, address)
}

const marked = "Dear {name},\n\n**New** things at [our shop](https://nile.example/shop?a=1&b=2) and https://nile.example/blog.\n\n- <i>one</i>\n- two"

// A campaign's mail is sent with its marks as HTML, an image that tells it was
// opened and links that go through this server. Each reader counts once, and
// nothing says whether a token is known.
func TestCampaign_CountsWhoOpenedAndFollowedALink(t *testing.T) {
	c := newCampaignApp(t)
	c.ownMail(0)
	dina := c.reader("Dina", "dina@example.com", true)
	amal := c.reader("Amal", "amal@example.com", true)
	basil := c.reader("Basil", "basil@example.com", true)
	id := c.campaign(map[string]any{"message": marked, "button_label": "See them", "button_url": "https://nile.example/spring"})

	// A test and the preview show the mail and count nothing.
	c.boss("sendCampaignTest", map[string]any{"campaign_id": id})
	c.tick()
	_, test := parts(t, c.to("boss@nile.example")[0])
	require.Contains(t, test, `<strong>New</strong> things at <a href="https://nile.example/shop?a=1&amp;b=2"`)
	require.Contains(t, test, `href="https://nile.example/spring"`)
	require.NotContains(t, test, "campaign-mail")
	require.NotContains(t, test, "<img")
	preview := c.boss("previewCampaignMail", map[string]any{"campaign_id": id})
	require.Equal(t, "Spring for Customer name", preview["subject"])
	require.Equal(t, true, preview["counted"])
	shown := preview["html"].(string)
	require.Contains(t, shown, `<head><base target="_blank">`)
	require.Contains(t, shown, "Dear Customer name,")
	require.Contains(t, shown, `<li dir="auto" style="margin:0">&lt;i&gt;one&lt;/i&gt;</li>`)
	require.NotContains(t, shown, "campaign-mail")
	require.Zero(t, c.number(`SELECT count(*) FROM customer_campaign_links WHERE campaign_id = $1`, id))

	c.boss("startCampaign", map[string]any{"campaign_id": id})
	c.tick()
	c.tick()
	require.Equal(t, "sent|3|3|", c.state(id))

	text, html := parts(t, c.to("dina@example.com")[0])
	require.Contains(t, html, "Dear Dina,")
	require.Contains(t, html, "<strong>New</strong> things at <a href=")
	require.Contains(t, html, ">https://nile.example/blog</a>.")
	require.NotContains(t, html, "<i>")
	require.NotContains(t, html, `href="https://nile.example/shop`)
	require.NotContains(t, html, `href="https://nile.example/blog`)
	require.NotContains(t, html, `href="https://nile.example/spring`)
	// The text names the real addresses and counts nothing.
	require.Contains(t, text, "New things at our shop (https://nile.example/shop?a=1&b=2) and https://nile.example/blog.")
	require.Contains(t, text, "- <i>one</i>\r\n- two")
	require.Contains(t, text, "See them: https://nile.example/spring")
	require.NotContains(t, text, "campaign-mail")

	token := openImage.FindStringSubmatch(html)[1]
	links := countedLink.FindAllStringSubmatch(html, -1)
	require.Len(t, links, 3)
	for _, l := range links {
		require.Equal(t, token, l[2], "one secret names the reader")
	}
	require.NotEqual(t, token, stopLink.FindStringSubmatch(html)[1], "and it is not the one that stops the mail")
	sum := sha256.Sum256([]byte(token))
	require.Equal(t, dina, c.text(`SELECT customer_id FROM customer_campaign_people WHERE tracking_hash = $1`, hex.EncodeToString(sum[:])))
	require.Zero(t, c.number(`SELECT count(*) FROM customer_campaign_people WHERE tracking_hash = $1 OR unsubscribe_hash = $1`, token), "the secret itself is not kept")
	require.Zero(t, c.number(`SELECT count(*) FROM outbound_emails WHERE html_body LIKE '%campaign-mail%' AND kind <> 'campaign'`))

	progress := c.boss("getCampaignProgress", map[string]any{"campaign_id": id})
	require.Equal(t, true, progress["counted"])
	require.Equal(t, []any{
		map[string]any{"url": "https://nile.example/shop?a=1&b=2", "label": "our shop", "people": 0.0, "clicks": 0.0},
		map[string]any{"url": "https://nile.example/blog", "people": 0.0, "clicks": 0.0},
		map[string]any{"url": "https://nile.example/spring", "label": "See them", "people": 0.0, "clicks": 0.0},
	}, progress["links"])
	shop := strings.Split(c.link(id, "https://nile.example/shop?a=1&b=2"), "|")[0]
	spring := strings.Split(c.link(id, "https://nile.example/spring"), "|")[0]
	require.Contains(t, html, `/campaign-mail/l/`+shop+`/`+token+`" style="color:`)

	// The image: the same answer for the reader, a stranger and nonsense.
	seen := c.get("/campaign-mail/o/" + token)
	require.Equal(t, http.StatusOK, seen.Code)
	require.Equal(t, "image/gif", seen.Header().Get("Content-Type"))
	require.Contains(t, seen.Header().Get("Cache-Control"), "no-store")
	picture, err := gif.Decode(bytes.NewReader(seen.Body.Bytes()))
	require.NoError(t, err)
	require.Equal(t, 1, picture.Bounds().Dx()*picture.Bounds().Dy())
	for _, other := range []string{strings.Repeat("A", 43), "x", token + "x", shop, "%00"} {
		stranger := c.get("/campaign-mail/o/" + other)
		require.Equal(t, seen.Code, stranger.Code, other)
		require.Equal(t, seen.Body.Bytes(), stranger.Body.Bytes(), other)
		require.Equal(t, seen.Header(), stranger.Header(), other)
	}
	require.Equal(t, "1|0", c.read(id))
	c.get("/campaign-mail/o/" + token)
	require.Equal(t, "1|0", c.read(id), "a reader counts once")
	require.Equal(t, "2|0|0", c.did(id, dina))

	// A link goes where the campaign says, whatever the request adds.
	for _, extra := range []string{"", "?url=https://evil.example", "?next=//evil.example&redirect=https://evil.example"} {
		went := c.get("/campaign-mail/l/" + shop + "/" + token + extra)
		require.Equal(t, http.StatusFound, went.Code, extra)
		require.Equal(t, "https://nile.example/shop?a=1&b=2", went.Header().Get("Location"), extra)
		require.Contains(t, went.Header().Get("Cache-Control"), "no-store")
	}
	require.Equal(t, "1|1", c.read(id))
	require.Equal(t, "2|3|1", c.did(id, dina))
	require.Equal(t, shop+"|1|3", c.link(id, "https://nile.example/shop?a=1&b=2"))
	require.Equal(t, http.StatusFound, c.get("/campaign-mail/l/"+spring+"/"+token).Code)
	require.Equal(t, "1|1", c.read(id))
	require.Equal(t, "2|4|2", c.did(id, dina))
	require.Equal(t, spring+"|1|1", c.link(id, "https://nile.example/spring"))

	// Amal's mail program shows no images. A link she follows says she read it.
	_, hers := parts(t, c.to("amal@example.com")[0])
	amalToken := openImage.FindStringSubmatch(hers)[1]
	require.NotEqual(t, token, amalToken)
	require.Equal(t, "https://nile.example/spring", c.get("/campaign-mail/l/"+spring+"/"+amalToken).Header().Get("Location"))
	require.Equal(t, "2|2", c.read(id))
	require.Equal(t, "1|1|1", c.did(id, amal))
	require.Equal(t, spring+"|2|2", c.link(id, "https://nile.example/spring"))

	// A link without its reader still goes there and counts nobody; one that
	// never was says so in the words of one that is gone.
	for _, nobody := range []string{strings.Repeat("A", 43), "x"} {
		went := c.get("/campaign-mail/l/" + shop + "/" + nobody)
		require.Equal(t, http.StatusFound, went.Code)
		require.Equal(t, "https://nile.example/shop?a=1&b=2", went.Header().Get("Location"))
	}
	require.Equal(t, shop+"|1|3", c.link(id, "https://nile.example/shop?a=1&b=2"))
	gone := c.get("/campaign-mail/l/" + strings.Repeat("A", 22) + "/" + token)
	require.Equal(t, http.StatusNotFound, gone.Code)
	require.Empty(t, gone.Header().Get("Location"))
	for _, bad := range []string{"x", token, shop + "x", "https:%2F%2Fevil.example"} {
		never := c.get("/campaign-mail/l/" + bad + "/" + token)
		require.Equal(t, gone.Code, never.Code, bad)
		require.Equal(t, gone.Body.String(), never.Body.String(), bad)
		require.Empty(t, never.Header().Get("Location"), bad)
	}
	require.Equal(t, "2|2", c.read(id))

	// The link of another campaign does not count for a reader of this one.
	other := c.campaign(map[string]any{"name": "Other", "message": "See https://nile.example/other"})
	c.boss("startCampaign", map[string]any{"campaign_id": other})
	c.tick()
	c.tick()
	elsewhere := strings.Split(c.link(other, "https://nile.example/other"), "|")[0]
	require.Equal(t, "https://nile.example/other", c.get("/campaign-mail/l/"+elsewhere+"/"+token).Header().Get("Location"))
	require.Equal(t, elsewhere+"|0|0", c.link(other, "https://nile.example/other"))
	require.Equal(t, "0|0", c.read(other))
	require.Equal(t, "2|4|2", c.did(id, dina))

	people := func(read string) float64 {
		return c.boss("listCampaignPeople", map[string]any{"campaign_id": id, "read": read})["total"].(float64)
	}
	require.Equal(t, []float64{3, 2, 2, 1}, []float64{people(""), people("opened"), people("clicked"), people("unopened")})
	first := c.boss("listCampaignPeople", map[string]any{"campaign_id": id, "read": "unopened"})["people"].([]any)[0].(map[string]any)
	require.Equal(t, basil, first["customer"].(map[string]any)["id"])
	require.Equal(t, 0.0, first["opens"])
	require.Nil(t, first["opened_at"])
	clicked := c.boss("listCampaignPeople", map[string]any{"campaign_id": id, "read": "clicked", "status": "sent"})["people"].([]any)
	require.Len(t, clicked, 2)
	for _, p := range clicked {
		require.NotEmpty(t, p.(map[string]any)["opened_at"])
		require.NotEmpty(t, p.(map[string]any)["clicked_at"])
	}
	require.Contains(t, c.refused(http.StatusUnprocessableEntity, "listCampaignPeople", map[string]any{"campaign_id": id, "read": "all"}), "read")
	progress = c.boss("getCampaignProgress", map[string]any{"campaign_id": id})
	require.Equal(t, []any{2.0, 2.0}, []any{progress["opened"], progress["clicked"]})
	require.Equal(t, map[string]any{"url": "https://nile.example/spring", "label": "See them", "people": 2.0, "clicks": 2.0}, progress["links"].([]any)[2])

	// Basil stops the mail by its link, Amal says no on the phone: from then
	// on neither is counted, and their links still take them there.
	_, his := parts(t, c.to("basil@example.com")[0])
	basilToken := openImage.FindStringSubmatch(his)[1]
	code, _ := c.post("/stop-emails", `{"token":"`+stopLink.FindStringSubmatch(his)[1]+`"}`)
	require.Equal(t, http.StatusOK, code)
	c.boss("recordCustomerConsent", map[string]any{"customer_id": amal, "kind": "marketing", "granted": false, "source": "phone"})
	for _, no := range []string{basilToken, amalToken} {
		require.Equal(t, seen.Body.Bytes(), c.get("/campaign-mail/o/"+no).Body.Bytes())
		require.Equal(t, "https://nile.example/shop?a=1&b=2", c.get("/campaign-mail/l/"+shop+"/"+no).Header().Get("Location"))
	}
	require.Equal(t, "2|2", c.read(id))
	require.Equal(t, "0|0|0", c.did(id, basil))
	require.Equal(t, "1|1|1", c.did(id, amal))
	require.Equal(t, shop+"|1|3", c.link(id, "https://nile.example/shop?a=1&b=2"))

	// The image of a closed company is still an image; its links end.
	c.exec(`UPDATE companies SET is_active = false WHERE id = $1`, c.companyID)
	require.Equal(t, seen.Body.Bytes(), c.get("/campaign-mail/o/"+token).Body.Bytes())
	closed := c.get("/campaign-mail/l/" + shop + "/" + token)
	require.Equal(t, http.StatusNotFound, closed.Code)
	require.Equal(t, gone.Body.String(), closed.Body.String())
	c.exec(`UPDATE companies SET is_active = true WHERE id = $1`, c.companyID)
	require.Equal(t, "2|4|2", c.did(id, dina))
}

// With the count switched off the mail has no image and its links are the
// author's own; nothing is kept that could count a reader.
func TestCampaign_CountsNothingWhenSwitchedOff(t *testing.T) {
	c := newCampaignApp(t)
	c.ownMail(0)
	c.reader("Dina", "dina@example.com", true)
	id := c.campaign(map[string]any{"message": marked, "button_label": "See them", "button_url": "https://nile.example/spring", "track_engagement": false})
	require.Equal(t, false, c.boss("previewCampaignMail", map[string]any{"campaign_id": id})["counted"])
	c.boss("startCampaign", map[string]any{"campaign_id": id})
	c.tick()
	c.tick()
	require.Equal(t, "sent|1|1|", c.state(id))
	mail := c.to("dina@example.com")[0]
	whole := body(t, mail)
	require.NotContains(t, whole, "campaign-mail")
	require.NotContains(t, whole, "<img")
	require.Contains(t, whole, `<strong>New</strong> things at <a href="https://nile.example/shop?a=1&amp;b=2"`)
	require.Contains(t, whole, `<a href="https://nile.example/blog"`)
	require.Contains(t, whole, `<a href="https://nile.example/spring" style="display:inline-block`)
	require.Regexp(t, stopLink, whole)
	require.Contains(t, mail.Data, "List-Unsubscribe: <https://nile.example/api/v1/public/stop-emails/")
	require.Zero(t, c.number(`SELECT count(*) FROM customer_campaign_links WHERE campaign_id = $1`, id))
	require.Zero(t, c.number(`SELECT count(*) FROM customer_campaign_people WHERE campaign_id = $1 AND tracking_hash IS NOT NULL`, id))
	progress := c.boss("getCampaignProgress", map[string]any{"campaign_id": id})
	require.Equal(t, false, progress["counted"])
	require.Empty(t, progress["links"])

	// Nobody but the server writes the counts, and a campaign that went out
	// keeps its choice.
	row, err := c.records.Create(c.as(c.manager()), "CustomerCampaign", map[string]any{"name": "X", "opened_count": 9, "clicked_count": 9})
	require.NoError(t, err)
	require.Equal(t, "0|0", c.read(row["id"].(string)))
	require.Equal(t, true, row["track_engagement"])
	_, err = c.records.Update(c.as(c.manager()), "CustomerCampaign", id, map[string]any{"track_engagement": true})
	require.ErrorContains(t, err, "has started")
	_, err = c.records.Create(c.as(c.manager()), "CustomerCampaign", map[string]any{"name": "Y", "message": strings.Repeat("https://nile.example/a ", 200)})
	require.NoError(t, err, "an address that comes often is one link")
	var many strings.Builder
	for i := range 101 {
		fmt.Fprintf(&many, "https://nile.example/%d ", i)
	}
	_, err = c.records.Create(c.as(c.manager()), "CustomerCampaign", map[string]any{"name": "Z", "message": many.String()})
	require.ErrorContains(t, err, "too many web addresses")
}

// An erased reader is found by none of the addresses in their mail any more.
// The campaign keeps how many read it, and its links still go where they went.
func TestCampaign_AnErasedReaderIsNotCounted(t *testing.T) {
	c := newCampaignApp(t)
	c.ownMail(0)
	dina := c.reader("Dina", "dina@example.com", true)
	c.reader("Amal", "amal@example.com", true)
	id := c.campaign(map[string]any{"message": "See https://nile.example/blog"})
	c.boss("startCampaign", map[string]any{"campaign_id": id})
	c.tick()
	c.tick()
	_, html := parts(t, c.to("dina@example.com")[0])
	token := openImage.FindStringSubmatch(html)[1]
	blog := countedLink.FindStringSubmatch(html)[1]
	c.get("/campaign-mail/o/" + token)
	c.get("/campaign-mail/l/" + blog + "/" + token)
	require.Equal(t, "1|1", c.read(id))
	require.Equal(t, "1|1|1", c.did(id, dina))

	svc := personaldata.New(c.deps.Config, c.deps.DB, c.deps.TxMgr, nil)
	r, err := svc.Create(c.as(c.scope("boss", "admin")), personaldata.NewRequest{PersonKind: pluginkit.PersonCustomer, PersonID: dina, Kind: personaldata.KindErase})
	require.NoError(t, err)
	_, err = svc.Erase(c.as(c.scope("chief", "admin")), r.ID, "")
	require.NoError(t, err)
	require.Equal(t, "0|0|0", c.did(id, dina))
	require.Equal(t, 1.0, c.number(`SELECT count(*) FROM customer_campaign_people WHERE campaign_id = $1 AND customer_id = $2
		AND tracking_hash IS NULL AND unsubscribe_hash IS NULL AND first_opened_at IS NULL AND last_opened_at IS NULL AND first_clicked_at IS NULL AND last_clicked_at IS NULL`, id, dina))
	require.Zero(t, c.number(`SELECT count(*) FROM outbound_emails WHERE entity_id = $1 AND html_body LIKE '%campaign-mail%'`, dina), "their mail is not kept with its addresses")

	require.Equal(t, http.StatusOK, c.get("/campaign-mail/o/"+token).Code)
	require.Equal(t, "https://nile.example/blog", c.get("/campaign-mail/l/"+blog+"/"+token).Header().Get("Location"))
	require.Equal(t, "0|0|0", c.did(id, dina))
	require.Equal(t, "1|1", c.read(id), "how many read it stays")
	require.Equal(t, blog+"|1|1", c.link(id, "https://nile.example/blog"))
}

// Two cards of one person both got the mail before they were joined. What the
// joined one's mail counts goes on counting, for the card that is left.
func TestCampaign_AJoinedCardsMailStillCounts(t *testing.T) {
	c := newCampaignApp(t)
	c.ownMail(0)
	keep := c.reader("Amal", "amal@example.com", true)
	joined := c.reader("Amal S", "amal@work.example", true)
	id := c.campaign(map[string]any{"message": "See https://nile.example/blog"})
	c.boss("startCampaign", map[string]any{"campaign_id": id})
	c.tick()
	c.tick()
	_, html := parts(t, c.to("amal@work.example")[0])
	token := openImage.FindStringSubmatch(html)[1]
	c.get("/campaign-mail/o/" + token)
	c.boss("mergeCustomers", map[string]any{"keep_id": keep, "join_id": joined})
	c.get("/campaign-mail/o/" + token)
	c.get("/campaign-mail/l/" + countedLink.FindStringSubmatch(html)[1] + "/" + token)
	require.Equal(t, "1|1", c.read(id))
	require.Equal(t, "2|1|1", c.did(id, joined))
	people := c.boss("listCampaignPeople", map[string]any{"campaign_id": id, "read": "clicked"})["people"].([]any)
	require.Len(t, people, 1)
	require.Equal(t, keep, people[0].(map[string]any)["customer"].(map[string]any)["id"])
}
