import type { StarterDocumentTemplate } from './types';

export const PURCHASE_ORDER_STARTERS: readonly StarterDocumentTemplate[] = [
  {
    id: 'starter-purchase-order-supplier',
    name: 'Formal Supplier Purchase Order',
    category: 'purchase_order',
    style: 'formal',
    defaultForKind: true,
    when: 'Most orders to most suppliers',
    description:
      'Where and when to deliver, prices with tax, and signature lines for you and the supplier.',
    content: `<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8" />
<title>{{document.title}} {{document.number}}</title>
{{> document_styles}}
<style>
  .two { display: flex; gap: 20px; margin-bottom: 4px; }
  .two > div { flex: 1; border: 1px solid #dbe3ec; border-radius: 8px; padding: 14px 16px; }
  .two .party-address { margin-bottom: 0; }
  .quote { margin-top: 18px; font-size: 12px; color: #475569; }
  .auth { margin-top: 56px; display: flex; gap: 32px; page-break-inside: avoid; }
  .auth div { flex: 1; border-top: 1px solid #94a3b8; padding-top: 6px; font-size: 11px; color: #475569; }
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
<div class="two">
  <div>{{> party_address}}</div>
  {{#if document.delivery_address}}<div>{{> delivery_address}}</div>{{/if}}
</div>
{{> line_items_table}}
{{> document_totals}}
{{#if document.notes}}<div class="notes"><strong>Notes for the supplier</strong><br/>{{document.notes}}</div>{{/if}}
<p class="quote">Please write {{document.number}} on the delivery note and on your invoice.</p>
<div class="auth"><div>Authorized for {{default company.legal_name company.name}}</div><div>Confirmed by {{default party.name "the supplier"}}</div><div>Date</div></div>
{{> company_footer}}
</body>
</html>`,
  },
  {
    id: 'starter-purchase-order-delivery',
    name: 'Purchase Order with Delivery Terms',
    category: 'purchase_order',
    style: 'bold',
    when: 'Deliveries come late, to the wrong gate or without papers',
    description:
      'The day and place first in large type, then the goods, then five delivery rules. Change the rules to yours.',
    content: `<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8" />
<title>{{document.title}} {{document.number}}</title>
{{> document_styles}}
<style>
  /* Your color: change it here once. */
  :root { --brand: #b45309; --brand-soft: #fffbeb; }
  body { -webkit-print-color-adjust: exact; print-color-adjust: exact; }
  h1.doc-title { color: var(--brand); }
  .when { display: flex; border: 2px solid var(--brand); border-radius: 10px; overflow: hidden; margin: 16px 0 22px; }
  .when > div { flex: 1; padding: 14px 18px; }
  .when > div:first-child { background: var(--brand); color: #fff; flex: 0 0 38%; }
  .when small { display: block; font-size: 11px; opacity: 0.85; }
  .when b { font-size: 19px; line-height: 1.3; }
  .line-items th { background: var(--brand-soft); color: var(--brand); }
  .total-row td { color: var(--brand); border-top-color: var(--brand); }
  .rules { margin-top: 26px; background: var(--brand-soft); border-radius: 10px; padding: 16px 20px; page-break-inside: avoid; }
  .rules ol { margin: 6px 0 0 18px; line-height: 1.7; }
  .confirm { display: flex; gap: 32px; margin-top: 52px; page-break-inside: avoid; }
  .confirm div { flex: 1; border-top: 1px solid #94a3b8; padding-top: 6px; font-size: 11px; color: #475569; }
</style>
</head>
<body>
{{> company_header}}
<h1 class="doc-title">{{document.title}} {{document.number}}</h1>
<div class="when">
  <div><small>{{document.due_label}}</small><b>{{#if document.due_date}}{{formatDate document.due_date "long"}}{{else}}Please confirm a date{{/if}}</b></div>
  <div><small>Deliver to</small><b>{{#if document.delivery_address}}{{document.delivery_address}}{{else}}{{company.address}}{{#if company.city}}, {{company.city}}{{/if}}{{/if}}</b></div>
</div>
<div class="doc-meta">{{#if document.date}}<span>Issued: {{formatDate document.date "short"}}</span>{{/if}}{{#if document.payment_terms}}<span>Payment terms: {{document.payment_terms}}</span>{{/if}}</div>
{{#if party.name}}{{> party_address}}{{/if}}
{{> line_items_table}}
{{> document_totals}}
{{#if document.notes}}<div class="notes">{{document.notes}}</div>{{/if}}
<div class="rules">
  <strong>Delivery</strong>
  <ol>
    <li>Confirm this order and the date in writing before you ship.</li>
    <li>Write {{document.number}} on every box, the delivery note and the invoice.</li>
    <li>Send the full quantity in one delivery unless we agree on parts.</li>
    <li>Tell us the same day if you cannot meet the date.</li>
    <li>We check the goods on arrival. Damaged or wrong items go back.</li>
  </ol>
</div>
<div class="confirm"><div>For {{default company.legal_name company.name}}</div><div>Confirmed by {{default party.name "the supplier"}}</div><div>Date</div></div>
</body>
</html>`,
  },
  {
    id: 'starter-purchase-order-short',
    name: 'Short Purchase Order',
    category: 'purchase_order',
    style: 'compact',
    when: 'Repeat orders to a supplier you know well',
    description:
      'Codes and quantities first, small type and no extras. Prices are there, but do not take over.',
    content: `<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8" />
<title>{{document.title}} {{document.number}}</title>
<style>
  * { box-sizing: border-box; margin: 0; padding: 0; }
  @page { margin: 12mm; }
  body { font-family: Arial, sans-serif; font-size: 12px; line-height: 1.5; color: #111; background: #fff; padding: 24px; }
  .top { display: flex; justify-content: space-between; gap: 24px; margin-bottom: 14px; }
  h1 { font-size: 18px; }
  .r { text-align: right !important; white-space: nowrap; }
  table { width: 100%; border-collapse: collapse; }
  th { text-align: left; border-top: 2px solid #111; border-bottom: 1px solid #111; padding: 5px 6px; font-size: 11px; }
  td { padding: 5px 6px; border-bottom: 1px solid #ddd; }
  .code { font-family: 'Courier New', monospace; font-weight: 700; }
  .qty { font-weight: 700; }
  .last td { border-bottom: 2px solid #111; font-weight: 700; }
  .deliver { margin-bottom: 10px; }
  .words { margin-top: 12px; white-space: pre-line; }
  @media print { body { padding: 0; } }
</style>
</head>
<body>
<div class="top">
  <div><h1>{{document.title}} {{document.number}}</h1>To <strong>{{party.name}}</strong>{{#if party.phone}}, {{party.phone}}{{/if}}<br/>From {{default company.legal_name company.name}}{{#if company.phone}}, {{company.phone}}{{/if}}{{#if company.tax_id}}, Tax ID {{company.tax_id}}{{/if}}</div>
  <div class="r">{{#if document.date}}Issued {{formatDate document.date "short"}}<br/>{{/if}}{{#if document.due_date}}<strong>{{document.due_label}} {{formatDate document.due_date "short"}}</strong><br/>{{/if}}{{document.payment_terms}}</div>
</div>
{{#if document.delivery_address}}<p class="deliver">Deliver to: <strong>{{document.delivery_address}}</strong></p>{{/if}}
<table>
  <tr><th>Code</th><th class="r">Quantity</th><th>Item</th><th class="r">Price</th><th class="r">Amount</th></tr>
  {{#each lines}}
  <tr><td class="code">{{sku}}</td><td class="r qty">{{quantity}}{{#if unit}} {{unit}}{{/if}}</td><td>{{name}}</td><td class="r">{{formatCurrency unit_price ../document.currency}}</td><td class="r">{{formatCurrency amount ../document.currency}}</td></tr>
  {{/each}}
  <tr class="last"><td colspan="4">Total{{#if document.tax}}, with {{formatCurrency document.tax document.currency}} tax{{/if}}</td><td class="r">{{formatCurrency document.total document.currency}}</td></tr>
</table>
{{#if document.notes}}<div class="words">{{document.notes}}</div>{{/if}}
</body>
</html>`,
  },
  {
    id: 'starter-purchase-order-bilingual',
    name: 'Arabic and English Purchase Order',
    category: 'purchase_order',
    style: 'bilingual',
    when: 'The supplier’s warehouse works in Arabic',
    description:
      'Right to left with both languages on every label, the delivery place and day in one row, and room for two signatures.',
    content: `<!DOCTYPE html>
<html dir="rtl" lang="ar">
<head>
<meta charset="utf-8" />
<title>{{document.title}} {{document.number}}</title>
<style>
  * { box-sizing: border-box; margin: 0; padding: 0; }
  @page { margin: 12mm; }
  body { font-family: 'Segoe UI', Tahoma, 'Geeza Pro', Arial, sans-serif; font-size: 13px; line-height: 1.7; color: #1e293b; background: #fff; padding: 32px; -webkit-print-color-adjust: exact; print-color-adjust: exact; }
  .en { direction: ltr; unicode-bidi: isolate; text-align: right; color: #64748b; font-size: 11px; font-weight: 400; }
  .num .en { text-align: left; }
  .value { direction: ltr; unicode-bidi: isolate; display: inline-block; }
  .top { display: flex; justify-content: space-between; gap: 24px; background: #1e3a8a; color: #fff; border-radius: 10px; padding: 18px 22px; margin-bottom: 18px; }
  .top .en { color: #bfdbfe; }
  h1 { font-size: 24px; line-height: 1.3; }
  .facts { width: 100%; border-collapse: collapse; margin-bottom: 18px; }
  .facts td { border: 1px solid #cbd5e1; padding: 9px 12px; vertical-align: top; width: 33.33%; }
  .facts .en { display: block; }
  .lines { width: 100%; border-collapse: collapse; }
  .lines th { background: #eff6ff; text-align: start; padding: 8px 10px; color: #1e3a8a; }
  .lines th .en { display: block; }
  .lines td { padding: 9px 10px; border-bottom: 1px solid #e2e8f0; }
  .num { text-align: end !important; white-space: nowrap; }
  .total { display: flex; justify-content: space-between; border-top: 2px solid #1e3a8a; padding: 10px; font-size: 16px; font-weight: 700; color: #1e3a8a; }
  .words { white-space: pre-line; margin-top: 14px; }
  .sign { display: flex; gap: 32px; margin-top: 60px; page-break-inside: avoid; }
  .sign div { flex: 1; border-top: 1px solid #94a3b8; padding-top: 6px; }
  .sign .en { display: block; }
  @media print { body { padding: 0; } }
</style>
</head>
<body>
<div class="top">
  <div><h1>أمر شراء</h1><span class="en">{{document.title}} {{document.number}}</span></div>
  <div class="num"><strong>{{default company.legal_name company.name}}</strong>{{#if company.phone}}<br/><span class="value">{{company.phone}}</span>{{/if}}{{#if company.tax_id}}<br/>الرقم الضريبي <span class="value">{{company.tax_id}}</span>{{/if}}</div>
</div>
<table class="facts">
  <tr>
    <td>المورد<span class="en">{{document.party_label}}</span><strong>{{party.name}}</strong>{{#if party.phone}}<br/><span class="value">{{party.phone}}</span>{{/if}}</td>
    <td>تاريخ التسليم<span class="en">{{document.due_label}}</span><strong class="value">{{formatDate document.due_date "DD/MM/YYYY"}}</strong></td>
    <td>مكان التسليم<span class="en">Deliver to</span><strong>{{#if document.delivery_address}}<bdi>{{document.delivery_address}}</bdi>{{else}}<bdi>{{company.address}}{{#if company.city}}، {{company.city}}{{/if}}</bdi>{{/if}}</strong></td>
  </tr>
</table>
<table class="lines">
  <tr><th>الكود<span class="en">Code</span></th><th>الصنف<span class="en">Description</span></th><th class="num">الكمية<span class="en">Quantity</span></th><th class="num">السعر<span class="en">Price</span></th><th class="num">المبلغ<span class="en">Amount</span></th></tr>
  {{#each lines}}
  <tr><td><span class="value">{{sku}}</span></td><td>{{name}}</td><td class="num"><bdi>{{quantity}} {{unit}}</bdi></td><td class="num"><span class="value">{{formatCurrency unit_price ../document.currency}}</span></td><td class="num"><span class="value">{{formatCurrency amount ../document.currency}}</span></td></tr>
  {{/each}}
</table>
<div class="total"><span>الإجمالي شامل الضريبة <span class="en">Total with tax</span></span><span class="value">{{formatCurrency document.total document.currency}}</span></div>
{{#if document.payment_terms}}<div class="words">شروط الدفع <span class="en">Payment terms</span>: <bdi>{{document.payment_terms}}</bdi></div>{{/if}}
{{#if document.notes}}<div class="words" dir="auto">{{document.notes}}</div>{{/if}}
<div class="sign"><div>اعتماد المشتري<span class="en">Approved by the buyer</span></div><div>موافقة المورد<span class="en">Confirmed by the supplier</span></div></div>
</body>
</html>`,
  },
];
