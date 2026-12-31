import { useEffect, useId, useMemo, useRef, useState, type FormEvent } from 'react';
import { ArrowRightIcon } from 'lucide-react';
import { Btn, chromeText, cn, Field, TextInput, useToast } from '@linearbits/sdk/ui';
import { formatMoney } from '@erp/kit/format';
import { useErpCan } from '@erp/hooks/useErpSession';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { focusFirstInvalid } from '@erp/components/ErpFormError';
import { ErpGrid, ErpStack } from '@erp/components/PageKit';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { LEDGER_CACHES } from '../lib/ledgerCaches';
import { accountCurrency, accountLabel, moneyAccounts } from '../lib/moneyAccounts';
import {
  buildTransfer,
  calculateArrival,
  changeDebitConvention,
  transferTotals,
  type TransferDraft,
  type TransferField,
  type TransferProblem,
} from '../lib/transferForm';
import { MoneyAccountSelect } from './MoneyAccountSelect';
import { Notice } from './Notice';
import { useAccounts } from './useAccounts';
import { useRetryKey } from './useRetryKey';

/** What a transfer changes, so the screens reading it refresh. */
export const TRANSFER_INVALIDATES = [
  'entity:FundTransfer:',
  'fn:getBankReconciliation:',
  'fn:getBankSignOff:',
  ...LEDGER_CACHES,
] as const;

/**
 * Moves money between two of the company's own accounts (`transferFunds`):
 * the amount that arrives, the fee the bank took on top, and, between
 * accounts of different currencies, what arrived in the other one.
 */
export function TransferForm({
  initial,
  currency,
  today,
  onCancel,
  onSaved,
}: {
  readonly initial: TransferDraft;
  /** The company's currency, for accounts without their own. */
  readonly currency: string;
  readonly today: string;
  readonly onCancel: () => void;
  readonly onSaved: () => void;
}) {
  const toast = useToast();
  const canTransfer = useErpCan()('journalentry:create');
  const retry = useRetryKey();
  const errorId = useId();
  const formRef = useRef<HTMLFormElement>(null);
  const submitting = useRef(false);
  const accounts = useAccounts();
  const [draft, setDraft] = useState(initial);
  const [includesFee, setIncludesFee] = useState(false);
  const [rate, setRate] = useState('');
  const [appliedRate, setAppliedRate] = useState('');
  const [problem, setProblem] = useState<TransferProblem | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [saved, setSaved] = useState(false);
  const dirty =
    !saved &&
    (includesFee ||
      rate !== '' ||
      (Object.keys(draft) as TransferField[]).some((key) => draft[key] !== initial[key]));
  const { guard, prompt } = useUnsavedChanges(dirty, {
    body: 'The transfer you entered has not been recorded.',
  });

  const byId = useMemo(
    () =>
      new Map(
        moneyAccounts(accounts.data?.items, 'transfer').map((a) => [String(a.id), a] as const),
      ),
    [accounts.data],
  );
  const from = byId.get(draft.from);
  const to = byId.get(draft.to);
  const currencies = {
    from: accountCurrency(from, currency),
    to: accountCurrency(to, currency),
  };
  const converts = Boolean(from && to) && currencies.from !== currencies.to;
  const totals = from && to && from !== to ? transferTotals(draft, currencies, includesFee) : null;
  const accountError = accounts.lastError ?? accounts.error;
  const blocked = !canTransfer || !accounts.data || accounts.loading || Boolean(accountError);

  useEffect(() => {
    if (problem) focusFirstInvalid(formRef.current);
  }, [problem]);

  const set = (field: TransferField) => (value: string) => {
    if (saving || draft[field] === value) return;
    const accountChanged = field === 'from' || field === 'to';
    if (accountChanged || field === 'received') {
      setRate('');
      setAppliedRate('');
    }
    const newCurrency = accountCurrency(byId.get(value), currency);
    const sourceChanged = field === 'from' && Boolean(from) && newCurrency !== currencies.from;
    const next = {
      ...draft,
      [field]: value,
      ...(accountChanged ? { received: '' } : {}),
      ...(sourceChanged ? { amount: '', fee: '' } : {}),
    };
    if (appliedRate && (field === 'amount' || (field === 'fee' && includesFee))) {
      const arrival = calculateArrival(next, currencies, includesFee, appliedRate);
      next.received = 'received' in arrival ? arrival.received : '';
    }
    setDraft(next);
    setError(null);
    setProblem(null);
  };
  const swap = () => {
    if (!from || !to || saving) return;
    setRate('');
    setAppliedRate('');
    setDraft((d) => ({
      ...d,
      from: d.to,
      to: d.from,
      ...(converts ? { amount: '', fee: '', received: '' } : {}),
    }));
    setProblem(null);
    setError(null);
  };
  const errorOf = (field: TransferField) => (problem?.field === field ? problem.error : undefined);

  const applyRate = () => {
    const result = calculateArrival(draft, currencies, includesFee, rate);
    if ('error' in result) {
      setProblem(result);
      return;
    }
    set('received')(result.received);
    setAppliedRate(rate.trim());
    setRate('');
    setProblem(null);
  };

  const reset = () => {
    setDraft(initial);
    setIncludesFee(false);
    setRate('');
    setAppliedRate('');
    setError(null);
    setProblem(null);
  };

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (saving || submitting.current || blocked || saved) return;
    if (rate.trim()) {
      setError('Apply the exchange rate or clear it before recording the transfer.');
      return;
    }
    if ((draft.from && !from) || (draft.to && !to)) {
      setProblem({
        field: draft.from && !from ? 'from' : 'to',
        error: 'Choose an available account.',
      });
      return;
    }
    const built = buildTransfer(draft, currencies, today, includesFee);
    if ('error' in built) {
      setProblem(built);
      return;
    }
    submitting.current = true;
    setSaving(true);
    setError(null);
    setProblem(null);
    try {
      await callErpFunction('transferFunds', {
        ...built.payload,
        idempotency_key: retry.keyFor(built.payload),
      });
      retry.settled();
      setSaved(true);
      for (const prefix of TRANSFER_INVALIDATES) invalidateErpResources(prefix);
      toast.push('Transfer recorded', 'success');
      onSaved();
    } catch (err) {
      setError(
        err instanceof Error && err.message ? err.message : 'Could not record the transfer.',
      );
    } finally {
      submitting.current = false;
      setSaving(false);
    }
  };

  return (
    <>
      <ErpStack
        as="form"
        tight
        ref={formRef}
        noValidate
        className="p-[var(--erp-panel-pad,0.75rem)]"
        onSubmit={(e) => void submit(e)}
        aria-describedby={error ? errorId : undefined}
      >
        {error && <Notice id={errorId}>{error}</Notice>}
        {!canTransfer && <Notice>You need permission to create journal entries.</Notice>}
        {accountError && (
          <LoadFailed what="your accounts" error={accountError} onRetry={accounts.reload} />
        )}
        <div className="flex flex-wrap gap-2">
          <Btn
            type="button"
            variant="quiet"
            className="self-start"
            disabled={!from || !to || saving}
            onClick={swap}
          >
            Swap accounts
          </Btn>
          <Btn type="button" variant="quiet" disabled={!dirty || saving} onClick={reset}>
            Reset transfer
          </Btn>
        </div>
        <ErpGrid min="13rem" fit>
          <Field label="Money leaves" required error={errorOf('from')}>
            <MoneyAccountSelect
              use="transfer"
              value={draft.from}
              empty="Choose an account"
              onChange={set('from')}
            />
          </Field>
          <Field
            label="Money goes into"
            required
            error={errorOf('to')}
            hint="To pay a company credit card, choose the card’s account."
          >
            <MoneyAccountSelect
              use="transfer"
              value={draft.to}
              empty="Choose an account"
              onChange={set('to')}
            />
          </Field>
          <Field
            label={`${includesFee ? 'Total debit' : 'Amount moved'} (${currencies.from})`}
            required
            error={errorOf('amount')}
            hint={
              includesFee
                ? 'The fee is deducted from this total.'
                : converts
                  ? undefined
                  : 'What arrives in the other account.'
            }
          >
            <TextInput
              inputMode="decimal"
              autoComplete="off"
              value={draft.amount}
              onChange={(e) => set('amount')(e.target.value)}
            />
          </Field>
          {converts && (
            <div className="flex min-w-0 items-start gap-2">
              <Field
                label={`Exchange rate (1 ${currencies.from} in ${currencies.to})`}
                hint={
                  rate.trim()
                    ? 'Click "Apply rate" or clear this field before recording the transfer.'
                    : appliedRate
                      ? `Using ${appliedRate} before fees. Edit the arrival to enter a statement amount.`
                      : 'Apply the rate to the amount before fees.'
                }
                className="min-w-0 flex-1"
              >
                <TextInput
                  inputMode="decimal"
                  value={rate}
                  disabled={saving}
                  onChange={(e) => {
                    setRate(e.target.value);
                    setProblem(null);
                  }}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter') {
                      e.preventDefault();
                      if (rate.trim()) applyRate();
                    }
                  }}
                />
              </Field>
              <Btn
                type="button"
                variant="quiet"
                className="mt-6 shrink-0"
                disabled={saving || !rate.trim()}
                onClick={applyRate}
              >
                Apply rate
              </Btn>
            </div>
          )}
          {converts && (
            <Field
              label={`Amount that arrived (${currencies.to})`}
              required
              error={errorOf('received')}
              hint="As the receiving account’s statement shows it."
            >
              <TextInput
                inputMode="decimal"
                autoComplete="off"
                value={draft.received}
                onChange={(e) => set('received')(e.target.value)}
              />
            </Field>
          )}
          <Field
            label={`Fee (${currencies.from})`}
            error={errorOf('fee')}
            hint={
              includesFee
                ? 'Included in the debit and posted as a bank charge.'
                : 'Optional. Taken on top of the amount and posted as a bank charge.'
            }
          >
            <TextInput
              inputMode="decimal"
              autoComplete="off"
              value={draft.fee}
              onChange={(e) => set('fee')(e.target.value)}
            />
          </Field>
          <Field label="Date" required error={errorOf('date')}>
            <TextInput
              type="date"
              max={today}
              value={draft.date}
              onChange={(e) => set('date')(e.target.value)}
            />
          </Field>
          <Field label="Reference" hint="Optional. The bank’s number for it.">
            <TextInput
              placeholder="TRF-20418"
              autoComplete="off"
              value={draft.reference}
              onChange={(e) => set('reference')(e.target.value)}
            />
          </Field>
          <Field label="Notes">
            <TextInput
              placeholder="Cash for the weekend float"
              autoComplete="off"
              value={draft.notes}
              onChange={(e) => set('notes')(e.target.value)}
            />
          </Field>
        </ErpGrid>
        <label className={cn(chromeText.sm, 'flex items-center gap-2 text-ink')}>
          <input
            type="checkbox"
            className="erp-check accent-[var(--eh)]"
            disabled={saving}
            checked={includesFee}
            onChange={(event) => {
              setDraft((d) => ({
                ...d,
                amount: changeDebitConvention(d, currencies.from, includesFee),
              }));
              setIncludesFee(event.target.checked);
              setProblem(null);
              setError(null);
            }}
          />
          Amount includes the fee
        </label>
        {totals && (
          <p
            className={cn(
              chromeText.sm,
              'm-0 flex flex-wrap items-center gap-1.5 rounded-[var(--radius)] border border-edge bg-panel2 px-3 py-2 text-ink2',
            )}
            role="status"
          >
            <span>
              {accountLabel(from)} goes down by{' '}
              <strong className="erp-num text-ink">
                {formatMoney(totals.leaves, currencies.from)}
              </strong>
            </span>
            <ArrowRightIcon className="size-3.5 text-ink3" aria-hidden="true" />
            <span>
              {accountLabel(to)} receives{' '}
              <strong className="erp-num text-ink">
                {formatMoney(totals.arrives, currencies.to)}
              </strong>
            </span>
            {totals.rate && (
              <span className="basis-full">
                Implied rate before fees · 1 {currencies.from} ={' '}
                {Number(totals.rate.toPrecision(6))} {currencies.to}
              </span>
            )}
          </p>
        )}
        <div className="flex justify-end gap-2 pt-1">
          <Btn variant="ghost" onClick={() => guard(onCancel)} disabled={saving}>
            Cancel
          </Btn>
          <Btn
            variant="primary"
            type="submit"
            loading={saving}
            disabled={blocked || saved || Boolean(rate.trim())}
          >
            {saving ? 'Recording…' : 'Record transfer'}
          </Btn>
        </div>
      </ErpStack>
      {prompt}
    </>
  );
}
