import type { EntityFormPreset, EntityStarterTemplate } from '@linearbits/sdk';
import type { DocumentKind } from './catalog';

export interface StarterDocumentTemplate {
  readonly id: string;
  readonly name: string;
  readonly category: DocumentKind;
  readonly defaultForKind?: boolean | undefined;
  readonly description: string;
  readonly content: string;
}

export const STARTER_DOCUMENT_TEMPLATES: readonly StarterDocumentTemplate[] = [
  {
    id: 'starter-invoice-classic',
    name: 'Classic Tax Invoice',
    category: 'invoice',
    defaultForKind: true,
    description:
      'Clean commercial tax invoice with due-date summary banner, itemised taxes, and payment terms.',
    content: `<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8" />
<title>{{document.title}} {{document.number}}</title>
{{> document_styles}}
<style>
  .summary-band { display: flex; justify-content: space-between; gap: 16px; background: #f8fafc; border: 1px solid #e2e8f0; border-radius: 6px; padding: 14px 18px; margin-bottom: 24px; }
  .summary-band .label { font-size: 11px; text-transform: uppercase; letter-spacing: 0.05em; color: #64748b; }
  .summary-band .val { font-size: 15px; font-weight: 700; color: #1e3a5f; margin-top: 2px; }
</style>
</head>
<body>
{{> company_header}}
<h1 class="doc-title">{{document.title}} {{document.number}}</h1>
<div class="summary-band">
  {{#if document.date}}<div><div class="label">Issued</div><div class="val">{{formatDate document.date "short"}}</div></div>{{/if}}
  {{#if document.due_date}}<div><div class="label">{{document.due_label}}</div><div class="val">{{formatDate document.due_date "short"}}</div></div>{{/if}}
  {{#if document.payment_terms}}<div><div class="label">Terms</div><div class="val">{{document.payment_terms}}</div></div>{{/if}}
  <div><div class="label">Total</div><div class="val">{{formatCurrency document.total document.currency}}</div></div>
</div>
{{#if party.name}}{{> party_address}}{{/if}}
{{> line_items_table}}
{{> document_totals}}
{{#if document.notes}}<div class="notes"><strong>Notes</strong><br/>{{document.notes}}</div>{{/if}}
{{#if document.terms}}<div class="notes"><strong>Terms &amp; payment instructions</strong><br/>{{document.terms}}</div>{{/if}}
{{> company_footer}}
</body>
</html>`,
  },
  {
    id: 'starter-invoice-compact',
    name: 'Compact Trade Invoice',
    category: 'invoice',
    description:
      'High-density single-page invoice tailored for counter and wholesale trade orders.',
    content: `<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8" />
<title>{{document.title}} {{document.number}}</title>
{{> document_styles}}
<style>
  body { padding: 20px; font-size: 12px; }
  .top-grid { display: flex; justify-content: space-between; align-items: flex-start; gap: 24px; margin-bottom: 16px; }
  .line-items th, .line-items td { padding: 7px 10px; }
</style>
</head>
<body>
{{> company_header}}
<div class="top-grid">
  <div>
    <h1 class="doc-title">{{document.title}} {{document.number}}</h1>
    <div class="doc-meta">
      {{#if document.date}}<span>Date: {{formatDate document.date "short"}}</span>{{/if}}
      {{#if document.due_date}}<span>{{document.due_label}}: {{formatDate document.due_date "short"}}</span>{{/if}}
      {{#if document.reference}}<span>Ref: {{document.reference}}</span>{{/if}}
    </div>
  </div>
  {{#if party.name}}{{> party_address}}{{/if}}
</div>
{{> line_items_table}}
{{> document_totals}}
{{#if document.notes}}<div class="notes">{{document.notes}}</div>{{/if}}
{{> company_footer}}
</body>
</html>`,
  },
  {
    id: 'starter-quotation-commercial',
    name: 'Commercial Quotation with Acceptance',
    category: 'quotation',
    defaultForKind: true,
    description:
      'Formal price proposal with validity window, scope notes, and customer signature block.',
    content: `<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8" />
<title>{{document.title}} {{document.number}}</title>
{{> document_styles}}
<style>
  .sign-box { margin-top: 32px; display: flex; justify-content: space-between; gap: 32px; page-break-inside: avoid; }
  .sign-col { flex: 1; border-top: 1px solid #94a3b8; padding-top: 8px; font-size: 11px; color: #475569; }
</style>
</head>
<body>
{{> company_header}}
<h1 class="doc-title">{{document.title}} {{document.number}}</h1>
<div class="doc-meta">
  {{#if document.date}}<span>Prepared: {{formatDate document.date "short"}}</span>{{/if}}
  {{#if document.due_date}}<span>{{document.due_label}}: {{formatDate document.due_date "short"}}</span>{{/if}}
  {{#if document.reference}}<span>Reference: {{document.reference}}</span>{{/if}}
</div>
{{#if party.name}}{{> party_address}}{{/if}}
{{> line_items_table}}
{{> document_totals}}
{{#if document.notes}}<div class="notes"><strong>Proposal notes</strong><br/>{{document.notes}}</div>{{/if}}
{{#if document.terms}}<div class="notes"><strong>Terms &amp; conditions</strong><br/>{{document.terms}}</div>{{/if}}
<div class="sign-box">
  <div class="sign-col">Prepared by {{default company.legal_name company.name}}</div>
  <div class="sign-col">Accepted by {{default party.name "Customer"}} · Signature &amp; Date</div>
</div>
{{> company_footer}}
</body>
</html>`,
  },
  {
    id: 'starter-sales-order-fulfilment',
    name: 'Sales Order & Delivery Confirmation',
    category: 'sales_order',
    defaultForKind: true,
    description:
      'Customer order confirmation with scheduled delivery metadata and recipient sign-off.',
    content: `<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8" />
<title>{{document.title}} {{document.number}}</title>
{{> document_styles}}
<style>
  .dispatch-sign { margin-top: 28px; border: 1px dashed #cbd5e1; border-radius: 6px; padding: 12px 16px; display: flex; justify-content: space-between; font-size: 11px; color: #475569; }
</style>
</head>
<body>
{{> company_header}}
<h1 class="doc-title">{{document.title}} {{document.number}}</h1>
<div class="doc-meta">
  {{#if document.date}}<span>Order date: {{formatDate document.date "short"}}</span>{{/if}}
  {{#if document.due_date}}<span>{{document.due_label}}: {{formatDate document.due_date "short"}}</span>{{/if}}
  {{#if document.payment_terms}}<span>Terms: {{document.payment_terms}}</span>{{/if}}
  {{#if document.reference}}<span>Reference: {{document.reference}}</span>{{/if}}
</div>
{{#if party.name}}{{> party_address}}{{/if}}
{{> line_items_table}}
{{> document_totals}}
{{#if document.notes}}<div class="notes"><strong>Order notes</strong><br/>{{document.notes}}</div>{{/if}}
{{#if document.terms}}<div class="notes"><strong>Terms</strong><br/>{{document.terms}}</div>{{/if}}
<div class="dispatch-sign">
  <span>Packed &amp; verified by: ______________________</span>
  <span>Received in good order: ______________________</span>
</div>
{{> company_footer}}
</body>
</html>`,
  },
  {
    id: 'starter-purchase-order-supplier',
    name: 'Formal Supplier Purchase Order',
    category: 'purchase_order',
    defaultForKind: true,
    description:
      'Purchase order with expected delivery date, receiving instructions, and buyer authorization.',
    content: `<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8" />
<title>{{document.title}} {{document.number}}</title>
{{> document_styles}}
<style>
  .po-auth { margin-top: 28px; display: flex; justify-content: space-between; gap: 32px; font-size: 11px; color: #475569; }
  .po-auth div { flex: 1; border-top: 1px solid #94a3b8; padding-top: 8px; }
</style>
</head>
<body>
{{> company_header}}
<h1 class="doc-title">{{document.title}} {{document.number}}</h1>
<div class="doc-meta">
  {{#if document.date}}<span>Issued: {{formatDate document.date "short"}}</span>{{/if}}
  {{#if document.due_date}}<span>{{document.due_label}}: {{formatDate document.due_date "short"}}</span>{{/if}}
  {{#if document.payment_terms}}<span>Payment terms: {{document.payment_terms}}</span>{{/if}}
</div>
{{#if party.name}}{{> party_address}}{{/if}}
{{> delivery_address}}
{{> line_items_table}}
{{> document_totals}}
<div class="notes"><strong>Receiving instructions</strong><br/>Please quote {{document.number}} on all packing slips and invoices.{{#if document.notes}} {{document.notes}}{{/if}}</div>
<div class="po-auth">
  <div>Authorized buyer · {{default company.legal_name company.name}}</div>
  <div>Supplier acknowledgement · {{default party.name "Supplier"}}</div>
</div>
{{> company_footer}}
</body>
</html>`,
  },
];

export const DOCUMENT_TEMPLATE_PRESETS: readonly EntityFormPreset[] =
  STARTER_DOCUMENT_TEMPLATES.map((tpl) => ({
    id: tpl.id,
    label: tpl.name,
    description: tpl.description,
    values: {
      name: tpl.name,
      category: tpl.category,
      description: tpl.description,
      is_active: true,
      is_default: tpl.defaultForKind === true,
      content: tpl.content,
    },
  }));

export const DOCUMENT_STARTER_TEMPLATES: readonly EntityStarterTemplate[] =
  STARTER_DOCUMENT_TEMPLATES.map((tpl) => ({
    id: tpl.id,
    label: tpl.name,
    description: tpl.description,
    matchField: 'name',
    payload: {
      name: tpl.name,
      category: tpl.category,
      description: tpl.description,
      is_active: true,
      is_default: tpl.defaultForKind === true,
      content: tpl.content,
    },
  }));
