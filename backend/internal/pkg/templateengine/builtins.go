package templateengine

// builtInPartials are the pieces of the standard document layout; a company
// template can use them or replace them with partials of its own name. They
// read the document context: company, document, party and lines.
var builtInPartials = map[string]string{
	"company_header": `<div class="company-header">
  {{#if company.logo_url}}<img src="{{company.logo_url}}" alt="{{company.name}}" class="company-logo" />{{/if}}
  <div class="company-info">
    <h2 class="company-name">{{default company.legal_name company.name}}</h2>
    {{#if company.address}}<div>{{company.address}}{{#if company.city}}, {{company.city}}{{/if}}</div>{{/if}}
    {{#if company.phone}}<div>{{company.phone}}</div>{{/if}}
    {{#if company.email}}<div>{{company.email}}</div>{{/if}}
    {{#if company.tax_id}}<div>Tax ID: {{company.tax_id}}</div>{{/if}}
    {{#if company.registration_number}}<div>Reg. No: {{company.registration_number}}</div>{{/if}}
  </div>
</div>`,

	"company_footer": `<div class="company-footer">
  <p>{{default company.legal_name company.name}}{{#if company.address}} · {{company.address}}{{/if}}{{#if company.phone}} · {{company.phone}}{{/if}}</p>
  {{#if company.website}}<p>{{company.website}}</p>{{/if}}
</div>`,

	"party_address": `<div class="party-address">
  <h4>{{document.party_label}}</h4>
  <strong>{{party.name}}</strong><br/>
  {{#if party.address}}{{party.address}}<br/>{{/if}}
  {{#if party.city}}{{party.city}}{{#if party.country}}, {{party.country}}{{/if}}<br/>{{else}}{{#if party.country}}{{party.country}}<br/>{{/if}}{{/if}}
  {{#if party.email}}{{party.email}}<br/>{{/if}}
  {{#if party.phone}}{{party.phone}}<br/>{{/if}}
  {{#if party.tax_id}}<small>Tax ID: {{party.tax_id}}</small><br/>{{/if}}
  {{#if party.registration_number}}<small>Reg. No: {{party.registration_number}}</small>{{/if}}
</div>`,

	"delivery_address": `{{#if document.delivery_address}}<div class="party-address">
  <h4>Deliver to</h4>
  {{document.delivery_address}}
</div>{{/if}}`,

	"line_items_table": `<table class="line-items">
  <thead>
    <tr>
      <th>#</th>
      <th>Description</th>
      <th class="text-right">Qty</th>
      <th class="text-right">Unit price</th>
      <th class="text-right">Discount</th>
      <th class="text-right">Tax</th>
      <th class="text-right">Amount</th>
    </tr>
  </thead>
  <tbody>
    {{#each lines}}
    <tr>
      <td>{{lineNumber @index}}</td>
      <td>{{name}}{{#if sku}} <span class="sku">{{sku}}</span>{{/if}}</td>
      <td class="text-right">{{quantity}}{{#if unit}} {{unit}}{{/if}}</td>
      <td class="text-right">{{formatCurrency unit_price ../document.currency}}</td>
      <td class="text-right">{{#if discount}}{{formatCurrency discount ../document.currency}}{{else}}—{{/if}}</td>
      <td class="text-right">{{formatCurrency tax ../document.currency}}</td>
      <td class="text-right">{{formatCurrency amount ../document.currency}}</td>
    </tr>
    {{/each}}
  </tbody>
</table>`,

	"document_totals": `<div class="document-totals">
  <table class="totals-table">
    <tr><td>Subtotal</td><td>{{formatCurrency document.subtotal document.currency}}</td></tr>
    {{#if document.discount}}<tr><td>Discount</td><td>-{{formatCurrency document.discount document.currency}}</td></tr>{{/if}}
    <tr><td>Tax</td><td>{{formatCurrency document.tax document.currency}}</td></tr>
    <tr class="total-row"><td>Total</td><td>{{formatCurrency document.total document.currency}}</td></tr>
    {{#if document.amount_paid}}<tr><td>Paid</td><td>{{formatCurrency document.amount_paid document.currency}}</td></tr>{{/if}}
    {{#if document.balance_due}}<tr class="balance-row"><td>Balance due</td><td>{{formatCurrency document.balance_due document.currency}}</td></tr>{{/if}}
  </table>
</div>`,

	"document_styles": `<style>
  * { box-sizing: border-box; margin: 0; padding: 0; }
  body { font-family: 'Segoe UI', Arial, sans-serif; font-size: 13px; color: #1a1a2e; background: #fff; padding: 32px; }
  .company-header { display: flex; align-items: flex-start; gap: 20px; margin-bottom: 28px; border-bottom: 2px solid #e2e8f0; padding-bottom: 20px; }
  .company-logo { max-height: 64px; max-width: 180px; object-fit: contain; }
  .company-name { font-size: 20px; font-weight: 700; color: #1e3a5f; }
  .company-info { color: #475569; font-size: 12px; line-height: 1.6; }
  h1.doc-title { font-size: 26px; font-weight: 800; color: #1e3a5f; margin-bottom: 4px; }
  .doc-meta { color: #64748b; font-size: 12px; display: flex; flex-wrap: wrap; gap: 24px; margin-bottom: 24px; }
  .party-address { margin-bottom: 24px; }
  .party-address h4 { font-size: 11px; text-transform: uppercase; letter-spacing: 0.05em; color: #94a3b8; margin-bottom: 6px; }
  .party-address strong { font-size: 14px; color: #1e293b; }
  table.line-items { width: 100%; border-collapse: collapse; margin: 24px 0; }
  .line-items th { background: #f1f5f9; color: #475569; font-size: 11px; text-transform: uppercase; letter-spacing: 0.05em; padding: 10px 12px; border-bottom: 1px solid #e2e8f0; text-align: left; }
  .line-items td { padding: 10px 12px; border-bottom: 1px solid #f1f5f9; }
  .line-items .sku { color: #94a3b8; font-size: 11px; }
  .text-right { text-align: right !important; }
  .document-totals { display: flex; justify-content: flex-end; margin-top: 16px; }
  .totals-table { width: 300px; border-collapse: collapse; }
  .totals-table td { padding: 6px 12px; }
  .totals-table td:last-child { text-align: right; }
  .total-row td { border-top: 2px solid #1e3a5f; font-size: 15px; font-weight: 700; color: #1e3a5f; padding-top: 8px; }
  .balance-row td { color: #dc2626; font-weight: 700; }
  .notes { background: #f8fafc; border-left: 4px solid #94a3b8; padding: 12px 16px; margin-top: 24px; border-radius: 4px; white-space: pre-line; }
  .company-footer { margin-top: 40px; text-align: center; color: #94a3b8; font-size: 11px; border-top: 1px solid #e2e8f0; padding-top: 12px; }
  @media print { body { padding: 0; } }
</style>`,
}

// StandardDocument is the standard layout of every printed document; a
// company's default template for a category replaces it.
const StandardDocument = `<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8" />
<title>{{document.title}} {{document.number}}</title>
{{> document_styles}}
</head>
<body>
{{> company_header}}
<h1 class="doc-title">{{document.title}} {{document.number}}</h1>
<div class="doc-meta">
  {{#if document.date}}<span>Date: {{formatDate document.date "short"}}</span>{{/if}}
  {{#if document.due_date}}<span>{{document.due_label}}: {{formatDate document.due_date "short"}}</span>{{/if}}
  {{#if document.reference}}<span>Reference: {{document.reference}}</span>{{/if}}
  {{#if document.payment_terms}}<span>Terms: {{document.payment_terms}}</span>{{/if}}
</div>
{{#if party.name}}{{> party_address}}{{/if}}
{{> delivery_address}}
{{> line_items_table}}
{{> document_totals}}
{{#if document.notes}}<div class="notes">{{document.notes}}</div>{{/if}}
{{#if document.terms}}<div class="notes">{{document.terms}}</div>{{/if}}
{{#if document.footer}}<div class="notes">{{document.footer}}</div>{{/if}}
{{> company_footer}}
</body>
</html>`

func (r *PartialRegistry) loadBuiltIns() {
	for _, set := range []map[string]string{builtInPartials, receiptPartials} {
		for name, content := range set {
			r.partials[name] = content
		}
	}
}
