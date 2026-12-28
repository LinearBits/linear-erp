package templateengine

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/aymerick/raymond"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/defaultimage"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/tender"
)

// Seller is the company block every printed document carries (the
// company_header partial): its names, address, contacts and tax
// registration, from the company's settings.
func Seller(company map[string]any) map[string]any {
	field := func(key string) string { return strings.TrimSpace(conv.AsString(company[key])) }
	return map[string]any{
		"name": field("name"), "legal_name": field("legal_name"),
		"address": field("address"), "city": field("city"), "country": field("country"),
		"phone": field("phone"), "email": field("email"), "website": field("website"),
		"tax_id": field("tax_id"), "registration_number": field("registration_number"),
		// A logo preset (default:logo/…) is drawn with the company initials.
		"logo_url": defaultimage.DocumentSrc(field("logo_url"), field("name")), "currency": field("currency"),
	}
}

// receiptLabels is the receipt's fixed wording per language. A key missing
// from a language reads the English one.
var receiptLabels = map[string]map[string]string{
	"en": {
		"receipt": "Receipt", "tax_invoice": "Tax invoice", "copy": "COPY", "voided": "VOIDED",
		"invoice": "Invoice", "date": "Date", "cashier": "Cashier", "customer": "Customer",
		"customer_tax_id": "Customer tax ID", "tax_id": "Tax ID", "registration": "Reg. No",
		"subtotal": "Subtotal", "discount": "Discount", "tax": "Tax", "total": "Total",
		"tax_included": "Includes tax", "refunded": "Refunded", "tip": "Tip", "change": "Change",
		"thanks": "Thank you for your purchase", "payment": "Payment",
		"product_unavailable": "Product unavailable", "walk_in": "Walk-in customer",
		"date_format": "Jan 2, 2006 15:04",
		"tender_cash": "Cash", "tender_card": "Card", "tender_store_credit": "Store credit",
		"tender_account_credit": "On account", "tender_gift_card": "Gift card",
		"tender_loyalty": "Loyalty", "tender_exchange_credit": "Exchange credit", "tender_prepaid_order": "Paid online",
		"tender_mobile": "Mobile", "tender_bank_transfer": "Bank transfer",
		"tender_mobile_payment": "Mobile wallet", "tender_check": "Check",
		"order_type": "Order", "order_dine_in": "Dine in", "order_takeaway": "Takeaway", "order_delivery": "Delivery",
		"service_charge": "Service charge", "serial_numbers": "Serial no.",
	},
	//nolint:gosec // G101: localized receipt labels, not credentials.
	"ar": {
		"receipt": "إيصال", "tax_invoice": "فاتورة ضريبية", "copy": "نسخة", "voided": "ملغاة",
		"invoice": "رقم الفاتورة", "date": "التاريخ", "cashier": "الكاشير", "customer": "العميل",
		"customer_tax_id": "الرقم الضريبي للعميل", "tax_id": "الرقم الضريبي", "registration": "السجل التجاري",
		"subtotal": "المجموع", "discount": "الخصم", "tax": "الضريبة", "total": "الإجمالي",
		"tax_included": "شامل الضريبة", "refunded": "المسترد", "tip": "إكرامية", "change": "الباقي",
		"thanks": "شكرًا لتسوقكم معنا", "payment": "دفعة",
		"product_unavailable": "صنف غير متاح", "walk_in": "عميل عابر",
		"date_format": "02/01/2006 15:04",
		"tender_cash": "نقدًا", "tender_card": "بطاقة", "tender_store_credit": "رصيد المتجر",
		"tender_account_credit": "على الحساب", "tender_gift_card": "بطاقة هدية",
		"tender_loyalty": "نقاط الولاء", "tender_exchange_credit": "رصيد استبدال", "tender_prepaid_order": "مدفوع عبر الإنترنت",
		"tender_mobile": "محفظة إلكترونية", "tender_bank_transfer": "تحويل بنكي",
		"tender_mobile_payment": "محفظة إلكترونية", "tender_check": "شيك",
		"tender_loyalty_points": "نقاط الولاء",
		"order_type":            "نوع الطلب", "order_dine_in": "داخل المطعم", "order_takeaway": "سفري", "order_delivery": "توصيل",
		"service_charge": "رسوم الخدمة", "serial_numbers": "الرقم التسلسلي",
	},
}

// receiptCurrencyNames is how a currency prints on an Arabic receipt; any
// other currency prints its code.
var receiptCurrencyNames = map[string]string{
	"EGP": "ج.م.", "SAR": "ر.س.", "AED": "د.إ.", "KWD": "د.ك.", "QAR": "ر.ق.",
	"BHD": "د.ب.", "OMR": "ر.ع.", "JOD": "د.أ.",
}

// ReceiptLanguage is the language a receipt prints in for a requested UI
// language: Arabic for any "ar…" tag, "bilingual" for mixed EN/AR labels,
// and English otherwise.
func ReceiptLanguage(requested string) string {
	norm := strings.ToLower(strings.TrimSpace(requested))
	if norm == "bilingual" {
		return "bilingual"
	}
	if strings.HasPrefix(norm, "ar") {
		return "ar"
	}
	return "en"
}

// ReceiptLabels is the receipt's wording in a language (see ReceiptLanguage).
func ReceiptLabels(language string) map[string]any {
	lang := ReceiptLanguage(language)
	out := make(map[string]any, len(receiptLabels["en"]))
	for key, text := range receiptLabels["en"] {
		out[key] = text
	}
	if lang == "bilingual" {
		ar := receiptLabels["ar"]
		for key, enText := range receiptLabels["en"] {
			if key == "date_format" {
				continue
			}
			if arText, ok := ar[key]; ok && arText != "" && arText != enText {
				out[key] = enText + " / " + arText
			}
		}
		return out
	}
	for key, text := range receiptLabels[lang] {
		out[key] = text
	}
	return out
}

// receiptUnits are the units goods are weighed or measured in, and how each
// prints on an Arabic receipt.
var receiptUnits = map[string]string{
	"kg": "كجم", "g": "جم", "l": "لتر", "ml": "مل", "lb": "رطل", "oz": "أونصة", "m": "متر",
}

var receiptUnitNames = map[string]string{
	"kgs": "kg", "kilo": "kg", "kilos": "kg", "kilogram": "kg", "kilograms": "kg", "كجم": "kg", "كيلو": "kg",
	"gm": "g", "gms": "g", "gram": "g", "grams": "g", "جرام": "g", "جم": "g",
	"liter": "l", "liters": "l", "litre": "l", "litres": "l", "لتر": "l",
	"milliliter": "ml", "millilitre": "ml",
	"lbs": "lb", "pound": "lb", "pounds": "lb", "ounce": "oz", "ounces": "oz",
	"meter": "m", "meters": "m", "metre": "m", "metres": "m", "متر": "m",
}

// ReceiptUnit is how a line's unit prints beside its quantity ("kg" / "كجم"),
// or "" for goods sold by the piece, whose count needs none.
func ReceiptUnit(unit, language string) string {
	key := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(unit)), ".")
	if name, ok := receiptUnitNames[key]; ok {
		key = name
	}
	arabic, ok := receiptUnits[key]
	if !ok {
		return ""
	}
	if ReceiptLanguage(language) == "ar" {
		return arabic
	}
	return key
}

// ReceiptTenderLabel is how a payment method prints on the receipt
// ("gift_card" → "Gift card" / "بطاقة هدية"); a method without wording of its
// own prints its name.
func ReceiptTenderLabel(method, language string) string {
	key := tender.Normalize(method)
	lang := ReceiptLanguage(language)
	if lang == "bilingual" {
		en := ReceiptTenderLabel(method, "en")
		ar := ReceiptTenderLabel(method, "ar")
		if ar != "" && ar != en {
			return en + " / " + ar
		}
		return en
	}
	labels := receiptLabels[lang]
	if key == "" {
		return labels["payment"]
	}
	if text, ok := labels["tender_"+key]; ok {
		return text
	}
	if text, ok := receiptLabels["en"]["tender_"+key]; ok {
		return text
	}
	name := strings.TrimSpace(strings.ReplaceAll(method, "_", " "))
	first, size := utf8.DecodeRuneInString(name)
	if size == 0 {
		return labels["payment"]
	}
	return string(unicode.ToUpper(first)) + name[size:]
}

// ReceiptLocale puts a language's wording and direction on the receipt
// context: `labels`, and on the document `rtl`, `date_format` and the
// currency's Arabic name. currency is the document's currency code.
func ReceiptLocale(vars, document map[string]any, language, currency string) {
	labels := ReceiptLabels(language)
	vars["labels"] = labels
	document["date_format"] = labels["date_format"]
	if ReceiptLanguage(language) != "ar" {
		return
	}
	document["rtl"] = true
	if name, ok := receiptCurrencyNames[strings.ToUpper(strings.TrimSpace(currency))]; ok {
		document["currency_label"] = name
	}
}

// receiptMoney writes an amount on the receipt: "-1,234.50 EGP", or on an
// Arabic receipt the figure kept left-to-right beside the currency's Arabic
// name, so a minus sign stays in front of its number in a right-to-left line.
func receiptMoney(amount any, currency, label, sign string, _ *raymond.Options) raymond.SafeString {
	if amount == nil {
		return ""
	}
	val, ok := conv.AsFloat64(amount)
	if !ok {
		return raymond.SafeString(raymond.Escape(fmt.Sprintf("%v %s", amount, currency)))
	}
	figure := sign + money.Text(val, money.Decimals(currency))
	if label == "" {
		return raymond.SafeString(raymond.Escape(strings.TrimSpace(figure + " " + strings.ToUpper(strings.TrimSpace(currency)))))
	}
	return raymond.SafeString(`<span dir="ltr">` + raymond.Escape(figure) + `</span> ` + raymond.Escape(label))
}

// receiptPartials are the pieces of the till receipt. It reads the same
// company context as the other documents, the document (number, date,
// cashier, totals, copy marking, rtl, tax_included), party, lines (name,
// quantity, unit, unit_price, amount), tenders (method, amount) and labels (the
// wording in the receipt's language, ReceiptLabels).
var receiptPartials = map[string]string{
	"receipt_styles": `<style>
  * { box-sizing: border-box; margin: 0; padding: 0; }
  body { font-family: 'Courier New', monospace; font-size: 12px; line-height: 1.4; color: #000; background: #fff; max-width: 80mm; margin: 0 auto; padding: 4mm; }
  body.rtl { direction: rtl; font-family: Tahoma, 'Noto Naskh Arabic', 'Geeza Pro', Arial, sans-serif; }
  .company-header { text-align: center; border-bottom: 1px dashed #000; padding-bottom: 6px; margin-bottom: 6px; }
  .company-logo { max-height: 48px; max-width: 60mm; margin-bottom: 4px; }
  .company-name { font-size: 15px; font-weight: 700; }
  .company-info { font-size: 11px; }
  .receipt-title { text-align: center; font-size: 14px; font-weight: 700; text-transform: uppercase; margin: 4px 0; }
  .receipt-mark { text-align: center; font-size: 14px; font-weight: 700; border: 2px solid #000; margin: 4px 0; padding: 2px; }
  .receipt-note { text-align: center; white-space: pre-line; margin: 4px 0; }
  .receipt-row { display: flex; justify-content: space-between; gap: 8px; }
  .receipt-section { border-bottom: 1px dashed #000; padding: 4px 0; }
  .receipt-line-detail { font-size: 11px; padding-inline-start: 8px; }
  .receipt-total { font-size: 14px; font-weight: 700; border-top: 1px solid #000; margin-top: 2px; padding-top: 2px; }
  .receipt-footer { text-align: center; white-space: pre-line; margin-top: 8px; }
  .receipt-barcode { text-align: center; font-size: 10px; margin-top: 8px; direction: ltr; }
  .receipt-barcode svg { display: block; margin: 0 auto; max-width: 100%; }
  body.paper-58 { max-width: 58mm; padding: 2mm; }
  body.paper-a4 { max-width: 190mm; font-size: 13px; }
  body.font-small { font-size: 11px; }
  body.font-large { font-size: 14px; }
  @media print { @page { size: 80mm auto; margin: 0; } body { padding: 2mm; } }
</style>{{#if document.paper}}<style>@media print { @page { size: {{#ifEq document.paper "58"}}58mm auto{{/ifEq}}{{#ifEq document.paper "a4"}}A4{{/ifEq}}; margin: {{#ifEq document.paper "a4"}}10mm{{else}}0{{/ifEq}}; } }</style>{{/if}}`,

	// The company's own masthead, with the receipt's wording for the tax and
	// registration numbers (the shared company_header partial is English).
	"receipt_company": `<div class="company-header">
  {{#if company.logo_url}}<img src="{{company.logo_url}}" alt="{{company.name}}" class="company-logo" />{{/if}}
  {{#if document.header_text}}<p class="receipt-note company-name">{{document.header_text}}</p>{{else}}<div class="company-info">
    <h2 class="company-name">{{default company.legal_name company.name}}</h2>
    {{#if company.address}}<div>{{company.address}}{{#if company.city}}, {{company.city}}{{/if}}</div>{{/if}}
    {{#if company.phone}}<div dir="ltr">{{company.phone}}</div>{{/if}}
    {{#if company.email}}<div dir="ltr">{{company.email}}</div>{{/if}}
  </div>{{/if}}
  {{#if company.tax_id}}<div>{{labels.tax_id}}: {{company.tax_id}}</div>{{/if}}
  {{#if company.registration_number}}<div>{{labels.registration}}: {{company.registration_number}}</div>{{/if}}
</div>`,

	"receipt_lines": `<div class="receipt-section">
  {{#each lines}}
  <div class="receipt-row"><span>{{name}}</span><span>{{receiptMoney amount ../document.currency ../document.currency_label ""}}</span></div>
  <div class="receipt-line-detail">{{quantity}}{{#if unit}} {{unit}}{{/if}} x {{receiptMoney unit_price ../document.currency ../document.currency_label ""}}{{#if unit}}/{{unit}}{{/if}}</div>
  {{#if note}}<div class="receipt-line-detail">{{note}}</div>{{/if}}
  {{/each}}
</div>`,

	// Prices before tax: subtotal, less discount, plus tax, is the total.
	// Tax-inclusive prices: the lines and the subtotal already hold the tax,
	// so subtotal less discount is the total and the tax inside it prints
	// under the total ("Includes tax"), not as a row to add.
	"receipt_totals": `<div class="receipt-section">
  {{#if document.tax_included}}
  {{#if document.discount}}<div class="receipt-row"><span>{{labels.subtotal}}</span><span>{{receiptMoney document.subtotal document.currency document.currency_label ""}}</span></div>
  <div class="receipt-row"><span>{{labels.discount}}</span><span>{{receiptMoney document.discount document.currency document.currency_label "-"}}</span></div>{{/if}}
  <div class="receipt-row receipt-total"><span>{{labels.total}}</span><span>{{receiptMoney document.total document.currency document.currency_label ""}}</span></div>
  <div class="receipt-row"><span>{{labels.tax_included}}</span><span>{{receiptMoney document.tax document.currency document.currency_label ""}}</span></div>
  {{else}}
  <div class="receipt-row"><span>{{labels.subtotal}}</span><span>{{receiptMoney document.subtotal document.currency document.currency_label ""}}</span></div>
  {{#if document.discount}}<div class="receipt-row"><span>{{labels.discount}}</span><span>{{receiptMoney document.discount document.currency document.currency_label "-"}}</span></div>{{/if}}
  <div class="receipt-row"><span>{{labels.tax}}</span><span>{{receiptMoney document.tax document.currency document.currency_label ""}}</span></div>
  <div class="receipt-row receipt-total"><span>{{labels.total}}</span><span>{{receiptMoney document.total document.currency document.currency_label ""}}</span></div>
  {{/if}}
  {{#if document.refunded}}<div class="receipt-row"><span>{{labels.refunded}}</span><span>{{receiptMoney document.refunded document.currency document.currency_label "-"}}</span></div>{{/if}}
</div>`,

	"receipt_tenders": `<div class="receipt-section">
  {{#each tenders}}
  <div class="receipt-row"><span>{{method}}</span><span>{{receiptMoney amount ../document.currency ../document.currency_label ""}}</span></div>
  {{/each}}
  {{#if document.tip}}<div class="receipt-row"><span>{{labels.tip}}</span><span>{{receiptMoney document.tip document.currency document.currency_label ""}}</span></div>{{/if}}
  {{#if document.change}}<div class="receipt-row"><span>{{labels.change}}</span><span>{{receiptMoney document.change document.currency document.currency_label ""}}</span></div>{{/if}}
</div>`,
}

// StandardReceipt is the till receipt of a sale, in the language of its
// labels (ReceiptLocale): right-to-left for Arabic. The receipt template's
// header text is the shop's own masthead: it replaces the company's name and
// address (the tax and registration numbers still print). A receipt issued
// again after the sale's original says COPY and its number; a voided sale's
// says VOIDED.
const StandardReceipt = `<!DOCTYPE html>
<html{{#if document.rtl}} lang="ar" dir="rtl"{{/if}}>
<head>
<meta charset="utf-8" />
<title>{{document.title}} {{document.number}}</title>
{{> receipt_styles}}
</head>
<body class="{{#if document.rtl}}rtl {{/if}}{{#if document.paper}}paper-{{document.paper}}{{/if}} {{#if document.font}}font-{{document.font}}{{/if}}">
{{> receipt_company}}
<h1 class="receipt-title">{{document.title}}</h1>
{{#if document.copy}}<p class="receipt-mark">{{labels.copy}}{{#if document.copy_number}} {{document.copy_number}}{{/if}}</p>{{/if}}
{{#if document.voided}}<p class="receipt-mark">{{labels.voided}}</p>{{/if}}
<div class="receipt-section">
  <div class="receipt-row"><span>{{labels.invoice}}</span><span dir="ltr">{{document.number}}</span></div>
  <div class="receipt-row"><span>{{labels.date}}</span><span dir="ltr">{{formatDate document.date document.date_format}}</span></div>
  {{#unless document.hide_cashier}}{{#if document.cashier}}<div class="receipt-row"><span>{{labels.cashier}}</span><span>{{document.cashier}}</span></div>{{/if}}{{/unless}}
  {{#if document.order_type}}<div class="receipt-row"><span>{{labels.order_type}}</span><span>{{document.order_type}}</span></div>{{/if}}
  {{#unless document.hide_customer}}{{#if party.name}}<div class="receipt-row"><span>{{labels.customer}}</span><span>{{party.name}}</span></div>{{/if}}
  {{#if party.tax_id}}<div class="receipt-row"><span>{{labels.customer_tax_id}}</span><span>{{party.tax_id}}</span></div>{{/if}}{{/unless}}
</div>
{{> receipt_lines}}
{{> receipt_totals}}
{{> receipt_tenders}}
{{#if document.promotional_message}}<p class="receipt-note">{{document.promotional_message}}</p>{{/if}}
<p class="receipt-footer">{{default document.footer_text labels.thanks}}</p>
{{#unless document.hide_barcode}}{{#if document.number}}<div class="receipt-barcode">{{code128 document.number}}<div>{{document.number}}</div></div>{{/if}}{{/unless}}
</body>
</html>`
