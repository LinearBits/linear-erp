package service

import (
	"context"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/templateengine"
	"github.com/LinearBits/linear-erp/internal/pkg/validitywindow"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// ReceiptTemplatePreviewRequest names the receipt template to preview.
type ReceiptTemplatePreviewRequest struct {
	TemplateID string `json:"template_id"`
	// Language is the display language of whoever previews it ("ar" shows
	// the Arabic, right-to-left receipt); empty shows English.
	Language string `json:"language"`
}

// ReceiptTemplatePreviewResponse is a sample receipt rendered with the
// template's texts.
type ReceiptTemplatePreviewResponse struct {
	HTML string `json:"html"`
}

// receiptTemplateTexts are the receipt template's fields the till receipt
// prints.
var receiptTemplateTexts = []string{"header_text", "footer_text", "promotional_message"}

// receiptTemplateShows are the template's print switches and the document
// flag that hides each part when the switch is off (the columns default to
// on, so a template that never set them prints everything).
var receiptTemplateShows = map[string]string{
	"show_company_logo":  "hide_logo",
	"show_barcode":       "hide_barcode",
	"show_customer_info": "hide_customer",
	"show_cashier_name":  "hide_cashier",
}

// applyReceiptTemplate copies a receipt template's texts, print switches,
// paper width and type size onto the receipt document.
func applyReceiptTemplate(document, tpl map[string]any) {
	for _, key := range receiptTemplateTexts {
		document[key] = strings.TrimSpace(crud.Stringify(tpl[key]))
	}
	for show, hide := range receiptTemplateShows {
		if v, ok := tpl[show].(bool); ok && !v {
			document[hide] = true
		}
	}
	switch strings.ToUpper(strings.TrimSpace(crud.Stringify(tpl["paper_size"]))) {
	case "58":
		document["paper"] = "58"
	case "A4":
		document["paper"] = "a4"
	}
	switch strings.ToLower(strings.TrimSpace(crud.Stringify(tpl["font_size"]))) {
	case "small", "large":
		document["font"] = strings.ToLower(strings.TrimSpace(crud.Stringify(tpl["font_size"])))
	}
}

// receiptSeller is the company block the receipt prints: without the logo
// when the template hides it.
func receiptSeller(seller, document map[string]any) map[string]any {
	if document["hide_logo"] != true {
		return seller
	}
	out := make(map[string]any, len(seller))
	for k, v := range seller {
		out[k] = v
	}
	out["logo_url"] = ""
	return out
}

// PreviewReceiptTemplate renders a sample sale through the till receipt with
// the company's seller details and the template's texts: what the template
// will print, from the same renderer. It issues nothing.
func (s *DefaultService) PreviewReceiptTemplate(ctx context.Context, req ReceiptTemplatePreviewRequest) (*ReceiptTemplatePreviewResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.PreviewReceiptTemplate")
	defer span.End()
	id := strings.TrimSpace(req.TemplateID)
	if id == "" {
		return nil, apperr.Validation("template_id is required")
	}
	scope, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	if scope.CompanyID == "" {
		return nil, apperr.Forbidden("receipt templates require company scope")
	}
	repo := s.Repo()
	tpl, err := repo.Get(ctx, "ReceiptTemplate", id)
	if err != nil && !apperr.IsNotFound(err) {
		return nil, err
	}
	if tpl == nil || crud.Stringify(tpl["company_id"]) != scope.CompanyID {
		return nil, apperr.NotFound("ReceiptTemplate", id)
	}
	company, err := repo.Get(ctx, "Company", scope.CompanyID)
	if err != nil {
		return nil, err
	}
	seller := templateengine.Seller(company)
	labels := templateengine.ReceiptLabels(req.Language)
	title := labels["receipt"]
	if crud.Stringify(seller["tax_id"]) != "" {
		title = labels["tax_invoice"]
	}
	currency := strings.ToUpper(crud.Stringify(seller["currency"]))
	document := map[string]any{
		"title":    title,
		"number":   "INV-000001",
		"date":     time.Now().In(validitywindow.Location(crud.Stringify(company["timezone"]))),
		"currency": currency,
		"cashier":  labels["cashier"],
		"subtotal": 625.0,
		"tax":      87.5,
		"total":    712.5,
		"change":   7.5,
	}
	applyReceiptTemplate(document, tpl)
	vars := map[string]any{
		"company":  receiptSeller(seller, document),
		"document": document,
		"party":    map[string]any{"name": labels["walk_in"]},
		"lines": []any{
			map[string]any{"name": "Cotton T-shirt", "quantity": 2.0, "unit_price": 150.0, "amount": 300.0},
			map[string]any{"name": "Denim jeans", "quantity": 1.0, "unit_price": 250.0, "amount": 250.0},
			map[string]any{"name": "Socks", "quantity": 3.0, "unit_price": 25.0, "amount": 75.0},
		},
		"tenders": []any{map[string]any{"method": templateengine.ReceiptTenderLabel("cash", req.Language), "amount": 720.0}},
	}
	templateengine.ReceiptLocale(vars, document, req.Language, currency)
	html, err := s.receiptEngine.Render(ctx, templateengine.StandardReceipt, vars, nil)
	if err != nil {
		return nil, apperr.Internal("render receipt preview", err)
	}
	return &ReceiptTemplatePreviewResponse{HTML: html}, nil
}
