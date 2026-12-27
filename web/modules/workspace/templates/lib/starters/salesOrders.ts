import type { StarterDocumentTemplate } from './types';

export const SALES_ORDER_STARTERS: readonly StarterDocumentTemplate[] = [
  {
    id: 'starter-sales-order-fulfilment',
    name: 'Sales Order & Delivery Confirmation',
    category: 'sales_order',
    style: 'formal',
    defaultForKind: true,
    when: 'One paper for the office, the warehouse and the customer',
    description:
      'Prices and the delivery day, with lines to sign when it is packed and when it arrives.',
    content: `<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8" />
<title>{{document.title}} {{document.number}}</title>
{{> document_styles}}
<style>
  body { -webkit-print-color-adjust: exact; print-color-adjust: exact; }
  .delivery { display: flex; justify-content: space-between; align-items: center; gap: 24px; background: #ecfdf5; border-radius: 8px; padding: 12px 18px; margin-bottom: 22px; color: #065f46; }
  .delivery b { font-size: 17px; }
  .checks { margin-top: 32px; display: flex; gap: 28px; page-break-inside: avoid; }
  .checks div { flex: 1; border: 1px solid #cbd5e1; border-radius: 8px; padding: 10px 14px 40px; font-size: 11px; color: #475569; }
</style>
</head>
<body>
{{> company_header}}
<h1 class="doc-title">{{document.title}} {{document.number}}</h1>
<div class="doc-meta">
  {{#if document.date}}<span>Ordered: {{formatDate document.date "short"}}</span>{{/if}}
  {{#if document.payment_terms}}<span>Terms: {{document.payment_terms}}</span>{{/if}}
</div>
{{#if document.due_date}}<div class="delivery"><span>{{document.due_label}}</span><b>{{formatDate document.due_date "long"}}</b></div>{{/if}}
{{#if party.name}}{{> party_address}}{{/if}}
{{> delivery_address}}
{{> line_items_table}}
{{> document_totals}}
{{#if document.notes}}<div class="notes"><strong>Notes</strong><br/>{{document.notes}}</div>{{/if}}
{{#if document.terms}}<div class="notes"><strong>Terms</strong><br/>{{document.terms}}</div>{{/if}}
<div class="checks"><div>Packed and checked by</div><div>Received in good order by</div><div>Date and time</div></div>
{{> company_footer}}
</body>
</html>`,
  },
  {
    id: 'starter-sales-order-packing',
    name: 'Packing and Delivery Note',
    category: 'sales_order',
    style: 'compact',
    when: 'The box needs a paper without prices',
    description:
      'No prices. A tick box and a “sent” column for each line, the order number as a barcode, and a receipt line.',
    content: `<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8" />
<title>{{document.number}}</title>
<style>
  * { box-sizing: border-box; margin: 0; padding: 0; }
  @page { margin: 12mm; }
  body { font-family: Arial, sans-serif; font-size: 13px; line-height: 1.5; color: #000; background: #fff; padding: 28px; }
  .top { display: flex; justify-content: space-between; align-items: flex-start; gap: 24px; border-bottom: 3px solid #000; padding-bottom: 14px; margin-bottom: 16px; }
  h1 { font-size: 24px; }
  .to { display: flex; gap: 24px; margin-bottom: 18px; }
  .to div { flex: 1; border: 1px solid #000; border-radius: 4px; padding: 10px 14px; }
  .to strong { font-size: 17px; }
  .to small, th { font-size: 11px; font-weight: 700; }
  .to small { display: block; }
  table { width: 100%; border-collapse: collapse; }
  th { text-align: left; border-bottom: 2px solid #000; padding: 6px; }
  td { border-bottom: 1px solid #999; padding: 9px 6px; vertical-align: middle; }
  .tick { width: 34px; }
  .tick span { display: inline-block; width: 16px; height: 16px; border: 1.5px solid #000; }
  .qty { text-align: right; white-space: nowrap; }
  td.qty { font-size: 16px; font-weight: 700; }
  .sent { width: 80px; border-left: 1px solid #999; }
  .words { margin-top: 16px; white-space: pre-line; }
  .sign { display: flex; gap: 24px; margin-top: 48px; page-break-inside: avoid; }
  .sign div { flex: 1; border-top: 1px solid #000; padding-top: 4px; font-size: 11px; }
  @media print { body { padding: 0; } }
</style>
</head>
<body>
<div class="top">
  <div><h1>Packing note</h1>{{company.name}}{{#if company.phone}}, {{company.phone}}{{/if}}</div>
  <div>{{#if document.number}}{{code128 document.number}}<br/>{{/if}}<strong>{{document.number}}</strong></div>
</div>
<div class="to">
  <div><small>Deliver to</small><strong>{{party.name}}</strong>{{#if document.delivery_address}}<br/>{{document.delivery_address}}{{else}}{{#if party.address}}<br/>{{party.address}}{{/if}}{{#if party.city}}<br/>{{party.city}}{{/if}}{{/if}}{{#if party.phone}}<br/>{{party.phone}}{{/if}}</div>
  <div>{{#if document.due_date}}<small>{{document.due_label}}</small><strong>{{formatDate document.due_date "short"}}</strong><br/>{{/if}}{{#if document.date}}<small>Ordered</small>{{formatDate document.date "short"}}{{/if}}</div>
</div>
<table>
  <tr><th class="tick"></th><th>Item</th><th>Code</th><th class="qty">Ordered</th><th class="sent">Sent</th></tr>
  {{#each lines}}
  <tr><td class="tick"><span></span></td><td>{{name}}</td><td>{{sku}}</td><td class="qty">{{quantity}}{{#if unit}} {{unit}}{{/if}}</td><td class="sent"></td></tr>
  {{/each}}
</table>
{{#if document.notes}}<div class="words"><strong>Notes</strong><br/>{{document.notes}}</div>{{/if}}
<div class="sign"><div>Packed by</div><div>Number of boxes</div><div>Received by, name and signature</div><div>Date and time</div></div>
</body>
</html>`,
  },
  {
    id: 'starter-sales-order-friendly',
    name: 'Friendly Order Confirmation',
    category: 'sales_order',
    style: 'simple',
    when: 'Shops that send the confirmation to people, not to accounts departments',
    description:
      'Thanks the customer by name, says when the order arrives, and lists what they bought without jargon.',
    content: `<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8" />
<title>{{document.title}} {{document.number}}</title>
{{> document_styles}}
<style>
  body { padding: 44px; line-height: 1.65; color: #292524; -webkit-print-color-adjust: exact; print-color-adjust: exact; }
  .logo { max-height: 52px; max-width: 180px; object-fit: contain; margin-bottom: 24px; display: block; }
  h1 { font-size: 27px; color: #1c1917; line-height: 1.25; margin-bottom: 8px; }
  .lead { font-size: 14px; color: #57534e; margin-bottom: 26px; }
  .when { background: #fef9c3; border-radius: 12px; padding: 16px 20px; margin-bottom: 26px; }
  .when b { display: block; font-size: 19px; }
  .item { display: flex; justify-content: space-between; gap: 24px; padding: 12px 0; border-bottom: 1px solid #e7e5e4; }
  .item small { display: block; color: #78716c; }
  .sum { width: 260px; margin: 14px 0 0 auto; border-collapse: collapse; }
  .sum td { padding: 4px 0; color: #57534e; }
  .sum td:last-child { text-align: right; }
  .sum .big td { font-size: 17px; font-weight: 700; color: #1c1917; }
  .words { margin-top: 24px; white-space: pre-line; }
  .foot { margin-top: 44px; color: #78716c; font-size: 12px; }
</style>
</head>
<body>
{{#if company.logo_url}}<img class="logo" src="{{company.logo_url}}" alt="{{company.name}}" />{{/if}}
<h1>Thank you for your order{{#if party.name}}, {{party.name}}{{/if}}</h1>
<p class="lead">This is what we have for you. Your order number is <strong>{{document.number}}</strong>.</p>
{{#if document.due_date}}<div class="when">{{document.due_label}}<b>{{formatDate document.due_date "long"}}</b>{{#if document.delivery_address}}{{document.delivery_address}}{{else}}{{#if party.address}}{{party.address}}{{#if party.city}}, {{party.city}}{{/if}}{{/if}}{{/if}}</div>{{/if}}
{{#each lines}}
<div class="item"><div>{{name}}<small>{{quantity}}{{#if unit}} {{unit}}{{/if}}</small></div><strong>{{formatCurrency amount ../document.currency}}</strong></div>
{{/each}}
<table class="sum">
  {{#if document.discount}}<tr><td>You save</td><td>{{formatCurrency document.discount document.currency}}</td></tr>{{/if}}
  {{#if document.tax}}<tr><td>Tax</td><td>{{formatCurrency document.tax document.currency}}</td></tr>{{/if}}
  <tr class="big"><td>Total</td><td>{{formatCurrency document.total document.currency}}</td></tr>
</table>
{{#if document.notes}}<div class="words">{{document.notes}}</div>{{/if}}
{{#if document.terms}}<div class="words">{{document.terms}}</div>{{/if}}
<div class="foot">Something not right?{{#if company.phone}} Call us on {{company.phone}}.{{/if}}{{#if company.email}} Write to {{company.email}}.{{/if}}<br/>{{default company.legal_name company.name}}{{#if company.address}} · {{company.address}}{{/if}}</div>
</body>
</html>`,
  },
];
