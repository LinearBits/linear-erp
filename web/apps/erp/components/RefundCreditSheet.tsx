import { useEffect, useMemo, useRef, useState, type FormEvent } from 'react';
import {
  Btn,
  chromeText,
  cn,
  Field,
  INPUT_CLS,
  TextArea,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { localIsoDay } from '@erp/kit/days';
import { currencyMinorUnits, formatMoney } from '@erp/kit/format';
import {
  amountMinor,
  buildRefundPayload,
  creditOn,
  refundableCurrencies,
  refundPlan,
  type RefundableCredit,
  type RefundField,
  type RefundSide,
} from '@erp/kit/refundCredit';
import { createRetryKey } from '@erp/kit/retryKey';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { ErpFormError, focusFirstInvalid } from './ErpFormError';
import { Sheet } from './Sheet';
import { useUnsavedChanges } from './UnsavedChanges';

/** What `refundCredit` answers. */
export interface RefundCreditResult {
  readonly payment_id: string;
  readonly payment_number?: string;
  readonly status?: string;
  readonly approval_id?: string;
  readonly amount: number;
  readonly currency: string;
  readonly remaining?: number;
  readonly already_recorded?: boolean;
}

/**
 * The party's refundable credit (finance `getRefundableCredit`); off (no
 * request) when `enabled` is false.
 */
export function useRefundableCredit(side: RefundSide, partyId: string, enabled: boolean) {
  return useErpResource(
    enabled && partyId ? `finance:refundable-credit:${side}:${partyId}` : null,
    (signal) =>
      callErpFunction<RefundableCredit>('getRefundableCredit', { side, party_id: partyId }, signal),
  );
}

/** Everything a refund changes: balances, statements, open items, payments and approvals. */
function invalidateAfterRefund() {
  for (const prefix of [
    'finance:refundable-credit:',
    'finance:open-items:',
    'customers:statement:',
    'entity:Payment:',
    'entity:Invoice:',
    'entity:Customer:',
    'entity:Vendor:',
    'entity:ApprovalWorkflow:',
  ]) {
    invalidateErpResources(prefix);
  }
}

const FORM_ID = 'refund-credit-form';

const SOURCE_KIND: Readonly<Record<string, string>> = {
  credit_note: 'Credit note',
  payment: 'Unapplied payment',
};

/**
 * The "Refund credit" sheet: pays a customer's credit back out of a cash or
 * bank account (side `receivable`), or records what a supplier paid back into
 * one (side `payable`), and posts it to the ledger. The refund uses the
 * credits oldest first. Mount it while open; closing with typed details asks
 * first.
 */
export function RefundCreditSheet({
  side,
  partyId,
  credit,
  onClose,
  onRefunded,
}: {
  readonly side: RefundSide;
  readonly partyId: string;
  /** The party's credit when the sheet opens. */
  readonly credit: RefundableCredit;
  readonly onClose: () => void;
  /** After the refund is recorded, before the sheet closes. */
  readonly onRefunded?: (result: RefundCreditResult) => void;
}) {
  const toast = useToast();
  const supplier = side === 'payable';
  const currencies = useMemo(() => refundableCurrencies(credit), [credit]);
  // Finance takes refunds into and out of cash or bank accounts only.
  const accounts = useErpResource('entity:Account:refund-cash-bank', (signal) =>
    listEntities('Account', {
      filter: {
        account_type: 'asset',
        // The server compares the subtype lowercased; a stored "Bank" counts.
        account_subtype: { $in: ['cash', 'bank', 'Cash', 'Bank', 'CASH', 'BANK'] },
        is_active: true,
      },
      sort: 'account_code',
      size: 100,
      fields: ['id', 'account_code', 'account_name'],
      signal,
    }),
  );
  const formRef = useRef<HTMLFormElement>(null);
  const retry = useRef(createRetryKey());
  const today = localIsoDay();
  const [currency, setCurrency] = useState(currencies[0]?.currency ?? '');
  const selected = currencies.find((c) => c.currency === currency) ?? currencies[0];
  const decimals = currencyMinorUnits(selected?.currency);
  const fullAmount = (selected?.available ?? 0).toFixed(decimals);
  const [initial] = useState(() => ({ amount: fullAmount, date: today }));
  const [amount, setAmount] = useState(initial.amount);
  const [accountId, setAccountId] = useState('');
  const [date, setDate] = useState(initial.date);
  const [reference, setReference] = useState('');
  const [notes, setNotes] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [invalid, setInvalid] = useState<{
    readonly field: RefundField;
    readonly error: string;
  } | null>(null);
  const [failedTries, setFailedTries] = useState(0);
  const dirty =
    amount !== initial.amount ||
    accountId !== '' ||
    date !== initial.date ||
    reference.trim() !== '' ||
    notes.trim() !== '';
  const { guard, prompt } = useUnsavedChanges(dirty, {
    body: 'The refund you started has not been recorded.',
  });
  const close = () => {
    if (!busy) guard(onClose);
  };
  const fieldError = (field: RefundField) => (invalid?.field === field ? invalid.error : undefined);
  const edit = (field: RefundField, set: (value: string) => void) => (value: string) => {
    set(value);
    if (invalid?.field === field) setInvalid(null);
  };

  useEffect(() => {
    if (failedTries > 0) focusFirstInvalid(formRef.current);
  }, [failedTries]);

  const typedMinor = amountMinor(amount, decimals);
  const plan = refundPlan(
    selected && /^\d{4}-\d{2}-\d{2}$/.test(date)
      ? creditOn(selected, date).sources
      : selected?.sources,
    typedMinor === null ? 0 : typedMinor / 10 ** decimals,
    decimals,
  );

  const pickCurrency = (code: string) => {
    const next = currencies.find((c) => c.currency === code);
    setCurrency(code);
    if (next) setAmount(next.available.toFixed(currencyMinorUnits(code)));
    if (invalid?.field === 'amount') setInvalid(null);
  };

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (busy || !selected) return;
    const built = buildRefundPayload(
      side,
      partyId,
      selected,
      { amount, accountId, date, reference, notes },
      today,
      decimals,
    );
    setError(null);
    if ('error' in built) {
      setInvalid({ field: built.field, error: built.error });
      setFailedTries((n) => n + 1);
      return;
    }
    setInvalid(null);
    setBusy(true);
    const key = retry.current.keyFor(JSON.stringify(built.payload));
    try {
      const result = await callErpFunction<RefundCreditResult>('refundCredit', {
        ...built.payload,
        idempotency_key: key,
      });
      retry.current.settle();
      invalidateAfterRefund();
      const paid = formatMoney(built.payload.amount, built.payload.currency);
      const pending = result.status === 'pending' || Boolean(result.approval_id);
      toast.push(
        pending
          ? supplier
            ? `Sent ${paid} supplier refund for approval`
            : `Sent ${paid} refund for approval`
          : supplier
            ? `Recorded ${paid} refunded by the supplier`
            : `Refunded ${paid} to the customer`,
        'success',
      );
      onRefunded?.(result);
      onClose();
    } catch (err) {
      retry.current.settle(err);
      setError(
        err instanceof Error && err.message
          ? err.message
          : 'The refund was not recorded. Try again.',
      );
    } finally {
      setBusy(false);
    }
  };

  const noun = supplier ? 'The supplier' : 'The customer';
  return (
    <Sheet
      open
      onClose={close}
      title="Refund credit"
      subtitle={
        supplier
          ? 'Records money the supplier paid back and posts it to the ledger.'
          : 'Pays the customer’s credit back and posts it to the ledger.'
      }
      footer={
        <>
          <Btn variant="quiet" disabled={busy} onClick={close}>
            Cancel
          </Btn>
          <Btn type="submit" form={FORM_ID} variant="primary" loading={busy} disabled={!selected}>
            {busy ? 'Recording…' : 'Record refund'}
          </Btn>
        </>
      }
    >
      {!selected ? (
        <p className={cn(chromeText.sm, 'text-ink2')}>
          {supplier ? 'The supplier owes nothing back.' : 'The customer has no credit to refund.'}
        </p>
      ) : (
        <form
          ref={formRef}
          id={FORM_ID}
          noValidate
          onSubmit={(e) => void submit(e)}
          className="flex flex-col gap-3"
        >
          {error && <ErpFormError>{error}</ErpFormError>}
          <p className={cn(chromeText.sm, 'text-ink2')}>
            {`${noun} ${supplier ? 'owes back' : 'has'} ${formatMoney(selected.available, selected.currency)}${supplier ? '' : ' of credit'}: credit notes not yet used and payments not yet applied. The refund uses the oldest first.`}
          </p>
          {Number(selected.awaiting_approval) > 0 && (
            <p className={cn(chromeText.sm, 'text-ink2')}>
              {`Refunds of ${formatMoney(Number(selected.awaiting_approval), selected.currency)} are waiting for approval and will use this credit when approved.`}
            </p>
          )}
          {currencies.length > 1 && (
            <Field label="Currency" hint="Each currency’s credit is refunded on its own.">
              <select
                className={cn(INPUT_CLS, 'erp-select')}
                name="currency"
                value={selected.currency}
                onChange={(e) => pickCurrency(e.target.value)}
              >
                {currencies.map((c) => (
                  <option key={c.currency} value={c.currency}>
                    {`${c.currency} · ${formatMoney(c.available, c.currency)}`}
                  </option>
                ))}
              </select>
            </Field>
          )}
          <Field
            label="Amount"
            required
            hint={`At most ${formatMoney(selected.available, selected.currency)}.`}
            error={fieldError('amount')}
          >
            <TextInput
              inputMode="decimal"
              autoComplete="off"
              name="amount"
              value={amount}
              required
              onChange={(e) => edit('amount', setAmount)(e.target.value)}
            />
          </Field>
          {plan.length > 0 && (
            <ul
              className={cn(chromeText.xs, 'm-0 flex list-none flex-col gap-0.5 p-0 text-ink3')}
              aria-label="Credits this refund uses"
            >
              {plan.map(({ source, take }) => (
                <li key={source.id} className="flex justify-between gap-2">
                  <span className="min-w-0 truncate">
                    {[SOURCE_KIND[source.kind] ?? 'Credit', source.number, source.date]
                      .filter(Boolean)
                      .join(' · ')}
                  </span>
                  <span className="erp-num">
                    {take < source.available
                      ? `${formatMoney(take, selected.currency)} of ${formatMoney(source.available, selected.currency)}`
                      : formatMoney(take, selected.currency)}
                  </span>
                </li>
              ))}
            </ul>
          )}
          <Field
            label={supplier ? 'Paid into' : 'Paid from'}
            required
            hint={
              supplier
                ? 'The cash or bank account the money came into.'
                : 'The cash or bank account the money leaves.'
            }
            error={fieldError('accountId')}
          >
            <select
              className={cn(INPUT_CLS, 'erp-select')}
              name="payment_account_id"
              value={accountId}
              required
              onChange={(e) => edit('accountId', setAccountId)(e.target.value)}
            >
              <option value="">
                {accounts.data
                  ? accounts.data.items.length
                    ? 'Choose an account…'
                    : 'No active cash or bank accounts'
                  : accounts.error
                    ? "Couldn't load accounts. Close and try again."
                    : 'Loading accounts…'}
              </option>
              {(accounts.data?.items ?? []).map((a) => (
                <option key={String(a['id'])} value={String(a['id'])}>
                  {[a['account_code'], a['account_name']].filter(Boolean).join(' · ')}
                </option>
              ))}
            </select>
          </Field>
          {accounts.data && accounts.data.items.length === 0 && (
            <p className={cn(chromeText.xs, 'text-warn')}>
              Add an active cash or bank account to the chart of accounts, then refund.
            </p>
          )}
          <Field label="Refund date" required error={fieldError('date')}>
            <TextInput
              type="date"
              name="date"
              value={date}
              max={today}
              required
              onChange={(e) => edit('date', setDate)(e.target.value)}
            />
          </Field>
          <Field label="Reference" hint="A transfer or cheque number, if there is one.">
            <TextInput
              name="reference"
              value={reference}
              maxLength={120}
              autoComplete="off"
              onChange={(e) => setReference(e.target.value)}
            />
          </Field>
          <Field label="Notes">
            <TextArea
              name="notes"
              value={notes}
              rows={2}
              maxLength={500}
              onChange={(e) => setNotes(e.target.value)}
            />
          </Field>
        </form>
      )}
      {prompt}
    </Sheet>
  );
}
