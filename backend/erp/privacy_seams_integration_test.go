//go:build integration

package erp

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// attach uploads a file to a record as the shop's owner.
func (im *importer) attach(entity, id, name, content string) {
	im.at.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	part, err := w.CreateFormFile("file", name)
	require.NoError(im.at, err)
	_, _ = part.Write([]byte(content))
	require.NoError(im.at, w.Close())
	req := httptest.NewRequest(http.MethodPost, "/api/v1/attachments/"+entity+"/"+id+"/files", &buf)
	for key, value := range map[string]string{
		"Content-Type": w.FormDataContentType(), "Origin": testOrigin, "X-Test-Pad-Email": im.owner, "X-Test-Pad-Profile": im.ownerProfile,
		"X-Tenant-ID": im.tenantID, "X-Company-ID": im.companyID,
	} {
		req.Header.Set(key, value)
	}
	rec := httptest.NewRecorder()
	im.rt.Handler().ServeHTTP(rec, req)
	require.Less(im.at, rec.Code, 300, rec.Body.String())
}

// left lists the tables of the workspace that still hold a text.
func (im *importer) left(text string) []string {
	im.at.Helper()
	rows, err := im.pool.Query(im.ctx, `
		SELECT DISTINCT quote_ident(n.nspname) || '.' || quote_ident(c.relname) FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		  JOIN pg_attribute a ON a.attrelid = c.oid AND a.attname = 'tenant_id' AND NOT a.attisdropped
		 WHERE c.relkind = 'r' AND n.nspname IN ('public','kernel','commerce','supply','finance','people','crm_ops','analytics','automation')`)
	require.NoError(im.at, err)
	var tables []string
	for rows.Next() {
		var name string
		require.NoError(im.at, rows.Scan(&name))
		tables = append(tables, name)
	}
	require.NoError(im.at, rows.Err())
	out := []string{}
	for _, name := range tables {
		if n := im.one(`SELECT count(*)::text FROM `+name+` t WHERE tenant_id::text = $1 AND strpos(t::text, $2) > 0`, im.tenantID, text); n != "0" {
			out = append(out, name+" "+n)
		}
	}
	return out
}

func (im *importer) erase(kind, id string) map[string]any {
	im.at.Helper()
	request := im.ok(im.fn(im.owner, "createPrivacyRequest", map[string]any{"person_kind": kind, "person_id": id, "kind": "erase"}))
	return im.ok(im.fn(im.owner, "decidePrivacyRequest", map[string]any{"id": request["id"], "decision": "erase", "reason": "I run the shop alone"}))
}

func storedFiles(t *testing.T, dir string) string {
	t.Helper()
	var all []string
	require.NoError(t, filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || strings.HasSuffix(path, ".meta") {
			return err
		}
		raw, err := os.ReadFile(path)
		all = append(all, string(raw))
		return err
	}))
	return strings.Join(all, "\n")
}

func TestErasureReachesWhatOtherAppsKeep(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	uploads := t.TempDir()
	t.Setenv("FILE_UPLOAD_DIR", uploads)
	_, im := openAppShop(ctx, t, "attachments", "hr", "sales", "finance", "collaboration", "tickets", "bookings")

	t.Run("a customer's own fields and files leave the history too", func(t *testing.T) {
		im.at = t
		for _, entity := range []string{"Customer", "SalesOrder", "Invoice"} {
			im.ok(im.fn(im.owner, "saveCustomField", map[string]any{"entity": entity, "label": "Door code", "type": "text"}))
		}
		own := func(value string) map[string]any { return map[string]any{"door_code": value} }
		customer := im.save("Customer", map[string]any{"full_name": "Nadia Private", "phone": "+201550000101", "custom_fields": own("cust-secret-1")})["id"].(string)
		im.save("Customer", map[string]any{"id": customer, "custom_fields": own("cust-secret-2")})
		order, invoice, old := uuid.NewString(), uuid.NewString(), uuid.NewString()
		im.exec(`INSERT INTO sales_orders (id, tenant_id, company_id, order_number, customer_id, customer_name, status, items, subtotal, total)
			VALUES ($1, $2::uuid, $3, 'SO-PRIV', $4, 'Nadia Private', 'pending', '[]', 0, 0)`, order, im.tenantID, im.companyID, customer)
		for id, day := range map[string]string{invoice: "40 days", old: "10 years"} {
			im.exec(`INSERT INTO invoices (id, tenant_id, company_id, customer_id, customer_name, invoice_number, invoice_type, status, currency, subtotal, total, amount_paid, balance_due, invoice_date, issued_at, paid_at)
				VALUES ($1, $2::uuid, $3, $4, 'Nadia Private', 'INV-'||$1, 'sales', 'paid', 'USD', 50, 50, 50, 0, now() - $5::interval, now(), now())`, id, im.tenantID, im.companyID, customer, day)
		}
		im.save("SalesOrder", map[string]any{"id": order, "custom_fields": own("order-secret-1")})
		im.save("SalesOrder", map[string]any{"id": order, "custom_fields": own("order-secret-2")})
		im.save("Invoice", map[string]any{"id": invoice, "custom_fields": own("kept-invoice-secret")})
		im.save("Invoice", map[string]any{"id": old, "custom_fields": own("old-invoice-secret")})
		im.attach("SalesOrder", order, "passport-nadia.txt", "ORDER FILE")
		im.attach("Invoice", invoice, "kept-invoice-nadia.txt", "KEPT INVOICE FILE")
		im.attach("Invoice", old, "old-invoice-nadia.txt", "OLD INVOICE FILE")
		im.exec(`UPDATE sales_orders SET status = 'cancelled' WHERE id = $1`, order)
		time.Sleep(2 * time.Second)
		im.erase("customer", customer)
		for _, text := range []string{"cust-secret-1", "cust-secret-2", "order-secret-1", "order-secret-2", "old-invoice-secret", "passport-nadia", "old-invoice-nadia"} {
			if left := im.left(text); len(left) > 0 {
				t.Errorf("%s is still in %v", text, left)
			}
		}
		require.NotEmpty(t, im.left("kept-invoice-secret"), "the invoice of last month stays as it was issued")
		files := storedFiles(t, uploads)
		require.NotContains(t, files, "ORDER FILE")
		require.NotContains(t, files, "OLD INVOICE FILE")
		require.Contains(t, files, "KEPT INVOICE FILE")
	})

	t.Run("an employee's papers go and the shop's work stays", func(t *testing.T) {
		im.at = t
		employee := im.one(`SELECT id FROM employees WHERE tenant_id = $1 AND full_name = 'Cara Cashier'`, im.tenantID)
		account := im.one(`SELECT id FROM users WHERE tenant_id = $1 AND employee_id = $2`, im.tenantID, employee)
		session := im.one(`SELECT id FROM cashier_sessions WHERE tenant_id = $1 LIMIT 1`, im.tenantID)
		paper := im.save("EmployeeDocument", map[string]any{"employee_id": employee, "doc_type": "passport", "title": "Passport"})["id"].(string)
		task := im.save("Task", map[string]any{"title": "Fix the freezer"})["id"].(string)
		im.exec(`UPDATE tasks SET assigned_to = $2, assigned_to_name = 'Cara Cashier' WHERE id = $1`, task, account)
		im.attach("EmployeeDocument", paper, "passport-cara.txt", "PASSPORT SCAN")
		im.attach("Task", task, "freezer.txt", "FREEZER MANUAL")
		im.attach("CashierSession", session, "count.txt", "CASH COUNT SHEET")
		im.save("Employee", map[string]any{"id": employee, "employment_status": "resigned"})
		time.Sleep(time.Second)
		im.erase("employee", employee)
		files := storedFiles(t, uploads)
		require.NotContains(t, files, "PASSPORT SCAN")
		if left := im.left("passport-cara"); len(left) > 0 {
			t.Errorf("the name of the scan is still in %v", left)
		}
		if !strings.Contains(files, "FREEZER MANUAL") || !strings.Contains(files, "CASH COUNT SHEET") {
			t.Errorf("a file of the shop's own work went; left: %s", files)
		}
	})
}
