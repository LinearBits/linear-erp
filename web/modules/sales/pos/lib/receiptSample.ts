import type { ReceiptDraft } from './receiptStarters';

/**
 * A receipt drawn here for a draft that is not saved: the server previews only
 * saved templates (`previewReceiptTemplate`). Same sale, same order of parts
 * and same styles as `StandardReceipt` in `templateengine/receipt.go`.
 */

export interface SampleShop {
  readonly name: string;
  readonly address?: string | undefined;
  readonly phone?: string | undefined;
  readonly taxId?: string | undefined;
  readonly logo?: string | undefined;
}

const SALE = {
  lines: [
    { name: 'Cotton T-shirt', quantity: 2, price: 150 },
    { name: 'Denim jeans', quantity: 1, price: 250 },
    { name: 'Socks', quantity: 3, price: 25 },
  ],
  subtotal: 625,
  tax: 87.5,
  total: 712.5,
  cash: 720,
  change: 7.5,
};

const escape = (value: string) => value.replace(/[&<>"]/g, (c) => `&#${c.charCodeAt(0)};`);

const STYLES = `*{box-sizing:border-box;margin:0;padding:0}
body{font-family:'Courier New',monospace;font-size:12px;line-height:1.4;color:#000;background:#fff;max-width:80mm;margin:0 auto;padding:4mm}
header{text-align:center;border-bottom:1px dashed #000;padding-bottom:6px;margin-bottom:6px;font-size:11px}
header img{max-height:48px;max-width:60mm;margin-bottom:4px}h2{font-size:15px}
h1{text-align:center;font-size:14px;text-transform:uppercase;margin:4px 0}
.row{display:flex;justify-content:space-between;gap:8px}section{border-bottom:1px dashed #000;padding:4px 0}
.detail{font-size:11px;padding-inline-start:8px}.total{font-size:14px;font-weight:700;border-top:1px solid #000;margin-top:2px;padding-top:2px}
.note,footer{text-align:center;white-space:pre-line;margin:8px 0 4px}.code{text-align:center;font-size:10px;margin-top:8px}
.bars{height:40px;width:150px;margin:0 auto;background:repeating-linear-gradient(90deg,#000 0 2px,#fff 2px 3px,#000 3px 4px,#fff 4px 7px)}
.paper-58{max-width:58mm;padding:2mm}.paper-A4{max-width:190mm;font-size:13px}.font-small{font-size:11px}.font-large{font-size:14px}`;

export function sampleReceiptHtml(
  draft: ReceiptDraft,
  shop: SampleShop,
  money: (amount: number) => string,
): string {
  const row = (label: string, value: string, style = 'row') =>
    `<div class="${style}"><span>${escape(label)}</span><span>${escape(value)}</span></div>`;
  const line = (text: string | undefined) => (text ? `<div>${escape(text)}</div>` : '');
  const header = draft.header_text.trim();
  const footer = draft.footer_text.trim() || 'Thank you for your purchase';
  const promotion = draft.promotional_message.trim();
  return `<!doctype html><html><head><meta charset="utf-8"><title>${escape(draft.name)}</title><style>${STYLES}</style></head>
<body class="paper-${draft.paper_size} font-${draft.font_size}">
<header>${draft.show_company_logo && shop.logo ? `<img src="${escape(shop.logo)}" alt="">` : ''}${
    header
      ? `<h2 class="note">${escape(header)}</h2>`
      : `<h2>${escape(shop.name)}</h2>${line(shop.address)}${line(shop.phone)}`
  }${shop.taxId ? line(`Tax ID: ${shop.taxId}`) : ''}</header>
<h1>${shop.taxId ? 'Tax invoice' : 'Receipt'}</h1>
<section>${row('Invoice', 'INV-000001')}${draft.show_cashier_name ? row('Cashier', 'Cashier') : ''}${
    draft.show_customer_info ? row('Customer', 'Walk-in customer') : ''
  }</section>
<section>${SALE.lines
    .map(
      (item) =>
        row(item.name, money(item.quantity * item.price)) +
        `<div class="detail">${escape(`${item.quantity} x ${money(item.price)}`)}</div>`,
    )
    .join('')}</section>
<section>${row('Subtotal', money(SALE.subtotal))}${row('Tax', money(SALE.tax))}${row('Total', money(SALE.total), 'row total')}</section>
<section>${row('Cash', money(SALE.cash))}${row('Change', money(SALE.change))}</section>
${promotion ? `<p class="note">${escape(promotion)}</p>` : ''}<footer>${escape(footer)}</footer>
${draft.show_barcode ? '<div class="code"><div class="bars"></div>INV-000001</div>' : ''}</body></html>`;
}
