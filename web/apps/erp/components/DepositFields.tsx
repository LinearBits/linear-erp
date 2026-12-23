import { useEffect, useRef, useState, type FormEvent } from 'react';
import { chromeText, cn, Field, INPUT_CLS, TextInput, useToast } from '@linearbits/sdk/ui';
import { localIsoDay } from '@erp/kit/days';
import {
  buildDeposit,
  DEPOSIT_INVALIDATES,
  DEPOSIT_METHODS,
  depositsKey,
  depositDocument,
  startingDeposit,
  type DepositDocument,
  type DepositField,
  type OrderDeposits,
} from '@erp/kit/deposits';
import { currencyMinorUnits, formatMoney } from '@erp/kit/format';
import { createRetryKey } from '@erp/kit/retryKey';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { CashAccountSelect, useCashAccounts } from './CashAccountSelect';
import { ErpFormError, focusFirstInvalid } from './ErpFormError';

/** What a document asks for and holds; off (no request) without an id. */
export function useOrderDeposits(document: DepositDocument, id: string, enabled = true) {
  return useErpResource(enabled && id ? depositsKey(document, id) : null, (signal) =>
    callErpFunction<OrderDeposits>('getOrderDeposits', depositDocument(document, id), signal),
  );
}

export function invalidateAfterDeposit() {
  for (const prefix of DEPOSIT_INVALIDATES) invalidateErpResources(prefix);
}

/**
 * The form of a deposit taken at the office. `order` is where its document
 * stands; `formId` ties the caller's submit button to it.
 */
export function TakeDepositForm({
  formId,
  document,
  id,
  order,
  reference: startReference = '',
  accountId: startAccount = '',
  onBusy,
  onDirty,
  onTaken,
}: {
  readonly formId: string;
  readonly document: DepositDocument;
  readonly id: string;
  readonly order: OrderDeposits;
  readonly reference?: string;
  readonly accountId?: string;
  readonly onBusy: (busy: boolean) => void;
  readonly onDirty?: (dirty: boolean) => void;
  readonly onTaken: () => void;
}) {
  const toast = useToast();
  const accounts = useCashAccounts();
  const decimals = currencyMinorUnits(order.currency);
  const formRef = useRef<HTMLFormElement>(null);
  const retry = useRef(createRetryKey());
  const today = localIsoDay();
  const [start] = useState(() => ({
    amount: startingDeposit(order, decimals),
    method: 'bank_transfer',
    accountId: startAccount,
    date: today,
    reference: startReference,
  }));
  const [form, setForm] = useState(start);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [invalid, setInvalid] = useState<{ field: DepositField; error: string } | null>(null);
  const set = (key: keyof typeof start) => (value: string) => {
    setForm((prev) => ({ ...prev, [key]: value }));
    if (invalid?.field === key) setInvalid(null);
  };
  const dirty = JSON.stringify(form) !== JSON.stringify(start);
  useEffect(() => {
    onDirty?.(dirty);
    return () => onDirty?.(false);
  }, [dirty, onDirty]);
  useEffect(() => {
    if (invalid) focusFirstInvalid(formRef.current);
  }, [invalid]);

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (busy) return;
    setError(null);
    const built = buildDeposit(document, id, order, form, today, decimals);
    if ('error' in built) {
      setInvalid(built);
      return;
    }
    setInvalid(null);
    setBusy(true);
    onBusy(true);
    try {
      await callErpFunction('takeOrderDeposit', {
        ...built.payload,
        idempotency_key: retry.current.keyFor(JSON.stringify(built.payload)),
      });
      retry.current.settle();
      invalidateAfterDeposit();
      toast.push(
        `Took ${formatMoney(built.payload.amount, order.currency)} for ${order.number}`,
        'success',
      );
      onTaken();
    } catch (err) {
      retry.current.settle(err);
      setError(
        err instanceof Error && err.message
          ? err.message
          : 'The deposit was not recorded. Try again.',
      );
    } finally {
      setBusy(false);
      onBusy(false);
    }
  };

  return (
    <form
      ref={formRef}
      id={formId}
      noValidate
      onSubmit={(e) => void submit(e)}
      className="flex flex-col gap-3"
    >
      {error && <ErpFormError>{error}</ErpFormError>}
      <p className={cn(chromeText.sm, 'text-ink2')}>
        {`${formatMoney(order.left_to_pay, order.currency)} of ${formatMoney(order.total, order.currency)} is left to pay. The deposit is held for this ${document === 'order' ? 'order' : 'quotation'} only and comes off its invoices.`}
      </p>
      <Field
        label={`Amount (${order.currency})`}
        required
        hint={
          order.asked_left > 0
            ? `${formatMoney(order.asked_left, order.currency)} of the deposit asked for is still to come.`
            : undefined
        }
        error={invalid?.field === 'amount' ? invalid.error : undefined}
      >
        <TextInput
          inputMode="decimal"
          autoComplete="off"
          name="amount"
          required
          value={form.amount}
          onChange={(e) => set('amount')(e.target.value)}
        />
      </Field>
      <Field label="How it was paid" required>
        <select
          className={cn(INPUT_CLS, 'erp-select')}
          name="payment_method"
          value={form.method}
          onChange={(e) => set('method')(e.target.value)}
        >
          {DEPOSIT_METHODS.map((option) => (
            <option key={option.value} value={option.value}>
              {option.label}
            </option>
          ))}
        </select>
      </Field>
      <Field label="Paid into" hint="Choose one when you have more than one bank account or safe.">
        <CashAccountSelect
          accounts={accounts}
          name="payment_account_id"
          value={form.accountId}
          empty="The usual account for this method"
          onChange={set('accountId')}
        />
      </Field>
      <Field label="Date" required error={invalid?.field === 'date' ? invalid.error : undefined}>
        <TextInput
          type="date"
          name="date"
          required
          max={today}
          value={form.date}
          onChange={(e) => set('date')(e.target.value)}
        />
      </Field>
      <Field label="Cheque or transfer number" hint="Optional.">
        <TextInput
          name="reference"
          maxLength={120}
          autoComplete="off"
          value={form.reference}
          onChange={(e) => set('reference')(e.target.value)}
        />
      </Field>
    </form>
  );
}
