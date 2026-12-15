package service

import (
	"strings"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// The template preview goes through the till receipt: the company's seller
// block, the template's texts, a sample sale; it issues nothing.
func TestPreviewReceiptTemplate_RendersTillReceipt(t *testing.T) {
	h, _ := newReceiptHarness(t, permissiveAuthPort{})
	h.repo.Seed("ReceiptTemplate", map[string]any{
		"id": "rt2", "tenant_id": "t1", "company_id": "c1", "is_active": true,
		"header_text": "Welcome <b>in</b>", "promotional_message": "10% off next visit",
	})
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "manager")

	res, err := h.svc.PreviewReceiptTemplate(ctx, ReceiptTemplatePreviewRequest{TemplateID: "rt2"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Tax ID: TAX-123", "Welcome &lt;b&gt;in&lt;/b&gt;", "10% off next visit", "Cotton T-shirt", `class="barcode"`} {
		if !strings.Contains(res.HTML, want) {
			t.Errorf("preview lacks %q", want)
		}
	}
	// The header text is the shop's masthead: the company's name is not
	// printed above it a second time.
	if strings.Contains(res.HTML, "Noor Trading LLC") {
		t.Error("the company name prints as well as the header text")
	}
	if strings.Contains(res.HTML, "COPY") {
		t.Error("preview is marked as a copy")
	}
	if rows := receiptRows(t, h); len(rows) != 0 {
		t.Fatalf("a preview issued %d receipts", len(rows))
	}
}

func TestPreviewReceiptTemplate_OtherCompanyNotFound(t *testing.T) {
	h, _ := newReceiptHarness(t, permissiveAuthPort{})
	h.repo.Seed("ReceiptTemplate", map[string]any{"id": "rt-other", "tenant_id": "t1", "company_id": "c2"})
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "manager")

	if _, err := h.svc.PreviewReceiptTemplate(ctx, ReceiptTemplatePreviewRequest{TemplateID: "rt-other"}); !apperr.IsNotFound(err) {
		t.Fatalf("want not found, got %v", err)
	}
	if _, err := h.svc.PreviewReceiptTemplate(ctx, ReceiptTemplatePreviewRequest{}); err == nil {
		t.Fatal("empty template_id accepted")
	}
}

// The template's print switches, paper width and type size change the
// printout; a template that never set them prints every part.
func TestPreviewReceiptTemplate_PrintOptions(t *testing.T) {
	h, _ := newReceiptHarness(t, permissiveAuthPort{})
	company, _ := h.repo.Get(t.Context(), "Company", "c1")
	company["logo_url"] = "https://cdn.example.test/logo.png"
	h.repo.Seed("Company", company)
	h.repo.Seed("ReceiptTemplate", map[string]any{
		"id": "all", "tenant_id": "t1", "company_id": "c1", "is_active": true,
		"show_company_logo": true, "show_barcode": true, "show_customer_info": true, "show_cashier_name": true,
	})
	h.repo.Seed("ReceiptTemplate", map[string]any{
		"id": "lean", "tenant_id": "t1", "company_id": "c1", "is_active": true,
		"show_company_logo": false, "show_barcode": false, "show_customer_info": false, "show_cashier_name": false,
		"paper_size": "58", "font_size": "large",
	})
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "manager")
	parts := map[string]string{
		"logo": "logo.png", "barcode": `class="barcode"`, "customer": "Walk-in customer", "cashier": "<span>Cashier</span>",
	}

	all, err := h.svc.PreviewReceiptTemplate(ctx, ReceiptTemplatePreviewRequest{TemplateID: "all"})
	if err != nil {
		t.Fatal(err)
	}
	for part, marker := range parts {
		if !strings.Contains(all.HTML, marker) {
			t.Errorf("the full template does not print the %s", part)
		}
	}
	if strings.Contains(all.HTML, `class="paper-`) || strings.Contains(all.HTML, "font-large\"") {
		t.Error("the full template is not the default 80 mm, medium type")
	}

	lean, err := h.svc.PreviewReceiptTemplate(ctx, ReceiptTemplatePreviewRequest{TemplateID: "lean"})
	if err != nil {
		t.Fatal(err)
	}
	for part, marker := range parts {
		if strings.Contains(lean.HTML, marker) {
			t.Errorf("the lean template still prints the %s", part)
		}
	}
	for _, want := range []string{`class="paper-58 font-large"`, "size: 58mm auto"} {
		if !strings.Contains(lean.HTML, want) {
			t.Errorf("the lean template lacks %q", want)
		}
	}
}
