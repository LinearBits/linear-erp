import { useEffect, useId, useMemo, useRef, useState, type FormEvent } from 'react';
import { ArrowRightIcon } from 'lucide-react';
import { Btn, chromeText, cn, Field, TextInput, useToast } from '@linearbits/sdk/ui';
import { formatMoney } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { focusFirstInvalid } from '@erp/components/ErpFormError';
import { ErpGrid, ErpStack } from '@erp/components/PageKit';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { LEDGER_CACHES } from '../lib/ledgerCaches';
import { accountCurrency, accountLabel } from '../lib/moneyAccounts';
import {
  buildTransfer,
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
  const retry = useRetryKey();
  const errorId = useId();
  const formRef = useRef<HTMLFormElement>(null);
  const accounts = useAccounts();
  const [draft, setDraft] = useState(initial);
  const [problem, setProblem] = useState<TransferProblem | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [saved, setSaved] = useState(false);
  const dirty =
    !saved && (Object.keys(draft) as TransferField[]).some((key) => draft[key] !== initial[key]);
  const { guard, prompt } = useUnsavedChanges(dirty, {
    body: 'The transfer you entered has not been recorded.',
  });

  const byId = useMemo(
    () => new Map((accounts.data?.items ?? []).map((a) => [String(a.id), a] as const)),
    [accounts.data],
  );
  const from = byId.get(draft.from);
  const to = byId.get(draft.to);
  const currencies = {
    from: accountCurrency(from, currency),
    to: accountCurrency(to, currency),
  };
  const converts = Boolean(from && to) && currencies.from !== currencies.to;
  const totals = from && to ? transferTotals(draft, currencies) : null;

  useEffect(() => {
    if (problem) focusFirstInvalid(formRef.current);
  }, [problem]);

  const set = (field: TransferField) => (value: string) => {
    setDraft((d) => ({ ...d, [field]: value }));
    setProblem((p) => (p?.field === field ? null : p));
  };
  const errorOf = (field: TransferField) => (problem?.field === field ? problem.error : undefined);

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (saving) return;
    const built = buildTransfer(draft, currencies, today);
    if ('error' in built) {
      setProblem(built);
      return;
    }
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
        {accounts.error && !accounts.data && (
          <LoadFailed what="your accounts" error={accounts.error} onRetry={accounts.reload} />
        )}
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
            label={`Amount moved (${currencies.from})`}
            required
            error={errorOf('amount')}
            hint={converts ? undefined : 'What arrives in the other account.'}
          >
            <TextInput
              inputMode="decimal"
              autoComplete="off"
              value={draft.amount}
              onChange={(e) => set('amount')(e.target.value)}
            />
          </Field>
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
            hint="Optional. Taken on top of the amount and posted as a bank charge."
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
          </p>
        )}
        <div className="flex justify-end gap-2 pt-1">
          <Btn variant="ghost" onClick={() => guard(onCancel)} disabled={saving}>
            Cancel
          </Btn>
          <Btn variant="primary" type="submit" loading={saving}>
            {saving ? 'Recording…' : 'Record transfer'}
          </Btn>
        </div>
      </ErpStack>
      {prompt}
    </>
  );
}
