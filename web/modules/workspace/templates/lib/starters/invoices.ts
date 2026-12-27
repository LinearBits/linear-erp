import type { StarterDocumentTemplate } from './types';

export const INVOICE_STARTERS: readonly StarterDocumentTemplate[] = [
  {
    id: 'starter-invoice-classic',
    name: 'Classic Tax Invoice',
    category: 'invoice',
    style: 'formal',
    defaultForKind: true,
    when: 'Most businesses, most invoices',
    description:
      'The dates, terms and total in one band at the top, tax on every line, and room for payment instructions.',
    content: `<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8" />
<title>{{document.title}} {{document.number}}</title>
{{> document_styles}}
<style>
  body { -webkit-print-color-adjust: exact; print-color-adjust: exact; }
  .head { display: flex; justify-content: space-between; align-items: flex-start; gap: 24px; }
  .head .number { color: #64748b; font-size: 13px; }
  .band { display: flex; border: 1px solid #dbe3ec; border-radius: 8px; margin: 18px 0 24px; overflow: hidden; }
  .band div { flex: 1; padding: 12px 16px; border-left: 1px solid #dbe3ec; }
  .band div:first-child { border-left: 0; }
  .band .due { background: #1e3a5f; color: #fff; }
  .band small { display: block; font-size: 11px; color: #64748b; margin-bottom: 3px; }
  .band .due small { color: #cbd5e1; }
  .band b { font-size: 15px; }
</style>
</head>
<body>
{{> company_header}}
<div class="head">
  <div><h1 class="doc-title">{{document.title}}</h1><div class="number">{{document.number}}{{#if document.reference}} · Your reference {{document.reference}}{{/if}}</div></div>
</div>
<div class="band">
  {{#if document.date}}<div><small>Issued</small><b>{{formatDate document.date "short"}}</b></div>{{/if}}
  {{#if document.due_date}}<div><small>{{document.due_label}}</small><b>{{formatDate document.due_date "short"}}</b></div>{{/if}}
  {{#if document.payment_terms}}<div><small>Terms</small><b>{{document.payment_terms}}</b></div>{{/if}}
  <div class="due"><small>Total</small><b>{{formatCurrency document.total document.currency}}</b></div>
</div>
{{#if party.name}}{{> party_address}}{{/if}}
{{> line_items_table}}
{{> document_totals}}
{{#if document.notes}}<div class="notes"><strong>Notes</strong><br/>{{document.notes}}</div>{{/if}}
{{#if document.terms}}<div class="notes"><strong>Terms and payment</strong><br/>{{document.terms}}</div>{{/if}}
{{#if document.footer}}<div class="notes">{{document.footer}}</div>{{/if}}
{{> company_footer}}
</body>
</html>`,
  },
  {
    id: 'starter-invoice-compact',
    name: 'Compact Trade Invoice',
    category: 'invoice',
    style: 'compact',
    when: 'Wholesale and trade counters with many lines',
    description: 'Small type and tight rows, so about 35 lines fit on one page.',
    content: `<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8" />
<title>{{document.title}} {{document.number}}</title>
{{> document_styles}}
<style>
  body { padding: 20px; font-size: 11px; }
  .top { display: flex; justify-content: space-between; gap: 24px; border-bottom: 2px solid #111827; padding-bottom: 8px; margin-bottom: 10px; }
  .top h1 { font-size: 17px; color: #111827; }
  .top .right { text-align: right; line-height: 1.5; }
  .who { display: flex; justify-content: space-between; gap: 24px; line-height: 1.5; }
  .who small { color: #6b7280; }
  .line-items { margin: 10px 0; }
  .line-items th { background: none; border-bottom: 1px solid #111827; padding: 4px 6px; font-size: 10px; text-transform: none; letter-spacing: 0; }
  .line-items td { padding: 3px 6px; border-bottom: 1px solid #e5e7eb; }
  .document-totals { margin-top: 4px; }
  .totals-table { width: 240px; }
  .totals-table td { padding: 2px 6px; }
  .total-row td { font-size: 13px; color: #111827; border-top-color: #111827; }
  .notes { padding: 6px 10px; margin-top: 10px; }
  .company-footer { margin-top: 14px; padding-top: 6px; }
</style>
</head>
<body>
<div class="top">
  <div>
    <strong>{{default company.legal_name company.name}}</strong><br/>
    {{#if company.address}}{{company.address}}{{#if company.city}}, {{company.city}}{{/if}}<br/>{{/if}}
    {{#if company.phone}}{{company.phone}}{{/if}}{{#if company.tax_id}} · Tax ID {{company.tax_id}}{{/if}}
  </div>
  <div class="right">
    <h1>{{document.title}} {{document.number}}</h1>
    {{#if document.date}}{{formatDate document.date "short"}}{{/if}}{{#if document.due_date}} · {{document.due_label}} {{formatDate document.due_date "short"}}{{/if}}
  </div>
</div>
<div class="who">
  <div><small>{{document.party_label}}</small><br/><strong>{{party.name}}</strong>{{#if party.address}}, {{party.address}}{{/if}}{{#if party.city}}, {{party.city}}{{/if}}{{#if party.tax_id}}<br/>Tax ID {{party.tax_id}}{{/if}}</div>
  <div class="text-right">{{#if document.reference}}<small>Your reference</small> {{document.reference}}<br/>{{/if}}{{#if document.payment_terms}}<small>Terms</small> {{document.payment_terms}}{{/if}}</div>
</div>
{{> line_items_table}}
{{> document_totals}}
{{#if document.notes}}<div class="notes">{{document.notes}}</div>{{/if}}
{{#if document.terms}}<div class="notes">{{document.terms}}</div>{{/if}}
{{#if document.footer}}<div class="notes">{{document.footer}}</div>{{/if}}
{{> company_footer}}
</body>
</html>`,
  },
  {
    id: 'starter-invoice-minimal',
    name: 'Minimal Invoice',
    category: 'invoice',
    style: 'simple',
    when: 'Freelancers, studios and small shops',
    description: 'Plenty of white space, thin lines, and one large amount nobody can miss.',
    content: `<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8" />
<title>{{document.title}} {{document.number}}</title>
{{> document_styles}}
<style>
  body { padding: 48px; color: #18181b; }
  .top { display: flex; justify-content: space-between; align-items: baseline; margin-bottom: 56px; }
  .top b { font-size: 15px; }
  .top span { color: #71717a; }
  .amount { font-size: 40px; font-weight: 300; letter-spacing: -0.02em; margin-bottom: 4px; }
  .sub { color: #71717a; margin-bottom: 44px; }
  .parties { display: flex; gap: 48px; margin-bottom: 40px; line-height: 1.6; }
  .parties div { flex: 1; }
  .parties small { display: block; color: #a1a1aa; font-size: 11px; }
  table { width: 100%; border-collapse: collapse; }
  .rows td { padding: 14px 0; border-bottom: 1px solid #e4e4e7; vertical-align: top; }
  .rows small { display: block; color: #a1a1aa; }
  .sum { margin-top: 18px; margin-left: auto; width: 260px; }
  .sum td { padding: 4px 0; color: #52525b; }
  .sum td:last-child, .rows td:last-child { text-align: right; }
  .sum .big td { color: #18181b; font-weight: 600; font-size: 15px; border-top: 1px solid #18181b; padding-top: 10px; }
  .words { margin-top: 44px; color: #52525b; white-space: pre-line; line-height: 1.6; }
  .foot { margin-top: 56px; color: #a1a1aa; font-size: 11px; line-height: 1.6; }
</style>
</head>
<body>
<div class="top"><b>{{company.name}}</b><span>{{document.title}} {{document.number}}</span></div>
<div class="amount">{{formatCurrency document.total document.currency}}</div>
<div class="sub">{{#if document.due_date}}{{document.due_label}} {{formatDate document.due_date "long"}}{{else}}{{formatDate document.date "long"}}{{/if}}{{#if document.payment_terms}} · {{document.payment_terms}}{{/if}}</div>
<div class="parties">
  <div><small>{{document.party_label}}</small>{{party.name}}{{#if party.address}}<br/>{{party.address}}{{/if}}{{#if party.city}}<br/>{{party.city}}{{/if}}{{#if party.email}}<br/>{{party.email}}{{/if}}{{#if party.tax_id}}<br/>Tax ID {{party.tax_id}}{{/if}}</div>
  <div>{{#if document.date}}<small>Date</small>{{formatDate document.date "long"}}{{/if}}{{#if document.reference}}<small style="margin-top:10px">Your reference</small>{{document.reference}}{{/if}}</div>
</div>
<table class="rows">
  {{#each lines}}
  <tr><td>{{name}}<small>{{quantity}}{{#if unit}} {{unit}}{{/if}} at {{formatCurrency unit_price ../document.currency}}{{#if discount}}, less {{formatCurrency discount ../document.currency}}{{/if}}</small></td><td>{{formatCurrency amount ../document.currency}}</td></tr>
  {{/each}}
</table>
<table class="sum">
  <tr><td>Subtotal</td><td>{{formatCurrency document.subtotal document.currency}}</td></tr>
  {{#if document.discount}}<tr><td>Discount</td><td>-{{formatCurrency document.discount document.currency}}</td></tr>{{/if}}
  {{#if document.tax}}<tr><td>Tax</td><td>{{formatCurrency document.tax document.currency}}</td></tr>{{/if}}
  <tr class="big"><td>Total</td><td>{{formatCurrency document.total document.currency}}</td></tr>
  {{#if document.amount_paid}}<tr><td>Paid</td><td>{{formatCurrency document.amount_paid document.currency}}</td></tr><tr class="big"><td>Still to pay</td><td>{{formatCurrency document.balance_due document.currency}}</td></tr>{{/if}}
</table>
{{#if document.notes}}<div class="words">{{document.notes}}</div>{{/if}}
{{#if document.terms}}<div class="words">{{document.terms}}</div>{{/if}}
{{#if document.footer}}<div class="words">{{document.footer}}</div>{{/if}}
<div class="foot">{{default company.legal_name company.name}}{{#if company.address}} · {{company.address}}{{/if}}{{#if company.city}}, {{company.city}}{{/if}}{{#if company.tax_id}}<br/>Tax ID {{company.tax_id}}{{/if}}{{#if company.email}} · {{company.email}}{{/if}}{{#if company.phone}} · {{company.phone}}{{/if}}</div>
</body>
</html>`,
  },
  {
    id: 'starter-invoice-bold',
    name: 'Bold Header Invoice',
    category: 'invoice',
    style: 'bold',
    when: 'You want people to recognize your invoices',
    description:
      'A full-width colored header with your name and the amount. Change one color to make it yours.',
    content: `<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8" />
<title>{{document.title}} {{document.number}}</title>
{{> document_styles}}
<style>
  /* Your color: change it here once. */
  :root { --brand: #0f766e; --brand-soft: #e6f4f2; }
  body { padding: 0; -webkit-print-color-adjust: exact; print-color-adjust: exact; }
  .hero { background: var(--brand); color: #fff; padding: 32px 40px; display: flex; justify-content: space-between; align-items: flex-end; gap: 24px; }
  .hero img { max-height: 48px; max-width: 180px; object-fit: contain; background: #fff; border-radius: 6px; padding: 6px; margin-bottom: 12px; display: block; }
  .hero h2 { font-size: 22px; }
  .hero .title { font-size: 13px; opacity: 0.85; }
  .hero .total { text-align: right; }
  .hero .total b { display: block; font-size: 30px; line-height: 1.15; }
  .page { padding: 28px 40px 40px; }
  .facts { display: flex; justify-content: space-between; gap: 32px; line-height: 1.6; margin-bottom: 8px; }
  .facts small { color: var(--brand); font-weight: 700; display: block; }
  .line-items th { background: var(--brand-soft); color: var(--brand); border-bottom: 0; text-transform: none; letter-spacing: 0; }
  .total-row td { color: var(--brand); border-top-color: var(--brand); }
  .notes { border-left-color: var(--brand); background: var(--brand-soft); }
  @media print { @page { margin: 0 0 12mm; } }
</style>
</head>
<body>
<div class="hero">
  <div>{{#if company.logo_url}}<img src="{{company.logo_url}}" alt="{{company.name}}" />{{/if}}<h2>{{company.name}}</h2><div class="title">{{document.title}} {{document.number}}</div></div>
  <div class="total"><span class="title">{{#if document.due_date}}{{document.due_label}} {{formatDate document.due_date "long"}}{{else}}Total{{/if}}</span><b>{{formatCurrency document.total document.currency}}</b></div>
</div>
<div class="page">
  <div class="facts">
    <div><small>{{document.party_label}}</small><strong>{{party.name}}</strong>{{#if party.address}}<br/>{{party.address}}{{/if}}{{#if party.city}}<br/>{{party.city}}{{/if}}{{#if party.email}}<br/>{{party.email}}{{/if}}{{#if party.tax_id}}<br/>Tax ID {{party.tax_id}}{{/if}}</div>
    <div>{{#if document.date}}<small>Issued</small>{{formatDate document.date "short"}}{{/if}}{{#if document.reference}}<small>Your reference</small>{{document.reference}}{{/if}}{{#if document.payment_terms}}<small>Terms</small>{{document.payment_terms}}{{/if}}</div>
    <div><small>From</small>{{default company.legal_name company.name}}{{#if company.address}}<br/>{{company.address}}{{/if}}{{#if company.city}}<br/>{{company.city}}{{/if}}{{#if company.tax_id}}<br/>Tax ID {{company.tax_id}}{{/if}}</div>
  </div>
  {{> line_items_table}}
  {{> document_totals}}
  {{#if document.notes}}<div class="notes">{{document.notes}}</div>{{/if}}
  {{#if document.terms}}<div class="notes">{{document.terms}}</div>{{/if}}
  {{#if document.footer}}<div class="notes">{{document.footer}}</div>{{/if}}
  {{> company_footer}}
</div>
</body>
</html>`,
  },
  {
    id: 'starter-invoice-letterhead',
    name: 'Letterhead Invoice',
    category: 'invoice',
    style: 'formal',
    when: 'Law, accounting, clinics and consulting',
    description:
      'Centered letterhead, a serif typeface and a signature line. Reads like a letter from your firm.',
    content: `<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8" />
<title>{{document.title}} {{document.number}}</title>
{{> document_styles}}
<style>
  body { font-family: Georgia, 'Times New Roman', serif; padding: 44px 56px; color: #1c1917; font-size: 13px; line-height: 1.6; }
  .letterhead { text-align: center; border-bottom: 3px double #78716c; padding-bottom: 16px; margin-bottom: 32px; }
  .letterhead img { max-height: 56px; margin-bottom: 8px; }
  .letterhead h2 { font-size: 24px; font-weight: 400; letter-spacing: 0.04em; }
  .letterhead p { color: #57534e; font-size: 12px; }
  .to { display: flex; justify-content: space-between; gap: 32px; margin-bottom: 28px; }
  h1 { font-size: 19px; font-weight: 400; margin-bottom: 10px; }
  table { width: 100%; border-collapse: collapse; margin: 18px 0; }
  th { text-align: left; font-weight: 400; font-style: italic; color: #57534e; border-bottom: 1px solid #78716c; padding: 6px 4px; }
  td { padding: 8px 4px; border-bottom: 1px solid #e7e5e4; vertical-align: top; }
  th:last-child, td:last-child { text-align: right; }
  .sum { width: 300px; margin-left: auto; margin-top: 0; }
  .sum td { border: 0; padding: 3px 4px; }
  .sum .big td { border-top: 1px solid #78716c; border-bottom: 3px double #78716c; font-weight: 700; padding: 6px 4px; }
  .words { white-space: pre-line; margin-top: 16px; }
  .sign { margin-top: 56px; width: 240px; border-top: 1px solid #78716c; padding-top: 6px; color: #57534e; font-size: 12px; page-break-inside: avoid; }
</style>
</head>
<body>
<div class="letterhead">
  {{#if company.logo_url}}<img src="{{company.logo_url}}" alt="{{company.name}}" />{{/if}}
  <h2>{{default company.legal_name company.name}}</h2>
  <p>{{#if company.address}}{{company.address}}{{#if company.city}}, {{company.city}}{{/if}}{{/if}}{{#if company.phone}} · {{company.phone}}{{/if}}{{#if company.email}} · {{company.email}}{{/if}}</p>
  {{#if company.tax_id}}<p>Tax ID {{company.tax_id}}{{#if company.registration_number}} · Reg. No {{company.registration_number}}{{/if}}</p>{{/if}}
</div>
<div class="to">
  <div><strong>{{party.name}}</strong>{{#if party.address}}<br/>{{party.address}}{{/if}}{{#if party.city}}<br/>{{party.city}}{{/if}}{{#if party.country}}<br/>{{party.country}}{{/if}}{{#if party.tax_id}}<br/>Tax ID {{party.tax_id}}{{/if}}</div>
  <div class="text-right">{{#if document.date}}{{formatDate document.date "long"}}{{/if}}{{#if document.reference}}<br/>Your reference {{document.reference}}{{/if}}</div>
</div>
<h1>{{document.title}} {{document.number}}</h1>
<table>
  <tr><th>Description</th><th>Amount</th></tr>
  {{#each lines}}
  <tr><td>{{name}}{{#ifGt quantity 1}}, {{quantity}}{{#if unit}} {{unit}}{{/if}} at {{formatCurrency unit_price ../document.currency}}{{/ifGt}}</td><td>{{formatCurrency amount ../document.currency}}</td></tr>
  {{/each}}
</table>
<table class="sum">
  <tr><td>Subtotal</td><td>{{formatCurrency document.subtotal document.currency}}</td></tr>
  {{#if document.discount}}<tr><td>Discount</td><td>-{{formatCurrency document.discount document.currency}}</td></tr>{{/if}}
  {{#if document.tax}}<tr><td>Tax</td><td>{{formatCurrency document.tax document.currency}}</td></tr>{{/if}}
  <tr class="big"><td>Total</td><td>{{formatCurrency document.total document.currency}}</td></tr>
  {{#if document.amount_paid}}<tr><td>Received</td><td>{{formatCurrency document.amount_paid document.currency}}</td></tr><tr><td>Balance</td><td>{{formatCurrency document.balance_due document.currency}}</td></tr>{{/if}}
</table>
{{#if document.balance_due}}{{#if document.due_date}}<p>Payment is due on {{formatDate document.due_date "long"}}{{#if document.payment_terms}} ({{document.payment_terms}}){{/if}}.</p>{{/if}}{{/if}}
{{#if document.notes}}<div class="words">{{document.notes}}</div>{{/if}}
{{#if document.terms}}<div class="words">{{document.terms}}</div>{{/if}}
{{#if document.footer}}<div class="words">{{document.footer}}</div>{{/if}}
<div class="sign">For {{default company.legal_name company.name}}</div>
</body>
</html>`,
  },
  {
    id: 'starter-invoice-narrow',
    name: 'Narrow Invoice for Receipt Printers',
    category: 'invoice',
    style: 'compact',
    when: 'You print invoices on an 80 mm roll',
    description:
      'One narrow column in black only, with a barcode of the invoice number at the bottom.',
    content: `<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8" />
<title>{{document.title}} {{document.number}}</title>
<style>
  @page { size: 80mm auto; margin: 0; }
  * { box-sizing: border-box; margin: 0; padding: 0; }
  body { width: 72mm; margin: 0 auto; padding: 4mm 0; font-family: Arial, sans-serif; font-size: 12px; line-height: 1.4; color: #000; background: #fff; }
  .center { text-align: center; }
  h2 { font-size: 16px; }
  .rule { border-top: 1px dashed #000; margin: 6px 0; }
  table { width: 100%; border-collapse: collapse; }
  td { vertical-align: top; padding: 1px 0; }
  td:last-child { text-align: right; white-space: nowrap; padding-left: 6px; }
  .big td { font-size: 15px; font-weight: 700; padding-top: 4px; }
  .words { white-space: pre-line; }
</style>
</head>
<body>
<div class="center"><h2>{{company.name}}</h2>{{#if company.address}}{{company.address}}{{#if company.city}}, {{company.city}}{{/if}}<br/>{{/if}}{{#if company.phone}}{{company.phone}}<br/>{{/if}}{{#if company.tax_id}}Tax ID {{company.tax_id}}{{/if}}</div>
<div class="rule"></div>
<table>
  <tr><td><strong>{{document.title}}</strong></td><td><strong>{{document.number}}</strong></td></tr>
  {{#if document.date}}<tr><td>Date</td><td>{{formatDate document.date "short"}}</td></tr>{{/if}}
  {{#if document.due_date}}<tr><td>{{document.due_label}}</td><td>{{formatDate document.due_date "short"}}</td></tr>{{/if}}
</table>
{{#if party.name}}<div>{{document.party_label}}: {{party.name}}{{#if party.phone}}, {{party.phone}}{{/if}}{{#if party.tax_id}}<br/>Tax ID {{party.tax_id}}{{/if}}</div>{{/if}}
<div class="rule"></div>
<table>
  {{#each lines}}
  <tr><td>{{name}}<br/>{{quantity}}{{#if unit}} {{unit}}{{/if}} x {{formatCurrency unit_price ../document.currency}}</td><td>{{formatCurrency amount ../document.currency}}</td></tr>
  {{/each}}
</table>
<div class="rule"></div>
<table>
  <tr><td>Subtotal</td><td>{{formatCurrency document.subtotal document.currency}}</td></tr>
  {{#if document.discount}}<tr><td>Discount</td><td>-{{formatCurrency document.discount document.currency}}</td></tr>{{/if}}
  {{#if document.tax}}<tr><td>Tax</td><td>{{formatCurrency document.tax document.currency}}</td></tr>{{/if}}
  <tr class="big"><td>Total</td><td>{{formatCurrency document.total document.currency}}</td></tr>
  {{#if document.amount_paid}}<tr><td>Paid</td><td>{{formatCurrency document.amount_paid document.currency}}</td></tr><tr><td>Balance due</td><td>{{formatCurrency document.balance_due document.currency}}</td></tr>{{/if}}
</table>
{{#if document.notes}}<div class="rule"></div><div class="words">{{document.notes}}</div>{{/if}}
{{#if document.footer}}<div class="rule"></div><div class="words center">{{document.footer}}</div>{{/if}}
{{#if document.number}}<div class="center" style="margin-top:8px">{{code128 document.number}}</div>{{/if}}
</body>
</html>`,
  },
];
