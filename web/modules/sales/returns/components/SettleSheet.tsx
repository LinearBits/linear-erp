import { useEffect, useId, useMemo, useRef, useState, type FormEvent, type ReactNode } from 'react';
import {
  Btn,
  chromeText,
  cn,
  DialogStepFooter,
  DialogStepTabs,
  dialogTabPanelProps,
  Field,
  INPUT_CLS,
  PillChoiceGroup,
  QuickFillChips,
  Skeleton,
  TextInput,
  useDialogTabs,
  useToast,
  type DialogStepTabItem,
} from '@linearbits/sdk/ui';
import { formatMoney } from '@erp/kit/format';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { LoadFailed } from '@erp/components/HubParts';
import { Sheet } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import {
  arrivedValue,
  outcomeHint,
  settledText,
  settleRequest,
  suggestedOutcome,
  type Outcome,
  type RequestItem,
  type ReturnSource,
  type SettledRequest,
  type SettleDraft,
  type SettleField,
} from '../lib/returnRequest';
import { RMA_OUTCOMES } from '../lib/statuses';
import { errorText } from './shared';

const METHODS = [
  { value: 'original_payment', label: 'The way it was paid' },
  { value: 'cash', label: 'Cash' },
  { value: 'card', label: 'Card' },
];

const outcomeLabel = (value: Outcome) =>
  RMA_OUTCOMES.find((option) => option.value === value)?.label ?? value;

/**
 * How a request whose goods arrived ends: a refund, store credit, a credit
 * note or a replacement, less a restocking fee. The server puts the goods in
 * stock, takes out what cannot be sold and closes the request, all at once.
 */
export function SettleSheet({
  id,
  title,
  source,
  items,
  onClose,
  onSettled,
}: {
  readonly id: string;
  readonly title: string;
  readonly source: ReturnSource;
  readonly items: readonly RequestItem[];
  readonly onClose: () => void;
  readonly onSettled: () => void;
}) {
  const toast = useToast();
  const formId = useId();
  const formRef = useRef<HTMLFormElement>(null);
  const till = Boolean(source.sale_id);
  const suggested = suggestedOutcome(source);
  const [initial] = useState<SettleDraft>(() => ({
    outcome: suggested ?? (source.outcomes.length === 1 ? (source.outcomes[0] ?? '') : ''),
    fee: source.restocking_fee_percent > 0 ? String(source.restocking_fee_percent) : '',
    method: 'original_payment',
    session: '',
    cardDone: false,
    cardReference: '',
    account: '',
    reference: '',
  }));
  const [draft, setDraft] = useState(initial);
  const [invalid, setInvalid] = useState<{ field: SettleField; error: string } | null>(null);
  const [attempt, setAttempt] = useState(0);
  const [serverError, setServerError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const tabIds = useMemo(() => ['outcome', 'payout'] as const, []);
  const tabs = useDialogTabs(tabIds, { resetKey: id });
  const { guard, prompt } = useUnsavedChanges(!busy && draft !== initial, {
    body: 'This request has not been settled.',
  });
  const refunding = draft.outcome === 'refund';
  const sessions = useErpResource(
    till && refunding ? 'entity:CashierSession:return-request-tills' : null,
    (signal) =>
      listEntities('CashierSession', {
        filter: { status: 'open' },
        sort: '-opened_at',
        size: 50,
        fields: ['id', 'session_number', 'register_id', 'register_name', 'cashier_name'],
        signal,
      }),
  );
  const accounts = useErpResource(
    !till && refunding ? 'entity:Account:refund-cash-bank' : null,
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

  useEffect(() => {
    if (attempt > 0) focusFirstInvalid(formRef.current);
  }, [attempt]);

  const set = (patch: Partial<SettleDraft>) => {
    setDraft((now) => ({ ...now, ...patch }));
    setInvalid(null);
    setServerError(null);
  };
  const errorOf = (field: SettleField) => (invalid?.field === field ? invalid.error : undefined);

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (busy) return;
    const built = settleRequest(id, till, draft, sessions.data?.items ?? []);
    if ('error' in built) {
      if (refunding) {
        tabs.setActiveTab(
          built.field === 'outcome' || built.field === 'fee' ? 'outcome' : 'payout',
        );
      }
      setInvalid(built);
      setAttempt((n) => n + 1);
      return;
    }
    setBusy(true);
    setServerError(null);
    try {
      const result = await callErpFunction<SettledRequest>('settleRmaRequest', built.payload);
      toast.push(settledText(result ?? {}), 'success');
      onSettled();
    } catch (err) {
      setServerError(errorText(err, 'The request was not settled. Try again.'));
      setAttempt((n) => n + 1);
    } finally {
      setBusy(false);
    }
  };
  const close = () => {
    if (!busy) guard(onClose);
  };
  const outcomeErr = invalid?.field === 'outcome' || invalid?.field === 'fee';
  const payoutErr = invalid?.field === 'session' || invalid?.field === 'account';
  const payoutReady = till
    ? draft.method !== 'cash' || Boolean(draft.session)
    : Boolean(draft.account);
  const stepTabItems: readonly DialogStepTabItem<'outcome' | 'payout'>[] = [
    {
      id: 'outcome',
      label: 'Outcome & Fee',
      description: outcomeErr
        ? '1 error'
        : draft.outcome
          ? `${outcomeLabel(draft.outcome)}${draft.fee ? ` · ${draft.fee}% fee` : ''}`
          : 'Required',
      status: outcomeErr ? 'error' : draft.outcome ? 'complete' : 'pending',
    },
    {
      id: 'payout',
      label: 'Payout Details',
      description: payoutErr
        ? '1 error'
        : payoutReady
          ? 'Ready'
          : till
            ? 'Till required'
            : 'Account required',
      status: payoutErr ? 'error' : payoutReady ? 'complete' : 'pending',
    },
  ];

  return (
    <>
      <Sheet
        size="lg"
        open
        onClose={close}
        title="Settle the return"
        subtitle={title}
        scrollResetKey={refunding ? tabs.activeTab : undefined}
        tabs={
          refunding ? (
            <DialogStepTabs
              idPrefix={formId}
              surface="overlay"
              aria-label="Return settlement sections"
              items={stepTabItems}
              value={tabs.activeTab}
              onChange={tabs.setActiveTab}
            />
          ) : undefined
        }
        shortcutHint={refunding ? null : undefined}
        footer={
          refunding ? (
            <DialogStepFooter
              stepIndex={tabs.stepIndex}
              stepCount={tabs.stepCount}
              nextStepLabel={tabs.nextTabId === 'payout' ? 'Payout Details' : undefined}
              onBack={tabs.goBack}
              onNext={tabs.goNext}
              onCancel={close}
              formId={formId}
              submitLabel="Settle and close"
              submitting={busy}
              allowEarlySubmit={payoutReady}
            />
          ) : (
            <>
              <Btn variant="quiet" disabled={busy} onClick={close}>
                Cancel
              </Btn>
              <Btn type="submit" form={formId} variant="primary" loading={busy}>
                Settle and close
              </Btn>
            </>
          )
        }
      >
        <form
          id={formId}
          ref={formRef}
          noValidate
          onSubmit={(event) => void submit(event)}
          className="flex flex-col gap-3"
        >
          {serverError && <ErpFormError>{serverError}</ErpFormError>}
          <p className={cn(chromeText.sm, 'text-ink2')}>
            {`At the price it was sold for, what arrived comes to ${formatMoney(arrivedValue(items), source.currency)}. Any discount on it is taken off when you settle.`}
          </p>
          <fieldset disabled={busy} className="m-0 flex min-w-0 flex-col gap-3 border-0 p-0">
            {(!refunding || tabs.activeTab === 'outcome') && (
              <div
                className="flex flex-col gap-3"
                {...(refunding ? dialogTabPanelProps(formId, 'outcome') : {})}
              >
                <fieldset className="m-0 flex flex-col gap-2 border-0 p-0">
                  <legend className={cn(chromeText.sm, 'mb-1.5 p-0 font-medium text-ink')}>
                    How does it end?
                  </legend>
                  {source.outcomes.map((outcome) => (
                    <label
                      key={outcome}
                      className="flex items-start gap-2 rounded-[var(--radius)] border border-edge p-2.5"
                    >
                      <input
                        type="radio"
                        name="outcome"
                        value={outcome}
                        className="mt-0.5 size-4 accent-[var(--accent)]"
                        checked={draft.outcome === outcome}
                        aria-invalid={errorOf('outcome') ? true : undefined}
                        onChange={() => set({ outcome })}
                      />
                      <span className="min-w-0">
                        <span className={cn(chromeText.sm, 'block font-medium text-ink')}>
                          {outcomeLabel(outcome)}
                        </span>
                        <span className={cn(chromeText.xs, 'block text-ink3')}>
                          {outcomeHint(outcome, till)}
                        </span>
                      </span>
                    </label>
                  ))}
                  {errorOf('outcome') && (
                    <p role="alert" className={cn(chromeText.xs, 'text-bad')}>
                      {errorOf('outcome')}
                    </p>
                  )}
                </fieldset>
                <div className="flex flex-col gap-1.5">
                  <Field
                    label="Restocking fee, %"
                    hint="Kept from what is given back. Leave blank for none."
                    error={errorOf('fee')}
                  >
                    <TextInput
                      placeholder="10"
                      inputMode="decimal"
                      autoComplete="off"
                      value={draft.fee}
                      onChange={(e) => set({ fee: e.target.value })}
                    />
                  </Field>
                  <QuickFillChips
                    label="Quick restocking fee"
                    activeValue={draft.fee}
                    onPick={(value) => set({ fee: value })}
                    options={[
                      { label: 'None', value: '' },
                      { label: '5%', value: '5' },
                      { label: '10%', value: '10' },
                      { label: '15%', value: '15' },
                      { label: '20%', value: '20' },
                    ]}
                  />
                </div>
              </div>
            )}
            {refunding && tabs.activeTab === 'payout' && (
              <div className="flex flex-col gap-3" {...dialogTabPanelProps(formId, 'payout')}>
                {till ? (
                  <>
                    <div className="flex flex-col gap-1.5">
                      <span className={cn(chromeText.sm, 'font-medium text-ink')}>Pay it back</span>
                      <PillChoiceGroup
                        aria-label="Pay it back"
                        value={draft.method}
                        onChange={(value) => set({ method: value })}
                        options={METHODS.map((method) => ({
                          value: method.value,
                          label: method.label,
                        }))}
                      />
                    </div>
                    <Loaded
                      what="the open tills"
                      error={sessions.error}
                      ready={Boolean(sessions.data)}
                      onRetry={sessions.reload}
                    >
                      <Field
                        label="Till the cash comes from"
                        hint={
                          sessions.data?.items.length
                            ? 'Needed when cash goes back to the customer.'
                            : 'No till is open. Open one to give cash back.'
                        }
                        error={errorOf('session')}
                      >
                        <select
                          className={cn(INPUT_CLS, 'erp-select')}
                          value={draft.session}
                          onChange={(e) => set({ session: e.target.value })}
                        >
                          <option value="">None</option>
                          {(sessions.data?.items ?? []).map((row) => (
                            <option key={String(row.id)} value={String(row.id)}>
                              {[row['register_name'], row['session_number'], row['cashier_name']]
                                .filter(Boolean)
                                .join(' · ')}
                            </option>
                          ))}
                        </select>
                      </Field>
                    </Loaded>
                    {draft.method !== 'cash' && (
                      <>
                        <label className={cn(chromeText.sm, 'flex items-start gap-2 text-ink2')}>
                          <input
                            type="checkbox"
                            className="mt-0.5 size-4 accent-[var(--accent)]"
                            checked={draft.cardDone}
                            onChange={(e) => set({ cardDone: e.target.checked })}
                          />
                          The card was already refunded on the terminal
                        </label>
                        {draft.cardDone && (
                          <Field label="Terminal receipt number">
                            <TextInput
                              placeholder="004512"
                              autoComplete="off"
                              value={draft.cardReference}
                              onChange={(e) => set({ cardReference: e.target.value })}
                            />
                          </Field>
                        )}
                      </>
                    )}
                  </>
                ) : (
                  <>
                    <Loaded
                      what="the cash and bank accounts"
                      error={accounts.error}
                      ready={Boolean(accounts.data)}
                      onRetry={accounts.reload}
                    >
                      <Field
                        label="Paid from"
                        required
                        hint="The cash or bank account the money leaves."
                        error={errorOf('account')}
                      >
                        <select
                          className={cn(INPUT_CLS, 'erp-select')}
                          value={draft.account}
                          onChange={(e) => set({ account: e.target.value })}
                        >
                          <option value="">Choose an account</option>
                          {(accounts.data?.items ?? []).map((row) => (
                            <option key={String(row.id)} value={String(row.id)}>
                              {[row['account_code'], row['account_name']]
                                .filter(Boolean)
                                .join(' · ')}
                            </option>
                          ))}
                        </select>
                      </Field>
                    </Loaded>
                    <Field label="Reference" hint="For example the bank transfer number.">
                      <TextInput
                        placeholder="TRF-20418"
                        autoComplete="off"
                        value={draft.reference}
                        onChange={(e) => set({ reference: e.target.value })}
                      />
                    </Field>
                  </>
                )}
              </div>
            )}
          </fieldset>
        </form>
      </Sheet>
      {prompt}
    </>
  );
}

function Loaded({
  what,
  error,
  ready,
  onRetry,
  children,
}: {
  readonly what: string;
  readonly error: string | null;
  readonly ready: boolean;
  readonly onRetry: () => void;
  readonly children: ReactNode;
}) {
  if (ready) return children;
  if (error)
    return <LoadFailed quiet title={`Could not load ${what}.`} error={error} onRetry={onRetry} />;
  return <Skeleton className="h-14 w-full" ariaLabel={`Loading ${what}`} />;
}
