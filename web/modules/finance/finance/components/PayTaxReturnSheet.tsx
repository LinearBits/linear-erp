import { useEffect, useRef, useState, type FormEvent } from 'react';
import {
  Btn,
  chromeText,
  cn,
  DialogShortcutHint,
  Field,
  INPUT_CLS,
  QuickFillChips,
  SyntaxClauseChip,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { localIsoDay } from '@erp/kit/days';
import { currencyMinorUnits, formatMoney } from '@erp/kit/format';
import { createRetryKey } from '@erp/kit/retryKey';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCurrency } from '@erp/hooks/useErpSession';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { LoadFailed } from '@erp/components/HubParts';
import { Sheet } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { buildTaxPayment, type TaxDueRow, type TaxPaymentField } from '../lib/taxDue';

const FORM_ID = 'pay-tax-return-form';

/** Everything a tax payment changes. */
function invalidateAfterTaxPayment() {
  for (const prefix of ['entity:TaxReport:', 'entity:TaxPayment:', 'entity:JournalEntry:']) {
    invalidateErpResources(prefix);
  }
}

/**
 * Records money paid to the tax authority for a filed return, or refunded by
 * it, and posts it to the ledger (`payTaxReturn`). Mount it per return;
 * closing with typed details asks first.
 */
export function PayTaxReturnSheet({
  row,
  onClose,
}: {
  readonly row: TaxDueRow;
  readonly onClose: () => void;
}) {
  const toast = useToast();
  const currency = useErpCurrency();
  const decimals = currencyMinorUnits(currency);
  const { taxReturn, due } = row;
  const code = taxReturn.report_code ?? 'this return';
  const today = localIsoDay();
  const accounts = useErpResource('entity:Account:tax-cash-bank', (signal) =>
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
  const submittingRef = useRef(false);
  const retry = useRef(createRetryKey());
  const [initial] = useState(() => ({
    amount: due.outstanding.toFixed(decimals),
    accountId: '',
    date: today,
    reference: '',
  }));
  const [draft, setDraft] = useState(initial);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [invalid, setInvalid] = useState<{
    readonly field: TaxPaymentField;
    readonly error: string;
  } | null>(null);
  const [failedTries, setFailedTries] = useState(0);
  const dirty = (Object.keys(initial) as TaxPaymentField[]).some((k) => draft[k] !== initial[k]);
  const { guard, prompt } = useUnsavedChanges(dirty, {
    body: 'The payment you started has not been recorded.',
  });
  const close = () => {
    if (!busy) guard(onClose);
  };
  const edit = (field: TaxPaymentField) => (value: string) => {
    setDraft((d) => ({ ...d, [field]: value }));
    if (invalid?.field === field) setInvalid(null);
  };
  const errorOf = (field: TaxPaymentField) =>
    invalid?.field === field ? invalid.error : undefined;

  useEffect(() => {
    if (failedTries > 0) focusFirstInvalid(formRef.current);
  }, [failedTries]);

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (busy || submittingRef.current) return;
    const built = buildTaxPayment(taxReturn.id, due, draft, today, decimals);
    setError(null);
    if ('field' in built) {
      setInvalid(built);
      setFailedTries((n) => n + 1);
      return;
    }
    setInvalid(null);
    submittingRef.current = true;
    setBusy(true);
    const key = retry.current.keyFor(JSON.stringify(built.payload));
    try {
      await callErpFunction('payTaxReturn', { ...built.payload, idempotency_key: key });
      retry.current.settle();
      invalidateAfterTaxPayment();
      const money = formatMoney(Number(built.payload['amount']), currency);
      toast.push(due.refund ? `Recorded ${money} refunded` : `Recorded ${money} paid`, 'success');
      onClose();
    } catch (err) {
      retry.current.settle(err);
      setError(
        err instanceof Error && err.message
          ? err.message
          : 'The payment was not recorded. Try again.',
      );
    } finally {
      submittingRef.current = false;
      setBusy(false);
    }
  };

  const items = accounts.data?.items ?? [];
  return (
    <Sheet
      size="lg"
      open
      onClose={close}
      title={due.refund ? `Refund for ${code}` : `Pay ${code}`}
      subtitle={
        due.refund
          ? 'Records the money the tax authority sent back and posts it to the ledger.'
          : 'Records the money you paid the tax authority and posts it to the ledger.'
      }
      footer={
        <>
          <DialogShortcutHint label="to record" className="me-auto" />
          <Btn variant="quiet" disabled={busy} onClick={close}>
            Cancel
          </Btn>
          <Btn type="submit" form={FORM_ID} variant="primary" loading={busy}>
            {busy ? 'Recording…' : due.refund ? 'Record refund' : 'Record payment'}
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
          {due.refund
            ? 'This does not ask the tax authority for the money. Record it here when it arrives.'
            : 'This does not send any money. Pay the tax authority first, then record it here.'}
        </p>
        <Field
          label="Amount"
          required
          afterLabel={<SyntaxClauseChip>{currency}</SyntaxClauseChip>}
          hint={`${formatMoney(due.outstanding, currency)} is left on the return.`}
          error={errorOf('amount')}
          quickFill={
            <QuickFillChips
              label="Tax payment amount presets"
              activeValue={draft.amount}
              onPick={(value) => edit('amount')(value)}
              options={[
                { label: '50%', value: (due.outstanding * 0.5).toFixed(decimals) },
                { label: 'Full', value: due.outstanding.toFixed(decimals) },
              ]}
            />
          }
        >
          <TextInput
            inputMode="decimal"
            autoComplete="off"
            value={draft.amount}
            required
            onChange={(e) => edit('amount')(e.target.value)}
          />
        </Field>
        <Field
          label={due.refund ? 'Paid into' : 'Paid from'}
          required
          hint={
            due.refund
              ? 'The cash or bank account the money came into.'
              : 'The cash or bank account the money left.'
          }
          error={errorOf('accountId')}
        >
          <select
            className={cn(INPUT_CLS, 'erp-select')}
            name="payment_account_id"
            value={draft.accountId}
            required
            onChange={(e) => edit('accountId')(e.target.value)}
          >
            <option value="">
              {accounts.data
                ? items.length
                  ? 'Choose an account…'
                  : 'No active cash or bank accounts'
                : accounts.error
                  ? 'Could not load accounts'
                  : 'Loading accounts…'}
            </option>
            {items.map((a) => (
              <option key={String(a['id'])} value={String(a['id'])}>
                {[a['account_code'], a['account_name']].filter(Boolean).join(' · ')}
              </option>
            ))}
          </select>
          {accounts.error && (
            <LoadFailed
              bare
              title="Could not load accounts."
              error={accounts.error}
              onRetry={accounts.reload}
            />
          )}
        </Field>
        <Field
          label="Date"
          required
          error={errorOf('date')}
          quickFill={
            <QuickFillChips
              label="Quick payment dates"
              activeValue={draft.date}
              onPick={(value) => edit('date')(value)}
              options={[0, -1, -7].map((offset) => {
                const d = new Date();
                d.setDate(d.getDate() + offset);
                const iso = `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
                return {
                  label: offset === 0 ? 'Today' : offset === -1 ? 'Yesterday' : '7d ago',
                  value: iso,
                };
              })}
            />
          }
        >
          <TextInput
            type="date"
            value={draft.date}
            max={today}
            required
            onChange={(e) => edit('date')(e.target.value)}
          />
        </Field>
        <Field
          label="Payment reference"
          required
          hint="The tax authority’s or the bank’s number for this payment."
          error={errorOf('reference')}
        >
          <TextInput
            placeholder="TRF-20418"
            value={draft.reference}
            maxLength={120}
            autoComplete="off"
            required
            onChange={(e) => edit('reference')(e.target.value)}
          />
        </Field>
      </form>
      {prompt}
    </Sheet>
  );
}
