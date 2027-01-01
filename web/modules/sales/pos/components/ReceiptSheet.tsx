import { useRef, useState, type ReactNode } from 'react';
import { Link } from 'react-router-dom';
import {
  BanIcon,
  CopyIcon,
  GiftIcon,
  MessageCircleIcon,
  PackageXIcon,
  ReceiptTextIcon,
} from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  Field,
  focusRing,
  Skeleton,
  TextArea,
  useToast,
} from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import type { ErpEntityField, ErpRecord } from '@erp/kit/entity';
import { formatDateTime, formatMoney } from '@erp/kit/format';
import { getEntity } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCompany } from '@erp/hooks/useErpSession';
import { readLabelsOnly, useRefLabels } from '@erp/hooks/useRefLabels';
import { returnRequestPath, useMayAskReturn } from '@erp/hooks/useReturnRequestPath';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpFormError } from '@erp/components/ErpFormError';
import { focusLanding } from '@erp/components/focusRescue';
import { PrintPreviewPanel } from '@erp/components/PrintHtmlPreview';
import { Sheet } from '@erp/components/Sheet';
import { LoadFailed, StatusChip } from '@erp/components/CommerceBlocks';
import { Timestamp } from '@erp/components/Timestamp';
import { errorText } from '../lib/errors';
import { lineQuantityLabel } from '../lib/measured';
import {
  buildReceiptShareText,
  whatsappShareUrl,
  type ShareableReceipt,
} from '../lib/receiptShare';
import { taxIsIncluded } from '../lib/receiptTypes';
import {
  paymentDetailsOf,
  receiptLines,
  saleAgeCheck,
  saleObjections,
  saleTip,
} from '../lib/salesLedger';
import { orderTypeLabel } from '../lib/tableService';
import { paymentLabel, tenderReferences } from '../lib/tender';
import { salesSurface } from '../lib/surfaces';
import { useFieldErrors } from './focusHelpers';
import { GiftReceiptPreviewDialog } from './GiftReceiptPreviewDialog';
import { PrintedReceipt } from './PrintedReceipt';
import { invalidateSaleReads } from '../lib/saleReads';

const REGISTER_REF: readonly ErpEntityField[] = [
  { key: 'register_id', label: 'Register', type: 'ref', refEntity: 'Register' },
];

const statusField = salesSurface.fields.find((f) => f.key === 'status');
const tenderField = salesSurface.fields.find((f) => f.key === 'payment_method');
const voidAction = salesSurface.actions?.find((a) => a.id === 'void');

export function saleStatusOption(value: unknown) {
  const status = String(value ?? '').toLowerCase();
  return (
    statusField?.options?.find((o) => o.value === status) ?? {
      value: status,
      label: status.replace(/_/g, ' ') || '—',
      tone: 'neutral' as const,
    }
  );
}

export function tenderLabel(value: unknown): string {
  const method = String(value ?? '').toLowerCase();
  return (
    tenderField?.options?.find((o) => o.value === method)?.label ??
    (method.replace(/_/g, ' ') || '—')
  );
}

function Total({
  label,
  value,
  strong = false,
}: {
  readonly label: string;
  readonly value: string;
  readonly strong?: boolean;
}) {
  return (
    <>
      <dt className={cn(strong ? 'font-semibold text-ink' : 'text-ink3')}>{label}</dt>
      <dd className={cn('erp-num m-0', strong ? 'font-semibold text-ink' : 'text-ink2')}>
        {value}
      </dd>
    </>
  );
}

export function ReceiptSummary({
  sale,
  currency,
}: {
  readonly sale: ErpRecord;
  readonly currency: string | undefined;
}) {
  const saleCurrency =
    typeof sale['currency'] === 'string' && sale['currency'] ? sale['currency'] : currency;
  const money = (value: unknown) => formatMoney(Number(value) || 0, saleCurrency);
  const discount = Number(sale['discount']) || 0;
  const taxIncluded = taxIsIncluded({
    subtotal: Number(sale['subtotal']) || 0,
    discount,
    tax: Number(sale['tax']) || 0,
    total: Number(sale['total']) || 0,
  });
  const lines = receiptLines(sale['items'], taxIncluded);
  const registers = useRefLabels(REGISTER_REF, [sale]);
  const registerId = String(sale['register_id'] ?? '');
  const customerId = String(sale['customer_id'] ?? '');
  const tip = saleTip(sale);
  const change = Number(sale['change_given']) || 0;
  const when = sale['sale_date'] ?? sale['created_at'];
  // The clock of the shop, as on the printed copy, not of whoever is looking.
  const zone = useErpCompany()?.timezone;
  const age = saleAgeCheck(sale);
  const meta: [string, ReactNode][] = [
    ['Date', formatDateTime(when) ? <Timestamp value={when} timeZone={zone} /> : '—'],
    ['Register', readLabelsOnly(registers).get(registerId) ?? '—'],
    ['Cashier', String(sale['cashier_name'] ?? '') || '—'],
    ...(orderTypeLabel(sale['order_type'])
      ? [['Order', orderTypeLabel(sale['order_type'])] as [string, ReactNode]]
      : []),
    [
      'Customer',
      customerId ? (
        <Link
          to={`${erpModulePath('customers', 'profile')}?id=${encodeURIComponent(customerId)}`}
          className={cn(focusRing, 'rounded text-[var(--eh-ink)] hover:underline')}
        >
          {String(sale['customer_name'] ?? '') || 'Open profile'}
        </Link>
      ) : (
        'Walk-in customer'
      ),
    ],
    ...(age ? ([['Buyer’s age', age]] satisfies [string, ReactNode][]) : []),
  ];

  return (
    <article
      aria-label="Receipt"
      className="mx-auto flex w-full max-w-sm flex-col gap-3 rounded-[var(--radius)] border border-dashed border-edge2 bg-panel px-4 py-4"
    >
      <header className="flex flex-col items-center gap-1 text-center">
        <span aria-hidden="true" className="erp-chip erp-chip--solid size-9">
          <ReceiptTextIcon className="size-4" />
        </span>
        <p className="font-mono text-sm font-semibold text-ink">
          {String(sale['sale_number'] ?? 'Sale')}
        </p>
        {String(sale['invoice_number'] ?? '') && (
          <p className={cn(chromeText.xs, 'text-ink3')}>Invoice {String(sale['invoice_number'])}</p>
        )}
        <StatusChip option={saleStatusOption(sale['status'])} />
      </header>
      <dl className={cn(chromeText.xs, 'm-0 grid grid-cols-[auto_1fr] gap-x-3 gap-y-1')}>
        {meta.map(([label, value]) => (
          <div key={label} className="contents">
            <dt className="text-ink3">{label}</dt>
            <dd className="m-0 truncate text-end text-ink2">{value}</dd>
          </div>
        ))}
      </dl>
      <ul
        className="flex flex-col gap-1.5 border-y border-dashed border-edge2 py-2.5"
        aria-label="Items"
      >
        {lines.length === 0 ? (
          <li className={cn(chromeText.sm, 'text-ink3')}>No item lines on this sale.</li>
        ) : (
          lines.map((line, i) => (
            <li key={i} className={cn(chromeText.sm, 'flex items-baseline gap-2')}>
              <span className="min-w-0 flex-1">
                <span className="block truncate text-ink">{line.name}</span>
                <span className={cn(chromeText.xs, 'block text-ink3 tabular-nums')}>
                  {`${lineQuantityLabel(line)} × ${money(line.unitPrice)}${line.unit ? `/${line.unit}` : ''}${line.discount > 0 ? ` · −${money(line.discount)}` : ''}`}
                </span>
              </span>
              <span className="erp-num shrink-0 text-ink">{money(line.amount)}</span>
            </li>
          ))
        )}
      </ul>
      <dl className={cn(chromeText.sm, 'm-0 grid grid-cols-[1fr_auto] gap-x-4 gap-y-1')}>
        <Total label="Subtotal" value={money(sale['subtotal'])} />
        {discount > 0 && <Total label="Discount" value={`−${money(discount)}`} />}
        <Total label={taxIncluded ? 'Tax included' : 'Tax'} value={money(sale['tax'])} />
        {tip > 0 && <Total label="Tip" value={money(tip)} />}
        <Total label="Total" value={money(sale['total'])} strong />
        <Total
          label={`Paid by ${tenderLabel(sale['payment_method']).toLowerCase()}`}
          value={money(sale['amount_received'] ?? sale['total'])}
        />
        {[...tenderReferences(paymentDetailsOf(sale))].map(([method, reference]) => (
          <Total
            key={method}
            label={`${paymentLabel(method)} ${method === 'check' ? 'number' : 'reference'}`}
            value={reference}
          />
        ))}
        {change > 0 && <Total label="Change" value={money(change)} />}
      </dl>
      {String(sale['void_reason'] ?? '') && (
        <p className={cn(chromeText.xs, 'rounded bg-badbg px-2 py-1 text-bad')}>
          Voided: {String(sale['void_reason'])}
        </p>
      )}
      {saleObjections(sale).map((said) => (
        <p key={said} className={cn(chromeText.xs, 'rounded bg-warnbg px-2 py-1 text-warn')}>
          Sold offline against a rule of your company. {said}
        </p>
      ))}
    </article>
  );
}

/** One till sale as a receipt, with the printed copy and a void. */
export function ReceiptSheet({
  saleId,
  currency,
  onClose,
}: {
  readonly saleId: string;
  readonly currency: string | undefined;
  readonly onClose: () => void;
}) {
  const can = useErpCan();
  const company = useErpCompany();
  const mayAskReturn = useMayAskReturn();
  const toast = useToast();
  const [voiding, setVoiding] = useState(false);
  const [giftPreview, setGiftPreview] = useState<ShareableReceipt | null>(null);
  const [reason, setReason] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const fields = useFieldErrors<'reason'>();
  const body = useRef<HTMLDivElement>(null);
  const sale = useErpResource(`entity:Sale:record:${saleId}`, (signal) =>
    getEntity('Sale', saleId, signal),
  );
  const record = sale.data;
  const mayVoid =
    voidAction !== undefined &&
    record !== undefined &&
    String(record['status'] ?? '').toLowerCase() === 'completed' &&
    can(voidAction.permission ?? 'sales:edit');
  const returnable =
    mayAskReturn &&
    ['completed', 'partially_refunded'].includes(String(record?.['status'] ?? '').toLowerCase());

  const runVoid = async () => {
    if (!record || !voidAction) return;
    if (!reason.trim()) return fields.fail('reason', 'Say why the sale is voided.');
    fields.clear();
    setBusy(true);
    setError(null);
    try {
      await voidAction.run(record, { reason: reason.trim() });
      toast.push(voidAction.done, 'success');
      invalidateSaleReads();
      invalidateErpResources(`pos:receipt-html:${saleId}`);
      setVoiding(false);
      setReason('');
      if (body.current) focusLanding(body.current);
    } catch (err) {
      setError(errorText(err, 'The sale was not voided.'));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Sheet
      open
      size="xl"
      onClose={onClose}
      dirty={voiding && reason.trim() !== ''}
      busy={busy}
      title={record ? String(record['sale_number'] ?? 'Sale') : 'Sale'}
      subtitle={record ? saleStatusOption(record['status']).label : undefined}
      footer={
        !voiding && (mayVoid || returnable) ? (
          <>
            {returnable && (
              <ButtonLink
                to={returnRequestPath({ sale: saleId })}
                icon={<PackageXIcon className="size-3.5" />}
              >
                Ask for a return
              </ButtonLink>
            )}
            {mayVoid && (
              <Btn
                variant="danger"
                icon={<BanIcon className="size-3.5" />}
                onClick={() => setVoiding(true)}
              >
                Void sale
              </Btn>
            )}
          </>
        ) : undefined
      }
    >
      {sale.error && !record ? (
        <LoadFailed what="this sale" error={sale.error} onRetry={sale.reload} />
      ) : !record ? (
        <Skeleton className="h-96 w-full" ariaLabel="Loading the sale" />
      ) : (
        <div
          ref={body}
          tabIndex={-1}
          className="grid items-start gap-5 outline-none @2xl:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]"
        >
          <div data-print="hide" className="flex flex-col gap-3">
            <div className="flex flex-wrap items-center gap-1.5 rounded-[var(--radius)] border border-edge bg-panel2/50 px-2.5 py-1.5">
              {(() => {
                const saleCurrency =
                  typeof record['currency'] === 'string' && record['currency']
                    ? record['currency']
                    : currency;
                const items = receiptLines(record['items'], false);
                const payload = {
                  storeName: company?.name || 'Receipt',
                  invoiceNumber: String(record['invoice_number'] ?? record['sale_number'] ?? ''),
                  date: String(record['sale_date'] ?? record['created_at'] ?? ''),
                  customer: String(record['customer_name'] ?? '') || undefined,
                  total: Number(record['total']) || 0,
                  currency: saleCurrency,
                  lines: items.map((l) => ({
                    name: l.name,
                    quantity: l.quantity,
                    unit: l.unit,
                    amount: l.amount,
                  })),
                };
                return (
                  <>
                    <Btn
                      size="xs"
                      variant="ghost"
                      icon={<GiftIcon className="size-3.5" />}
                      onClick={() => setGiftPreview(payload)}
                    >
                      Gift receipt
                    </Btn>
                    <Btn
                      size="xs"
                      variant="ghost"
                      icon={<CopyIcon className="size-3.5" />}
                      onClick={() => {
                        void navigator.clipboard
                          ?.writeText(buildReceiptShareText(payload))
                          .then(() => toast.push('Digital receipt copied', 'success'))
                          .catch(() => toast.push('Could not copy receipt text.', 'warn'));
                      }}
                    >
                      Copy text
                    </Btn>
                    <Btn
                      size="xs"
                      variant="ghost"
                      icon={<MessageCircleIcon className="size-3.5" />}
                      onClick={() =>
                        window.open(
                          whatsappShareUrl(buildReceiptShareText(payload)),
                          '_blank',
                          'noopener,noreferrer',
                        )
                      }
                    >
                      WhatsApp
                    </Btn>
                  </>
                );
              })()}
            </div>
            <ReceiptSummary sale={record} currency={currency} />
            {voiding && voidAction && (
              <form
                ref={fields.formRef}
                noValidate
                data-print="hide"
                className="flex flex-col gap-2 rounded-[var(--radius)] border border-bad/40 bg-badbg/40 p-3"
                onSubmit={(e) => {
                  e.preventDefault();
                  if (!busy) void runVoid();
                }}
              >
                <p className={cn(chromeText.sm, 'text-ink2')}>{voidAction.confirm}</p>
                <Field
                  label={voidAction.reason?.label ?? 'Reason'}
                  required
                  error={fields.errorOf('reason')}
                >
                  <TextArea
                    rows={2}
                    value={reason}
                    onChange={(e) => setReason(e.target.value)}
                    autoFocus
                  />
                </Field>
                {error && <ErpFormError>{error}</ErpFormError>}
                <div className="flex justify-end gap-2">
                  <Btn
                    variant="quiet"
                    onClick={() => {
                      setVoiding(false);
                      fields.clear();
                      if (body.current) focusLanding(body.current);
                    }}
                    disabled={busy}
                  >
                    Keep the sale
                  </Btn>
                  <Btn variant="danger" type="submit" loading={busy}>
                    {busy ? 'Voiding…' : 'Void sale'}
                  </Btn>
                </div>
              </form>
            )}
          </div>
          <PrintPreviewPanel badge="Receipt">
            <PrintedReceipt saleId={saleId} />
          </PrintPreviewPanel>
        </div>
      )}
      <GiftReceiptPreviewDialog receipt={giftPreview} onClose={() => setGiftPreview(null)} />
    </Sheet>
  );
}
