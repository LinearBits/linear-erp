import type { StarterDocumentTemplate } from './types';

/** Invoices for work by the hour, work in stages, exports, and two languages. */
export const PROJECT_INVOICE_STARTERS: readonly StarterDocumentTemplate[] = [
  {
    id: 'starter-invoice-hours',
    name: 'Service Hours Invoice',
    category: 'invoice',
    style: 'services',
    when: 'You charge by the hour or by the day',
    description:
      'Columns for the work, the hours and the rate, with a line where the customer approves the hours.',
    content: `<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8" />
<title>{{document.title}} {{document.number}}</title>
{{> document_styles}}
<style>
  body { padding: 40px; }
  .head { display: flex; justify-content: space-between; gap: 32px; padding-bottom: 18px; border-bottom: 1px solid #cbd5e1; margin-bottom: 22px; line-height: 1.6; }
  .head h1 { font-size: 24px; color: #312e81; line-height: 1.2; }
  .cards { display: flex; gap: 12px; margin-bottom: 22px; }
  .cards div { flex: 1; background: #f5f3ff; border-radius: 8px; padding: 12px 14px; -webkit-print-color-adjust: exact; print-color-adjust: exact; }
  .cards small { display: block; color: #6d28d9; font-size: 11px; }
  .cards b { font-size: 15px; }
  .work { width: 100%; border-collapse: collapse; }
  .work th { text-align: left; color: #6d28d9; font-size: 11px; padding: 8px 6px; border-bottom: 2px solid #6d28d9; }
  .work td { padding: 11px 6px; border-bottom: 1px solid #e2e8f0; vertical-align: top; }
  .work small { display: block; color: #64748b; }
  .total-row td { color: #312e81; border-top-color: #312e81; }
  .approve { display: flex; gap: 32px; margin-top: 44px; page-break-inside: avoid; }
  .approve div { flex: 1; border-top: 1px solid #94a3b8; padding-top: 6px; font-size: 11px; color: #475569; }
</style>
</head>
<body>
<div class="head">
  <div><h1>{{document.title}}</h1>{{document.number}}{{#if document.reference}}<br/>Project or order {{document.reference}}{{/if}}</div>
  <div class="text-right"><strong>{{default company.legal_name company.name}}</strong>{{#if company.address}}<br/>{{company.address}}{{#if company.city}}, {{company.city}}{{/if}}{{/if}}{{#if company.email}}<br/>{{company.email}}{{/if}}{{#if company.tax_id}}<br/>Tax ID {{company.tax_id}}{{/if}}</div>
</div>
<div class="cards">
  <div><small>{{document.party_label}}</small><b>{{party.name}}</b>{{#if party.address}}<br/>{{party.address}}{{/if}}{{#if party.tax_id}}<br/>Tax ID {{party.tax_id}}{{/if}}</div>
  <div>{{#if document.date}}<small>Issued</small><b>{{formatDate document.date "short"}}</b>{{/if}}</div>
  <div><small>{{#if document.due_date}}{{document.due_label}}{{else}}Total{{/if}}</small><b>{{#if document.due_date}}{{formatDate document.due_date "short"}}{{else}}{{formatCurrency document.total document.currency}}{{/if}}</b></div>
</div>
<table class="work">
  <thead><tr><th>Work done</th><th class="text-right">Time</th><th class="text-right">Rate</th><th class="text-right">Amount</th></tr></thead>
  <tbody>
    {{#each lines}}
    <tr><td><strong>{{name}}</strong>{{#if discount}}<small>Includes a discount of {{formatCurrency discount ../document.currency}}</small>{{/if}}</td><td class="text-right">{{quantity}} {{default unit "h"}}</td><td class="text-right">{{formatCurrency unit_price ../document.currency}}</td><td class="text-right">{{formatCurrency amount ../document.currency}}</td></tr>
    {{/each}}
  </tbody>
</table>
{{> document_totals}}
{{#if document.notes}}<div class="notes"><strong>About this work</strong><br/>{{document.notes}}</div>{{/if}}
{{#if document.terms}}<div class="notes"><strong>Terms</strong><br/>{{document.terms}}</div>{{/if}}
{{#if document.footer}}<div class="notes">{{document.footer}}</div>{{/if}}
<div class="approve"><div>Hours approved by {{default party.name "the customer"}}</div><div>Name and date</div></div>
{{> company_footer}}
</body>
</html>`,
  },
  {
    id: 'starter-invoice-stages',
    name: 'Project Stages Invoice',
    category: 'invoice',
    style: 'services',
    when: 'Construction, software and design work paid in stages',
    description:
      'Every line is a numbered stage, followed by a clear box: this invoice, paid so far, still to pay.',
    content: `<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8" />
<title>{{document.title}} {{document.number}}</title>
{{> document_styles}}
<style>
  body { -webkit-print-color-adjust: exact; print-color-adjust: exact; }
  .doc-title { color: #7c2d12; }
  .stage { display: flex; gap: 16px; padding: 14px 0; border-bottom: 1px solid #e7e5e4; page-break-inside: avoid; }
  .stage .n { flex: none; width: 30px; height: 30px; border-radius: 50%; background: #ffedd5; color: #9a3412; font-weight: 700; text-align: center; line-height: 30px; }
  .stage .what { flex: 1; }
  .stage small { display: block; color: #78716c; margin-top: 2px; }
  .stage b { white-space: nowrap; }
  .boxes { display: flex; gap: 12px; margin-top: 24px; page-break-inside: avoid; }
  .boxes div { flex: 1; border: 1px solid #e7e5e4; border-radius: 8px; padding: 12px 14px; }
  .boxes small { display: block; color: #78716c; margin-bottom: 2px; }
  .boxes b { font-size: 17px; }
  .boxes .now { background: #9a3412; border-color: #9a3412; color: #fff; }
  .boxes .now small { color: #fed7aa; }
  .tax { color: #78716c; margin-top: 10px; text-align: right; }
</style>
</head>
<body>
{{> company_header}}
<h1 class="doc-title">{{document.title}} {{document.number}}</h1>
<div class="doc-meta">
  {{#if document.reference}}<span>Contract or project: {{document.reference}}</span>{{/if}}
  {{#if document.date}}<span>Issued: {{formatDate document.date "short"}}</span>{{/if}}
  {{#if document.due_date}}<span>{{document.due_label}}: {{formatDate document.due_date "short"}}</span>{{/if}}
</div>
{{#if party.name}}{{> party_address}}{{/if}}
{{#each lines}}
<div class="stage">
  <div class="n">{{lineNumber @index}}</div>
  <div class="what"><strong>{{name}}</strong><small>{{quantity}}{{#if unit}} {{unit}}{{/if}} at {{formatCurrency unit_price ../document.currency}}{{#if tax}}, tax {{formatCurrency tax ../document.currency}}{{/if}}</small></div>
  <b>{{formatCurrency amount ../document.currency}}</b>
</div>
{{/each}}
{{#if document.due_date}}
<div class="boxes">
  <div><small>This invoice</small><b>{{formatCurrency document.total document.currency}}</b></div>
  <div><small>Paid so far</small><b>{{formatCurrency document.amount_paid document.currency}}</b></div>
  <div class="now"><small>Still to pay</small><b>{{formatCurrency document.balance_due document.currency}}</b></div>
</div>
<div class="tax">Before tax {{formatCurrency document.subtotal document.currency}}{{#if document.discount}} · Discount {{formatCurrency document.discount document.currency}}{{/if}} · Tax {{formatCurrency document.tax document.currency}}</div>
{{else}}
{{> document_totals}}
{{/if}}
{{#if document.notes}}<div class="notes"><strong>Progress</strong><br/>{{document.notes}}</div>{{/if}}
{{#if document.terms}}<div class="notes"><strong>Terms</strong><br/>{{document.terms}}</div>{{/if}}
{{#if document.footer}}<div class="notes">{{document.footer}}</div>{{/if}}
{{> company_footer}}
</body>
</html>`,
  },
  {
    id: 'starter-invoice-export',
    name: 'Export Invoice with Full Party Details',
    category: 'invoice',
    style: 'formal',
    when: 'Goods leave the country and customs reads the invoice',
    description:
      'Boxed seller and buyer details, blank lines for origin, delivery rule and transport, and a signed declaration.',
    content: `<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8" />
<title>{{document.title}} {{document.number}}</title>
<style>
  * { box-sizing: border-box; margin: 0; padding: 0; }
  @page { margin: 12mm; }
  body { font-family: Arial, sans-serif; font-size: 11.5px; line-height: 1.5; color: #111; background: #fff; padding: 24px; }
  h1 { font-size: 20px; margin-bottom: 10px; }
  table { width: 100%; border-collapse: collapse; }
  .box td { border: 1px solid #333; padding: 8px 10px; vertical-align: top; width: 50%; }
  .box small, .lines th { font-size: 10px; color: #444; font-weight: 700; }
  .box small { display: block; }
  .blank { display: inline-block; min-width: 150px; border-bottom: 1px dotted #666; }
  .lines { margin-top: -1px; }
  .lines th, .lines td { border: 1px solid #333; padding: 6px 8px; text-align: left; }
  .lines th { background: #eee; -webkit-print-color-adjust: exact; print-color-adjust: exact; }
  .r { text-align: right !important; white-space: nowrap; }
  .sum td { border: 1px solid #333; padding: 5px 8px; }
  .sum { width: 50%; margin: -1px 0 0 auto; }
  .sum .big td { font-weight: 700; font-size: 13px; }
  .words { margin-top: 12px; white-space: pre-line; }
  .sign { display: flex; justify-content: space-between; gap: 32px; margin-top: 18px; page-break-inside: avoid; }
  .sign div { flex: 1; }
  .sign .line { flex: none; width: 240px; border-top: 1px solid #333; margin-top: 44px; padding-top: 4px; }
  @media print { body { padding: 0; } }
</style>
</head>
<body>
<h1>{{document.title}} {{document.number}}</h1>
<table class="box">
  <tr>
    <td><small>Seller and exporter</small><strong>{{default company.legal_name company.name}}</strong>{{#if company.address}}<br/>{{company.address}}{{/if}}{{#if company.city}}<br/>{{company.city}}{{#if company.country}}, {{company.country}}{{/if}}{{/if}}{{#if company.phone}}<br/>{{company.phone}}{{/if}}{{#if company.email}}<br/>{{company.email}}{{/if}}{{#if company.tax_id}}<br/>Tax ID {{company.tax_id}}{{/if}}{{#if company.registration_number}}<br/>Reg. No {{company.registration_number}}{{/if}}</td>
    <td><small>Buyer</small><strong>{{party.name}}</strong>{{#if party.address}}<br/>{{party.address}}{{/if}}{{#if party.city}}<br/>{{party.city}}{{/if}}{{#if party.country}}<br/>{{party.country}}{{/if}}{{#if party.phone}}<br/>{{party.phone}}{{/if}}{{#if party.email}}<br/>{{party.email}}{{/if}}{{#if party.tax_id}}<br/>Tax ID {{party.tax_id}}{{/if}}{{#if party.registration_number}}<br/>Reg. No {{party.registration_number}}{{/if}}</td>
  </tr>
  <tr>
    <td><small>Invoice date</small>{{#if document.date}}{{formatDate document.date "long"}}{{/if}}{{#if document.due_date}}<br/>{{document.due_label}} {{formatDate document.due_date "long"}}{{/if}}{{#if document.reference}}<br/>Buyer’s order {{document.reference}}{{/if}}</td>
    <td><small>Payment and currency</small>{{#if document.payment_terms}}{{document.payment_terms}}<br/>{{/if}}All amounts are in {{document.currency}}</td>
  </tr>
  <tr>
    <td><small>Delivery rule (Incoterms 2020) and place</small><span class="blank">&nbsp;</span><br/><small>Country of origin</small><span class="blank">&nbsp;</span></td>
    <td><small>Ship to</small>{{#if document.delivery_address}}{{document.delivery_address}}{{else}}Same as buyer{{/if}}<br/><small>Transport and tracking</small><span class="blank">&nbsp;</span></td>
  </tr>
</table>
<table class="lines">
  <tr><th>No.</th><th>Goods</th><th>Item code</th><th>Tariff code</th><th class="r">Quantity</th><th class="r">Unit price</th><th class="r">Amount</th></tr>
  {{#each lines}}
  <tr><td>{{lineNumber @index}}</td><td>{{name}}</td><td>{{sku}}</td><td>&nbsp;</td><td class="r">{{quantity}}{{#if unit}} {{unit}}{{/if}}</td><td class="r">{{formatCurrency unit_price ../document.currency}}</td><td class="r">{{formatCurrency amount ../document.currency}}</td></tr>
  {{/each}}
</table>
<table class="sum">
  <tr><td>Subtotal</td><td class="r">{{formatCurrency document.subtotal document.currency}}</td></tr>
  {{#if document.discount}}<tr><td>Discount</td><td class="r">-{{formatCurrency document.discount document.currency}}</td></tr>{{/if}}
  <tr><td>Tax</td><td class="r">{{formatCurrency document.tax document.currency}}</td></tr>
  <tr class="big"><td>Total {{document.currency}}</td><td class="r">{{formatCurrency document.total document.currency}}</td></tr>
</table>
{{#if document.notes}}<div class="words">{{document.notes}}</div>{{/if}}
{{#if document.terms}}<div class="words">{{document.terms}}</div>{{/if}}
{{#if document.footer}}<div class="words">{{document.footer}}</div>{{/if}}
<div class="sign">
  <div>We declare that this invoice shows the actual price of the goods described and that all details are true and correct.</div>
  <div class="line">Name, signature and stamp</div>
</div>
</body>
</html>`,
  },
  {
    id: 'starter-invoice-bilingual',
    name: 'Arabic and English Invoice',
    category: 'invoice',
    style: 'bilingual',
    when: 'Your customers or your tax office read Arabic',
    description:
      'Every label in both languages, set right to left, with tax numbers for both sides.',
    content: `<!DOCTYPE html>
<html dir="rtl" lang="ar">
<head>
<meta charset="utf-8" />
<title>{{document.title}} {{document.number}}</title>
<style>
  * { box-sizing: border-box; margin: 0; padding: 0; }
  @page { margin: 12mm; }
  body { font-family: 'Segoe UI', Tahoma, 'Geeza Pro', Arial, sans-serif; font-size: 13px; line-height: 1.6; color: #14213d; background: #fff; padding: 32px; -webkit-print-color-adjust: exact; print-color-adjust: exact; }
  .top { display: flex; justify-content: space-between; align-items: flex-start; gap: 24px; border-bottom: 3px solid #14532d; padding-bottom: 16px; }
  .top img { max-height: 60px; max-width: 160px; object-fit: contain; }
  .top h2 { font-size: 20px; color: #14532d; }
  h1 { font-size: 24px; color: #14532d; }
  .en { direction: ltr; unicode-bidi: isolate; text-align: right; color: #64748b; font-size: 11px; font-weight: 400; }
  .num .en { text-align: left; }
  .value { direction: ltr; unicode-bidi: isolate; display: inline-block; }
  .facts { width: 100%; border-collapse: collapse; margin: 20px 0; }
  .facts td { border: 1px solid #cbd5e1; padding: 8px 12px; vertical-align: top; width: 25%; }
  .facts .label { background: #f0fdf4; }
  .label .en { display: block; }
  .lines { width: 100%; border-collapse: collapse; margin-bottom: 16px; }
  .lines th { background: #14532d; color: #fff; padding: 8px 10px; font-weight: 600; text-align: start; }
  .lines th .en { display: block; color: #bbf7d0; }
  .lines td { border-bottom: 1px solid #e2e8f0; padding: 9px 10px; }
  .num { text-align: end !important; white-space: nowrap; }
  .sum { width: 340px; border-collapse: collapse; margin-inline-start: auto; }
  .sum td { padding: 6px 10px; border-bottom: 1px solid #e2e8f0; }
  .sum .big td { background: #14532d; color: #fff; font-size: 15px; font-weight: 700; }
  .sum .big .en { color: #bbf7d0; }
  .words { white-space: pre-line; margin-top: 18px; border-inline-start: 4px solid #14532d; padding-inline-start: 12px; }
  @media print { body { padding: 0; } }
</style>
</head>
<body>
<div class="top">
  <div><h2>{{default company.legal_name company.name}}</h2>{{#if company.address}}<bdi>{{company.address}}{{#if company.city}}، {{company.city}}{{/if}}</bdi><br/>{{/if}}{{#if company.phone}}<span class="value">{{company.phone}}</span><br/>{{/if}}{{#if company.tax_id}}الرقم الضريبي <span class="en">Tax ID</span> <span class="value">{{company.tax_id}}</span>{{/if}}</div>
  <div class="num">{{#if company.logo_url}}<img src="{{company.logo_url}}" alt="{{company.name}}" />{{/if}}<h1>{{#ifEq document.title "Credit note"}}إشعار دائن{{else}}{{#ifEq document.title "Bill"}}فاتورة مورد{{else}}{{#ifEq document.title "Supplier credit note"}}إشعار دائن من المورد{{else}}فاتورة{{/ifEq}}{{/ifEq}}{{/ifEq}}</h1><span class="en">{{document.title}}</span></div>
</div>
<table class="facts">
  <tr>
    <td class="label">رقم المستند<span class="en">Number</span></td><td><span class="value">{{document.number}}</span></td>
    <td class="label">التاريخ<span class="en">Date</span></td><td><span class="value">{{formatDate document.date "DD/MM/YYYY"}}</span></td>
  </tr>
  <tr>
    <td class="label">الطرف الآخر<span class="en">{{document.party_label}}</span></td><td><strong>{{party.name}}</strong>{{#if party.address}}<br/><bdi>{{party.address}}</bdi>{{/if}}{{#if party.city}}<br/>{{party.city}}{{/if}}</td>
    <td class="label">الرقم الضريبي<span class="en">Tax ID</span></td><td><span class="value">{{party.tax_id}}</span></td>
  </tr>
  {{#if document.due_date}}<tr>
    <td class="label">تاريخ الاستحقاق<span class="en">{{document.due_label}}</span></td><td><span class="value">{{formatDate document.due_date "DD/MM/YYYY"}}</span></td>
    <td class="label">شروط الدفع<span class="en">Terms</span></td><td>{{document.payment_terms}}</td>
  </tr>{{/if}}
</table>
<table class="lines">
  <tr><th>#</th><th>الصنف<span class="en">Description</span></th><th class="num">الكمية<span class="en">Quantity</span></th><th class="num">سعر الوحدة<span class="en">Unit price</span></th><th class="num">الضريبة<span class="en">Tax</span></th><th class="num">المبلغ<span class="en">Amount</span></th></tr>
  {{#each lines}}
  <tr><td>{{lineNumber @index}}</td><td>{{name}}</td><td class="num"><bdi>{{quantity}} {{unit}}</bdi></td><td class="num"><span class="value">{{formatCurrency unit_price ../document.currency}}</span></td><td class="num"><span class="value">{{formatCurrency tax ../document.currency}}</span></td><td class="num"><span class="value">{{formatCurrency amount ../document.currency}}</span></td></tr>
  {{/each}}
</table>
<table class="sum">
  <tr><td>المجموع قبل الضريبة <span class="en">Subtotal</span></td><td class="num"><span class="value">{{formatCurrency document.subtotal document.currency}}</span></td></tr>
  {{#if document.discount}}<tr><td>الخصم <span class="en">Discount</span></td><td class="num"><span class="value">-{{formatCurrency document.discount document.currency}}</span></td></tr>{{/if}}
  <tr><td>الضريبة <span class="en">Tax</span></td><td class="num"><span class="value">{{formatCurrency document.tax document.currency}}</span></td></tr>
  <tr class="big"><td>الإجمالي <span class="en">Total</span></td><td class="num"><span class="value">{{formatCurrency document.total document.currency}}</span></td></tr>
  {{#if document.amount_paid}}<tr><td>المدفوع <span class="en">Paid</span></td><td class="num"><span class="value">{{formatCurrency document.amount_paid document.currency}}</span></td></tr><tr><td>المتبقي <span class="en">Balance due</span></td><td class="num"><span class="value">{{formatCurrency document.balance_due document.currency}}</span></td></tr>{{/if}}
</table>
{{#if document.notes}}<div class="words" dir="auto">{{document.notes}}</div>{{/if}}
{{#if document.terms}}<div class="words" dir="auto">{{document.terms}}</div>{{/if}}
{{#if document.footer}}<div class="words" dir="auto">{{document.footer}}</div>{{/if}}
</body>
</html>`,
  },
];
