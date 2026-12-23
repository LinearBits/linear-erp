//go:build integration

package http_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/adapters/outbox"
	"github.com/LinearBits/linear-erp/internal/modules/catalog"
	catalogservice "github.com/LinearBits/linear-erp/internal/modules/catalog/service"
	catalogtypes "github.com/LinearBits/linear-erp/internal/modules/catalog/types"
	financerepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

// placed gives the company the address an electronic invoice needs.
func (f *pdfFlow) placed() {
	f.exec(`UPDATE companies SET address = '1 River Street', city = 'Cairo', country = 'Egypt', timezone = 'UTC' WHERE id = $1`, f.company)
}

func (f *pdfFlow) setting(key, value string) {
	f.exec(`INSERT INTO system_settings (id, tenant_id, company_id, category, setting_key, setting_value) VALUES (gen_random_uuid(), $1, $2, 'sales', $3, $4::jsonb)
		ON CONFLICT DO NOTHING`, f.tenantID, f.company, key, value)
}

func (f *pdfFlow) buyer(country string) string {
	id := f.customer("boss")
	f.exec(`UPDATE customers SET billing_country = NULLIF($2, ''), billing_address = '2 Hill Road', billing_city = 'Nairobi' WHERE id = $1`, id, country)
	return id
}

func (f *pdfFlow) ok(sc tenant.Scope, fn string, payload map[string]any) map[string]any {
	f.t.Helper()
	code, out := f.call(sc, fn, payload)
	require.Equal(f.t, http.StatusOK, code, "%s: %v", fn, out)
	return out
}

func (f *pdfFlow) refused(sc tenant.Scope, fn string, payload map[string]any, want int, words string) {
	f.t.Helper()
	code, out := f.call(sc, fn, payload)
	require.Equal(f.t, want, code, "%s: %v", fn, out)
	require.Contains(f.t, fmt.Sprint(out), words)
}

// einvoiceOf downloads the electronic invoice and returns its name and text.
func (f *pdfFlow) einvoiceOf(sc tenant.Scope, invoice string) (string, string) {
	f.t.Helper()
	out := f.ok(sc, "getEInvoiceFile", map[string]any{"invoice_id": invoice})
	require.Equal(f.t, "application/xml", out["content_type"])
	content, err := base64.StdEncoding.DecodeString(out["content"].(string))
	require.NoError(f.t, err)
	return out["file_name"].(string), string(content)
}

func (f *pdfFlow) einvoices(invoice string) (states []string) {
	f.t.Helper()
	rows, err := f.owner.Query(f.ctx, `SELECT state FROM einvoice_documents WHERE invoice_id = $1 ORDER BY created_at`, invoice)
	require.NoError(f.t, err)
	defer rows.Close()
	for rows.Next() {
		var state string
		require.NoError(f.t, rows.Scan(&state))
		states = append(states, state)
	}
	return states
}

func TestEInvoice_IsCheckedMadeOnceAndDownloaded(t *testing.T) {
	f := newPDFFlow(t)
	manager := f.scope("boss", "manager")
	customer := f.buyer("")
	invoice := f.invoice("sales", "sent", customer)
	ask := map[string]any{"invoice_id": invoice}

	state := f.ok(manager, "getEInvoice", ask)
	require.Equal(t, []any{"", false}, []any{state["state"], state["can_make"]})
	told := fmt.Sprint(state["problems"])
	for _, want := range []string{"Your company's street address and city are needed", "Your company has no country", "The customer has no country"} {
		require.Contains(t, told, want)
	}
	f.refused(manager, "makeEInvoice", ask, http.StatusUnprocessableEntity, "The customer has no country")
	f.refused(manager, "getEInvoiceFile", ask, http.StatusNotFound, "no electronic invoice was made")
	f.refused(manager, "makeEInvoice", map[string]any{"invoice_id": invoice, "agian": true}, http.StatusBadRequest, "agian")
	require.Empty(t, f.einvoices(invoice))

	f.placed()
	f.exec(`UPDATE customers SET billing_country = 'Kenya' WHERE id = $1`, customer)
	for _, err := range atOnce(5, func() error {
		if code, out := f.call(manager, "makeEInvoice", ask); code != http.StatusOK || out["state"] != "ready" {
			return fmt.Errorf("%d %v", code, out)
		}
		return nil
	}) {
		require.NoError(t, err)
	}
	require.Equal(t, []string{"ready"}, f.einvoices(invoice), "asked for five times at once")

	name, text := f.einvoiceOf(manager, invoice)
	require.Equal(t, "Invoice INV-"+invoice[:4]+".xml", name)
	var read struct {
		XMLName  xml.Name
		ID       string `xml:"ID"`
		Currency string `xml:"DocumentCurrencyCode"`
		Buyer    string `xml:"AccountingCustomerParty>Party>PostalAddress>Country>IdentificationCode"`
		Tax      string `xml:"TaxTotal>TaxAmount"`
		Rate     string `xml:"TaxTotal>TaxSubtotal>TaxCategory>Percent"`
		Payable  string `xml:"LegalMonetaryTotal>PayableAmount"`
	}
	require.NoError(t, xml.Unmarshal([]byte(text), &read))
	require.Equal(t, []string{"Invoice", "INV-" + invoice[:4], "EGP", "KE", "14.00", "14", "114.00"},
		[]string{read.XMLName.Local, read.ID, read.Currency, read.Buyer, read.Tax, read.Rate, read.Payable})
	require.NotContains(t, text, "ada@example.test")

	// What it says stays until somebody makes it again.
	f.exec(`UPDATE customers SET tax_id = '7788' WHERE id = $1`, customer)
	state = f.ok(manager, "getEInvoice", ask)
	require.Equal(t, []any{true, true}, []any{state["changed"], state["can_make"]})
	f.ok(manager, "makeEInvoice", ask)
	_, again := f.einvoiceOf(manager, invoice)
	require.Equal(t, text, again)
	state = f.ok(manager, "makeEInvoice", map[string]any{"invoice_id": invoice, "again": true})
	require.Nil(t, state["changed"])
	_, again = f.einvoiceOf(manager, invoice)
	require.Contains(t, again, "7788")
	f.ok(manager, "makeEInvoice", map[string]any{"invoice_id": invoice, "again": true})
	require.Equal(t, []string{"withdrawn", "ready"}, f.einvoices(invoice), "made again although nothing changed")

	note := f.invoice("credit_note", "sent", customer)
	f.exec(`UPDATE invoices SET credited_invoice_id = $2 WHERE id = $1`, note, invoice)
	f.ok(manager, "makeEInvoice", map[string]any{"invoice_id": note})
	name, text = f.einvoiceOf(manager, note)
	require.Equal(t, "Credit note INV-"+note[:4]+".xml", name)
	require.Contains(t, text, "<CreditNote ")
	require.Contains(t, text, "INV-"+invoice[:4])

	for what, id := range map[string]string{
		"Issue it first":                    f.invoice("sales", "draft", customer),
		"It is cancelled":                   f.invoice("sales", "voided", customer),
		"Only invoices and credit notes to": f.invoice("purchase", "sent", f.supplier()),
	} {
		f.refused(manager, "makeEInvoice", map[string]any{"invoice_id": id}, http.StatusUnprocessableEntity, what)
		require.Contains(t, f.ok(manager, "getEInvoice", map[string]any{"invoice_id": id})["reason"], what)
	}
}

func TestEInvoice_OnlyForWhoMaySeeTheInvoice(t *testing.T) {
	f := newPDFFlow(t)
	f.placed()
	manager := f.scope("boss", "manager")
	invoice := f.invoice("sales", "sent", f.buyer("Kenya"))
	ask := map[string]any{"invoice_id": invoice}
	f.ok(manager, "makeEInvoice", ask)

	otherCompany, otherTenant, strangers := uuid.NewString(), uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(f.ctx, t, f.owner, f.tenantID, otherCompany, "Nile", "Nile 2")
	testutil.SeedIntegrationTenantAndCompany(f.ctx, t, f.owner, otherTenant, strangers, "Other", "Other")
	elsewhere, stranger := f.scope("boss", "tenant_admin"), f.scope("boss", "tenant_admin")
	elsewhere.CompanyID, stranger.TenantID, stranger.CompanyID = otherCompany, otherTenant, strangers
	for _, fn := range []string{"getEInvoice", "makeEInvoice", "getEInvoiceFile"} {
		f.refused(stranger, fn, ask, http.StatusNotFound, "")
		f.refused(elsewhere, fn, ask, http.StatusNotFound, "")
		f.refused(f.scope("staff", "employee"), fn, ask, http.StatusForbidden, "")
	}
	require.NoError(t, f.deps.TxMgr.WithTx(tenant.WithScope(f.ctx, stranger), func(ctx context.Context, _ db.Tx) error {
		var seen int
		if err := db.TxFromContext(ctx).QueryRow(ctx, `SELECT count(*) FROM einvoice_documents`).Scan(&seen); err != nil {
			return err
		}
		require.Zero(t, seen, "another tenant's rows are visible")
		return nil
	}))

	reader := f.scope("clerk", "employee")
	reader.RoleID = seedCustomRole(f.ctx, t, f.owner, f.tenantID, `{}`, "invoice:view", "customer:view")
	require.Equal(t, false, f.ok(reader, "getEInvoice", ask)["can_make"])
	f.einvoiceOf(reader, invoice)
	f.refused(reader, "makeEInvoice", ask, http.StatusForbidden, "")

	// The file says where the customer is: a role that hides it gets neither the
	// file nor what is missing from it.
	unmade := map[string]any{"invoice_id": f.invoice("sales", "sent", f.buyer("Atlantis"))}
	for _, hidden := range []string{`{"customer":{"tax_id":false}}`, `{"customer":{"billing_country":false}}`, `{"invoice":{"total":false}}`} {
		clerk := f.scope("clerk", "employee")
		clerk.RoleID = seedCustomRole(f.ctx, t, f.owner, f.tenantID, hidden, "invoice:view", "invoice:edit", "customer:view")
		f.refused(clerk, "getEInvoiceFile", ask, http.StatusForbidden, "does not show everything")
		f.refused(clerk, "makeEInvoice", unmade, http.StatusForbidden, "does not show everything")
		state := f.ok(clerk, "getEInvoice", unmade)
		require.Empty(t, state["problems"], hidden)
		require.NotContains(t, fmt.Sprint(state), "Atlantis")
		require.Contains(t, state["reason"], "does not show everything")
	}
}

// Cancelling the invoice takes its electronic form back; one that was submitted
// is only corrected with a credit note.
func TestEInvoice_FollowsACancelledInvoice(t *testing.T) {
	b := newFinanceBooks(t, permissiveIntegrationAuthPort{})
	b.exec(b.ctx, `UPDATE companies SET address = '1 River Street', city = 'Cairo', country = 'Egypt', tax_id = 'TAX-9' WHERE id = $1`, b.companyID)
	customer := b.create("Customer", map[string]any{"full_name": "Ada", "billing_country": "Kenya"})
	states := func(id string) int {
		return b.count(`SELECT count(*) FROM einvoice_documents WHERE invoice_id = $1 AND state = 'withdrawn'`, id)
	}
	invoice := b.issue("2025-01-10", 1000, map[string]any{"customer_id": customer, "customer_name": "Ada"})
	b.mustCall("makeEInvoice", map[string]any{"invoice_id": invoice})
	_, err := b.fin.Invoices().Update(b.ctx, invoice, map[string]any{"status": "cancelled"})
	require.NoError(t, err)
	require.Equal(t, 1, states(invoice))
	_, err = b.call(b.ctx, "getEInvoiceFile", map[string]any{"invoice_id": invoice})
	require.ErrorContains(t, err, "It is cancelled")
	require.Equal(t, 2, b.count(`SELECT count(*) FROM audit_logs WHERE entity_id = $1 AND action IN ('make_einvoice', 'withdraw_einvoice')`, invoice))

	invoice = b.issue("2025-01-11", 500, map[string]any{"customer_id": customer, "customer_name": "Ada"})
	b.mustCall("makeEInvoice", map[string]any{"invoice_id": invoice})
	b.exec(b.ctx, `UPDATE einvoice_documents SET state = 'submitted' WHERE invoice_id = $1`, invoice)
	_, err = b.fin.Invoices().Update(b.ctx, invoice, map[string]any{"status": "cancelled"})
	require.ErrorContains(t, err, "Correct it with a credit note")
	require.Equal(t, "sent", crud.Stringify(b.get("Invoice", invoice)["status"]))
	_, err = b.call(b.ctx, "makeEInvoice", map[string]any{"invoice_id": invoice, "again": true})
	require.ErrorContains(t, err, "was submitted")
}

func TestEInvoice_GoesOutWithTheEmail(t *testing.T) {
	f := newPDFFlow(t)
	f.placed()
	manager := f.scope("boss", "manager")
	customer := f.buyer("Kenya")
	send := func(invoice string) map[string]any { return map[string]any{"document": "invoice", "id": invoice} }
	plain := f.invoice("sales", "sent", customer)
	f.ok(manager, "emailSalesDocument", send(plain))
	require.Len(t, f.mail.all()[0].Attachments, 1, "a company that did not ask for it")
	require.Empty(t, f.einvoices(plain))

	f.setting("einvoice_attach", "true")
	invoice := f.invoice("sales", "sent", customer)
	f.ok(manager, "makeEInvoice", map[string]any{"invoice_id": invoice})
	f.exec(`UPDATE customers SET tax_id = '7788' WHERE id = $1`, customer)
	f.ok(manager, "emailSalesDocument", send(invoice))
	files := f.mail.all()[1].Attachments
	require.Len(t, files, 2)
	require.Equal(t, []string{"Invoice INV-" + invoice[:4] + ".xml", "application/xml"}, []string{files[1].Filename, files[1].ContentType})
	first := string(files[1].Content)
	require.Contains(t, first, "7788", "the first email carries what the PDF beside it says")
	_, kept := f.einvoiceOf(manager, invoice)
	require.Equal(t, kept, first)

	// Sent again, it is the same one, as the PDF is.
	f.exec(`UPDATE customers SET tax_id = '9900' WHERE id = $1`, customer)
	f.ok(manager, "emailSalesDocument", send(invoice))
	require.Equal(t, first, string(f.mail.all()[2].Attachments[1].Content))
	require.Equal(t, []string{"withdrawn", "ready"}, f.einvoices(invoice))

	// One that lacks something is not sent half, by hand or by the queue.
	nowhere := f.invoice("sales", "sent", f.buyer(""))
	f.refused(manager, "emailSalesDocument", send(nowhere), http.StatusUnprocessableEntity, "The customer has no country")
	queued := f.invoice("sales", "sent", f.buyer(""))
	f.queue(queued, "")
	f.runQueue()
	require.Equal(t, "failed", f.emailOf(queued)["state"])
	require.Contains(t, f.emailOf(queued)["problem"], "The customer has no country")
	require.Len(t, f.mail.all(), 3)
	good := f.invoice("sales", "sent", customer)
	f.queue(good, "")
	f.runQueue()
	require.Len(t, f.mail.all()[3].Attachments, 2)

	// An invoice from before the books were kept here has no electronic form.
	opening := f.invoice("sales", "sent", customer)
	f.exec(`WITH set AS (INSERT INTO opening_balances (tenant_id, company_id, cutover_date, status, posted_at) VALUES ($2, $3, '2026-01-01', 'posted', now()) RETURNING id)
		UPDATE invoices SET is_opening = true, opening_balance_id = (SELECT id FROM set) WHERE id = $1`, opening, f.tenantID, f.company)
	f.ok(manager, "emailSalesDocument", send(opening))
	require.Len(t, f.mail.all()[4].Attachments, 1)

	// The file goes to an address of the clerk's own only if they may read it.
	clerk := f.scope("clerk", "employee")
	clerk.RoleID = seedCustomRole(f.ctx, t, f.owner, f.tenantID, `{"customer":{"postal_code":false}}`, "invoice:view", "invoice:edit", "customer:view")
	f.exec(`UPDATE customers SET postal_code = '00100' WHERE id = $1`, customer)
	own := send(good)
	own["to"] = "clerk@example.test"
	f.refused(clerk, "emailSalesDocument", own, http.StatusForbidden, "does not show everything")
}

func TestInvoiceQR_IsPrintedWhereTheCompanyTurnsItOn(t *testing.T) {
	f := newPDFFlow(t)
	manager := f.scope("boss", "manager")
	invoice := f.invoice("sales", "sent", f.customer("boss"))
	ask, pdf := map[string]any{"invoice_id": invoice}, map[string]any{"document": "invoice", "id": invoice}
	require.Empty(t, f.ok(manager, "getInvoiceQr", ask)["text"])
	_, before := f.pdf(manager, "getSalesDocumentPdf", pdf)

	f.setting("invoice_qr", "true")
	raw, err := base64.StdEncoding.DecodeString(f.ok(manager, "getInvoiceQr", ask)["text"].(string))
	require.NoError(t, err)
	var fields []string
	for i := 0; len(raw) > 0; i++ {
		require.Equal(t, byte(i+1), raw[0])
		size := int(raw[1])
		fields, raw = append(fields, string(raw[2:2+size])), raw[2+size:]
	}
	require.Len(t, fields, 5)
	require.Equal(t, []string{"Nile", "TAX-9", "114.00", "14.00"}, []string{fields[0], fields[1], fields[3], fields[4]})
	require.True(t, strings.HasSuffix(fields[2], "Z"), fields[2])
	_, after := f.pdf(manager, "getSalesDocumentPdf", pdf)
	require.NotEqual(t, before, after)

	draft := f.invoice("sales", "draft", f.customer("boss"))
	require.Empty(t, f.ok(manager, "getInvoiceQr", map[string]any{"invoice_id": draft})["text"])
	clerk := f.scope("clerk", "employee")
	clerk.RoleID = seedCustomRole(f.ctx, t, f.owner, f.tenantID, `{"invoice":{"total":false}}`, "invoice:view")
	require.Empty(t, f.ok(clerk, "getInvoiceQr", ask)["text"], "the code holds a total the role hides")
	f.exec(`UPDATE companies SET tax_id = '' WHERE id = $1`, f.company)
	require.Empty(t, f.ok(manager, "getInvoiceQr", ask)["text"], "a company without a tax number")
}

// What a till wrote adds up in the electronic form too: the sale's discount is
// in its lines, and the service charge is one more of them.
func TestEInvoice_OfATillSale(t *testing.T) {
	till := newTillFixture(t)
	// The till's company is every till test's: the next one finds it as it was.
	var began time.Time
	var address, city, country, taxID *string
	require.NoError(t, till.db.QueryRow(till.ctx, `SELECT clock_timestamp(), address, city, country, tax_id FROM companies WHERE id = $1`, till.companyID).
		Scan(&began, &address, &city, &country, &taxID))
	t.Cleanup(func() {
		ctx := context.WithoutCancel(till.ctx)
		for q, args := range map[string][]any{
			`UPDATE companies SET address = $2, city = $3, country = $4, tax_id = $5 WHERE id = $1`:           {till.companyID, address, city, country, taxID},
			`UPDATE products SET sku = sku || '-' || id WHERE company_id = $1 AND sku = 'SYS-SERVICE-CHARGE'`: {till.companyID},
			`DELETE FROM tax_rate_history WHERE company_id = $1 AND in_force_from >= $2`:                      {till.companyID, began},
		} {
			if _, err := till.db.Exec(ctx, q, args...); err != nil {
				t.Error(err)
			}
		}
	})
	seedSaleJournalChart(till.ctx, t, till.db, till.tenantID, till.companyID, []saleJournalAccount{
		{"2200", "Sales Tax Payable", "liability", "sales_tax_payable"},
		{"4110", "Service Charge Income", "revenue", "service_charge_revenue"},
	})
	till.salesTax(t, 5)
	till.posSetting(t, till.companyID, "service_charge_pct", "10")
	plate, drink, customer := till.product(t, "Plate", 50), till.product(t, "Drink", 50), uuid.NewString()
	exec := func(q string, args ...any) {
		t.Helper()
		_, err := till.db.Exec(till.ctx, q, args...)
		require.NoError(t, err, q)
	}
	exec(`UPDATE products SET item_code = '2106.90', item_code_list = 'hs' WHERE id = $1`, plate)
	exec(`INSERT INTO customers (id, tenant_id, company_id, full_name, status, country) VALUES ($1, $2, $3, 'Ada', 'active', 'Kenya')`, customer, till.tenantID, till.companyID)
	exec(`UPDATE companies SET address = '1 River Street', city = 'Cairo', country = 'Egypt', tax_id = 'TAX-9' WHERE id = $1`, till.companyID)

	// 100.00 less 10.00, a 9.00 service charge, and 5% tax: 4.95.
	req := till.cashSale(50, plate, drink)
	charge := decimal.NewFromInt(9)
	req.OrderType, req.CustomerID, req.ServiceCharge = "dine_in", customer, &charge
	req.Discount, req.Tax, req.Total = decimal.NewFromInt(10), decimal.NewFromFloat(4.95), decimal.NewFromFloat(103.95)
	req.AmountReceived = req.Total
	sale, err := till.services.sales.ProcessSaleTransaction(till.scoped, req)
	require.NoError(t, err)
	var invoice string
	require.NoError(t, till.db.QueryRow(till.ctx, `SELECT id FROM invoices WHERE sale_id = $1`, sale.SaleID).Scan(&invoice))

	deps := till.services.deps
	books := financeservice.NewService(deps, financerepo.NewRepository(till.db))
	made, err := books.MakeEInvoice(till.scoped, financetypes.MakeEInvoiceRequest{InvoiceID: invoice})
	require.NoError(t, err)
	require.Equal(t, "ready", made.State)
	file, err := books.GetEInvoiceFile(till.scoped, financetypes.EInvoiceRequest{InvoiceID: invoice})
	require.NoError(t, err)
	var read struct {
		Lines []struct {
			Net  string `xml:"LineExtensionAmount"`
			Code struct {
				Value string `xml:",chardata"`
				List  string `xml:"listID,attr"`
			} `xml:"Item>CommodityClassification>ItemClassificationCode"`
		} `xml:"InvoiceLine"`
		Tax     string `xml:"TaxTotal>TaxAmount"`
		Taxable string `xml:"TaxTotal>TaxSubtotal>TaxableAmount"`
		Payable string `xml:"LegalMonetaryTotal>PayableAmount"`
	}
	require.NoError(t, xml.Unmarshal(file.Content, &read), string(file.Content))
	require.Len(t, read.Lines, 3)
	require.Equal(t, []string{"45.00", "45.00", "9.00"}, []string{read.Lines[0].Net, read.Lines[1].Net, read.Lines[2].Net})
	require.Equal(t, []string{"2106.90", "HS"}, []string{read.Lines[0].Code.Value, read.Lines[0].Code.List})
	require.Equal(t, []string{"99.00", "4.95", "103.95"}, []string{read.Taxable, read.Tax, read.Payable})
}

// The forms and the product import write what an electronic invoice reads.
func TestEInvoice_FieldsAreKeptByFormsAndImport(t *testing.T) {
	f := newPDFFlow(t)
	manager := f.scope("boss", "manager")
	products := catalogservice.NewService(f.deps)
	reg := crud.NewServiceRegistry()
	catalog.RegisterCRUDServices(reg.Binder(), products)
	entities := adaptershttp.NewEntityHandler(f.deps.CRUD, f.deps.TxMgr, nil, outbox.NewPostgresOutbox(f.owner), authztest.RealAuthorizationPort()).WithRegistry(reg).Routes()
	save := func(want int, method, path string, body map[string]any) (string, map[string]any) {
		t.Helper()
		h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { entities.ServeHTTP(w, r.WithContext(f.as(manager))) })
		rec := doEntityRequestIT(t, h, method, path, body)
		require.Equal(t, want, rec.Code, rec.Body.String())
		var out struct {
			Data map[string]any `json:"data"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return crud.Stringify(out.Data["id"]), out.Data
	}
	id, row := save(http.StatusCreated, http.MethodPost, "/Product/", map[string]any{"name": "Tea", "sku": "TEA", "price": 5, "item_code": " 0902.30 ", "item_code_list": "HS"})
	require.Equal(t, []any{"0902.30", "hs"}, []any{row["item_code"], row["item_code_list"]})
	save(http.StatusUnprocessableEntity, http.MethodPut, "/Product/"+id, map[string]any{"item_code": "tea leaves", "item_code_list": "hs"})
	_, row = save(http.StatusOK, http.MethodPut, "/Product/"+id, map[string]any{"item_code": "50201713", "item_code_list": "unspsc"})
	require.Equal(t, []any{"50201713", "unspsc"}, []any{row["item_code"], row["item_code_list"]})
	_, row = save(http.StatusCreated, http.MethodPost, "/Customer/", map[string]any{"full_name": "Ada", "country": "Kenya", "postal_code": "00100"})
	require.Equal(t, []any{"Kenya", "00100"}, []any{row["country"], row["postal_code"]})

	out, err := products.ImportProducts(tenant.WithScope(f.ctx, manager), catalogtypes.ImportProductsRequest{Products: []catalogtypes.ProductImportItem{
		{Name: "Tea", SKU: "TEA", ItemCode: "0902.40", ItemCodeList: "hs"},
		{Name: "Cup", SKU: "CUP", ItemCode: "cup", ItemCodeList: "hs"},
	}})
	require.NoError(t, err)
	require.Equal(t, "update", out.Rows[0].Action)
	require.NotEmpty(t, out.Rows[1].Error)
	_, row = save(http.StatusOK, http.MethodGet, "/Product/"+id, nil)
	require.Equal(t, []any{"0902.40", "hs"}, []any{row["item_code"], row["item_code_list"]})
}
