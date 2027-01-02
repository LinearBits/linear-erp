//go:build integration

package erp

import (
	"archive/zip"
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// TestPrivacyRequest takes a customer and a cashier of a working shop from
// their request to the answer, on the records the shop's own till and pages
// wrote.
func TestPrivacyRequest(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	t.Setenv("FILE_UPLOAD_DIR", t.TempDir())
	till := openCheckoutShopWithout(ctx, t, "commissions")
	shop := &rolesShop{t: t, ctx: ctx, rt: till.rt, pool: till.pool, tenantID: till.tenantID, companyID: till.companyID}
	require.NoError(t, till.pool.QueryRow(ctx, `SELECT email, user_id::text FROM workspace_members WHERE tenant_id = $1 AND full_name = 'Checkout Owner'`, till.tenantID).Scan(&shop.owner, &shop.ownerProfile))
	other := openRolesShop(ctx, t, till.rt, till.pool, "Shop Next Door")
	managerEmail, managerID := shop.person("Manager")
	shop.give(managerID, "manager")

	at := t // the subtest that is running
	ok := func(code int, body map[string]any) map[string]any {
		at.Helper()
		require.Equal(at, http.StatusOK, code, "%v", body)
		if data, found := body["data"].(map[string]any); found {
			return data
		}
		return body
	}
	refused := func(want int, contains string) func(code int, body map[string]any) {
		return func(code int, body map[string]any) {
			at.Helper()
			require.Equal(at, want, code, "%v", body)
			require.Contains(at, body["detail"], contains, "%v", body)
		}
	}
	one := func(sql string, args ...any) string {
		at.Helper()
		var out string
		require.NoError(at, till.pool.QueryRow(ctx, sql, args...).Scan(&out), sql)
		return out
	}

	customer := till.customerID
	const email, phone = "nadia.private@example.test", "+201001234567"
	ok(shop.callIn(shop.companyID, shop.owner, http.MethodPut, "/api/v1/entities/Customer/"+customer, map[string]any{"email": email, "phone": phone, "address": "12 Private Street", "notes": "likes blue"}))

	t.Run("consent is recorded with its date and source", func(t *testing.T) {
		at = t
		refused(http.StatusUnprocessableEntity, "say how")(shop.fn(shop.owner, "recordCustomerConsent", map[string]any{"customer_id": customer, "kind": "marketing", "granted": true}))
		ok(shop.fn(shop.owner, "recordCustomerConsent", map[string]any{"customer_id": customer, "kind": "marketing", "granted": true, "source": "paper"}))
		require.Equal(t, "true", one(`SELECT consent_marketing::text FROM customers WHERE id = $1`, customer))
		ok(shop.callIn(shop.companyID, shop.owner, http.MethodPut, "/api/v1/entities/Customer/"+customer, map[string]any{"consent_marketing": true, "notes": "likes red"}))
		ok(shop.callIn(shop.companyID, shop.owner, http.MethodPut, "/api/v1/entities/Customer/"+customer, map[string]any{"consent_marketing": false}))
		consents := ok(shop.fn(shop.owner, "listCustomerConsents", map[string]any{"customer_id": customer}))["consents"].([]any)
		require.Len(t, consents, 2, "saving the same answer again adds nothing: %v", consents)
		require.Equal(t, "not_stated", consents[0].(map[string]any)["source"])
		require.Equal(t, false, consents[0].(map[string]any)["granted"])
		require.Equal(t, "paper", consents[1].(map[string]any)["source"])
		require.Equal(t, "Checkout Owner", consents[1].(map[string]any)["recorded_by"])
		code, _ := other.fn(other.owner, "listCustomerConsents", map[string]any{"customer_id": customer})
		require.Equal(t, http.StatusNotFound, code)
	})

	body := till.cashSale(ctx)
	body["customer_id"], body["customer_name"] = customer, "Regular Customer"
	saleID, _, _ := till.checkout(ctx, body)
	ok(shop.fn(shop.owner, "logInteraction", map[string]any{"entity_type": "customer", "entity_id": customer, "channel": "call", "subject": "Called " + phone, "body": "Asked about " + email}))
	invoiceID := uuid.NewString()
	till.exec(ctx, `INSERT INTO invoices (id, tenant_id, company_id, customer_id, customer_name, customer_email, customer_phone, customer_address, invoice_number, invoice_type,
		status, currency, subtotal, total, amount_paid, balance_due, invoice_date, issued_at, paid_at)
		VALUES ($1, $2, $3, $4, 'Regular Customer', $5, $6, '12 Private Street', 'INV-PRIV-1', 'sales', 'paid', 'USD', 50, 50, 50, 0, now() - interval '40 days', now(), now())`,
		invoiceID, shop.tenantID, shop.companyID, customer, email, phone)
	saleTotal := one(`SELECT total::text FROM sales WHERE id = $1`, saleID)
	require.Equal(t, "Regular Customer", one(`SELECT customer_name FROM sales WHERE id = $1`, saleID))

	t.Run("the person gets a copy", func(t *testing.T) {
		at = t
		refused(http.StatusForbidden, "")(shop.fn(managerEmail, "createPrivacyRequest", map[string]any{"person_kind": "customer", "person_id": customer, "kind": "export"}))
		code, _ := other.fn(other.owner, "createPrivacyRequest", map[string]any{"person_kind": "customer", "person_id": customer, "kind": "export"})
		require.Equal(t, http.StatusNotFound, code)
		request := ok(shop.fn(shop.owner, "createPrivacyRequest", map[string]any{"person_kind": "customer", "person_id": customer, "kind": "export"}))
		id := request["id"].(string)
		require.Equal(t, time.Now().UTC().AddDate(0, 0, 30).Format(time.DateOnly), request["due_on"])
		code, _ = other.fn(other.owner, "getPrivacyCopyLink", map[string]any{"id": id})
		require.Equal(t, http.StatusNotFound, code)
		link := ok(shop.fn(shop.owner, "getPrivacyCopyLink", map[string]any{"id": id}))["url"].(string)
		get := func(path string) *httptest.ResponseRecorder {
			rec := httptest.NewRecorder()
			till.rt.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
			return rec
		}
		require.Equal(t, http.StatusForbidden, get(link[:len(link)-4]+"0000").Code)
		require.Equal(t, http.StatusForbidden, get(strings.Replace(link, shop.tenantID, other.tenantID, 1)).Code)
		rec := get(link)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		archive, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len()))
		require.NoError(t, err)
		require.Contains(t, zipText(t, archive, "customer-details.csv"), email)
		sales := zipText(t, archive, "sales.csv")
		require.Contains(t, sales, saleID)
		require.NotContains(t, sales, "Cara Cashier", "another person's name")
		require.NotContains(t, sales, "cost", "what the goods cost the shop")
		require.Contains(t, zipText(t, archive, "consent.csv"), "paper")
		require.Equal(t, "completed", ok(shop.fn(shop.owner, "getPrivacyRequest", map[string]any{"id": id}))["status"])
	})

	deputyEmail, deputyID := shop.person("Deputy")
	t.Run("a customer is erased once nothing is open and someone else agrees", func(t *testing.T) {
		at = t
		request := ok(shop.fn(shop.owner, "createPrivacyRequest", map[string]any{"person_kind": "customer", "person_id": customer, "kind": "erase", "note": "wrote from " + email}))
		id := request["id"].(string)
		details := ok(shop.fn(shop.owner, "getPrivacyRequest", map[string]any{"id": id}))
		require.Contains(t, details["blockers"], "The customer still has store credit. Pay it out or use it first.")
		require.Equal(t, true, details["can_approve"])
		require.Equal(t, true, details["needs_reason"], "nobody else can approve yet")
		refused(http.StatusUnprocessableEntity, "give a reason")(shop.fn(shop.owner, "decidePrivacyRequest", map[string]any{"id": id, "decision": "erase"}))
		refused(http.StatusConflict, "store credit")(shop.fn(shop.owner, "decidePrivacyRequest", map[string]any{"id": id, "decision": "erase", "reason": "I run the shop alone"}))
		require.Equal(t, email, one(`SELECT email FROM customers WHERE id = $1`, customer), "a refused erasure changes nothing")
		till.exec(ctx, `UPDATE customers SET store_credit_balance = 0 WHERE id = $1`, customer)

		shop.give(deputyID, "company_admin")
		require.Equal(t, false, ok(shop.fn(shop.owner, "getPrivacyRequest", map[string]any{"id": id}))["can_approve"])
		refused(http.StatusForbidden, "someone other")(shop.fn(shop.owner, "decidePrivacyRequest", map[string]any{"id": id, "decision": "erase", "reason": "I run the shop alone"}))
		code, _ := other.fn(other.owner, "decidePrivacyRequest", map[string]any{"id": id, "decision": "erase"})
		require.Equal(t, http.StatusNotFound, code)

		// Two people press the button at once: one erasure, one refusal.
		codes := make([]int, 2)
		var both sync.WaitGroup
		for i := range codes {
			both.Go(func() {
				codes[i], _ = shop.fn(deputyEmail, "decidePrivacyRequest", map[string]any{"id": id, "decision": "erase"})
			})
		}
		both.Wait()
		require.ElementsMatch(t, []int{http.StatusOK, http.StatusConflict}, codes)

		done := ok(shop.fn(shop.owner, "getPrivacyRequest", map[string]any{"id": id}))
		require.Equal(t, "completed", done["status"])
		require.Equal(t, "Removed customer", done["person_name"])
		require.Equal(t, "Deputy", done["decided_by"])
		require.Empty(t, done["note"])
		require.Equal(t, time.Now().UTC().AddDate(7, 0, 0).Format(time.DateOnly), done["names_kept_until"], "the payment of today's sale is the last document")

		require.Equal(t, "Removed customer||", one(`SELECT full_name || '|' || COALESCE(email, '') || '|' || COALESCE(phone, '') || COALESCE(address, '') || COALESCE(notes, '') FROM customers WHERE id = $1`, customer))
		require.Equal(t, "Removed customer", one(`SELECT customer_name FROM sales WHERE id = $1`, saleID))
		require.Equal(t, saleTotal, one(`SELECT total::text FROM sales WHERE id = $1`, saleID))
		require.Equal(t, "Regular Customer|12 Private Street||", one(`SELECT customer_name || '|' || customer_address || '|' || COALESCE(customer_email, '') || '|' || COALESCE(customer_phone, '') FROM invoices WHERE id = $1`, invoiceID))
		for _, value := range []string{email, phone, "likes red", "likes blue"} {
			for _, table := range []string{"audit_logs", "entity_revisions", "customer_interactions", "event_outbox", "privacy_requests"} {
				require.Equal(t, "0", one(`SELECT count(*)::text FROM `+table+` x WHERE tenant_id = $1 AND x::text LIKE '%' || $2 || '%'`, shop.tenantID, value), "%s is still in %s", value, table)
			}
		}
		require.Equal(t, "1", one(`SELECT count(*)::text FROM audit_logs WHERE tenant_id = $1 AND entity_id = $2 AND action = 'erase'`, shop.tenantID, id))
		refused(http.StatusConflict, "erased at their request")(shop.callIn(shop.companyID, shop.owner, http.MethodPut, "/api/v1/entities/Customer/"+customer, map[string]any{"full_name": "Nadia again"}))
		code, _ = shop.callIn(shop.companyID, shop.owner, http.MethodPost, "/api/v1/entities/Customer/"+customer+"/restore", map[string]any{})
		require.Equal(t, http.StatusConflict, code)
		refused(http.StatusConflict, "already erased")(shop.fn(shop.owner, "createPrivacyRequest", map[string]any{"person_kind": "customer", "person_id": customer, "kind": "erase"}))
	})

	t.Run("a cashier who left is erased and their sales stay", func(t *testing.T) {
		at = t
		employee := one(`SELECT id FROM employees WHERE tenant_id = $1 AND full_name = 'Cara Cashier'`, shop.tenantID)
		require.Equal(t, "Cara Cashier", one(`SELECT cashier_name FROM sales WHERE id = $1`, saleID))
		request := ok(shop.fn(deputyEmail, "createPrivacyRequest", map[string]any{"person_kind": "employee", "person_id": employee, "kind": "erase", "received_on": time.Now().UTC().AddDate(0, 0, -5).Format(time.DateOnly)}))
		id := request["id"].(string)
		details := ok(shop.fn(shop.owner, "getPrivacyRequest", map[string]any{"id": id}))
		require.Contains(t, details["blockers"], "This person still works here. End their employment first.")
		require.Contains(t, details["blockers"], "This person can still sign in. Remove their access first.")
		ok(shop.callIn(shop.companyID, shop.owner, http.MethodPut, "/api/v1/entities/Employee/"+employee, map[string]any{"employment_status": "resigned"}))
		blockers := ok(shop.fn(shop.owner, "getPrivacyRequest", map[string]any{"id": id}))["blockers"]
		require.Empty(t, blockers, "leaving closes the account too")
		ok(shop.fn(shop.owner, "decidePrivacyRequest", map[string]any{"id": id, "decision": "erase"}))
		require.Equal(t, "Former employee", one(`SELECT cashier_name FROM sales WHERE id = $1`, saleID))
		require.Equal(t, saleTotal, one(`SELECT total::text FROM sales WHERE id = $1`, saleID))
		require.Equal(t, "Former employee|Former employee|deactivated", one(`SELECT e.full_name || '|' || u.full_name || '|' || u.status FROM employees e JOIN workspace_members u ON u.employee_id = e.id WHERE e.id = $1`, employee))
		require.Equal(t, "0", one(`SELECT count(*)::text FROM audit_logs x WHERE tenant_id = $1 AND x::text LIKE '%BADGE-CO%'`, shop.tenantID))
	})

	t.Run("the rules are the company's own", func(t *testing.T) {
		at = t
		refused(http.StatusForbidden, "")(shop.fn(managerEmail, "savePrivacySettings", map[string]any{"customer_name": "X", "employee_name": "Y", "keep_names_years": 0, "answer_days": 1}))
		refused(http.StatusUnprocessableEntity, "0 to 30")(shop.fn(shop.owner, "savePrivacySettings", map[string]any{"customer_name": "X", "employee_name": "Y", "keep_names_years": 31, "answer_days": 1}))
		ok(shop.fn(shop.owner, "savePrivacySettings", map[string]any{"customer_name": "Gone", "employee_name": "Left", "keep_names_years": 0, "answer_days": 10}))
		require.EqualValues(t, 7, ok(other.fn(other.owner, "getPrivacySettings", map[string]any{}))["keep_names_years"])

		second := uuid.NewString()
		till.exec(ctx, `INSERT INTO customers (id, tenant_id, company_id, full_name, email) VALUES ($1, $2, $3, 'Second Customer', 'second@example.test')`, second, shop.tenantID, shop.companyID)
		till.exec(ctx, `INSERT INTO invoices (id, tenant_id, company_id, customer_id, customer_name, invoice_number, invoice_type, status, currency, subtotal, total, amount_paid, balance_due, invoice_date, issued_at, paid_at)
			VALUES (gen_random_uuid()::text, $1, $2, $3, 'Second Customer', 'INV-PRIV-2', 'sales', 'paid', 'USD', 5, 5, 5, 0, now(), now(), now())`, shop.tenantID, shop.companyID, second)
		request := ok(shop.fn(shop.owner, "createPrivacyRequest", map[string]any{"person_kind": "customer", "person_id": second, "kind": "erase"}))
		ok(shop.fn(deputyEmail, "decidePrivacyRequest", map[string]any{"id": request["id"], "decision": "erase"}))
		require.Equal(t, "Gone", one(`SELECT customer_name FROM invoices WHERE customer_id = $1`, second), "with 0 years the name goes at once")

		third := uuid.NewString()
		till.exec(ctx, `INSERT INTO customers (id, tenant_id, company_id, full_name) VALUES ($1, $2, $3, 'Third Customer')`, third, shop.tenantID, shop.companyID)
		request = ok(shop.fn(shop.owner, "createPrivacyRequest", map[string]any{"person_kind": "customer", "person_id": third, "kind": "erase"}))
		refused(http.StatusUnprocessableEntity, "say why")(shop.fn(deputyEmail, "decidePrivacyRequest", map[string]any{"id": request["id"], "decision": "refuse"}))
		ok(shop.fn(deputyEmail, "decidePrivacyRequest", map[string]any{"id": request["id"], "decision": "refuse", "reason": "could not prove who they are"}))
		require.Equal(t, "Third Customer", one(`SELECT full_name FROM customers WHERE id = $1`, third))
		list := ok(shop.fn(shop.owner, "listPrivacyRequests", map[string]any{"status": "refused"}))
		require.EqualValues(t, 1, list["total"])
		require.Empty(t, ok(other.fn(other.owner, "listPrivacyRequests", map[string]any{}))["requests"])
	})
}
