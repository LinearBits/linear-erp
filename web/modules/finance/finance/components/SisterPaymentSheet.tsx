import { useEffect, useMemo, useRef, useState, type FormEvent } from 'react';
import {
  Btn,
  chromeText,
  cn,
  DialogShortcutHint,
  DialogStepFooter,
  DialogStepTabs,
  dialogTabPanelProps,
  Field,
  INPUT_CLS,
  PillChoiceGroup,
  QuickFillChips,
  SyntaxClauseChip,
  TextArea,
  TextInput,
  useDialogTabs,
  useToast,
  type DialogStepTabItem,
} from '@linearbits/sdk/ui';
import { formatDate, formatMoney } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { LoadFailed } from '@erp/components/HubParts';
import { Sheet } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import {
  buildSisterPayment,
  PAYMENT_KINDS,
  SISTER_PAYMENT_CACHES,
  type SisterAccountChoice,
  type SisterCompany,
  type SisterPaymentChoices,
  type SisterPaymentDraft,
  type SisterPaymentField,
  type SisterPaymentKind,
  type SisterPaymentProblem,
} from '../lib/betweenCompanies';
import { MoneyAccountSelect } from './MoneyAccountSelect';
import { useAccounts } from './useAccounts';
import { moneyAccounts } from '../lib/moneyAccounts';
import { useRetryKey } from './useRetryKey';

const FORM_ID = 'sister-payment-form';

const EXPLAINS: Readonly<Record<SisterPaymentKind, string>> = {
  bill: 'The bill is paid in their books, and they owe you the amount.',
  expense: 'The expense is booked in their books, and they owe you the amount.',
  advance: 'It arrives in their account, and they owe you the amount.',
  repayment: 'It takes the amount off what you owe them.',
};

/**
 * Records money this company paid for another company of the workspace, or
 * paid back to it, in both sets of books (`recordSisterPayment`). Mount it per
 * company; closing with typed details asks first.
 */
export function SisterPaymentSheet({
  company,
  companyReady,
  currency,
  today,
  onClose,
}: {
  readonly company: SisterCompany;
  readonly companyReady: boolean;
  /** The open company's currency. */
  readonly currency: string;
  readonly today: string;
  readonly onClose: () => void;
}) {
  const toast = useToast();
  const retry = useRetryKey();
  const formRef = useRef<HTMLFormElement>(null);
  const companyId = company.company_id ?? '';
  const name = company.name ?? '';
  const [initial] = useState<SisterPaymentDraft>(() => ({
    company: companyId,
    kind: 'bill',
    account: '',
    bill: '',
    partnerAccount: '',
    currency,
    amount: '',
    date: today,
    reference: '',
    notes: '',
  }));
  const [draft, setDraft] = useState(initial);
  const [problem, setProblem] = useState<SisterPaymentProblem | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const choices = useReviewResource<SisterPaymentChoices>(
    `fn:getSisterPaymentChoices:${companyId}`,
    (signal) => callErpFunction('getSisterPaymentChoices', { company_id: companyId }, signal),
  );
  const dirty = (Object.keys(initial) as SisterPaymentField[]).some((k) => draft[k] !== initial[k]);
  const { guard, prompt } = useUnsavedChanges(dirty, {
    body: 'The payment you entered has not been recorded.',
  });
  const close = () => {
    if (!busy) guard(onClose);
  };

  useEffect(() => {
    if (problem) focusFirstInvalid(formRef.current);
  }, [problem]);

  const set = (patch: Partial<SisterPaymentDraft>) => {
    setDraft((d) => ({ ...d, ...patch }));
    setProblem((p) => (p && ('kind' in patch || p.field in patch) ? null : p));
  };
  const errorOf = (field: SisterPaymentField) =>
    problem?.field === field ? problem.error : undefined;

  const data = choices.data;
  const accounts = useAccounts();
  const accountError = accounts.lastError ?? accounts.error;
  const ready =
    companyReady &&
    !choices.loading &&
    !choices.error &&
    !choices.lastError &&
    !accounts.loading &&
    !accountError &&
    Boolean(accounts.data);
  const bill = data?.bills.find((b) => b.id === draft.bill);
  const owed = data?.owed_by_us ?? [];
  const paysIn = draft.kind === 'bill' && bill ? bill.currency : draft.currency;
  const balance =
    draft.kind === 'bill'
      ? bill?.balance
      : draft.kind === 'repayment'
        ? owed.find((b) => b.currency === paysIn)?.amount
        : undefined;
  const currencies = [
    ...new Set(
      draft.kind === 'repayment'
        ? owed.map((b) => b.currency)
        : [currency, data?.currency ?? currency],
    ),
  ];

  const chooseKind = (kind: SisterPaymentKind) =>
    set({
      kind,
      bill: '',
      partnerAccount: '',
      currency: kind === 'repayment' ? (owed[0]?.currency ?? currency) : currency,
      amount: kind === 'repayment' && owed[0] ? String(owed[0].amount) : '',
    });

  const tabIds = useMemo(() => ['payment', 'details'] as const, []);
  const tabs = useDialogTabs(tabIds, { resetKey: companyId });

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (busy || !data || !ready) return;
    if (
      draft.account &&
      !moneyAccounts(accounts.data?.items, 'transfer').some((row) => row.id === draft.account)
    ) {
      tabs.setActiveTab('payment');
      setProblem({ field: 'account', error: 'Choose an available source account.' });
      return;
    }
    const built = buildSisterPayment(draft, data, currency, today);
    setError(null);
    if ('field' in built) {
      tabs.setActiveTab(
        built.field === 'reference' || built.field === 'notes' ? 'details' : 'payment',
      );
      setProblem(built);
      return;
    }
    setProblem(null);
    setBusy(true);
    try {
      await callErpFunction('recordSisterPayment', {
        ...built.payload,
        idempotency_key: retry.keyFor(built.payload),
      });
      retry.settled();
      for (const prefix of SISTER_PAYMENT_CACHES) invalidateErpResources(prefix);
      toast.push(`Recorded in both companies’ books`, 'success');
      onClose();
    } catch (err) {
      setError(
        err instanceof Error && err.message
          ? err.message
          : 'The payment was not recorded. Try again.',
      );
    } finally {
      setBusy(false);
    }
  };

  const accountOptions = (list: readonly SisterAccountChoice[]) =>
    list.map((a) => (
      <option key={a.id} value={a.id}>
        {[a.code, a.name].filter(Boolean).join(' ')}
      </option>
    ));

  const paymentHasErr = Boolean(
    errorOf('bill') ||
    errorOf('partnerAccount') ||
    errorOf('account') ||
    errorOf('currency') ||
    errorOf('amount') ||
    errorOf('date'),
  );
  const paymentFilled =
    Boolean(draft.account) &&
    Boolean(draft.amount.trim()) &&
    Boolean(draft.date) &&
    (draft.kind === 'bill' ? Boolean(draft.bill) : Boolean(draft.partnerAccount));
  const stepTabItems: readonly DialogStepTabItem<'payment' | 'details'>[] = [
    {
      id: 'payment',
      label: 'Payment',
      description: paymentHasErr
        ? '1 error'
        : paymentFilled
          ? `${draft.amount} ${paysIn}`
          : 'Required',
      status: paymentHasErr ? 'error' : paymentFilled ? 'complete' : 'pending',
    },
    {
      id: 'details',
      label: 'Reference & Notes',
      description:
        draft.reference.trim() || draft.notes.trim()
          ? draft.reference.trim() || 'Notes set'
          : 'Optional',
      status: draft.reference.trim() || draft.notes.trim() ? 'complete' : 'optional',
    },
  ];

  return (
    <Sheet
      size="lg"
      open
      onClose={close}
      title={`Payment for ${name}`}
      subtitle="Books what you paid in your books and in theirs, at once."
      scrollResetKey={tabs.activeTab}
      tabs={
        <DialogStepTabs
          idPrefix={FORM_ID}
            surface="overlay"
          aria-label="Intercompany payment sections"
          items={stepTabItems}
          value={tabs.activeTab}
          onChange={tabs.setActiveTab}
        />
      }
      shortcutHint={null}
      footer={
        <DialogStepFooter
          stepIndex={tabs.stepIndex}
          stepCount={tabs.stepCount}
          nextStepLabel={tabs.nextTabId === 'details' ? 'Reference & Notes' : undefined}
          onBack={tabs.goBack}
          onNext={tabs.goNext}
          onCancel={close}
          leading={<DialogShortcutHint label="to record" />}
          formId={FORM_ID}
          submitLabel="Record payment"
          submittingLabel="Recording…"
          submitDisabled={!data || !ready}
          submitting={busy}
          allowEarlySubmit
        />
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
        {accountError && (
          <LoadFailed
            bare
            title="Could not refresh your accounts"
            error={accountError}
            onRetry={accounts.reload}
          />
        )}
        {!companyReady && (
          <ErpFormError>Refresh company details before recording the payment.</ErpFormError>
        )}
        {(choices.error || choices.lastError) && (
          <LoadFailed
            bare
            title={`Could not load what ${name} has open.`}
            error={choices.error || choices.lastError}
            onRetry={choices.reload}
          />
        )}
        {tabs.activeTab === 'payment' ? (
          <div className="flex flex-col gap-3" {...dialogTabPanelProps(FORM_ID, 'payment')}>
            <div className="flex flex-col gap-1">
              <span id="sister-kind-label" className={cn(chromeText.xs, 'font-medium text-ink2')}>
                What you did
              </span>
              <PillChoiceGroup
                aria-labelledby="sister-kind-label"
                value={draft.kind}
                showIndicator={false}
                onChange={(value) => chooseKind(value as SisterPaymentKind)}
                options={PAYMENT_KINDS.map((kind) => ({
                  value: kind.value,
                  label: kind.label,
                  disabled: kind.value === 'repayment' && owed.length === 0,
                }))}
              />
              <span className={cn(chromeText.xs, 'text-ink3')}>{EXPLAINS[draft.kind]}</span>
            </div>
            {draft.kind === 'bill' ? (
              <Field
                label="Their bill"
                required
                error={errorOf('bill')}
                hint={
                  data && data.bills.length === 0
                    ? 'They have no open bill you may pay.'
                    : bill
                      ? `${formatMoney(bill.balance, bill.currency)} open${bill.due_on ? `, due ${formatDate(bill.due_on)}` : ''}`
                      : undefined
                }
              >
                <select
                  className={cn(INPUT_CLS, 'erp-select')}
                  value={draft.bill}
                  onChange={(e) => {
                    const next = data?.bills.find((b) => b.id === e.target.value);
                    set({ bill: e.target.value, amount: next ? String(next.balance) : '' });
                  }}
                >
                  <option value="">{data ? 'Choose a bill' : 'Loading…'}</option>
                  {data?.bills.map((b) => (
                    <option key={b.id} value={b.id}>
                      {`${b.supplier}, ${b.number}, ${formatMoney(b.balance, b.currency)}`}
                    </option>
                  ))}
                </select>
              </Field>
            ) : (
              <Field
                label={draft.kind === 'expense' ? 'What it was for' : 'Arrives in'}
                required
                error={errorOf('partnerAccount')}
                hint={`An account of ${name}.`}
              >
                <select
                  className={cn(INPUT_CLS, 'erp-select')}
                  value={draft.partnerAccount}
                  onChange={(e) => set({ partnerAccount: e.target.value })}
                >
                  <option value="">{data ? 'Choose an account' : 'Loading…'}</option>
                  {data &&
                    accountOptions(draft.kind === 'expense' ? data.expenses : data.money_accounts)}
                </select>
              </Field>
            )}
            <Field label="Money leaves" required error={errorOf('account')}>
              <MoneyAccountSelect
                use="transfer"
                value={draft.account}
                empty="Choose an account"
                onChange={(account) => set({ account })}
              />
            </Field>
            {draft.kind !== 'bill' && currencies.length > 1 && (
              <Field label="Currency" error={errorOf('currency')}>
                <select
                  className={cn(INPUT_CLS, 'erp-select')}
                  value={draft.currency}
                  onChange={(e) => {
                    const owes = owed.find((b) => b.currency === e.target.value);
                    set({
                      currency: e.target.value,
                      amount: draft.kind === 'repayment' && owes ? String(owes.amount) : '',
                    });
                  }}
                >
                  {currencies.map((code) => (
                    <option key={code} value={code}>
                      {code}
                    </option>
                  ))}
                </select>
              </Field>
            )}
            <Field
              label={`Amount (${paysIn})`}
              required
              afterLabel={<SyntaxClauseChip>{paysIn}</SyntaxClauseChip>}
              error={errorOf('amount')}
            >
              <TextInput
                inputMode="decimal"
                autoComplete="off"
                value={draft.amount}
                onChange={(e) => set({ amount: e.target.value })}
              />
            </Field>
            {balance !== undefined && balance > 0 && (
              <div className="flex flex-wrap items-center gap-2">
                <Btn
                  type="button"
                  size="xs"
                  variant="quiet"
                  disabled={busy || draft.amount === String(balance)}
                  onClick={() => set({ amount: String(balance) })}
                >
                  Use full balance {formatMoney(balance, paysIn)}
                </Btn>
              </div>
            )}
            <Field
              label="Date"
              required
              error={errorOf('date')}
              quickFill={
                <QuickFillChips
                  label="Quick payment dates"
                  activeValue={draft.date}
                  onPick={(value) => set({ date: value })}
                  options={[0, -1, -7].map((offset) => {
                    const d = new Date(`${today}T00:00:00`);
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
                max={today}
                value={draft.date}
                onChange={(e) => set({ date: e.target.value })}
              />
            </Field>
          </div>
        ) : (
          <div className="flex flex-col gap-3" {...dialogTabPanelProps(FORM_ID, 'details')}>
            <Field label="Reference" hint="Optional. The bank’s number for it.">
              <TextInput
                placeholder="TRF-20418"
                autoComplete="off"
                maxLength={200}
                value={draft.reference}
                onChange={(e) => set({ reference: e.target.value })}
              />
            </Field>
            <Field label="Notes" hint="Both companies see the reference and the notes.">
              <TextArea
                placeholder="Their bill was due before our transfer arrived."
                rows={2}
                maxLength={2000}
                value={draft.notes}
                onChange={(e) => set({ notes: e.target.value })}
              />
            </Field>
          </div>
        )}
      </form>
      {prompt}
    </Sheet>
  );
}
