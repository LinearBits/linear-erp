import { code128SvgMarkup } from '@erp/kit/code128';
import { formatDateTime, formatMoney } from '@erp/kit/format';
import { lineQuantityLabel } from './measured';

export interface ShareableReceiptLine {
  readonly name: string;
  readonly quantity: number;
  readonly unit?: string | undefined;
  readonly amount?: number | undefined;
}

export interface ShareableReceipt {
  readonly storeName?: string | undefined;
  readonly invoiceNumber?: string | undefined;
  readonly date?: string | undefined;
  readonly customer?: string | undefined;
  readonly total: number;
  readonly currency?: string | undefined;
  readonly lines: readonly ShareableReceiptLine[];
}

function escapeHtml(raw: string): string {
  return raw
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;');
}

/** Builds a crisp plain-text digital receipt for Clipboard or WhatsApp sharing. */
export function buildReceiptShareText(receipt: ShareableReceipt): string {
  const money = (n: number) => formatMoney(n, receipt.currency || undefined);
  const header = [
    receipt.storeName?.trim() || 'Receipt',
    receipt.invoiceNumber ? `Receipt #${receipt.invoiceNumber}` : '',
    receipt.date ? formatDateTime(receipt.date) : '',
    receipt.customer && receipt.customer !== 'Walk-in customer'
      ? `Customer: ${receipt.customer}`
      : '',
  ].filter(Boolean);
  const items = receipt.lines.map((line) => {
    const qty = lineQuantityLabel({ quantity: line.quantity, unit: line.unit });
    const amount = line.amount !== undefined ? ` — ${money(line.amount)}` : '';
    return `• ${qty} × ${line.name}${amount}`;
  });
  return [...header, '', ...items, '', `Total: ${money(receipt.total)}`].join('\n');
}

/** Builds a `wa.me` share URL prefilled with the digital receipt text. */
export function whatsappShareUrl(text: string, phone?: string | undefined): string {
  const digits = (phone ?? '').replace(/[^\d]/g, '');
  const base = digits ? `https://wa.me/${digits}` : 'https://wa.me/';
  return `${base}?text=${encodeURIComponent(text)}`;
}

/**
 * Generates clean, self-contained HTML for a price-hidden Gift Receipt
 * (displays store, receipt reference, date, items & quantities — zero prices).
 */
export function buildGiftReceiptHtml(receipt: ShareableReceipt): string {
  const title = escapeHtml(receipt.storeName?.trim() || 'Gift Receipt');
  const ref = receipt.invoiceNumber ? escapeHtml(receipt.invoiceNumber) : 'POS Sale';
  const when = escapeHtml(
    receipt.date ? formatDateTime(receipt.date) : formatDateTime(new Date().toISOString()),
  );
  const rows = receipt.lines
    .map(
      (line) =>
        `<tr><td class="item">${escapeHtml(line.name)}</td><td class="qty">${escapeHtml(
          lineQuantityLabel({ quantity: line.quantity, unit: line.unit }),
        )}</td></tr>`,
    )
    .join('');
  const refRaw = receipt.invoiceNumber?.trim() || '';
  const barcodeSvg = refRaw ? code128SvgMarkup(refRaw, { height: 36, maxWidth: '240px' }) : '';
  return `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8" />
<title>Gift Receipt · ${ref}</title>
<style>
  body { font-family: ui-monospace, SFMono-Regular, Menlo, monospace; margin: 0; padding: 16px; color: #111; background: #fff; font-size: 13px; }
  .wrap { max-width: 320px; margin: 0 auto; }
  h1 { margin: 0 0 4px; font-size: 16px; text-align: center; }
  .badge { text-align: center; font-weight: 700; letter-spacing: 0.08em; text-transform: uppercase; border-top: 1px dashed #666; border-bottom: 1px dashed #666; padding: 6px 0; margin: 8px 0; }
  .meta { font-size: 12px; color: #444; text-align: center; margin-bottom: 12px; }
  table { width: 100%; border-collapse: collapse; }
  th, td { padding: 5px 0; border-bottom: 1px dotted #ccc; text-align: left; }
  th.qty, td.qty { text-align: right; white-space: nowrap; padding-left: 12px; }
  .barcode { margin: 14px auto 4px; text-align: center; }
  .barcode-code { font-size: 11px; letter-spacing: 0.08em; margin-top: 4px; color: #222; }
  .foot { margin-top: 12px; text-align: center; font-size: 12px; color: #555; }
  @media print { body { padding: 0; } }
</style>
</head>
<body>
  <div class="wrap">
    <h1>${title}</h1>
    <div class="badge">Gift Receipt · Prices Hidden</div>
    <div class="meta">Ref: ${ref}<br/>${when}</div>
    <table>
      <thead><tr><th>Item</th><th class="qty">Qty</th></tr></thead>
      <tbody>${rows || '<tr><td colspan="2">No line items</td></tr>'}</tbody>
    </table>
    ${barcodeSvg ? `<div class="barcode">${barcodeSvg}<div class="barcode-code">${ref}</div></div>` : ''}
    <div class="foot">Present this gift receipt for exchanges or store credit.<br/>Prices intentionally omitted.</div>
  </div>
</body>
</html>`;
}

/** Prints a price-hidden Gift Receipt using a clean hidden iframe or popup fallback. */
export function printGiftReceipt(receipt: ShareableReceipt): boolean {
  if (typeof window === 'undefined' || typeof document === 'undefined') return false;
  const html = buildGiftReceiptHtml(receipt);
  const iframe = document.createElement('iframe');
  iframe.setAttribute('aria-hidden', 'true');
  iframe.style.position = 'fixed';
  iframe.style.right = '0';
  iframe.style.bottom = '0';
  iframe.style.width = '0';
  iframe.style.height = '0';
  iframe.style.border = '0';
  document.body.appendChild(iframe);
  const cleanup = () => {
    window.setTimeout(() => iframe.remove(), 1000);
  };
  iframe.onload = () => {
    try {
      iframe.contentWindow?.focus();
      iframe.contentWindow?.print();
    } finally {
      cleanup();
    }
  };
  iframe.srcdoc = html;
  return true;
}
