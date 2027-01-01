import { code128SvgMarkup } from '@erp/kit/code128';
import { dayMediumLabel } from '@erp/kit/days';
import { formatDate, formatMoney, formatQuantity, formatTime } from '@erp/kit/format';
import { readUnlessRefused } from '@erp-platform/api/optionalRead';
import { printHtml } from '@erp/components/printFrame';
import type { ErpRecord } from '@erp/kit/entity';
import { EscPosBuilder } from './hardware/escpos';
import { printerManager } from './hardware/printerManager';
import { companyDetails } from './offlineReceipt';
import { paymentLabel } from './tender';
import type { TillOrder } from './tillOrders';

/**
 * The slip a customer keeps for money paid ahead, or for goods handed over:
 * the order's own number, what was paid and what is left. It is no tax
 * invoice; the invoice comes when the goods leave.
 */

export interface SlipEvent {
  readonly kind: 'paid' | 'collected' | 'cancelled' | 'standing';
  readonly amount?: number | undefined;
  readonly method?: string | undefined;
  readonly kept?: number | undefined;
  readonly invoiceNumber?: string | undefined;
}

/** What just happened to the order, and the slip that says so. */
export interface TillOrderResult {
  readonly said: string;
  readonly event: SlipEvent;
}

export interface OrderSlip {
  readonly title: string;
  readonly number: string;
  readonly customer: string;
  readonly goods: readonly (readonly [string, string])[];
  readonly money: readonly (readonly [string, string])[];
  readonly note: string;
}

const TITLES: Readonly<Record<SlipEvent['kind'], string>> = {
  paid: 'Payment received',
  collected: 'Goods handed over',
  cancelled: 'Order cancelled',
  standing: 'Where the order stands',
};

export function orderSlip({ order, lines }: TillOrder, event: SlipEvent): OrderSlip {
  const money = (n: number) => formatMoney(n, order.currency || undefined);
  const row = (label: string, value: number | undefined) =>
    value ? ([[label, money(value)]] as const) : [];
  const method = event.method ? ` (${paymentLabel(event.method)})` : '';
  const layaway = order.layaway;
  const open = event.kind === 'paid' || event.kind === 'standing';
  return {
    title: TITLES[event.kind],
    number: order.number,
    customer: order.customer_name,
    goods: lines.map((line) => [
      `${formatQuantity(line.quantity)} × ${line.name}`,
      money(line.total),
    ]),
    money: [
      ['Total', money(order.total)],
      ...(event.kind === 'paid' ? row(`Paid now${method}`, event.amount) : []),
      ...(event.kind === 'cancelled'
        ? [...row(`Paid back${method}`, event.amount), ...row('Kept by the shop', event.kept)]
        : [['Paid so far', money(order.paid + order.held)] as const]),
      ...(open ? [['Left to pay', money(order.left_to_pay)] as const] : []),
      ...(event.invoiceNumber ? [['Invoice', event.invoiceNumber] as const] : []),
    ],
    note: !open
      ? ''
      : layaway?.state === 'open'
        ? `Your goods are set aside until ${dayMediumLabel(layaway.collect_by)}. Bring this slip to pay the rest and collect them.${
            layaway.keep_percent > 0
              ? ` If you cancel, the shop keeps ${formatQuantity(layaway.keep_percent)}% of what you paid.`
              : ''
          } This is not a tax invoice.`
        : 'This payment comes off the invoice of your order. This is not a tax invoice.',
  };
}

const escape = (value: string): string => value.replace(/[&<>"]/g, (c) => `&#${c.charCodeAt(0)};`);

export function orderSlipHtml(
  slip: OrderSlip,
  store: readonly string[],
  when: string,
  till: string,
): string {
  const table = (rows: OrderSlip['money']) =>
    `<table>${rows
      .map(
        ([label, value]) =>
          `<tr><td dir="auto">${escape(label)}</td><td>${escape(value)}</td></tr>`,
      )
      .join('')}</table>`;
  const [name = '', ...details] = store;
  const line = (text: string) => (text ? `<div dir="auto">${escape(text)}</div>` : '');
  const barcodeSvg = slip.number
    ? code128SvgMarkup(slip.number, { height: 34, maxWidth: '64mm' })
    : '';
  return `<!doctype html><html><head><meta charset="utf-8"><title>${escape(`${slip.title} ${slip.number}`)}</title><style>
@page{margin:4mm}body{font:12px/1.4 system-ui,sans-serif;width:72mm;margin:0 auto;color:#000}
h1{font-size:15px;margin:0}h2{font-size:14px;margin:6px 0 0}header,footer{text-align:center}table{width:100%;border-collapse:collapse;margin:6px 0;border-top:1px dashed #000}
td{padding:2px 0;vertical-align:top}td+td{text-align:end;white-space:nowrap;padding-inline-start:8px}.code{margin:8px auto 4px;text-align:center;font:10px ui-monospace,monospace}
</style></head><body><header><h1 dir="auto">${escape(name)}</h1>${details.map(line).join('')}<h2>${escape(slip.title)}</h2>${line(slip.number)}${line(slip.customer)}${line(when)}${line(till)}</header>
${table(slip.goods)}${table(slip.money)}${barcodeSvg ? `<div class="code">${barcodeSvg}<div>${escape(slip.number)}</div></div>` : ''}<footer>${line(slip.note)}</footer></body></html>`;
}

/** Formats store lines, timestamp, and till label shared by slip preview and print. */
export function orderSlipMeta(
  company:
    | { readonly id: string; readonly name: string; readonly timezone?: string | undefined }
    | undefined,
  session: ErpRecord,
  record: Record<string, unknown> | null | undefined,
): { readonly store: readonly string[]; readonly when: string; readonly till: string } {
  const said = (field: string) => String(record?.[field] ?? '').trim();
  const store = [
    said('name') || company?.name || '',
    said('address'),
    said('phone'),
    said('tax_id') ? `Tax no. ${said('tax_id')}` : '',
  ].filter(Boolean);
  const now = new Date().toISOString();
  const when = `${formatDate(now, { timeZone: company?.timezone })} ${formatTime(now, { timeZone: company?.timezone })}`;
  const till = [session['register_name'], session['cashier_name']].filter(Boolean).join(' · ');
  return { store, when, till };
}

/** Prints on the receipt printer when one is connected, otherwise through the browser. */
export async function printOrderSlip(
  slip: OrderSlip,
  company:
    | { readonly id: string; readonly name: string; readonly timezone?: string | undefined }
    | undefined,
  session: ErpRecord,
): Promise<void> {
  const record = company ? await readUnlessRefused(companyDetails(company.id)) : null;
  const { store, when, till } = orderSlipMeta(company, session, record);
  if (!printerManager.isConnected()) {
    if (!printHtml(orderSlipHtml(slip, store, when, till)))
      throw new Error('This browser did not open the print window. Try again.');
    return;
  }
  const width = printerManager.paperColumns();
  const b = new EscPosBuilder({ dots: printerManager.paperDots() });
  b.align('center')
    .bold(true)
    .line(store[0] ?? '');
  b.bold(false);
  for (const text of store.slice(1)) b.line(text);
  b.bold(true).line(slip.title).bold(false).line(slip.number);
  if (slip.customer) b.line(slip.customer);
  b.line(when);
  if (till) b.line(till);
  b.align('left').separator('-', width);
  for (const [label, value] of slip.goods) b.twoColumns(label, value, width);
  b.separator('-', width);
  for (const [label, value] of slip.money) b.twoColumns(label, value, width);
  if (slip.note) b.separator('-', width).line(slip.note);
  await printerManager.sendRaw(b.emptyLine().emptyLine().cut().build());
}

/** Opens the drawer for cash that moves, as a sale does. */
export function openDrawerForCash(method: string): void {
  if (
    method === 'cash' &&
    printerManager.isConnected() &&
    printerManager.getConfig()?.openDrawerOnCash !== false
  )
    void printerManager.openDrawer('pin2').catch(() => undefined);
}
