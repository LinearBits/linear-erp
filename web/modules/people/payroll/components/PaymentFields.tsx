import { useState } from 'react';
import { cn, Field, INPUT_CLS, TextInput } from '@linearbits/sdk/ui';
import { localIsoDay } from '@erp/kit/days';
import { PAYMENT_METHOD, type PaymentMethod } from '../lib/payments';
import { PaidFromSelect, usePaidFromAccounts } from './PaidFromSelect';

/** How money moved: the method, the account, the day, and the bank's number for it. */
export function usePaymentDetails() {
  const accounts = usePaidFromAccounts();
  const [today] = useState(localIsoDay);
  const [method, setMethod] = useState<PaymentMethod>('bank');
  const [accountId, setAccountId] = useState('');
  const [date, setDate] = useState(today);
  const [reference, setReference] = useState('');
  const [invalid, setInvalid] = useState<'account' | 'date' | null>(null);
  // Cash has no account of its own to fall back on, as the bank has.
  const accountNeeded = method !== 'bank' && Boolean(accounts.data?.items.length);
  return {
    accounts,
    method,
    accountId,
    date,
    reference,
    invalid,
    accountNeeded,
    setMethod,
    setAccountId: (id: string) => {
      setAccountId(id);
      setInvalid(null);
    },
    setDate: (day: string) => {
      setDate(day);
      setInvalid(null);
    },
    setReference,
    changed: method !== 'bank' || accountId !== '' || date !== today || reference !== '',
    /** Marks what is missing; true when nothing is. */
    check: (): boolean => {
      const missing = accountNeeded && !accountId ? 'account' : !date ? 'date' : null;
      setInvalid(missing);
      return missing === null;
    },
    payload: () => ({
      payment_method: method,
      payment_date: date,
      ...(accountId ? { payment_account_id: accountId } : {}),
      ...(reference.trim() ? { reference: reference.trim() } : {}),
    }),
  };
}

export function PaymentFields({
  payment,
  disabled,
  incoming = false,
}: {
  readonly payment: ReturnType<typeof usePaymentDetails>;
  readonly disabled: boolean;
  /** The money comes to the company. */
  readonly incoming?: boolean;
}) {
  return (
    <>
      <Field label="Paid by">
        <select
          className={cn(INPUT_CLS, 'erp-select')}
          value={payment.method}
          disabled={disabled}
          onChange={(e) => payment.setMethod(e.target.value as PaymentMethod)}
        >
          {PAYMENT_METHOD.map((option) => (
            <option key={option.value} value={option.value}>
              {option.label}
            </option>
          ))}
        </select>
      </Field>
      <Field
        label={incoming ? 'Paid into' : 'Paid from'}
        required={payment.accountNeeded}
        hint={
          incoming
            ? 'The bank or cash account the money went to.'
            : 'The bank or cash account the money left.'
        }
        error={
          payment.invalid === 'account'
            ? `Choose the account the money ${incoming ? 'went to' : 'left'}.`
            : undefined
        }
      >
        <PaidFromSelect
          accounts={payment.accounts}
          value={payment.accountId}
          required={payment.accountNeeded}
          disabled={disabled}
          blank={payment.accountNeeded ? 'Choose an account…' : 'The payroll bank account'}
          onChange={payment.setAccountId}
        />
      </Field>
      <Field
        label="Payment date"
        required
        error={payment.invalid === 'date' ? 'Enter the day it was paid.' : undefined}
      >
        <TextInput
          type="date"
          value={payment.date}
          required
          disabled={disabled}
          onChange={(e) => payment.setDate(e.target.value)}
        />
      </Field>
      <Field label="Payment reference" hint="The bank’s transfer number, if there is one.">
        <TextInput
          placeholder="TRF-20418"
          value={payment.reference}
          maxLength={120}
          autoComplete="off"
          disabled={disabled}
          onChange={(e) => payment.setReference(e.target.value)}
        />
      </Field>
    </>
  );
}
