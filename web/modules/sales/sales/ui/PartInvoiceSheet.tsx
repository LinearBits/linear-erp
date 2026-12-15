import { useId, useMemo, useState, type FormEvent } from 'react';
import { Btn, chromeText, cn, Field, TextInput } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { formatQuantity } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { ErpFormError } from '@erp/components/ErpFormError';
import { Sheet } from '@erp/components/Sheet';
import { text } from '../lib/documents';
import { errorText } from '../lib/format';
import {
  checkPartDraft,
  fullPartDraft,
  orderInvoiceLines,
  partInvoiceRequest,
} from '../lib/orderInvoicing';

/**
 * "Invoice part" on a confirmed or processing sales order: each line's open
 * quantity, prefilled, to lower. The server bills them at the order's prices
 * and its share of the discounts, and ships the goods when it is issued.
 */
export function PartInvoiceSheet({
  order,
  onClose,
  onCreated,
}: {
  readonly order: ErpRecord;
  readonly onClose: () => void;
  readonly onCreated: (result: { readonly invoice_id?: string } | null) => void;
}) {
  const id = typeof order.id === 'string' ? order.id : '';
  const formId = useId();
  const lines = useMemo(() => orderInvoiceLines(order), [order]);
  const [draft, setDraft] = useState<Record<number, string>>(() => fullPartDraft(lines));
  const [attempted, setAttempted] = useState(false);
  const [serverError, setServerError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const check = checkPartDraft(lines, draft);

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (busy) return;
    setAttempted(true);
    if (check.formError || Object.keys(check.lineErrors).length > 0) return;
    setBusy(true);
    setServerError(null);
    try {
      const result = await callErpFunction<{ invoice_id?: string } | null>(
        'invoiceSalesOrder',
        partInvoiceRequest(id, lines, draft),
      );
      onCreated(result ?? null);
    } catch (err) {
      setServerError(errorText(err, 'The invoice was not created. Try again.'));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Sheet
      open
      onClose={() => !busy && onClose()}
      title="Invoice part of the order"
      subtitle={[text(order['order_number']), text(order['customer_name'])]
        .filter(Boolean)
        .join(' · ')}
      footer={
        <>
          <Btn variant="quiet" disabled={busy} onClick={onClose}>
            Cancel
          </Btn>
          <Btn type="submit" form={formId} variant="primary" loading={busy}>
            Create invoice
          </Btn>
        </>
      }
    >
      <form id={formId} noValidate onSubmit={(e) => void submit(e)} className="flex flex-col gap-3">
        {serverError && <ErpFormError>{serverError}</ErpFormError>}
        {attempted && check.formError && <ErpFormError>{check.formError}</ErpFormError>}
        <p className={cn(chromeText.sm, 'text-ink2')}>
          Lower a quantity to leave it for a later invoice. Stock items ship from the default or
          only active warehouse.
        </p>
        <ul aria-label="Lines to invoice" className="flex flex-col gap-2">
          {lines.map((line) => (
            <li key={line.index} className="rounded-[var(--radius)] border border-edge p-2.5">
              <div className="flex items-baseline justify-between gap-2">
                <p className={cn(chromeText.sm, 'truncate font-medium text-ink')}>{line.name}</p>
                <p className={cn(chromeText.xs, 'shrink-0 text-ink2 tabular-nums')}>
                  {`Ordered ${formatQuantity(line.ordered)} · invoiced ${formatQuantity(line.invoiced)}`}
                </p>
              </div>
              {line.open <= 0 ? (
                <p className={cn(chromeText.xs, 'mt-1 font-medium text-ink2')}>Fully invoiced</p>
              ) : (
                <Field
                  dense
                  label="Quantity"
                  hint={`Up to ${formatQuantity(line.open)}`}
                  error={attempted ? check.lineErrors[line.index] : undefined}
                >
                  <TextInput
                    inputMode="decimal"
                    autoComplete="off"
                    aria-label={`Quantity to invoice, ${line.name}`}
                    value={draft[line.index] ?? ''}
                    onChange={(e) => {
                      setDraft({ ...draft, [line.index]: e.target.value });
                      setServerError(null);
                    }}
                  />
                </Field>
              )}
            </li>
          ))}
        </ul>
      </form>
    </Sheet>
  );
}
