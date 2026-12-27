import type { StarterDocumentTemplate } from './types';

export const QUOTATION_STARTERS: readonly StarterDocumentTemplate[] = [
  {
    id: 'starter-quotation-commercial',
    name: 'Commercial Quotation with Acceptance',
    category: 'quotation',
    style: 'formal',
    defaultForKind: true,
    when: 'You want a signed yes on the same page',
    description:
      'Prices with tax on each line, how long they are valid, and signature lines for both sides.',
    content: `<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8" />
<title>{{document.title}} {{document.number}}</title>
{{> document_styles}}
<style>
  body { -webkit-print-color-adjust: exact; print-color-adjust: exact; }
  .valid { display: inline-block; background: #fef3c7; color: #92400e; border-radius: 999px; padding: 4px 12px; font-weight: 600; font-size: 12px; }
  .accept { margin-top: 32px; border: 1px solid #cbd5e1; border-radius: 8px; padding: 16px 20px 20px; page-break-inside: avoid; }
  .accept p { color: #475569; }
  .lines-2 { display: flex; gap: 32px; margin-top: 44px; }
  .lines-2 div { flex: 1; border-top: 1px solid #94a3b8; padding-top: 6px; font-size: 11px; color: #475569; }
</style>
</head>
<body>
{{> company_header}}
<h1 class="doc-title">{{document.title}} {{document.number}}</h1>
<div class="doc-meta">
  {{#if document.date}}<span>Prepared: {{formatDate document.date "short"}}</span>{{/if}}
  {{#if document.due_date}}<span class="valid">{{document.due_label}} {{formatDate document.due_date "short"}}</span>{{/if}}
</div>
{{#if party.name}}{{> party_address}}{{/if}}
{{> line_items_table}}
{{> document_totals}}
{{#if document.notes}}<div class="notes"><strong>Notes</strong><br/>{{document.notes}}</div>{{/if}}
{{#if document.terms}}<div class="notes"><strong>Terms</strong><br/>{{document.terms}}</div>{{/if}}
<div class="accept">
  <strong>To accept</strong>
  <p>Sign below and send this page back to us{{#if company.email}} at {{company.email}}{{/if}}.</p>
  <div class="lines-2"><div>For {{default company.legal_name company.name}}</div><div>For {{default party.name "the customer"}}, name and signature</div><div>Date</div></div>
</div>
{{> company_footer}}
</body>
</html>`,
  },
  {
    id: 'starter-quotation-proposal',
    name: 'Proposal with Next Steps',
    category: 'quotation',
    style: 'bold',
    when: 'Services and projects you have to win',
    description:
      'Opens like a proposal, lists what is included in plain words, then shows three steps to start and an acceptance block.',
    content: `<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8" />
<title>{{document.title}} {{document.number}}</title>
{{> document_styles}}
<style>
  /* Your color: change it here once. */
  :root { --brand: #1d4ed8; --brand-soft: #eff6ff; }
  body { padding: 0; line-height: 1.6; -webkit-print-color-adjust: exact; print-color-adjust: exact; }
  .cover { background: var(--brand); color: #fff; padding: 48px 48px 40px; }
  .cover p { opacity: 0.85; }
  .cover h1 { font-size: 34px; line-height: 1.15; margin: 10px 0 18px; }
  .cover .who { display: flex; gap: 40px; font-size: 12px; }
  .cover .who b { display: block; font-size: 14px; }
  .page { padding: 32px 48px 48px; }
  h3 { font-size: 16px; color: var(--brand); margin: 26px 0 8px; }
  .item { display: flex; justify-content: space-between; gap: 24px; padding: 12px 0; border-bottom: 1px solid #e2e8f0; page-break-inside: avoid; }
  .item small { display: block; color: #64748b; }
  .item b { white-space: nowrap; }
  .total { display: flex; justify-content: space-between; align-items: baseline; background: var(--brand-soft); border-radius: 8px; padding: 14px 18px; margin-top: 16px; }
  .total b { font-size: 22px; color: var(--brand); }
  .total small { color: #475569; }
  .words { white-space: pre-line; }
  .steps { display: flex; gap: 14px; margin-top: 6px; }
  .steps div { flex: 1; border: 1px solid #dbeafe; border-radius: 8px; padding: 12px 14px; }
  .steps b { color: var(--brand); display: block; }
  .sign { display: flex; gap: 28px; margin-top: 52px; page-break-inside: avoid; }
  .sign div { flex: 1; border-top: 1px solid #94a3b8; padding-top: 6px; font-size: 11px; color: #475569; }
  @media print { @page { margin: 0 0 12mm; } }
</style>
</head>
<body>
<div class="cover">
  <p>{{company.name}}</p>
  <h1>Proposal for {{default party.name "you"}}</h1>
  <div class="who">
    <div>Number<b>{{document.number}}</b></div>
    {{#if document.date}}<div>Prepared<b>{{formatDate document.date "long"}}</b></div>{{/if}}
    {{#if document.due_date}}<div>{{document.due_label}}<b>{{formatDate document.due_date "long"}}</b></div>{{/if}}
  </div>
</div>
<div class="page">
  {{#if document.notes}}<h3>About this proposal</h3><div class="words">{{document.notes}}</div>{{/if}}
  <h3>What is included</h3>
  {{#each lines}}
  <div class="item"><div><strong>{{name}}</strong><small>{{quantity}}{{#if unit}} {{unit}}{{/if}} at {{formatCurrency unit_price ../document.currency}}{{#if discount}}, less {{formatCurrency discount ../document.currency}}{{/if}}</small></div><b>{{formatCurrency amount ../document.currency}}</b></div>
  {{/each}}
  <div class="total"><div><strong>Total</strong><br/><small>{{#if document.discount}}After a discount of {{formatCurrency document.discount document.currency}}. {{/if}}{{#if document.tax}}Includes {{formatCurrency document.tax document.currency}} tax.{{/if}}</small></div><b>{{formatCurrency document.total document.currency}}</b></div>
  {{#if document.terms}}<h3>Terms</h3><div class="words">{{document.terms}}</div>{{/if}}
  <h3>How to start</h3>
  <div class="steps">
    <div><b>1. Say yes</b>Sign below and send this page back{{#if company.email}} to {{company.email}}{{/if}}.</div>
    <div><b>2. Agree on the dates</b>We confirm the start and the delivery with you in writing.</div>
    <div><b>3. We begin</b>We start on the date we agreed on.</div>
  </div>
  <div class="sign"><div>For {{default company.legal_name company.name}}</div><div>For {{default party.name "the customer"}}, name and signature</div><div>Date</div></div>
</div>
</body>
</html>`,
  },
  {
    id: 'starter-quotation-simple',
    name: 'One-Page Price Offer',
    category: 'quotation',
    style: 'simple',
    when: 'Quick prices for a customer who already knows you',
    description: 'A short list of items and prices, one total, and how long the offer stands.',
    content: `<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8" />
<title>{{document.title}} {{document.number}}</title>
{{> document_styles}}
<style>
  body { padding: 44px; color: #1f2937; line-height: 1.6; }
  .top { display: flex; justify-content: space-between; color: #6b7280; margin-bottom: 36px; }
  .top b { color: #111827; font-size: 15px; }
  h1 { font-size: 24px; font-weight: 600; color: #111827; margin-bottom: 6px; }
  table { width: 100%; border-collapse: collapse; margin-top: 26px; }
  td { padding: 11px 0; border-bottom: 1px solid #e5e7eb; }
  td:last-child { text-align: right; white-space: nowrap; }
  .q { color: #6b7280; width: 90px; }
  .last td { border-bottom: 0; font-size: 17px; font-weight: 600; color: #111827; padding-top: 16px; }
  .light td { border-bottom: 0; color: #6b7280; padding: 4px 0; }
  .words { margin-top: 24px; white-space: pre-line; }
  .foot { margin-top: 48px; color: #6b7280; font-size: 12px; }
</style>
</head>
<body>
<div class="top"><b>{{company.name}}</b><span>{{document.title}} {{document.number}}</span></div>
<h1>Our prices for {{default party.name "you"}}</h1>
<p>{{#if document.date}}{{formatDate document.date "long"}}.{{/if}}{{#if document.due_date}} These prices are valid until <strong>{{formatDate document.due_date "long"}}</strong>.{{/if}}</p>
<table>
  {{#each lines}}
  <tr><td class="q">{{quantity}}{{#if unit}} {{unit}}{{/if}}</td><td>{{name}}</td><td>{{formatCurrency amount ../document.currency}}</td></tr>
  {{/each}}
  {{#if document.discount}}<tr class="light"><td></td><td>Discount</td><td>-{{formatCurrency document.discount document.currency}}</td></tr>{{/if}}
  {{#if document.tax}}<tr class="light"><td></td><td>Tax</td><td>{{formatCurrency document.tax document.currency}}</td></tr>{{/if}}
  <tr class="last"><td></td><td>Total</td><td>{{formatCurrency document.total document.currency}}</td></tr>
</table>
{{#if document.notes}}<div class="words">{{document.notes}}</div>{{/if}}
{{#if document.terms}}<div class="words">{{document.terms}}</div>{{/if}}
<div class="foot">Questions, or ready to order?{{#if company.phone}} Call {{company.phone}}.{{/if}}{{#if company.email}} Write to {{company.email}}.{{/if}}<br/>{{default company.legal_name company.name}}{{#if company.address}} · {{company.address}}{{/if}}{{#if company.tax_id}} · Tax ID {{company.tax_id}}{{/if}}</div>
</body>
</html>`,
  },
  {
    id: 'starter-quotation-bilingual',
    name: 'Arabic and English Quotation',
    category: 'quotation',
    style: 'bilingual',
    when: 'The person who signs reads Arabic',
    description:
      'Right to left with every label in both languages, the validity in plain sight, and an acceptance line.',
    content: `<!DOCTYPE html>
<html dir="rtl" lang="ar">
<head>
<meta charset="utf-8" />
<title>{{document.title}} {{document.number}}</title>
<style>
  * { box-sizing: border-box; margin: 0; padding: 0; }
  @page { margin: 12mm; }
  body { font-family: 'Segoe UI', Tahoma, 'Geeza Pro', Arial, sans-serif; font-size: 13px; line-height: 1.7; color: #1f2937; background: #fff; padding: 36px; -webkit-print-color-adjust: exact; print-color-adjust: exact; }
  .en { direction: ltr; unicode-bidi: isolate; text-align: right; color: #6b7280; font-size: 11px; font-weight: 400; }
  .num .en { text-align: left; }
  .value { direction: ltr; unicode-bidi: isolate; display: inline-block; }
  .top { display: flex; justify-content: space-between; gap: 24px; margin-bottom: 24px; }
  .top img { max-height: 56px; max-width: 160px; object-fit: contain; }
  h1 { font-size: 28px; color: #9a3412; line-height: 1.3; }
  .cards { display: flex; gap: 12px; margin-bottom: 22px; }
  .cards div { flex: 1; background: #fff7ed; border-radius: 8px; padding: 10px 14px; }
  .cards .en { display: block; }
  table { border-collapse: collapse; width: 100%; }
  th { border-bottom: 2px solid #9a3412; text-align: start; padding: 8px; color: #9a3412; }
  th .en { display: block; }
  td { padding: 10px 8px; border-bottom: 1px solid #e5e7eb; }
  .num { text-align: end !important; white-space: nowrap; }
  .sum { width: 320px; margin-inline-start: auto; margin-top: 12px; }
  .sum .big td { font-size: 17px; font-weight: 700; color: #9a3412; border-bottom: 0; }
  .words { white-space: pre-line; margin-top: 18px; }
  .sign { display: flex; gap: 32px; margin-top: 56px; page-break-inside: avoid; }
  .sign div { flex: 1; border-top: 1px solid #9ca3af; padding-top: 6px; }
  .sign .en { display: block; }
  @media print { body { padding: 0; } }
</style>
</head>
<body>
<div class="top">
  <div><h1>عرض سعر</h1><span class="en">{{document.title}} {{document.number}}</span></div>
  <div class="num">{{#if company.logo_url}}<img src="{{company.logo_url}}" alt="{{company.name}}" /><br/>{{/if}}<strong>{{default company.legal_name company.name}}</strong>{{#if company.phone}}<br/><span class="value">{{company.phone}}</span>{{/if}}{{#if company.tax_id}}<br/>الرقم الضريبي <span class="value">{{company.tax_id}}</span>{{/if}}</div>
</div>
<div class="cards">
  <div>مقدم إلى<span class="en">{{document.party_label}}</span><strong>{{party.name}}</strong></div>
  <div>التاريخ<span class="en">Date</span><strong class="value">{{formatDate document.date "DD/MM/YYYY"}}</strong></div>
  {{#if document.due_date}}<div>صالح حتى<span class="en">{{document.due_label}}</span><strong class="value">{{formatDate document.due_date "DD/MM/YYYY"}}</strong></div>{{/if}}
</div>
<table>
  <tr><th>الصنف<span class="en">Description</span></th><th class="num">الكمية<span class="en">Quantity</span></th><th class="num">سعر الوحدة<span class="en">Unit price</span></th><th class="num">المبلغ<span class="en">Amount</span></th></tr>
  {{#each lines}}
  <tr><td>{{name}}</td><td class="num"><bdi>{{quantity}} {{unit}}</bdi></td><td class="num"><span class="value">{{formatCurrency unit_price ../document.currency}}</span></td><td class="num"><span class="value">{{formatCurrency amount ../document.currency}}</span></td></tr>
  {{/each}}
</table>
<table class="sum">
  <tr><td>المجموع <span class="en">Subtotal</span></td><td class="num"><span class="value">{{formatCurrency document.subtotal document.currency}}</span></td></tr>
  {{#if document.discount}}<tr><td>الخصم <span class="en">Discount</span></td><td class="num"><span class="value">-{{formatCurrency document.discount document.currency}}</span></td></tr>{{/if}}
  <tr><td>الضريبة <span class="en">Tax</span></td><td class="num"><span class="value">{{formatCurrency document.tax document.currency}}</span></td></tr>
  <tr class="big"><td>الإجمالي <span class="en">Total</span></td><td class="num"><span class="value">{{formatCurrency document.total document.currency}}</span></td></tr>
</table>
{{#if document.notes}}<div class="words" dir="auto">{{document.notes}}</div>{{/if}}
{{#if document.terms}}<div class="words" dir="auto">{{document.terms}}</div>{{/if}}
<div class="sign"><div>عن الشركة<span class="en">For {{company.name}}</span></div><div>موافقة العميل<span class="en">Accepted by the customer</span></div><div>التاريخ<span class="en">Date</span></div></div>
</body>
</html>`,
  },
];
