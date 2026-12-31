import { useEffect, useId, useRef, useState, type FormEvent } from 'react';
import {
  Btn,
  chromeText,
  cn,
  Field,
  INPUT_CLS,
  QuickFillChips,
  TextArea,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { localIsoDay } from '@erp/kit/days';
import {
  depositAmount,
  depositDocument,
  type DepositDocument,
  type OrderDeposits,
} from '@erp/kit/deposits';
import { currencyMinorUnits, formatMoney } from '@erp/kit/format';
import { createRetryKey } from '@erp/kit/retryKey';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { CashAccountSelect, useCashAccounts } from '@erp/components/CashAccountSelect';
import { invalidateAfterDeposit } from '@erp/components/DepositFields';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { Sheet } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { releasable } from '../lib/deposits';
import { errorText } from '../lib/format';

type ReleaseField = 'amount' | 'account' | 'reason' | 'date';

/**
 * Lets go of money held for an order or a quotation: refunded from a cash or
 * bank account, or kept by the company as income, for a reason.
 */
export function ReleaseDepositSheet({
  outcome,
  document,
  id,
  order,
  onClose,
}: {
  readonly outcome: 'refund' | 'keep';
  readonly document: DepositDocument;
  readonly id: string;
  readonly order: OrderDeposits;
  readonly onClose: () => void;
}) {
  const toast = useToast();
  const formId = useId();
  const keeping = outcome === 'keep';
  const cash = useCashAccounts();
  const income = useErpResource(keeping ? 'entity:Account:deposit-income' : null, (signal) =>
    listEntities('Account', {
      filter: { account_type: { $in: ['revenue', 'income'] }, is_active: true },
      sort: 'account_code',
      size: 200,
      fields: ['id', 'account_code', 'account_name'],
      signal,
    }),
  );
  const decimals = currencyMinorUnits(order.currency);
  const most = releasable(order);
  const today = localIsoDay();
  const formRef = useRef<HTMLFormElement>(null);
  const retry = useRef(createRetryKey());
  const [start] = useState({
    amount: most.toFixed(decimals),
    account: '',
    reason: '',
    date: today,
  });
  const [form, setForm] = useState(start);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [invalid, setInvalid] = useState<{ field: ReleaseField; error: string } | null>(null);
  const { guard, prompt } = useUnsavedChanges(JSON.stringify(form) !== JSON.stringify(start), {
    body: keeping ? 'The deposit has not been kept.' : 'The refund has not been recorded.',
  });
  const close = () => {
    if (!busy) guard(onClose);
  };
  const set = (key: ReleaseField) => (value: string) => {
    setForm((prev) => ({ ...prev, [key]: value }));
    if (invalid?.field === key) setInvalid(null);
  };
  const errorOf = (key: ReleaseField) => (invalid?.field === key ? invalid.error : undefined);
  useEffect(() => {
    if (invalid) focusFirstInvalid(formRef.current);
  }, [invalid]);

  const problem = (): { field: ReleaseField; error: string } | null => {
    const amount = depositAmount(form.amount, most, order.currency, decimals);
    if ('error' in amount) return { field: 'amount', error: amount.error };
    if (!form.account)
      return {
        field: 'account',
        error: keeping
          ? 'Choose the income account it goes to.'
          : 'Choose the cash or bank account the money is paid from.',
      };
    if (keeping && !form.reason.trim())
      return { field: 'reason', error: 'Say why the deposit is kept.' };
    if (!/^\d{4}-\d{2}-\d{2}$/.test(form.date)) return { field: 'date', error: 'Enter the day.' };
    if (form.date > today)
      return { field: 'date', error: 'That day is after today. Use today or an earlier day.' };
    return null;
  };

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (busy) return;
    setError(null);
    const wrong = problem();
    setInvalid(wrong);
    if (wrong) return;
    const amount = Number(form.amount.replace(/,/g, ''));
    const reason = form.reason.trim();
    const payload = {
      ...depositDocument(document, id),
      amount,
      date: form.date,
      ...(keeping ? { account_id: form.account } : { payment_account_id: form.account }),
      ...(reason ? { reason } : {}),
    };
    setBusy(true);
    try {
      const result = await callErpFunction<{ release?: { status?: string } }>(
        keeping ? 'keepOrderDeposit' : 'refundOrderDeposit',
        { ...payload, idempotency_key: retry.current.keyFor(JSON.stringify(payload)) },
      );
      retry.current.settle();
      invalidateAfterDeposit();
      const shown = formatMoney(amount, order.currency);
      toast.push(
        keeping
          ? `Kept ${shown}`
          : result.release?.status === 'pending'
            ? `Sent the ${shown} refund for approval`
            : `Refunded ${shown} to the customer`,
        'success',
      );
      onClose();
    } catch (err) {
      retry.current.settle(err);
      setError(errorText(err, 'That did not go through. Try again.'));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Sheet
      open
      onClose={close}
      title={keeping ? 'Keep the deposit' : 'Refund the deposit'}
      subtitle={[order.number, order.customer_name].filter(Boolean).join(' · ')}
      footer={
        <>
          <Btn variant="quiet" disabled={busy} onClick={close}>
            Cancel
          </Btn>
          <Btn type="submit" form={formId} variant="primary" loading={busy}>
            {keeping ? 'Keep it' : 'Record refund'}
          </Btn>
        </>
      }
    >
      <form
        ref={formRef}
        id={formId}
        noValidate
        onSubmit={(e) => void submit(e)}
        className="flex flex-col gap-3"
      >
        {error && <ErpFormError>{error}</ErpFormError>}
        <p className={cn(chromeText.sm, 'text-ink2')}>
          {keeping
            ? `${formatMoney(most, order.currency)} is held for the customer. What you keep becomes income of the company. Check the terms the customer agreed to first.`
            : `${formatMoney(most, order.currency)} is held for the customer.`}
        </p>
        <div className="flex flex-col gap-1.5">
          <Field label={`Amount (${order.currency})`} required error={errorOf('amount')}>
            <TextInput
              inputMode="decimal"
              autoComplete="off"
              name="amount"
              value={form.amount}
              onChange={(e) => set('amount')(e.target.value)}
            />
          </Field>
          {most > 0 && (
            <QuickFillChips
              label="Quick deposit amounts"
              activeValue={form.amount}
              onPick={set('amount')}
              options={[
                { label: '50%', value: (most * 0.5).toFixed(decimals) },
                { label: 'Full amount', value: most.toFixed(decimals) },
              ]}
            />
          )}
        </div>
        <Field
          label={keeping ? 'Income account' : 'Paid from'}
          required
          hint={
            keeping
              ? 'Where it shows in the profit and loss.'
              : 'The cash or bank account the money leaves.'
          }
          error={errorOf('account')}
        >
          {keeping ? (
            <select
              className={cn(INPUT_CLS, 'erp-select')}
              name="account"
              value={form.account}
              onChange={(e) => set('account')(e.target.value)}
            >
              <option value="">
                {income.data
                  ? income.data.items.length
                    ? 'Choose an account…'
                    : 'No active income accounts'
                  : income.error
                    ? "Couldn't load accounts. Close and try again."
                    : 'Loading accounts…'}
              </option>
              {(income.data?.items ?? []).map((a) => (
                <option key={String(a['id'])} value={String(a['id'])}>
                  {[a['account_code'], a['account_name']].filter(Boolean).join(' · ')}
                </option>
              ))}
            </select>
          ) : (
            <CashAccountSelect
              accounts={cash}
              name="account"
              value={form.account}
              onChange={set('account')}
            />
          )}
        </Field>
        <Field label="Date" required error={errorOf('date')}>
          <TextInput
            type="date"
            name="date"
            max={today}
            value={form.date}
            onChange={(e) => set('date')(e.target.value)}
          />
        </Field>
        <Field label="Reason" required={keeping} error={errorOf('reason')}>
          <TextArea
            placeholder="The order was canceled before work started."
            name="reason"
            rows={2}
            maxLength={500}
            value={form.reason}
            onChange={(e) => set('reason')(e.target.value)}
          />
        </Field>
      </form>
      {prompt}
    </Sheet>
  );
}
