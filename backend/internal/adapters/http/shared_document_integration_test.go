//go:build integration

package http_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

const safariOnPhone = "Mozilla/5.0 (iPhone; CPU iPhone OS 19_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/19.0 Mobile/15E148 Safari/604.1"

// sharedFlow is a company with links to its documents switched on, and the
// public routes a link opens.
type sharedFlow struct {
	*pdfFlow
	public http.Handler
	maker  string // who makes the links
}

func newSharedFlow(t *testing.T, setup ...func(*pluginkit.ServiceDeps)) *sharedFlow {
	t.Helper()
	f := &sharedFlow{pdfFlow: newPDFFlow(t, setup...), maker: "00000000-0000-4000-8000-000000000b01"}
	crud.RegisterEntity("Notification", "system", f.deps)
	r := chi.NewRouter()
	f.sales.(interface{ MountShared(r chi.Router) }).MountShared(r)
	f.public = r
	f.set(f.tenantID, f.company, "share_links_enabled", "true")
	return f
}

// set saves a sales setting of a company.
func (f *sharedFlow) set(tenantID, company, key, value string) {
	f.t.Helper()
	f.exec(`DELETE FROM system_settings WHERE tenant_id = $1 AND company_id = $2 AND category = 'sales' AND setting_key = $3`, tenantID, company, key)
	f.exec(`INSERT INTO system_settings (id, tenant_id, company_id, category, setting_key, setting_value) VALUES ($1, $2, $3, 'sales', $4, $5::jsonb)`,
		uuid.NewString(), tenantID, company, key, value)
}

func (f *sharedFlow) sent(customer string) string {
	id := uuid.NewString()
	f.exec(`INSERT INTO quotations (id, tenant_id, company_id, customer_id, customer_name, quotation_number, status, items, subtotal, tax_amount, total, currency, valid_until)
		VALUES ($1, $2, $3, $4, 'Ada', $5, 'sent', $6::jsonb, 100, 14, 114, 'EGP', date_trunc('day', now()) + interval '5 days')`,
		id, f.tenantID, f.company, customer, "QT-"+id[:4], teaLine)
	return id
}

// link makes a link as the manager and returns its token.
func (f *sharedFlow) link(document, id string) string {
	f.t.Helper()
	code, out := f.call(f.scope(f.maker, "manager"), "createDocumentLink", map[string]any{"document": document, "id": id})
	require.Equal(f.t, http.StatusOK, code, out)
	token, ok := strings.CutPrefix(out["url"].(string), "https://shop.example.com/erp/shared#")
	require.True(f.t, ok, out["url"])
	return token
}

func (f *sharedFlow) links(document, id string) []map[string]any {
	f.t.Helper()
	code, out := f.call(f.scope(f.maker, "manager"), "listDocumentLinks", map[string]any{"document": document, "id": id})
	require.Equal(f.t, http.StatusOK, code, out)
	return records(out["links"])
}

func records(list any) []map[string]any {
	items, _ := list.([]any)
	out := make([]map[string]any, len(items))
	for i := range items {
		out[i], _ = items[i].(map[string]any)
	}
	return out
}

// visit is a request from somebody without an account.
func (f *sharedFlow) visit(ip, path string, body map[string]any) (int, map[string]any, string) {
	f.t.Helper()
	raw, err := json.Marshal(body)
	require.NoError(f.t, err)
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", safariOnPhone)
	req.RemoteAddr = ip + ":4000"
	rec := httptest.NewRecorder()
	f.public.ServeHTTP(rec, req)
	require.Equal(f.t, "no-store", rec.Header().Get("Cache-Control"))
	var out struct {
		Data map[string]any `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out.Data, rec.Body.String()
}

func (f *sharedFlow) view(token string) (int, map[string]any, string) {
	return f.visit("41.0.0.9", "/shared-documents/view", map[string]any{"token": token})
}

func (f *sharedFlow) text(q string, args ...any) string {
	f.t.Helper()
	var out *string
	require.NoError(f.t, f.owner.QueryRow(f.ctx, q, args...).Scan(&out), q)
	if out == nil {
		return ""
	}
	return *out
}

func TestSharedDocument_EveryDocumentOpens(t *testing.T) {
	f := newSharedFlow(t)
	f.set(f.tenantID, f.company, "payment_instructions", `"Bank of Nile\nIBAN EG12 0000"`)
	customer := f.customer("boss")
	invoice, note := f.invoice("sales", "sent", customer), f.invoice("credit_note", "sent", customer)
	order := f.salesOrder("boss")
	for _, tc := range []struct{ document, id, title, file string }{
		{"quotation", f.sent(customer), "Quotation", "Quotation QT-"},
		{"sales_order", order, "Sales order", "Sales order SO-1.pdf"},
		{"invoice", invoice, "Invoice", "Invoice INV-" + invoice[:4] + ".pdf"},
		{"invoice", note, "Credit note", "Credit note INV-" + note[:4] + ".pdf"},
		{"statement", customer, "Statement of account", "Statement of account.pdf"},
	} {
		token := f.link(tc.document, tc.id)
		code, page, raw := f.view(token)
		require.Equal(t, http.StatusOK, code, raw)
		require.Equal(t, tc.title, page["title"])
		require.Equal(t, "Nile", page["seller"].(map[string]any)["name"])
		if tc.document != "statement" {
			require.Contains(t, raw, "Tea")
			require.Contains(t, raw, "EGP 114.00")
		}
		require.Equal(t, tc.title == "Invoice", page["pay"] != nil, "how to pay a %s: %v", tc.title, page["pay"])
		require.NotContains(t, raw, tc.id, "the page names the record")
		code, file, raw := f.visit("41.0.0.9", "/shared-documents/pdf", map[string]any{"token": token})
		require.Equal(t, http.StatusOK, code, raw)
		require.Contains(t, file["file_name"], tc.file)
		content, err := base64.StdEncoding.DecodeString(file["content"].(string))
		require.NoError(t, err)
		require.True(t, bytes.HasPrefix(content, []byte("%PDF-1.7")))

		// Opened again by the same browser and once by another.
		f.view(token)
		f.visit("41.0.0.10", "/shared-documents/view", map[string]any{"token": token})
		links := f.links(tc.document, tc.id)
		require.Len(t, links, 1)
		opens := records(links[0]["opens"])
		require.Len(t, opens, 2)
		require.Equal(t, "41.0.0.10", opens[0]["ip_address"])
		require.Equal(t, "Safari on iPhone", opens[1]["device"])
		require.EqualValues(t, 2, opens[1]["times"])

		// Nothing that is stored opens the link.
		require.Equal(t, "0", f.text(`SELECT count(*)::text FROM document_share_links l WHERE to_jsonb(l)::text LIKE '%' || $1 || '%'`, token))
	}
	require.Equal(t, "5", f.text(`SELECT count(*)::text FROM audit_logs WHERE tenant_id = $1::uuid AND action = 'share_link_created' AND user_id = $2`, f.tenantID, f.maker))
}

func TestSharedInvoice_SaysHowToPayWhileItIsDue(t *testing.T) {
	f := newSharedFlow(t)
	f.set(f.tenantID, f.company, "payment_instructions", `"IBAN EG12 0000"`)
	invoice := f.invoice("sales", "sent", f.customer("boss"))
	token := f.link("invoice", invoice)
	f.exec(`UPDATE invoices SET amount_paid = 100, balance_due = 14, status = 'partially_paid' WHERE id = $1`, invoice)
	_, page, raw := f.view(token)
	require.Equal(t, map[string]any{"amount": "EGP 14.00", "instructions": "IBAN EG12 0000"}, page["pay"], raw)
	require.Contains(t, raw, "EGP 100.00")
	f.exec(`UPDATE invoices SET amount_paid = 114, balance_due = 0, status = 'paid' WHERE id = $1`, invoice)
	_, page, raw = f.view(token)
	require.Nil(t, page["pay"], raw)
	f.exec(`UPDATE invoices SET amount_paid = 0, balance_due = 114, status = 'voided' WHERE id = $1`, invoice)
	_, page, raw = f.view(token)
	require.Equal(t, "Voided", page["mark"], raw)
	require.Nil(t, page["pay"], raw)
}

func TestSharedDocument_NothingUntilSwitchedOn(t *testing.T) {
	f := newSharedFlow(t)
	manager := f.scope(f.maker, "manager")
	quotation := f.sent(f.customer("boss"))
	token := f.link("quotation", quotation)
	f.exec(`DELETE FROM system_settings WHERE tenant_id = $1::uuid`, f.tenantID)

	code, out := f.call(manager, "createDocumentLink", map[string]any{"document": "quotation", "id": quotation})
	require.Equal(t, http.StatusConflict, code, out)
	code, _, raw := f.view(token)
	require.Equal(t, http.StatusNotFound, code, raw)
	code, out = f.call(manager, "emailSalesDocument", map[string]any{"document": "quotation", "id": quotation})
	require.Equal(t, http.StatusOK, code, out)
	require.NotContains(t, f.mail.all()[0].HTML, "/shared#")
	require.Len(t, f.links("quotation", quotation), 1, "an email made a link while links are off")
}

// A link that ended, was withdrawn or never was, one of a closed company or
// workspace and one to a document that is gone all answer the same.
func TestSharedDocument_ADeadLinkTellsNothing(t *testing.T) {
	f := newSharedFlow(t)
	quotation := f.sent(f.customer("boss"))
	_, _, never := f.view("AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA")
	never = regexp.MustCompile(`"request_id":"[^"]*"`).ReplaceAllString(never, "")
	token := f.link("quotation", quotation)
	linkID := f.links("quotation", quotation)[0]["id"].(string)
	alive := func() {
		t.Helper()
		code, _, raw := f.view(token)
		require.Equal(t, http.StatusOK, code, raw)
	}
	for why, change := range map[string][2]string{
		"expired":             {`UPDATE document_share_links SET expires_at = now() - interval '1 second' WHERE id = $1`, `UPDATE document_share_links SET expires_at = now() + interval '1 day' WHERE id = $1`},
		"closed company":      {`UPDATE companies SET is_active = false WHERE id = (SELECT company_id FROM document_share_links WHERE id = $1)`, `UPDATE companies SET is_active = true WHERE id = (SELECT company_id FROM document_share_links WHERE id = $1)`},
		"suspended workspace": {`UPDATE tenants SET is_active = false WHERE id = (SELECT tenant_id FROM document_share_links WHERE id = $1)`, `UPDATE tenants SET is_active = true WHERE id = (SELECT tenant_id FROM document_share_links WHERE id = $1)`},
		"back to draft":       {`UPDATE quotations SET status = 'draft' WHERE id = (SELECT entity_id FROM document_share_links WHERE id = $1)`, `UPDATE quotations SET status = 'sent' WHERE id = (SELECT entity_id FROM document_share_links WHERE id = $1)`},
		"deleted":             {`UPDATE quotations SET deleted_at = now() WHERE id = (SELECT entity_id FROM document_share_links WHERE id = $1)`, `UPDATE quotations SET deleted_at = NULL WHERE id = (SELECT entity_id FROM document_share_links WHERE id = $1)`},
		"another customer's":  {`UPDATE document_share_links SET customer_id = 'somebody else' WHERE id = $1`, `UPDATE document_share_links SET customer_id = (SELECT customer_id FROM quotations WHERE id = entity_id) WHERE id = $1`},
	} {
		alive()
		f.exec(change[0], linkID)
		for _, path := range []string{"/shared-documents/view", "/shared-documents/pdf", "/shared-documents/answer"} {
			code, _, raw := f.visit("41.0.1.1", path, map[string]any{"token": token, "decision": "accepted", "name": "Ada Byron", "version": "x"})
			require.Equal(t, http.StatusNotFound, code, "%s %s: %s", why, path, raw)
			require.Equal(t, never, regexp.MustCompile(`"request_id":"[^"]*"`).ReplaceAllString(raw, ""), "%s %s", why, path)
		}
		f.exec(change[1], linkID)
	}
	alive()
	manager := f.scope(f.maker, "manager")
	for range 2 {
		code, out := f.call(manager, "revokeDocumentLink", map[string]any{"link_id": linkID})
		require.Equal(t, http.StatusOK, code, out)
	}
	code, _, _ := f.view(token)
	require.Equal(t, http.StatusNotFound, code)
	require.NotNil(t, f.links("quotation", quotation)[0]["revoked_at"])
	require.Equal(t, "1", f.text(`SELECT count(*)::text FROM audit_logs WHERE tenant_id = $1::uuid AND action = 'share_link_revoked'`, f.tenantID))
}

func (f *sharedFlow) answer(ip, token, version, decision, name string) (int, map[string]any, string) {
	return f.visit(ip, "/shared-documents/answer", map[string]any{"token": token, "version": version, "decision": decision, "name": name, "note": "Call us"})
}

func (f *sharedFlow) version(token string) string {
	f.t.Helper()
	code, page, raw := f.view(token)
	require.Equal(f.t, http.StatusOK, code, raw)
	return page["version"].(string)
}

// Two people with two links answer at the same moment, each several times: the
// quotation is answered once, by one of them.
func TestSharedQuotation_IsAnsweredOnce(t *testing.T) {
	f := newSharedFlow(t)
	f.maker = uuid.NewString()
	f.exec(`INSERT INTO workspace_members (id, tenant_id, email, full_name, password_hash, status) VALUES ($1::uuid, $2, $1 || '@nile.test', 'Boss', 'x', 'active')`, f.maker, f.tenantID)
	f.exec(`INSERT INTO user_roles (id, tenant_id, company_id, member_id, role_type, is_active, status) VALUES ($1, $2, $3, $4, 'manager', true, 'active')`,
		uuid.NewString(), f.tenantID, f.company, f.maker)
	quotation := f.sent(f.customer("boss"))
	tokens := []string{f.link("quotation", quotation), f.link("quotation", quotation)}
	version := f.version(tokens[0])
	require.Equal(t, version, f.version(tokens[1]))

	type attempt struct{ decision, name string }
	of := []attempt{{"accepted", "Ada Byron"}, {"declined", "Charles B"}}
	var wg sync.WaitGroup
	codes, bodies := make([]int, 8), make([]string, 8)
	for i := range codes {
		wg.Go(func() {
			a := of[i%2]
			codes[i], _, bodies[i] = f.answer("41.0.2."+string(rune('1'+i)), tokens[i%2], version, a.decision, a.name)
		})
	}
	wg.Wait()
	status := f.text(`SELECT status FROM quotations WHERE id = $1`, quotation)
	winner := map[string]int{"accepted": 0, "rejected": 1}[status]
	require.Contains(t, []string{"accepted", "rejected"}, status, bodies)
	for i, code := range codes {
		want := http.StatusConflict
		if i%2 == winner {
			want = http.StatusOK // the same answer again changes nothing
		}
		require.Equal(t, want, code, bodies[i])
	}
	links := f.links("quotation", quotation)
	require.Len(t, links, 2)
	require.Equal(t, of[winner].decision, links[0]["decision"])
	require.Equal(t, of[winner].name, links[0]["decided_name"])
	require.Equal(t, "Call us", links[0]["decision_note"])
	require.Contains(t, links[0]["decided_ip"], "41.0.2.")
	require.NotEmpty(t, links[0]["decided_at"])
	require.Nil(t, links[1]["decision"])
	require.Equal(t, "1", f.text(`SELECT count(*)::text FROM audit_logs WHERE tenant_id = $1::uuid AND action = 'quotation_' || $2::text || '_online'`, f.tenantID, of[winner].decision))
	notices := f.notices()
	require.Len(t, notices, 1)
	require.Contains(t, notices[0], "was "+of[winner].decision)
	require.NotContains(t, notices[0], of[winner].name, "a stranger's text in a notice")

	// The other link's reader learns that it was answered, not by whom.
	_, page, raw := f.view(tokens[1-winner])
	require.Equal(t, map[string]any{"state": of[winner].decision}, page["quotation"], raw)
	_, page, _ = f.view(tokens[winner])
	require.Equal(t, of[winner].name, page["quotation"].(map[string]any)["name"])
	require.Equal(t, version, page["version"])
}

func TestSharedQuotation_OnlyAsReadAndWhileValid(t *testing.T) {
	f := newSharedFlow(t)
	customer := f.customer("boss")
	for why, tc := range map[string]struct {
		change string
		want   string
	}{
		"its last day is over":      {`UPDATE quotations SET valid_until = date_trunc('day', now()) - interval '2 days' WHERE id = $1`, "no longer valid"},
		"it was expired":            {`UPDATE quotations SET status = 'expired' WHERE id = $1`, "no longer valid"},
		"it was called off":         {`UPDATE quotations SET status = 'cancelled' WHERE id = $1`, "can no longer be answered"},
		"it was accepted by phone":  {`UPDATE quotations SET status = 'accepted' WHERE id = $1`, "already accepted"},
		"it was made into an order": {`UPDATE quotations SET status = 'converted' WHERE id = $1`, "already accepted"},
		"its note changed":          {`UPDATE quotations SET notes = 'Now without delivery' WHERE id = $1`, "changed since you opened it"},
		"its price changed":         {`UPDATE quotations SET total = 214, subtotal = 200 WHERE id = $1`, "changed since you opened it"},
	} {
		quotation := f.sent(customer)
		token := f.link("quotation", quotation)
		version := f.version(token)
		f.exec(tc.change, quotation)
		status := f.text(`SELECT status FROM quotations WHERE id = $1`, quotation)
		for _, decision := range []string{"accepted", "declined"} {
			code, _, raw := f.answer("41.0.3.1", token, version, decision, "Ada Byron")
			require.Equal(t, http.StatusConflict, code, "%s: %s", why, raw)
			require.Contains(t, raw, tc.want, why)
		}
		require.Equal(t, status, f.text(`SELECT status FROM quotations WHERE id = $1`, quotation), why)
	}
	// Read again, the changed one can be answered.
	quotation := f.sent(customer)
	token := f.link("quotation", quotation)
	f.exec(`UPDATE quotations SET notes = 'Now without delivery' WHERE id = $1`, quotation)
	for _, bad := range []struct{ decision, name string }{{"accepted", " "}, {"accepted", strings.Repeat("a", 121)}, {"maybe", "Ada Byron"}} {
		code, _, raw := f.answer("41.0.3.2", token, f.version(token), bad.decision, bad.name)
		require.Equal(t, http.StatusUnprocessableEntity, code, raw)
	}
	code, page, raw := f.answer("41.0.3.2", token, f.version(token), "accepted", "Ada   Byron")
	require.Equal(t, http.StatusOK, code, raw)
	require.Equal(t, "accepted", page["quotation"].(map[string]any)["state"])
	require.Equal(t, "Ada Byron", page["quotation"].(map[string]any)["name"])

	// Other documents have nothing to answer.
	invoice := f.link("invoice", f.invoice("sales", "sent", customer))
	code, _, _ = f.answer("41.0.3.2", invoice, f.version(invoice), "accepted", "Ada Byron")
	require.Equal(t, http.StatusNotFound, code)
}

// A link opens its own document only, whatever else is asked for with it, and
// its rows belong to its company.
func TestSharedDocument_OpensNothingElse(t *testing.T) {
	f := newSharedFlow(t)
	mine, theirs := f.customer("boss"), f.customer("boss")
	invoice := f.invoice("sales", "sent", mine)
	other := f.invoice("sales", "sent", theirs)
	token := f.link("invoice", invoice)
	_, page, raw := f.visit("41.0.4.1", "/shared-documents/view", map[string]any{"token": token, "id": other, "entity_id": other, "customer_id": theirs, "tenant_id": uuid.NewString()})
	if page != nil {
		require.Equal(t, "INV-"+invoice[:4], page["number"], raw)
	}
	require.NotContains(t, raw, other[:4])

	otherTenant, otherCompany, sister := uuid.NewString(), uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(f.ctx, t, f.owner, otherTenant, otherCompany, "Other", "Other")
	testutil.SeedIntegrationTenantAndCompany(f.ctx, t, f.owner, f.tenantID, sister, "Nile", "Nile 2")
	f.set(otherTenant, otherCompany, "share_links_enabled", "true")
	f.set(f.tenantID, sister, "share_links_enabled", "true")
	linkID := f.links("invoice", invoice)[0]["id"].(string)
	stranger, elsewhere := f.scope(f.maker, "tenant_admin"), f.scope(f.maker, "tenant_admin")
	stranger.TenantID, stranger.CompanyID, elsewhere.CompanyID = otherTenant, otherCompany, sister
	for who, sc := range map[string]tenant.Scope{"another workspace": stranger, "another company": elsewhere} {
		for fn, payload := range map[string]map[string]any{
			"createDocumentLink": {"document": "invoice", "id": invoice},
			"listDocumentLinks":  {"document": "invoice", "id": invoice},
			"revokeDocumentLink": {"link_id": linkID},
		} {
			code, out := f.call(sc, fn, payload)
			require.Equal(t, http.StatusNotFound, code, "%s, %s: %v", who, fn, out)
		}
	}
	require.NoError(t, f.deps.TxMgr.WithTx(tenant.WithScope(f.ctx, stranger), func(ctx context.Context, _ db.Tx) error {
		var seen int
		if err := db.TxFromContext(ctx).QueryRow(ctx, `SELECT (SELECT count(*) FROM document_share_links) + (SELECT count(*) FROM document_share_opens)`).Scan(&seen); err != nil {
			return err
		}
		require.Zero(t, seen, "another workspace's rows are visible")
		return nil
	}))
	require.Error(t, f.deps.TxMgr.WithTx(tenant.WithScope(f.ctx, stranger), func(ctx context.Context, _ db.Tx) error {
		_, err := db.TxFromContext(ctx).Exec(ctx, `INSERT INTO document_share_links (tenant_id, company_id, document, entity_id, token_hash, expires_at)
			VALUES ($1::uuid, $2, 'invoice', 'x', repeat('a', 64), now())`, f.tenantID, f.company)
		return err
	}), "wrote into another workspace")
	code, _, raw := f.view(token)
	require.Equal(t, http.StatusOK, code, raw)
}

func TestSharedDocument_WhoMayGiveALinkOut(t *testing.T) {
	f := newSharedFlow(t)
	customer := f.customer("rep-1")
	invoice, order := f.invoice("sales", "sent", customer), f.salesOrder("rep-1")
	for who, tc := range map[string]struct {
		sc       tenant.Scope
		document string
		id       string
		want     int
	}{
		"a rep, their own order":      {f.scope("rep-1", "sales_rep"), "sales_order", order, http.StatusOK},
		"a rep, a colleague's order":  {f.scope("rep-2", "sales_rep"), "sales_order", order, http.StatusNotFound},
		"somebody who only reads":     {f.scope("eye", "viewer"), "invoice", invoice, http.StatusForbidden},
		"an employee":                 {f.scope("staff", "employee"), "invoice", invoice, http.StatusForbidden},
		"an employee, statement":      {f.scope("staff", "employee"), "statement", customer, http.StatusForbidden},
		"a draft quotation":           {f.scope(f.maker, "manager"), "quotation", f.quotation(), http.StatusConflict},
		"a draft invoice":             {f.scope(f.maker, "manager"), "invoice", f.invoice("sales", "draft", customer), http.StatusConflict},
		"a voided invoice":            {f.scope(f.maker, "manager"), "invoice", f.invoice("sales", "voided", customer), http.StatusConflict},
		"a supplier's bill":           {f.scope(f.maker, "manager"), "invoice", f.invoice("purchase", "sent", f.supplier()), http.StatusUnprocessableEntity},
		"a document that is not ours": {f.scope(f.maker, "manager"), "payslip", invoice, http.StatusUnprocessableEntity},
	} {
		if code, out := f.call(tc.sc, "createDocumentLink", map[string]any{"document": tc.document, "id": tc.id}); code != tc.want {
			t.Errorf("%s: %d %.200v, want %d", who, code, out, tc.want)
		}
	}
}

var mailedLink = regexp.MustCompile(`https://shop\.example\.com/erp/shared#([A-Za-z0-9_-]{43})"`)

func TestDocumentEmail_CarriesTheLink(t *testing.T) {
	f := newSharedFlow(t)
	manager := f.scope(f.maker, "manager")
	customer := f.customer("boss")
	quotation := f.sent(customer)
	f.exec(`UPDATE quotations SET status = 'draft' WHERE id = $1`, quotation)
	for _, tc := range []struct{ document, id, title string }{
		{"quotation", quotation, "Quotation"}, {"invoice", f.invoice("sales", "sent", customer), "Invoice"}, {"statement", customer, "Statement of account"},
	} {
		before := len(f.mail.all())
		code, out := f.call(manager, "emailSalesDocument", map[string]any{"document": tc.document, "id": tc.id})
		require.Equal(t, http.StatusOK, code, out)
		mail := f.mail.all()[before]
		found := mailedLink.FindStringSubmatch(mail.HTML)
		require.Len(t, found, 2, mail.HTML)
		code, page, raw := f.view(found[1])
		require.Equal(t, http.StatusOK, code, raw)
		require.Equal(t, tc.title, page["title"])
		links := f.links(tc.document, tc.id)
		require.Len(t, links, 1)
		require.Equal(t, "ada@example.test", links[0]["sent_to"])
	}

	// A mail that did not go leaves no link behind.
	f.mail.fail = errors.New("smtp: refused")
	for document, id := range map[string]string{"quotation": f.sent(customer), "statement": customer} {
		had := len(f.links(document, id))
		code, _ := f.call(manager, "emailSalesDocument", map[string]any{"document": document, "id": id})
		require.Equal(t, http.StatusInternalServerError, code)
		require.Len(t, f.links(document, id), had)
	}
}

// An invoice that is tried again reads the same each time: the mail service
// refuses a second text under the key of the first.
func TestInvoiceEmail_QueuedKeepsItsLink(t *testing.T) {
	f := newSharedFlow(t)
	invoice := f.invoice("sales", "sent", f.customer("boss"))
	f.queue(invoice, f.maker)
	var tried []string
	f.mail.fail = errors.New("smtp: refused")
	f.runQueue()
	require.Len(t, f.links("invoice", invoice), 1)
	f.exec(`UPDATE invoice_emails SET next_attempt_at = now() WHERE invoice_id = $1`, invoice)
	f.mail.fail = nil
	f.runQueue()
	sent := f.mail.all()
	require.Len(t, sent, 1)
	tried = mailedLink.FindStringSubmatch(sent[0].HTML)
	require.Len(t, tried, 2)
	require.Len(t, f.links("invoice", invoice), 1, "a second try made a second link")
	code, _, raw := f.view(tried[1])
	require.Equal(t, http.StatusOK, code, raw)
}
