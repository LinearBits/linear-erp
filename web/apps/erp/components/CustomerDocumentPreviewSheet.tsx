import { useMemo, useState } from 'react';
import { ExternalLinkIcon, FileTextIcon, PrinterIcon, ReceiptTextIcon } from 'lucide-react';
import { Btn, Skeleton, useToast } from '@linearbits/sdk/ui';
import { code128SvgMarkup } from '@erp/kit/code128';
import { formatDate, formatMoney, formatQuantity } from '@erp/kit/format';
import { callErpFunction, getEntity } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCompany, useErpCurrency } from '@erp/hooks/useErpSession';
import { ButtonLink } from './ButtonLink';
import { LoadFailed } from './CommerceBlocks';
import { PrintHtmlPreview } from './PrintHtmlPreview';
import { printHtml } from './printFrame';
import { Sheet } from './Sheet';

function esc(v: unknown): string {
  return String(v ?? '')
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;');
}

function buildInvoicePreviewHtml(
  invoice: Record<string, unknown>,
  companyName: string,
  fallbackCurrency: string | undefined,
): string {
  const docNum = String(invoice['invoice_number'] ?? 'Draft').trim();
  const currency = String(invoice['currency'] ?? '').trim() || fallbackCurrency;
  const money = (n: unknown) => formatMoney(Number(n) || 0, currency);
  const rawItems = Array.isArray(invoice['items'])
    ? (invoice['items'] as Record<string, unknown>[])
    : Array.isArray(invoice['line_items'])
      ? (invoice['line_items'] as Record<string, unknown>[])
      : [];
  const rows = rawItems
    .map((line) => {
      const name = String(line['description'] ?? line['product_name'] ?? line['name'] ?? 'Item');
      const qty = Number(line['quantity']) || 1;
      const unitPrice = Number(line['unit_price'] ?? line['price']) || 0;
      const total = Number(line['total'] ?? line['line_total'] ?? qty * unitPrice) || 0;
      return `<tr><td>${esc(name)}</td><td class="num">${esc(formatQuantity(qty))}</td><td class="num">${esc(money(unitPrice))}</td><td class="num">${esc(money(total))}</td></tr>`;
    })
    .join('');
  const barcodeSvg =
    docNum && docNum !== 'Draft' ? code128SvgMarkup(docNum, { height: 38, maxWidth: '220px' }) : '';
  const total = Number(invoice['total']) || 0;
  const subtotal = Number(invoice['subtotal']) || total;
  const tax = Number(invoice['tax'] ?? invoice['tax_amount']) || 0;
  const paid = Number(invoice['paid_amount'] ?? invoice['amount_paid']) || 0;
  const balance = Number(invoice['balance_due'] ?? Math.max(0, total - paid)) || 0;

  return `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8" />
<title>Invoice ${esc(docNum)}</title>
<style>
  body { font-family: ui-sans-serif, system-ui, -apple-system, sans-serif; margin: 0; padding: 24px; background: #fff; color: #18181b; font-size: 12px; line-height: 1.45; }
  .sheet { max-width: 680px; margin: 0 auto; }
  .top { display: flex; justify-content: space-between; gap: 20px; border-bottom: 1.5px solid #18181b; padding-bottom: 14px; }
  h1 { margin: 0; font-size: 20px; }
  .company { font-weight: 700; font-size: 15px; margin: 0 0 2px; }
  .muted { color: #52525b; font-size: 11px; margin: 0; }
  .meta { text-align: right; }
  .bill { margin: 16px 0; }
  table { width: 100%; border-collapse: collapse; margin-top: 12px; }
  th { text-align: left; font-size: 10px; text-transform: uppercase; letter-spacing: 0.06em; color: #52525b; border-bottom: 1.5px solid #18181b; padding: 6px; }
  td { padding: 7px 6px; border-bottom: 1px solid #e4e4e7; }
  .num { text-align: right; font-variant-numeric: tabular-nums; white-space: nowrap; }
  .totals { width: 260px; margin-left: auto; margin-top: 14px; }
  .totals td { border: 0; padding: 4px 6px; }
  .totals .strong td { border-top: 1.5px solid #18181b; font-weight: 700; font-size: 13px; padding-top: 7px; }
  .due { color: #b91c1c; }
  .code { margin-top: 22px; text-align: center; }
  .code-label { font-family: ui-monospace, monospace; font-size: 10px; letter-spacing: 0.08em; color: #52525b; margin-top: 4px; }
  @media print { body { padding: 0; } }
</style>
</head>
<body>
  <div class="sheet">
    <div class="top">
      <div>
        <p class="company">${esc(companyName)}</p>
        <p class="muted">Customer invoice preview</p>
      </div>
      <div class="meta">
        <h1>INVOICE</h1>
        <div><strong>${esc(docNum)}</strong></div>
        <div class="muted">Date: ${esc(formatDate(invoice['invoice_date'] ?? invoice['created_at']) || '—')}</div>
        ${invoice['due_at'] ? `<div class="muted">Due: ${esc(formatDate(invoice['due_at']))}</div>` : ''}
      </div>
    </div>
    <div class="bill">
      <div class="muted" style="text-transform:uppercase;letter-spacing:0.06em;font-size:10px">Bill to</div>
      <div style="font-weight:600;font-size:13px">${esc(invoice['customer_name'] ?? 'Customer')}</div>
      ${invoice['customer_address'] ? `<div class="muted">${esc(invoice['customer_address'])}</div>` : ''}
    </div>
    <table>
      <thead><tr><th>Item</th><th class="num">Qty</th><th class="num">Unit price</th><th class="num">Amount</th></tr></thead>
      <tbody>${rows || '<tr><td colspan="4" class="muted" style="text-align:center">No line items</td></tr>'}</tbody>
    </table>
    <table class="totals">
      <tbody>
        <tr><td class="muted">Subtotal</td><td class="num">${esc(money(subtotal))}</td></tr>
        <tr><td class="muted">Tax</td><td class="num">${esc(money(tax))}</td></tr>
        <tr class="strong"><td>Total</td><td class="num">${esc(money(total))}</td></tr>
        ${paid > 0 ? `<tr><td class="muted">Paid</td><td class="num">−${esc(money(paid))}</td></tr>` : ''}
        ${balance > 0 ? `<tr class="strong due"><td>Balance due</td><td class="num">${esc(money(balance))}</td></tr>` : ''}
      </tbody>
    </table>
    ${barcodeSvg ? `<div class="code">${barcodeSvg}<div class="code-label">${esc(docNum)}</div></div>` : ''}
  </div>
</body>
</html>`;
}

/**
 * Shared live preview sheet for any customer Invoice or POS Sale Receipt,
 * always showing a print-ready preview with embedded Code 128 barcode before
 * printing.
 */
export function CustomerDocumentPreviewSheet({
  kind,
  id,
  openPath,
  onClose,
}: {
  readonly kind: 'invoice' | 'sale';
  readonly id: string;
  readonly openPath?: string | undefined;
  readonly onClose: () => void;
}) {
  const toast = useToast();
  const company = useErpCompany();
  const currency = useErpCurrency();
  const [printing, setPrinting] = useState(false);

  const saleRes = useErpResource(kind === 'sale' ? `preview:sale-receipt:${id}` : null, (signal) =>
    callErpFunction<Record<string, unknown> | null>('getSaleReceipt', { sale_id: id }, signal),
  );
  const invoiceRes = useErpResource(kind === 'invoice' ? `preview:invoice:${id}` : null, (signal) =>
    getEntity('Invoice', id, signal),
  );

  const saleHtml = String(saleRes.data?.['html'] ?? '');
  const invoiceHtml = useMemo(
    () =>
      invoiceRes.data
        ? buildInvoicePreviewHtml(invoiceRes.data, company?.name || 'Company', currency)
        : '',
    [invoiceRes.data, company?.name, currency],
  );

  const html = kind === 'sale' ? saleHtml : invoiceHtml;
  const loading = kind === 'sale' ? saleRes.loading : invoiceRes.loading;
  const error = kind === 'sale' ? saleRes.error : invoiceRes.error;
  const reload = kind === 'sale' ? saleRes.reload : invoiceRes.reload;

  const title =
    kind === 'sale'
      ? 'Receipt preview'
      : `Invoice ${String(invoiceRes.data?.['invoice_number'] ?? '').trim() || 'preview'}`;

  const handlePrint = async () => {
    if (!html) return;
    setPrinting(true);
    try {
      if (kind === 'sale') {
        const res = await callErpFunction<Record<string, unknown> | null>('printSaleReceipt', {
          sale_id: id,
        }).catch(() => null);
        const printDoc = String(res?.['html'] ?? '') || html;
        printHtml(printDoc);
      } else {
        printHtml(html);
      }
    } catch {
      toast.push('Could not open print preview.', 'warn');
    } finally {
      setPrinting(false);
    }
  };

  return (
    <Sheet
      open
      size="lg"
      onClose={onClose}
      title={title}
      subtitle={
        kind === 'sale'
          ? 'Thermal receipt with embedded barcode'
          : 'A4 invoice preview with barcode'
      }
      footer={
        <>
          <Btn variant="quiet" onClick={onClose}>
            Close
          </Btn>
          {openPath && (
            <ButtonLink
              to={openPath}
              variant="ghost"
              icon={<ExternalLinkIcon className="size-3.5" />}
            >
              Open full page
            </ButtonLink>
          )}
          <Btn
            variant="primary"
            icon={<PrinterIcon className="size-3.5" />}
            loading={printing}
            disabled={!html}
            onClick={() => void handlePrint()}
          >
            {printing ? 'Printing…' : 'Print'}
          </Btn>
        </>
      }
    >
      {error && !html ? (
        <LoadFailed
          what={kind === 'sale' ? 'this receipt' : 'this invoice'}
          error={error}
          onRetry={reload}
        />
      ) : loading || !html ? (
        <Skeleton className="h-96 w-full" ariaLabel="Loading preview" />
      ) : (
        <PrintHtmlPreview
          title={title}
          badge={kind === 'sale' ? 'Receipt · Barcode' : 'Invoice · Barcode'}
          html={html}
          maxWidth={kind === 'sale' ? '24rem' : undefined}
          maxHeight={640}
          hint={
            kind === 'sale'
              ? 'Preview of the printed till receipt with scannable barcode.'
              : 'Preview of the customer invoice with embedded Code 128 barcode.'
          }
        />
      )}
    </Sheet>
  );
}

export { FileTextIcon, ReceiptTextIcon };
