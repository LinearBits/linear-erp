import { useEffect, useMemo, useRef, useState, type FormEvent } from 'react';
import {
  Btn,
  chromeText,
  cn,
  Field,
  INPUT_CLS,
  Skeleton,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { localIsoDay } from '@erp/kit/days';
import { countOf, formatCount } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import type { ErpResource } from '@erp-platform/api/useErpResource';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { LoadFailed } from '@erp/components/HubParts';
import { Segments } from '@erp/components/Segments';
import { Sheet } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import type { BankFile, BankTransfer } from '../lib/payslip';
import { PAYMENT_METHOD, type PaymentMethod } from '../lib/payments';
import { PaidFromSelect, usePaidFromAccounts } from './PaidFromSelect';

const FORM_ID = 'payroll-pay-form';

type Group = 'all' | 'bank' | 'other';

const GROUPS: readonly { readonly value: Group; readonly label: string }[] = [
  { value: 'all', label: 'Everyone' },
  { value: 'bank', label: 'With a bank account' },
  { value: 'other', label: 'Without one' },
];

function inGroup(person: BankTransfer, group: Group): boolean {
  return group === 'all' || (group === 'bank') === (person.account !== '');
}

/**
 * The Pay employees sheet: who is paid, how, and from which account. A run
 * can be paid in several payments; it is paid once nobody is left. Mount it
 * per payment (`key={paymentId}`): the id makes a retry pay once.
 */
export function PayRunSheet({
  runId,
  runName,
  paymentId,
  unpaid,
  money,
  onClose,
  onPaid,
}: {
  readonly runId: string;
  /** "PR-0004". */
  readonly runName: string;
  readonly paymentId: string;
  /** The run's bank file: everyone not paid yet, and their bank account. */
  readonly unpaid: ErpResource<BankFile>;
  readonly money: (value: number) => string;
  readonly onClose: () => void;
  /** After the payment is recorded, before the sheet closes. */
  readonly onPaid: () => void;
}) {
  const toast = useToast();
  const accounts = usePaidFromAccounts();
  const formRef = useRef<HTMLFormElement>(null);
  const people = useMemo(
    () =>
      unpaid.data
        ? [...unpaid.data.transfers, ...unpaid.data.withoutAccount].sort((a, b) =>
            a.name.localeCompare(b.name),
          )
        : [],
    [unpaid.data],
  );
  const [today] = useState(localIsoDay);
  const [group, setGroup] = useState<Group>('all');
  const [skipped, setSkipped] = useState<ReadonlySet<string>>(new Set());
  const [method, setMethod] = useState<PaymentMethod>('bank');
  const [accountId, setAccountId] = useState('');
  const [date, setDate] = useState(today);
  const [reference, setReference] = useState('');
  const [paying, setPaying] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [invalid, setInvalid] = useState<'people' | 'account' | 'date' | null>(null);
  const [failedTries, setFailedTries] = useState(0);
  useEffect(() => {
    if (failedTries > 0) focusFirstInvalid(formRef.current);
  }, [failedTries]);

  const chosen = people.filter((p) => !skipped.has(p.payslipId));
  const total = chosen.reduce((sum, p) => sum + p.amount, 0);
  // Cash has no account of its own to fall back on, as the bank has.
  const accountNeeded = method !== 'bank' && Boolean(accounts.data?.items.length);
  const { guard, prompt } = useUnsavedChanges(
    skipped.size > 0 || method !== 'bank' || accountId !== '' || date !== today || reference !== '',
    { body: 'The payment you started has not been recorded.' },
  );
  const close = () => {
    if (!paying) guard(onClose);
  };
  const pick = (next: Group) => {
    setGroup(next);
    setSkipped(new Set(people.filter((p) => !inGroup(p, next)).map((p) => p.payslipId)));
    if (next !== 'all') setMethod(next === 'bank' ? 'bank' : 'cash');
    setInvalid(null);
  };

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (paying) return;
    setError(null);
    const wrong =
      people.length > 0 && chosen.length === 0
        ? 'people'
        : accountNeeded && !accountId
          ? 'account'
          : !date
            ? 'date'
            : null;
    setInvalid(wrong);
    if (wrong) {
      setFailedTries((n) => n + 1);
      return;
    }
    setPaying(true);
    try {
      await callErpFunction('payPayrollRun', {
        payroll_run_id: runId,
        payment_id: paymentId,
        payment_method: method,
        payment_date: date,
        ...(chosen.length ? { payslip_ids: chosen.map((p) => p.payslipId) } : {}),
        ...(accountId ? { payment_account_id: accountId } : {}),
        ...(reference.trim() ? { reference: reference.trim() } : {}),
      });
      toast.push(`Paid ${countOf(chosen.length, 'employee')} ${money(total)}`, 'success');
      onPaid();
      onClose();
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'The payment did not save.');
    } finally {
      setPaying(false);
    }
  };

  return (
    <Sheet
      open
      onClose={close}
      title={`Pay employees: ${runName}`}
      subtitle="Records the payment and posts it to the ledger. It does not send money by itself."
      footer={
        <>
          <Btn variant="quiet" disabled={paying} onClick={close}>
            Cancel
          </Btn>
          <Btn
            type="submit"
            form={FORM_ID}
            variant="primary"
            loading={paying}
            disabled={!unpaid.data}
          >
            {paying ? 'Recording…' : `Pay ${money(total)}`}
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
        {unpaid.error && !unpaid.data ? (
          <LoadFailed
            bare
            title="Could not load who is still to be paid."
            error={unpaid.error}
            onRetry={unpaid.reload}
          />
        ) : !unpaid.data ? (
          <Skeleton ariaLabel="Loading who is still to be paid" className="h-24 w-full" />
        ) : people.length === 0 ? (
          <p className={cn(chromeText.sm, 'text-ink2')}>
            Nobody is owed money. This marks the remaining payslips as paid.
          </p>
        ) : (
          <fieldset className="flex flex-col gap-2 border-0 p-0" disabled={paying}>
            <legend className={cn(chromeText.xs, 'pb-1 font-medium text-ink2')}>
              {`Who is paid now (${formatCount(chosen.length)} of ${formatCount(people.length)})`}
            </legend>
            {unpaid.data.withoutAccount.length > 0 && unpaid.data.transfers.length > 0 && (
              <Segments
                label="Choose who is paid"
                options={GROUPS}
                value={group}
                disabled={paying}
                onChange={pick}
              />
            )}
            <div className="flex max-h-64 flex-col gap-1 overflow-y-auto">
              {people.map((person) => (
                <label
                  key={person.payslipId}
                  className={cn(chromeText.sm, 'flex items-center gap-2 text-ink')}
                >
                  <input
                    type="checkbox"
                    checked={!skipped.has(person.payslipId)}
                    aria-invalid={invalid === 'people' || undefined}
                    onChange={() => {
                      setInvalid(null);
                      setSkipped((prior) => {
                        const next = new Set(prior);
                        if (!next.delete(person.payslipId)) next.add(person.payslipId);
                        return next;
                      });
                    }}
                  />
                  <span className="min-w-0 flex-1">
                    <span className="block truncate">{person.name}</span>
                    <span className={cn(chromeText.xs, 'block truncate text-ink3')}>
                      {person.account
                        ? [person.bank, person.account].filter(Boolean).join(' · ')
                        : 'No bank account'}
                    </span>
                  </span>
                  <span className="erp-num">{money(person.amount)}</span>
                </label>
              ))}
            </div>
            {invalid === 'people' && (
              <p role="alert" className={cn(chromeText.xs, 'text-bad')}>
                Choose at least one person.
              </p>
            )}
          </fieldset>
        )}
        <Field label="Paid by">
          <select
            className={cn(INPUT_CLS, 'erp-select')}
            value={method}
            disabled={paying}
            onChange={(e) => setMethod(e.target.value as PaymentMethod)}
          >
            {PAYMENT_METHOD.map((option) => (
              <option key={option.value} value={option.value}>
                {option.label}
              </option>
            ))}
          </select>
        </Field>
        <Field
          label="Paid from"
          required={accountNeeded}
          hint="The bank or cash account the money left."
          error={invalid === 'account' ? 'Choose the account the money left.' : undefined}
        >
          <PaidFromSelect
            accounts={accounts}
            value={accountId}
            required={accountNeeded}
            blank={accountNeeded ? 'Choose an account…' : 'The payroll bank account'}
            onChange={(id) => {
              setAccountId(id);
              setInvalid(null);
            }}
          />
        </Field>
        <Field
          label="Payment date"
          required
          error={invalid === 'date' ? 'Enter the day it was paid.' : undefined}
        >
          <TextInput
            type="date"
            value={date}
            required
            disabled={paying}
            onChange={(e) => setDate(e.target.value)}
          />
        </Field>
        <Field label="Payment reference" hint="The bank’s transfer number, if there is one.">
          <TextInput
            value={reference}
            maxLength={120}
            autoComplete="off"
            disabled={paying}
            onChange={(e) => setReference(e.target.value)}
          />
        </Field>
      </form>
      {prompt}
    </Sheet>
  );
}
