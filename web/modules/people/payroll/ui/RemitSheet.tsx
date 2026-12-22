import { useEffect, useRef, useState, type FormEvent } from 'react';
import { Btn, chromeText, cn, Field, INPUT_CLS, TextInput, useToast } from '@linearbits/sdk/ui';
import { localIsoDay } from '@erp/kit/days';
import { formatMoney } from '@erp/kit/format';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpBootstrap, useErpCan } from '@erp/hooks/useErpSession';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { Sheet } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import {
  buildRemitPayload,
  currencyDecimals,
  liabilityLabel,
  type LiabilityKey,
  type RemitField,
} from '../lib/liabilities';

/** A remittance being recorded; its id is chosen when the sheet opens, so a retry saves once. */
export interface Remitting {
  readonly id: string;
  readonly liability: LiabilityKey;
}

const FORM_ID = 'payroll-remit-form';

/**
 * The Remit sheet: pays a liability over and posts the payment to the ledger.
 * Mount it per remittance (`key={remitting.id}`); closing with typed details
 * asks first.
 */
export function RemitSheet({
  remitting,
  outstanding,
  currency,
  busy,
  onBusy,
  onClose,
  onRemitted,
}: {
  readonly remitting: Remitting;
  /** What payroll owes on the liability when the sheet opens. */
  readonly outstanding: number;
  readonly currency: string | undefined;
  readonly busy: boolean;
  readonly onBusy: (busy: boolean) => void;
  readonly onClose: () => void;
  /** After the remittance is recorded, before the sheet closes. */
  readonly onRemitted: () => void;
}) {
  const toast = useToast();
  const can = useErpCan();
  const enabled = useErpBootstrap().data?.enabledModules;
  const financeOn = !enabled || enabled.size === 0 || enabled.has('finance');
  // Payroll pays from a cash or bank account only: the server refuses any other.
  const accounts = useErpResource(
    financeOn && can('account:view') ? 'entity:Account:payroll-paid-from' : null,
    (signal) =>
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
  const decimals = currencyDecimals(currency);
  const formRef = useRef<HTMLFormElement>(null);
  const [initial] = useState(() => ({
    amount: outstanding.toFixed(decimals),
    date: localIsoDay(),
  }));
  const [amount, setAmount] = useState(initial.amount);
  const [accountId, setAccountId] = useState('');
  const [autoAccountId, setAutoAccountId] = useState('');
  const autoAccountPicked = useRef(false);
  const [date, setDate] = useState(initial.date);
  const [reference, setReference] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [invalid, setInvalid] = useState<{
    readonly field: RemitField;
    readonly error: string;
  } | null>(null);
  const [failedTries, setFailedTries] = useState(0);
  useEffect(() => {
    if (autoAccountPicked.current || accountId !== '') return;
    const items = accounts.data?.items ?? [];
    if (items.length === 1 && typeof items[0]?.['id'] === 'string') {
      autoAccountPicked.current = true;
      const id = String(items[0]['id']);
      setAutoAccountId(id);
      setAccountId(id);
    }
  }, [accountId, accounts.data]);
  const dirty =
    amount !== initial.amount ||
    accountId !== autoAccountId ||
    date !== initial.date ||
    reference.trim() !== '';
  const { guard, prompt } = useUnsavedChanges(dirty, {
    body: 'The remittance you started has not been recorded.',
  });
  const close = () => {
    if (!busy) guard(onClose);
  };
  const fieldError = (field: RemitField) => (invalid?.field === field ? invalid.error : undefined);
  const edit = (field: RemitField, set: (value: string) => void) => (value: string) => {
    set(value);
    if (invalid?.field === field) setInvalid(null);
  };

  useEffect(() => {
    if (failedTries > 0) focusFirstInvalid(formRef.current);
  }, [failedTries]);

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (busy) return;
    const built = buildRemitPayload(
      remitting.id,
      remitting.liability,
      outstanding,
      { amount, accountId, date, reference },
      decimals,
    );
    setError(null);
    if ('error' in built) {
      setInvalid({ field: built.field, error: built.error });
      setFailedTries((n) => n + 1);
      return;
    }
    setInvalid(null);
    onBusy(true);
    try {
      await callErpFunction('remitPayrollLiability', { ...built.payload });
      invalidateErpResources('entity:PayrollLiability:');
      invalidateErpResources('entity:PayrollRemittance:');
      toast.push(
        `Remitted ${formatMoney(built.payload.amount, currency)} of ${liabilityLabel(remitting.liability).toLowerCase()}`,
        'success',
      );
      onRemitted();
      onClose();
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'The remittance did not save.');
    } finally {
      onBusy(false);
    }
  };

  return (
    <Sheet
      open
      onClose={close}
      title={`Remit ${liabilityLabel(remitting.liability).toLowerCase()}`}
      subtitle="Pays it over and posts the payment to the ledger."
      footer={
        <>
          <Btn variant="quiet" disabled={busy} onClick={close}>
            Cancel
          </Btn>
          <Btn type="submit" form={FORM_ID} variant="primary" loading={busy}>
            {busy ? 'Recording…' : 'Record remittance'}
          </Btn>
        </>
      }
    >
      <form
        ref={formRef}
        id={FORM_ID}
        noValidate
        onSubmit={(e) => void submit(e)}
        className="flex flex-col gap-3"
      >
        {error && <ErpFormError>{error}</ErpFormError>}
        <p className={cn(chromeText.sm, 'text-ink2')}>
          {`Payroll owes ${formatMoney(outstanding, currency)}. The payment is posted to the ledger from the account you pick.`}
        </p>
        <Field
          label="Amount"
          required
          hint={`At most ${formatMoney(outstanding, currency)}.`}
          error={fieldError('amount')}
        >
          <TextInput
            inputMode="decimal"
            autoComplete="off"
            value={amount}
            required
            onChange={(e) => edit('amount', setAmount)(e.target.value)}
          />
        </Field>
        <Field
          label="Paid from"
          required
          hint="The bank or cash account the money left."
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
        <Field label="Payment date" required error={fieldError('date')}>
          <TextInput
            type="date"
            value={date}
            required
            onChange={(e) => edit('date', setDate)(e.target.value)}
          />
        </Field>
        <Field
          label="Payment reference"
          required
          hint="The tax office or provider’s receipt number."
          error={fieldError('reference')}
        >
          <TextInput
            value={reference}
            maxLength={120}
            autoComplete="off"
            required
            onChange={(e) => edit('reference', setReference)(e.target.value)}
          />
        </Field>
      </form>
      {prompt}
    </Sheet>
  );
}
