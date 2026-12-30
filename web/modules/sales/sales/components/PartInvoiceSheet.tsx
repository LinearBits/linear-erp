import { useId, useMemo, useState, type FormEvent } from 'react';
import { Btn, chromeText, cn, Field, TextInput } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { countOf, formatQuantity } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { useEdited } from '@erp/hooks/useEdited';
import { ErpFormError } from '@erp/components/ErpFormError';
import { Segments } from '@erp/components/Segments';
import { Sheet, SheetCancel } from '@erp/components/Sheet';
import { text } from '../lib/documents';
import { errorText } from '../lib/format';
import {
  checkPartDraft,
  deliveredPartDraft,
  fullPartDraft,
  orderInvoiceLines,
  partInvoiceRequest,
} from '../lib/orderInvoicing';
import { ShipLineUnits, ShipWarehouse, useShipUnits } from './ShipUnits';

const PART_TITLE = 'Invoice part of the order';

/**
 * "Invoice part" on a confirmed or processing sales order: each line's open
 * quantity, prefilled, to lower. The server bills them at the order's prices
 * and its share of the discounts, and ships the goods when it is issued.
 * Goods tracked by serial number or batch are chosen here.
 */
export function PartInvoiceSheet({
  order,
  title = PART_TITLE,
  onClose,
  onCreated,
}: {
  readonly order: ErpRecord;
  readonly title?: string | undefined;
  readonly onClose: () => void;
  readonly onCreated: (result: { readonly invoice_id?: string } | null) => void;
}) {
  const id = typeof order.id === 'string' ? order.id : '';
  const formId = useId();
  const lines = useMemo(() => orderInvoiceLines(order), [order]);
  const delivered = lines.some((line) => line.open > 0 && line.delivered > 0);
  const [draft, setDraft] = useState<Record<number, string>>(() =>
    delivered && title === PART_TITLE ? deliveredPartDraft(lines) : fullPartDraft(lines),
  );
  const [attempted, setAttempted] = useState(false);
  const [serverError, setServerError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [warehouse, setWarehouse] = useState('');
  const [openedWith, setOpenedWith] = useState('');
  const edited = useEdited(draft) || warehouse !== openedWith;
  const check = checkPartDraft(lines, draft);
  const openLines = lines.filter((line) => line.open > 0);
  const presets: Record<'delivered' | 'all' | 'none', Record<number, string>> = {
    delivered: deliveredPartDraft(lines),
    all: fullPartDraft(lines),
    none: Object.fromEntries(lines.map((line) => [line.index, ''])),
  };
  const start = (['delivered', 'all', 'none'] as const).find(
    (key) =>
      (key !== 'delivered' || delivered) &&
      openLines.every((line) => (draft[line.index] ?? '') === (presets[key][line.index] ?? '')),
  );
  const selected = openLines.filter((line) => Number(draft[line.index]) > 0);
  const remaining = openLines.filter((line) => Number(draft[line.index] || 0) < line.open);
  const toShip = selected.filter((line) => Number(draft[line.index]) > line.delivered);
  const changeLine = (index: number, value: string) => {
    setDraft((previous) => ({ ...previous, [index]: value }));
    setServerError(null);
  };
  const ship = useShipUnits(
    lines
      .filter((line) => line.open > 0)
      .map((line) => ({
        ...line,
        // What a delivery already sent is only billed.
        quantity: Math.max((Number((draft[line.index] ?? '').trim()) || 0) - line.delivered, 0),
      })),
    warehouse,
  );

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (busy) return;
    setAttempted(true);
    if (check.formError || Object.keys(check.lineErrors).length > 0) return;
    if (ship.tracked && !ship.ready) return;
    setBusy(true);
    setServerError(null);
    try {
      const result = await callErpFunction<{ invoice_id?: string } | null>(
        'invoiceSalesOrder',
        partInvoiceRequest(id, lines, draft, ship.tracked ? warehouse : '', ship.payload),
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
      onClose={onClose}
      dirty={edited || ship.edited}
      busy={busy}
      title={title}
      subtitle={[text(order['order_number']), text(order['customer_name'])]
        .filter(Boolean)
        .join(' · ')}
      footer={
        <>
          <SheetCancel />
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
          {`Lower a quantity to leave it for a later invoice.${ship.tracked ? '' : ` ${delivered ? 'What was delivered is only billed; other stock' : 'Stock'} items ship from the default or only active warehouse.`}`}
        </p>
        <div className="flex flex-wrap items-center gap-2">
          <Segments
            label="Start from"
            value={start ?? 'custom'}
            onChange={(next) => {
              if (next === 'custom') return;
              setDraft(presets[next]);
              setAttempted(false);
              setServerError(null);
            }}
            options={[
              ...(delivered ? [{ value: 'delivered' as const, label: 'What was delivered' }] : []),
              { value: 'all', label: 'Everything open' },
              { value: 'none', label: 'Clear quantities' },
            ]}
          />
        </div>
        {Object.keys(check.lineErrors).length === 0 && (
          <p role="status" className={cn(chromeText.sm, 'm-0 text-ink2')}>
            {countOf(selected.length, 'line')} selected · {countOf(remaining.length, 'line')} left
            open
            {delivered && ` · ${countOf(toShip.length, 'line')} beyond delivered quantities`}
          </p>
        )}
        {ship.failed}
        {attempted && ship.tracked && ship.notReady && <ErpFormError>{ship.notReady}</ErpFormError>}
        {ship.choosing && (
          <ShipWarehouse
            value={warehouse}
            missing={attempted && ship.needsWarehouse}
            onChange={setWarehouse}
            onAutoSelect={(id) => {
              setOpenedWith(id);
              setWarehouse(id);
            }}
          />
        )}
        <ul aria-label="Lines to invoice" className="flex flex-col gap-2">
          {lines.map((line) => (
            <li key={line.index} className="rounded-[var(--radius)] border border-edge p-2.5">
              <div className="flex items-baseline justify-between gap-2">
                <p className={cn(chromeText.sm, 'truncate font-medium text-ink')}>{line.name}</p>
                <p className={cn(chromeText.xs, 'shrink-0 text-ink2 tabular-nums')}>
                  {[
                    `Ordered ${formatQuantity(line.ordered)}`,
                    line.delivered > 0 ? `delivered ${formatQuantity(line.delivered)}` : '',
                    `invoiced ${formatQuantity(line.invoiced)}`,
                  ]
                    .filter(Boolean)
                    .join(' · ')}
                </p>
              </div>
              {line.open <= 0 ? (
                <p className={cn(chromeText.xs, 'mt-1 font-medium text-ink2')}>Fully invoiced</p>
              ) : (
                <div className="flex items-start gap-2">
                  <Field
                    dense
                    label="Quantity"
                    hint={`Up to ${formatQuantity(line.open)}`}
                    error={attempted ? check.lineErrors[line.index] : undefined}
                    className="min-w-0 flex-1"
                  >
                    <TextInput
                      inputMode="decimal"
                      autoComplete="off"
                      aria-label={`Quantity to invoice, ${line.name}`}
                      value={draft[line.index] ?? ''}
                      onChange={(e) => changeLine(line.index, e.target.value)}
                    />
                  </Field>
                  <Btn
                    size="xs"
                    type="button"
                    variant="quiet"
                    className="mt-5"
                    aria-label={`${draft[line.index] ? 'Skip' : 'Include'} ${line.name}, line ${line.index + 1}`}
                    onClick={() =>
                      changeLine(line.index, draft[line.index] ? '' : String(line.open))
                    }
                  >
                    {draft[line.index] ? 'Skip' : 'Include'}
                  </Btn>
                </div>
              )}
              <ShipLineUnits ship={ship} index={line.index} attempted={attempted} />
            </li>
          ))}
        </ul>
      </form>
    </Sheet>
  );
}
