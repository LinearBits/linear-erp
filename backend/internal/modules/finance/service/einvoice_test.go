package service

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/finance/einvoice"
	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

// shelf keeps electronic invoices as the table does: one that is not withdrawn
// for each invoice.
type shelf struct {
	*stubFinanceRepo
	kept []types.EInvoiceRecord
}

func (s *shelf) CurrentEInvoice(_ context.Context, _, _, invoiceID string) (*types.EInvoiceRecord, error) {
	for _, e := range s.kept {
		if e.InvoiceID == invoiceID && e.State != einvoice.Withdrawn {
			return &e, nil
		}
	}
	return nil, nil
}

func (s *shelf) InsertEInvoice(ctx context.Context, e *types.EInvoiceRecord) error {
	if there, _ := s.CurrentEInvoice(ctx, "", "", e.InvoiceID); there != nil {
		return errors.New("two electronic invoices of one invoice")
	}
	e.CreatedAt = time.Now()
	s.kept = append(s.kept, *e)
	return nil
}

func (s *shelf) MoveEInvoice(_ context.Context, e *types.EInvoiceRecord, from string) error {
	i := slices.IndexFunc(s.kept, func(k types.EInvoiceRecord) bool { return k.ID == e.ID && k.State == from })
	if i < 0 {
		return apperr.Conflict("moved meanwhile")
	}
	s.kept[i] = *e
	return nil
}

func (s *shelf) states() string {
	out := make([]string, len(s.kept))
	for i, e := range s.kept {
		out[i] = e.State
	}
	return strings.Join(out, " ")
}

// authority is a provider that answers at once.
type authority struct {
	einvoice.Download
	result einvoice.Result
	err    error
	got    []einvoice.Made
}

func (a *authority) ID() string { return "authority" }

func (a *authority) Check(d *einvoice.Document) []einvoice.Problem {
	if d.Buyer.TaxID == "" {
		return []einvoice.Problem{{At: einvoice.AtCustomer, Message: "It wants the customer's tax number", Blocks: true}}
	}
	return nil
}

func (a *authority) HandOver(_ context.Context, made einvoice.Made) (einvoice.Result, error) {
	a.got = append(a.got, made)
	return a.result, a.err
}

func einvoiceBench(t *testing.T) (*DefaultService, context.Context, *testutil.MockEntityRepository, *shelf) {
	t.Helper()
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "name": "Nile", "legal_name": "Nile Trading LLC", "tax_id": "TAX-9",
		"address": "1 River Street\nFloor 2", "city": "Cairo", "country": "Egypt", "currency": "EGP", "timezone": "UTC", "email": "hello@nile.test"})
	mock.Seed("Customer", map[string]any{"id": "cu", "tenant_id": "t1", "company_id": "c1", "full_name": "Ada Ltd", "tax_id": "77", "email": "ada@example.test",
		"phone": "555", "billing_address": "2 Hill Road", "billing_city": "Nairobi", "country": "Kenya", "postal_code": "00100"})
	mock.Seed("Product", map[string]any{"id": "tea", "tenant_id": "t1", "company_id": "c1", "name": "Tea", "sku": "T-1", "barcode": "4006381333931",
		"item_code": "0902.30", "item_code_list": "hs", "country_of_origin": "India", "is_active": true})
	prior := crud.DefaultRegistry()
	crud.SetDefaultRegistryForTest(crud.NewServiceRegistry())
	entitypolicy.RegisterEntitySupport("Invoice", entitypolicy.SupportImplemented)
	t.Cleanup(func() {
		crud.SetDefaultRegistryForTest(prior)
		entitypolicy.UnregisterEntitySupport("Invoice")
	})
	repo := &shelf{stubFinanceRepo: &stubFinanceRepo{}}
	svc, ctx := newHookTestService(t, mock, repo.stubFinanceRepo)
	svc.financeRepo, svc.catalog = repo, plugincaps.NewCRUDCatalogLookup(svc.deps.CRUD)
	svc.deps.Registry.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
	return svc, tenant.WithScope(ctx, tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "tenant_admin"}), mock, repo
}

func issued(id string, more map[string]any) map[string]any {
	row := map[string]any{"id": id, "tenant_id": "t1", "company_id": "c1", "invoice_number": strings.ToUpper(id), "invoice_type": "sales",
		"status": "sent", "customer_id": "cu", "customer_name": "Ada Ltd", "currency": "EGP", "invoice_date": "2026-03-02", "due_at": "2026-04-01",
		"payment_terms": "net_30", "subtotal": 100.0, "tax": 14.0, "total": 114.0, "discount": 0.0,
		"items": []any{map[string]any{"product_id": "tea", "product_name": "Tea", "quantity": 2.0, "unit_price": 50.0, "unit_of_measure": "kg",
			"subtotal": 100.0, "tax_amount": 14.0, "taxes": []any{map[string]any{"name": "VAT 14%", "rate": 14.0, "amount": 14.0}}}}}
	for k, v := range more {
		row[k] = v
	}
	return row
}

func TestEInvoiceReadsTheStoredDocument(t *testing.T) {
	svc, ctx, mock, _ := einvoiceBench(t)
	vat := func(amount float64) []any {
		return []any{map[string]any{"name": "VAT", "rate": 14.0, "amount": amount}}
	}
	mock.Seed("Invoice", issued("inv-1", nil))
	type lineAmounts struct{ gross, discount, net, share, tax int64 }
	for name, tc := range map[string]struct {
		row      map[string]any
		discount int64
		lines    []lineAmounts
	}{
		"plain": {issued("a", nil), 0, []lineAmounts{{10000, 0, 10000, 0, 1400}}},
		// 10% off a line of 100, then 9 off the document of 90 + 60.
		"discounts": {issued("b", map[string]any{"discount": 9.0, "subtotal": 141.0, "tax": 19.74, "total": 160.74, "items": []any{
			map[string]any{"description": "Tea", "quantity": 2.0, "unit_price": 50.0, "discount": 10.0, "discount_type": "percent", "subtotal": 90.0, "tax_amount": 11.84, "taxes": vat(11.84)},
			map[string]any{"description": "Cups", "quantity": 3.0, "unit_price": 20.0, "subtotal": 60.0, "tax_amount": 7.9, "taxes": vat(7.9)},
		}}), 900, []lineAmounts{{10000, 1000, 9000, 540, 1184}, {6000, 0, 6000, 360, 790}}},
		// 114 with its tax inside, 11.40 off: 102.60 holds 12.60 of tax.
		"tax in the price": {issued("c", map[string]any{"discount": 11.4, "subtotal": 90.0, "tax": 12.6, "total": 102.6, "items": []any{
			map[string]any{"description": "Tea", "quantity": 1.0, "unit_price": 114.0, "subtotal": 101.4, "tax_amount": 12.6, "taxes": vat(12.6)},
		}}), 1140, []lineAmounts{{10140, 0, 10140, 1140, 1260}}},
		// A till stores what was paid after every discount.
		"till": {issued("d", map[string]any{"discount": 10.0, "subtotal": 90.0, "tax": 12.6, "total": 102.6, "items": []any{
			map[string]any{"item_name": "Tea", "quantity": 2.0, "unit_price": 50.0, "line_total": 90.0, "discount_total": 10.0, "tax_total": 12.6,
				"taxes": []any{map[string]any{"tax_name": "VAT", "tax_rate": 14.0, "tax_amount": 12.6}}},
		}}), 0, []lineAmounts{{10000, 1000, 9000, 0, 1260}}},
		"packs": {issued("e", map[string]any{"items": []any{
			map[string]any{"product_name": "Tea", "quantity": 24.0, "unit_price": 4.16666667, "pack_quantity": 2.0, "units_per_pack": 12.0, "pack_price": 50.0,
				"unit_of_measure": "Case", "subtotal": 100.0, "tax_amount": 14.0, "taxes": vat(14)},
		}}), 0, []lineAmounts{{10000, 0, 10000, 0, 1400}}},
		"only the product is named": {issued("g", map[string]any{"items": []any{
			map[string]any{"product_id": "tea", "quantity": 2.0, "unit_price": 50.0, "subtotal": 100.0, "tax_amount": 14.0, "taxes": vat(14)},
		}}), 0, []lineAmounts{{10000, 0, 10000, 0, 1400}}},
		"before the split was kept": {issued("f", map[string]any{"items": []any{
			map[string]any{"product_name": "Tea", "quantity": 2.0, "unit_price": 50.0, "subtotal": 100.0, "tax_amount": 14.0},
		}}), 0, []lineAmounts{{10000, 0, 10000, 0, 1400}}},
	} {
		t.Run(name, func(t *testing.T) {
			doc, err := svc.einvoiceOf(ctx, tc.row)
			if err != nil {
				t.Fatal(err)
			}
			if err := einvoice.Refusal(doc.Check()); err != nil {
				t.Fatal(err)
			}
			if doc.Discount != tc.discount || len(doc.Lines) != len(tc.lines) {
				t.Fatalf("discount %d on %d lines", doc.Discount, len(doc.Lines))
			}
			for i, l := range doc.Lines {
				if got := (lineAmounts{l.Gross, l.Discount, l.Net, l.Share, l.Tax}); got != tc.lines[i] {
					t.Errorf("line %d is %+v, want %+v", i+1, got, tc.lines[i])
				}
				if l.Taxes[0].Rate != 14 {
					t.Errorf("line %d is taxed at %v", i+1, l.Taxes)
				}
			}
		})
	}

	doc, err := svc.einvoiceOf(ctx, issued("cn-1", map[string]any{"invoice_type": "credit_note", "credited_invoice_id": "inv-1", "customer_address": "9 New Road"}))
	if err != nil {
		t.Fatal(err)
	}
	xml := string(doc.UBL())
	for _, want := range []string{"<CreditNote ", "INV-1", "2026-03-02", "Nile Trading LLC", "1 River Street, Floor 2", "9 New Road", "4006381333931", ">0902.30<", ">KE<", ">IN<"} {
		if !strings.Contains(xml, want) {
			t.Errorf("the credit note does not say %q", want)
		}
	}
	for _, private := range []string{"ada@example.test", "555", "2 Hill Road"} {
		if strings.Contains(xml, private) {
			t.Errorf("the file says %q", private)
		}
	}
}

func TestPlainRateIsOnlyOneThatIsSure(t *testing.T) {
	for _, tc := range []struct {
		base, tax int64
		rate      float64
		known     bool
	}{
		{10000, 1400, 14, true}, {3333, 467, 14, true}, {80000, 10000, 12.5, true}, {10000, 888, 0, false},
		{10, 1, 0, false}, {0, 5, 0, false}, {10000, 0, 0, false},
	} {
		if rate, ok := plainRate(tc.base, tc.tax); rate != tc.rate || ok != tc.known {
			t.Errorf("%d on %d is %v %v", tc.tax, tc.base, rate, ok)
		}
	}
}

func TestEInvoiceStatesOfAProviderThatAnswers(t *testing.T) {
	svc, ctx, mock, repo := einvoiceBench(t)
	office, told := &authority{}, &recordingDrawerOutbox{}
	svc.einvoices = office
	crud.DefaultRegistry().SetOutbox(told)
	make := func(id string, again bool) (*types.EInvoice, error) {
		return svc.MakeEInvoice(ctx, types.MakeEInvoiceRequest{InvoiceID: id, Again: again})
	}
	mock.Seed("Invoice", issued("inv-1", nil))

	office.err = errors.New("no answer")
	_, err := make("inv-1", false)
	if err == nil {
		t.Fatal("an unreachable provider is not told")
	}
	if repo.states() != "ready" {
		t.Fatalf("after no answer: %s, %v", repo.states(), err)
	}

	if _, err := make("inv-1", true); err == nil || len(office.got) != 2 || office.got[0].ID != office.got[1].ID || repo.states() != "ready" {
		t.Fatalf("asked again after no answer: %v, %d", err, len(office.got))
	}

	office.err, office.result = nil, einvoice.Result{State: einvoice.Rejected, Reference: "R-1", Messages: []string{"The tax number is not registered."}}
	customer, _ := mock.Get(ctx, "Customer", "cu")
	customer["tax_id"] = "78"
	mock.Seed("Customer", customer)
	out, err := make("inv-1", true)
	if err != nil {
		t.Fatal(err)
	}
	if out.State != einvoice.Rejected || out.Reference != "R-1" || len(out.Messages) != 1 || !out.CanMake {
		t.Fatalf("rejected: %+v", out)
	}
	if _, err := svc.EInvoiceFile(ctx, "inv-1", true); err == nil || !strings.Contains(err.Error(), "rejected") {
		t.Fatalf("a rejected one is sent to the customer: %v", err)
	}

	office.result = einvoice.Result{State: einvoice.Accepted, Reference: "A-1"}
	if out, err = make("inv-1", true); err != nil || out.State != einvoice.Accepted || out.CanMake {
		t.Fatalf("accepted: %+v, %v", out, err)
	}
	if repo.states() != "withdrawn withdrawn accepted" {
		t.Fatalf("history: %s", repo.states())
	}
	if len(office.got) != 4 || office.got[3].ID != repo.kept[2].ID || !strings.Contains(string(office.got[3].XML), "78") {
		t.Fatalf("handed over: %d", len(office.got))
	}
	news := map[string][]string{}
	for _, event := range told.events {
		change, status := events.RecordChangeOf(event)
		news[event.EntityID] = append(news[event.EntityID], change+" "+status)
		if _, whole := event.Payload["content"]; whole || event.Payload["invoice_id"] != "inv-1" {
			t.Errorf("the workflows are told %v", event.Payload)
		}
	}
	for i, want := range []string{
		"created ready, updated withdrawn", "created ready, updated rejected, updated withdrawn", "created ready, updated accepted",
	} {
		if got := strings.Join(news[repo.kept[i].ID], ", "); got != want {
			t.Errorf("electronic invoice %d: the workflows are told %q, want %q", i+1, got, want)
		}
	}
	if _, err := make("inv-1", true); apperr.HTTPStatus(err) != 409 {
		t.Fatalf("made again after it was accepted: %v", err)
	}
	if _, err := svc.Invoices().Update(ctx, "inv-1", map[string]any{"status": "cancelled"}); err == nil || !strings.Contains(err.Error(), "credit note") {
		t.Fatalf("cancelled after it was accepted: %v", err)
	}
	if file, err := svc.EInvoiceFile(ctx, "inv-1", true); err != nil || file.Name != "Invoice INV-1.xml" {
		t.Fatalf("accepted file: %+v, %v", file, err)
	}

	delete(customer, "tax_id")
	mock.Seed("Customer", customer)
	mock.Seed("Invoice", issued("inv-2", nil))
	if _, err := make("inv-2", false); err == nil || !strings.Contains(err.Error(), "It wants the customer's tax number") {
		t.Fatalf("the provider's own check: %v", err)
	}
	office.result = einvoice.Result{State: "lost"}
	customer["tax_id"] = "78"
	mock.Seed("Customer", customer)
	if _, err := make("inv-2", false); err == nil {
		t.Fatal("a state nobody knows is taken")
	}
}
