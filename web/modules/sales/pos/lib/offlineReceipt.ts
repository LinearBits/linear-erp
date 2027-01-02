import { code128SvgMarkup } from '@erp/kit/code128';
import { formatMoney } from '@erp/kit/format';
import { getEntity } from '@erp-platform/api/client';
import { keptRead } from '@erp-platform/api/terminalReads';
import { currencyDecimals } from './checkout';
import { buildEscPosReceipt, printerManager } from './hardware/printerManager';
import type { EscPosReceiptData } from './hardware/receiptTemplate';
import type { SaleReceipt } from './receiptTypes';
import { buildStructuredThermalData } from './thermalReceipt';

/**
 * The receipt of a sale the server has not booked yet. The server draws every
 * other receipt from the shop's template; with no connection the till prints
 * its own plain one, marked as waiting for its invoice number.
 */

const NOTE = [
  'Taken offline. The invoice number follows',
  'once the sale reaches the shop server.',
];

/** The company's printed details; asked for while connected, so an outage finds them kept. */
export const companyDetails = (companyId: string) =>
  keptRead('company', () => getEntity('Company', companyId));

const escape = (value: string): string => value.replace(/[&<>"]/g, (c) => `&#${c.charCodeAt(0)};`);

export function offlineReceiptHtml(data: EscPosReceiptData, money: (n: number) => string): string {
  const row = (label: string, value: string, strong = false) =>
    `<tr${strong ? ' class="total"' : ''}><td dir="auto">${escape(label)}</td><td>${escape(value)}</td></tr>`;
  const { store, receipt, items, totals, payments, change } = data;
  const barcodeSvg = receipt.number
    ? code128SvgMarkup(receipt.number, { height: 34, maxWidth: '64mm' })
    : '';
  return `<!doctype html><html><head><meta charset="utf-8"><title>${escape(receipt.number)}</title><style>
@page{margin:4mm}body{font:12px/1.4 system-ui,sans-serif;width:72mm;margin:0 auto;color:#000}
h1{font-size:15px;margin:0}header,footer{text-align:center}table{width:100%;border-collapse:collapse;margin:6px 0;border-top:1px dashed #000}
td{padding:2px 0;vertical-align:top}td+td{text-align:end;white-space:nowrap;padding-inline-start:8px}.total td{font-size:15px;font-weight:700}.code{margin:8px auto 4px;text-align:center;font:10px ui-monospace,monospace}
</style></head><body><header><h1 dir="auto">${escape(store.name)}</h1>${[
    store.address,
    store.phone,
    store.taxId && `Tax no. ${store.taxId}`,
  ]
    .filter((line): line is string => Boolean(line))
    .map((line) => `<div dir="auto">${escape(line)}</div>`)
    .join(
      '',
    )}<div>${escape(receipt.number)}</div><div>${escape(`${receipt.date} ${receipt.time}`)}</div></header>
<table>${items.map((item) => row(`${item.quantity} × ${item.name}`, money(item.total))).join('')}</table>
<table>${row('Subtotal', money(totals.subtotal))}${totals.discount ? row('Discount', money(-totals.discount)) : ''}${row(totals.taxIncluded ? 'Tax (included)' : 'Tax', money(totals.tax))}${totals.tip ? row('Tip', money(totals.tip)) : ''}${row('Total', money(totals.total), true)}</table>
<table>${payments.map((p) => row(p.method, money(p.amount))).join('')}${change ? row('Change', money(change)) : ''}</table>
${barcodeSvg ? `<div class="code">${barcodeSvg}<div>${escape(receipt.number)}</div></div>` : ''}
<footer>${NOTE.map((line) => `<div>${line}</div>`).join('')}</footer></body></html>`;
}

/** Builds standalone HTML for previewing or browser-printing an offline receipt. */
export function offlineReceiptPreviewHtml(
  receipt: SaleReceipt,
  company:
    | { readonly id: string; readonly name: string; readonly timezone?: string | undefined }
    | undefined,
  currency: string,
  record?: Record<string, unknown> | null,
): string {
  const said = (field: string) => String(record?.[field] ?? '').trim() || undefined;
  const data: EscPosReceiptData = {
    ...buildStructuredThermalData({
      saleId: receipt.invoiceNumber,
      receiptData: receipt,
      storeName: said('name') ?? company?.name ?? 'Receipt',
      taxId: said('tax_id'),
      address: said('address'),
      phone: said('phone'),
      zone: company?.timezone,
    }),
    footer: NOTE,
  };
  return offlineReceiptHtml(data, (n) => formatMoney(n, currency || undefined));
}

/** Prints on the receipt printer when one is connected, otherwise through the browser. */
export async function printOfflineReceipt(
  receipt: SaleReceipt,
  company:
    | { readonly id: string; readonly name: string; readonly timezone?: string | undefined }
    | undefined,
  currency: string,
): Promise<void> {
  const record = company ? await companyDetails(company.id).catch(() => null) : null;
  const said = (field: string) => String(record?.[field] ?? '').trim() || undefined;
  const data: EscPosReceiptData = {
    ...buildStructuredThermalData({
      saleId: receipt.invoiceNumber,
      receiptData: receipt,
      storeName: said('name') ?? company?.name ?? 'Receipt',
      taxId: said('tax_id'),
      address: said('address'),
      phone: said('phone'),
      zone: company?.timezone,
    }),
    footer: NOTE,
  };
  if (printerManager.isConnected()) {
    await printerManager.sendRaw(
      buildEscPosReceipt(data, {
        width: printerManager.paperColumns(),
        cut: true,
        currency,
        decimals: currencyDecimals(currency),
      }),
    );
    return;
  }
  const frame = document.createElement('iframe');
  frame.style.cssText = 'position:fixed;width:0;height:0;border:0';
  frame.srcdoc = offlineReceiptHtml(data, (n) => formatMoney(n, currency || undefined));
  frame.onload = () => {
    frame.contentWindow?.addEventListener('afterprint', () => frame.remove());
    frame.contentWindow?.print();
  };
  document.body.append(frame);
}
