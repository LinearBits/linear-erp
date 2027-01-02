import { useEffect, useMemo, useRef, useState, type FormEvent } from 'react';
import { flushSync } from 'react-dom';
import { CheckCircle2Icon } from 'lucide-react';
import { Btn, Field, INPUT_CLS, TextInput, useToast } from '@linearbits/sdk/ui';
import { pickRecordLabel, type ErpRecord } from '@erp/kit/entity';
import { createRetryKey } from '@erp/kit/retryKey';
import { formatCount, formatMoney } from '@erp/kit/format';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCurrency } from '@erp/hooks/useErpSession';
import { useRefLabels } from '@erp/hooks/useRefLabels';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSection, ErpStack } from '@erp/components/PageKit';
import { RefPicker } from '@erp/components/RefPicker';
import {
  EMPTY_UNIT_PICK,
  unitPickPayload,
  UnitPickFields,
  type UnitPickSelection,
} from '@erp/components/UnitPickFields';
import { EVENT_REF } from '../lib/fields';
import { errorText, salesWindowStatus, TYPE_FIELDS } from '../lib/boxOffice';
import { ResultNote } from './ResultNote';

const TYPE_REFS = [EVENT_REF];

/**
 * Sells one ticket with `issueTicket`, which draws a code and takes a place
 * from the ticket type. A priced ticket is billed to a customer on an issued
 * invoice, which issues the ticket; a free one is issued at once.
 */
export function SellPanel({
  canSell,
  eventId,
  openEventIds,
}: {
  readonly canSell: boolean;
  readonly eventId: string;
  /**
   * With no event picked, the events still on sale: a ticket type of a draft,
   * finished or cancelled event stays active, but `issueTicket` refuses it.
   * Undefined when they are not known, and every active type is offered.
   */
  readonly openEventIds?: ReadonlySet<string> | undefined;
}) {
  const toast = useToast();
  const currency = useErpCurrency();
  const [typeId, setTypeId] = useState('');
  const [holder, setHolder] = useState('');
  const [customerId, setCustomerId] = useState('');
  const [customerError, setCustomerError] = useState<string | null>(null);
  const [unitPick, setUnitPick] = useState<UnitPickSelection>(EMPTY_UNIT_PICK);
  const formRef = useRef<HTMLFormElement>(null);
  const submittingRef = useRef(false);
  const retry = useRef(createRetryKey());
  const [saving, setSaving] = useState(false);
  const [typeError, setTypeError] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [lastCode, setLastCode] = useState<string | null>(null);
  const [lastInvoice, setLastInvoice] = useState<string | null>(null);
  const types = useErpResource(`entity:TicketType:box-office-sell:${eventId}`, (signal) =>
    listEntities('TicketType', {
      size: 100,
      sort: 'name',
      filter: { status: 'active', ...(eventId ? { event_id: eventId } : {}) },
      fields: TYPE_FIELDS,
      signal,
    }),
  );
  const rows = useMemo(() => {
    const items = types.data?.items ?? [];
    if (eventId || !openEventIds) return items;
    return items.filter((row) => openEventIds.has(String(row['event_id'] ?? '')));
  }, [types.data, eventId, openEventIds]);
  const eventNames = useRefLabels(TYPE_REFS, rows);
  const picked = rows.some(
    (row) => String(row.id) === typeId && salesWindowStatus(row) === 'open',
  )
    ? typeId
    : '';
  const autoPickedScope = useRef<string | null>(null);
  useEffect(() => {
    if (picked || autoPickedScope.current === eventId) return;
    const available = rows.filter(
      (row) =>
        salesWindowStatus(row) === 'open' &&
        (row['quantity_available'] === undefined || Number(row['quantity_available']) > 0),
    );
    if (available.length === 1 && typeof available[0]?.id === 'string') {
      autoPickedScope.current = eventId;
      setTypeId(available[0].id);
    }
  }, [eventId, picked, rows]);
  const pickedRow = rows.find((row) => String(row.id) === picked);
  const pickedProductId =
    typeof pickedRow?.['product_id'] === 'string' ? pickedRow['product_id'] : '';
  const priced = Number(pickedRow?.['price'] ?? 0) > 0;

  const optionLabel = (row: ErpRecord) => {
    const price = Number(row['price']);
    const windowStatus = salesWindowStatus(row);
    return [
      eventId ? '' : eventNames.get(String(row['event_id'] ?? '')),
      pickRecordLabel(row),
      Number.isFinite(price)
        ? formatMoney(price, typeof row['currency'] === 'string' ? row['currency'] : currency)
        : '',
      row['quantity_available'] !== undefined
        ? `${formatCount(Number(row['quantity_available']))} left`
        : '',
      windowStatus === 'not_started'
        ? 'Not on sale yet'
        : windowStatus === 'ended'
          ? 'Sales ended'
          : '',
    ]
      .filter(Boolean)
      .join(' · ');
  };

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (saving || submittingRef.current) return;
    if (!picked || (priced && !customerId)) {
      flushSync(() => {
        setTypeError(picked ? null : 'Pick what to sell.');
        setCustomerError(priced && !customerId ? 'Choose who to bill for this ticket.' : null);
      });
      focusFirstInvalid(formRef.current);
      return;
    }
    submittingRef.current = true;
    setSaving(true);
    setTypeError(null);
    setCustomerError(null);
    setError(null);
    const payload = {
      ticket_type_id: picked,
      ...(holder.trim() ? { name: holder.trim() } : {}),
      ...(customerId ? { customer_id: customerId } : {}),
      ...unitPickPayload(unitPick),
    };
    try {
      const issued = await callErpFunction<Record<string, unknown> | null>(
        'issueTicket',
        payload,
        undefined,
        { idempotencyKey: retry.current.keyFor(JSON.stringify(payload)) },
      );
      retry.current.settle();
      invalidateErpResources(
        'entity:IssuedTicket:',
        'entity:TicketType:',
        'entity:SerialNumber:',
        'entity:Batch:',
      );
      if (issued?.['invoice_id']) invalidateErpResources('entity:Invoice:');
      const code = issued?.['ticket_code'];
      const invoice = issued?.['invoice_number'];
      setLastCode(typeof code === 'string' ? code : null);
      setLastInvoice(typeof invoice === 'string' && invoice ? invoice : null);
      setHolder('');
      setUnitPick(EMPTY_UNIT_PICK);
      toast.push(
        invoice ? `Ticket sold and billed on ${String(invoice)}` : 'Ticket sold',
        'success',
      );
    } catch (err) {
      retry.current.settle(err);
      setError(errorText(err, 'The ticket was not issued.'));
    } finally {
      submittingRef.current = false;
      setSaving(false);
    }
  };

  const typesTruncated = Boolean(types.data && types.data.total > types.data.items.length);
  const typeHint = typesTruncated
    ? `Showing the first ${formatCount(types.data?.items.length ?? 0)} of ${formatCount(types.data?.total ?? 0)} active ticket types. Pick an event to narrow the list.`
    : types.data && rows.length === 0
      ? eventId
        ? 'No ticket type of this event is on sale.'
        : 'No ticket type is on sale.'
      : undefined;

  return (
    <ErpSection id="sell" title="Sell a ticket" landmark padded resetKeys={[eventId]}>
      <form ref={formRef} onSubmit={(e) => void submit(e)} noValidate>
        <fieldset disabled={!canSell || saving} className="m-0 border-0 p-0">
          <ErpStack tight>
            {error && <ErpFormError>{error}</ErpFormError>}
            {types.error && (
              <LoadFailed
                title="The ticket types could not load"
                error={types.error}
                onRetry={types.reload}
                bare
              />
            )}
            {lastCode && (
              <ResultNote tone="good" icon={CheckCircle2Icon}>
                Sold ticket <span className="font-mono font-semibold">{lastCode}</span>
                {lastInvoice && <> · billed on invoice {lastInvoice}</>}
              </ResultNote>
            )}
            <Field
              label="Ticket type"
              required
              error={typeError ?? undefined}
              {...(typeHint ? { hint: typeHint } : {})}
            >
              <select
                className={INPUT_CLS}
                value={picked}
                required
                disabled={!canSell || saving}
                onChange={(e) => {
                  setTypeId(e.target.value);
                  setTypeError(null);
                  setUnitPick(EMPTY_UNIT_PICK);
                }}
              >
                <option value="">Choose…</option>
                {rows.map((row) => (
                  <option
                    key={String(row.id)}
                    value={String(row.id)}
                    disabled={
                      Number(row['quantity_available']) <= 0 || salesWindowStatus(row) !== 'open'
                    }
                  >
                    {optionLabel(row)}
                  </option>
                ))}
              </select>
            </Field>
            <Field
              label="Bill to"
              required={priced}
              error={customerError ?? undefined}
              hint={
                priced
                  ? 'A priced ticket is billed to the customer on an invoice.'
                  : 'Optional for a free ticket.'
              }
            >
              <RefPicker
                entity="Customer"
                name="customer_id"
                label="Bill to"
                value={customerId}
                onChange={(id) => {
                  setCustomerId(id);
                  setCustomerError(null);
                }}
                required={priced}
              />
            </Field>
            <Field label="Holder name">
              <TextInput
                placeholder="Maria Lopez"
                value={holder}
                disabled={!canSell || saving}
                onChange={(e) => setHolder(e.target.value)}
                autoComplete="off"
              />
            </Field>
            {pickedProductId && (
              <UnitPickFields
                productId={pickedProductId}
                value={unitPick}
                onChange={setUnitPick}
                disabled={!canSell || saving}
              />
            )}
            <div>
              <Btn variant="primary" type="submit" loading={saving} disabled={!canSell}>
                {saving ? 'Issuing…' : 'Issue ticket'}
              </Btn>
            </div>
          </ErpStack>
        </fieldset>
      </form>
    </ErpSection>
  );
}
