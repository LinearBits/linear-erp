import { useEffect, useId, useRef, useState, type FormEvent } from 'react';
import {
  Btn,
  chromeText,
  cn,
  DialogShortcutHint,
  Field,
  INPUT_CLS,
  QuickFillChips,
  SyntaxClauseChip,
  TextArea,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { formatMoney } from '@erp/kit/format';
import { useErpCan } from '@erp/hooks/useErpSession';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { ErpStack } from '@erp/components/PageKit';
import { RefPicker } from '@erp/components/RefPicker';
import { Segments } from '@erp/components/Segments';
import { Sheet } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import {
  buildFunding,
  cardCurrency as currencyOf,
  currencyDigits,
  EMPTY_FUNDING,
  errorText,
  fundingDirty,
  newRequestKey,
  type FundingField,
  type FundingForm,
  type FundingMode,
  type IssuedCard,
  type PaymentMethod,
} from '../lib/giftCards';
import {
  invalidateGiftCards,
  issueGiftCard,
  loadGiftCard,
  useOpenDrawers,
} from '../lib/giftCardsApi';

export type FundTarget =
  | { readonly kind: 'issue' }
  | { readonly kind: 'topup'; readonly card: ErpRecord };

/** Issue a card or top one up: paid (cash into a till, card, bank) or a manager's goodwill. */
export function FundSheet({
  target,
  currency,
  onClose,
  onIssued,
}: {
  readonly target: FundTarget;
  readonly currency: string | undefined;
  readonly onClose: () => void;
  readonly onIssued: (card: IssuedCard) => void;
}) {
  const can = useErpCan();
  const toast = useToast();
  const formId = useId();
  const formRef = useRef<HTMLElement>(null);
  const [form, setForm] = useState<FundingForm>(EMPTY_FUNDING);
  const [autoSessionId, setAutoSessionId] = useState('');
  const autoDrawerPicked = useRef(false);
  const [customerId, setCustomerId] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [invalid, setInvalid] = useState<{
    readonly field: FundingField;
    readonly error: string;
  } | null>(null);
  const [failedTries, setFailedTries] = useState(0);
  const [saving, setSaving] = useState(false);
  const submitting = useRef(false);
  const failedAttempt = useRef(false);
  const prefix = target.kind === 'issue' ? 'ui-issue' : 'ui-topup';
  // One key for this sheet while retrying identical details; editing after an error rotates it.
  const [requestKey, setRequestKey] = useState(() => newRequestKey(prefix));
  const rotateAfterFailure = () => {
    if (!failedAttempt.current) return;
    failedAttempt.current = false;
    setRequestKey(newRequestKey(prefix));
  };
  const drawersAllowed = can('cashier_sessions:view');
  const drawers = useOpenDrawers(
    form.mode === 'payment' && form.method === 'cash' && drawersAllowed,
  );
  useEffect(() => {
    const items = drawers.data?.items ?? [];
    if (drawers.data && form.sessionId && !items.some((s) => s.id === form.sessionId)) {
      autoDrawerPicked.current = false;
      setAutoSessionId('');
      setForm((current) => (current.sessionId === '' ? current : { ...current, sessionId: '' }));
      return;
    }
    if (
      form.mode !== 'payment' ||
      form.method !== 'cash' ||
      form.sessionId !== '' ||
      autoDrawerPicked.current
    )
      return;
    if (items.length === 1 && typeof items[0]?.id === 'string') {
      autoDrawerPicked.current = true;
      const id = items[0].id;
      setAutoSessionId(id);
      setForm((current) => (current.sessionId === '' ? { ...current, sessionId: id } : current));
    }
  }, [drawers.data, form.method, form.mode, form.sessionId]);
  const drawersError = drawers.error ?? drawers.lastError;
  const cardCurrency = target.kind === 'topup' ? currencyOf(target.card, currency) : currency;
  const digits = currencyDigits(cardCurrency);
  const code = target.kind === 'topup' ? String(target.card['card_number'] ?? '') : '';
  const { guard, prompt } = useUnsavedChanges(
    fundingDirty(
      autoSessionId && form.sessionId === autoSessionId ? { ...form, sessionId: '' } : form,
      customerId,
    ),
    {
      body: 'The amount and payment details you entered have not been added to a card.',
    },
  );
  const set = <K extends keyof FundingForm>(key: K, value: FundingForm[K]) => {
    setForm((current) => ({ ...current, [key]: value }));
    setError(null);
    rotateAfterFailure();
    if (invalid && (invalid.field === key || key === 'mode' || key === 'method')) setInvalid(null);
  };
  const selectCustomer = (id: string) => {
    setCustomerId(id);
    setError(null);
    rotateAfterFailure();
  };
  const fieldError = (field: FundingField) =>
    invalid?.field === field ? invalid.error : undefined;
  const close = () => guard(onClose);

  useEffect(() => {
    if (failedTries > 0) focusFirstInvalid(formRef.current);
  }, [failedTries]);

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (submitting.current) return;
    const built = buildFunding(form, digits);
    if (!built.ok) {
      setError(null);
      setInvalid({ field: built.field, error: built.error });
      setFailedTries((n) => n + 1);
      return;
    }
    setError(null);
    setInvalid(null);
    submitting.current = true;
    setSaving(true);
    try {
      if (target.kind === 'issue') {
        const card = await issueGiftCard({
          amount: built.amount,
          customerId,
          idempotencyKey: requestKey,
          fields: built.fields,
        });
        invalidateGiftCards();
        onIssued(card);
      } else {
        const balance = await loadGiftCard({
          code,
          amount: built.amount,
          requestKey,
          fields: built.fields,
        });
        invalidateGiftCards();
        toast.push(
          `Topped up. ${code} now holds ${formatMoney(balance, cardCurrency)}.`,
          'success',
        );
        onClose();
      }
    } catch (err) {
      submitting.current = false;
      failedAttempt.current = true;
      setError(
        `${errorText(err, 'Nothing was added.')} Trying again with the same details never adds value twice.`,
      );
    } finally {
      setSaving(false);
    }
  };

  return (
    <>
      <Sheet
        size="lg"
        open
        onClose={saving ? () => undefined : close}
        title={target.kind === 'issue' ? 'Issue a gift card' : `Top up ${code}`}
        subtitle="Value is added only against a payment or a manager’s goodwill reason."
        footer={
          <>
            <DialogShortcutHint
              label={target.kind === 'issue' ? 'to issue' : 'to top up'}
              className="me-auto"
            />
            <Btn variant="quiet" onClick={close} disabled={saving}>
              Cancel
            </Btn>
            <Btn variant="primary" type="submit" form={formId} loading={saving}>
              {target.kind === 'issue' ? 'Issue card' : 'Top up'}
            </Btn>
          </>
        }
      >
        <ErpStack
          as="form"
          id={formId}
          ref={formRef}
          noValidate
          onSubmit={(event) => void submit(event)}
        >
          <Field
            label={`Amount${cardCurrency ? ` (${cardCurrency})` : ''}`}
            required
            afterLabel={
              cardCurrency ? <SyntaxClauseChip>{cardCurrency}</SyntaxClauseChip> : undefined
            }
            error={fieldError('amount')}
            quickFill={
              <QuickFillChips
                label="Gift card amount presets"
                activeValue={form.amount}
                onPick={(value) => set('amount', value)}
                options={(digits === 0
                  ? ['250', '500', '1000', '2000']
                  : ['25', '50', '100', '250']
                ).map((val) => ({
                  label: val,
                  value: digits === 0 ? val : `${val}.00`,
                }))}
              />
            }
          >
            <TextInput
              inputMode="decimal"
              autoComplete="off"
              autoFocus
              value={form.amount}
              placeholder={digits === 0 ? '500' : '50.00'}
              onChange={(e) => set('amount', e.target.value)}
            />
          </Field>
          {target.kind === 'issue' && (
            <Field label="Customer" hint="Optional: whose card it is.">
              <RefPicker
                entity="Customer"
                name="customer_id"
                label="Customer"
                value={customerId}
                onChange={selectCustomer}
                placeholder="No customer"
              />
            </Field>
          )}
          <div className="flex flex-col gap-1">
            <span className={cn(chromeText.xs, 'font-medium text-ink2')}>Funded by</span>
            <Segments<FundingMode>
              label="Funded by"
              value={form.mode}
              onChange={(mode) => set('mode', mode)}
              options={[
                { value: 'payment', label: 'A payment' },
                { value: 'goodwill', label: 'Goodwill (manager)' },
              ]}
            />
          </div>
          {form.mode === 'payment' ? (
            <>
              <div className="flex flex-col gap-1">
                <span className={cn(chromeText.xs, 'font-medium text-ink2')}>Paid by</span>
                <Segments<PaymentMethod>
                  label="Paid by"
                  value={form.method}
                  onChange={(method) => set('method', method)}
                  options={[
                    { value: 'cash', label: 'Cash' },
                    { value: 'card', label: 'Card' },
                    { value: 'bank', label: 'Bank transfer' },
                  ]}
                />
              </div>
              {form.method === 'cash' ? (
                <>
                  <Field
                    label="Into the drawer of"
                    required
                    error={fieldError('sessionId')}
                    hint={
                      !drawersAllowed
                        ? 'You cannot see open tills; ask someone who can, or take a card payment.'
                        : drawers.data && drawers.data.items.length === 0
                          ? 'No till is open. Open one under Point of sale, or take a card payment.'
                          : 'Cash goes into an open till, where it is counted at close.'
                    }
                  >
                    <select
                      className={INPUT_CLS}
                      value={form.sessionId}
                      onChange={(e) => set('sessionId', e.target.value)}
                      disabled={!drawersAllowed}
                    >
                      <option value="">
                        {drawers.loading ? 'Loading open tills…' : 'Choose a till'}
                      </option>
                      {drawers.data?.items.map((s) => (
                        <option key={String(s.id)} value={String(s.id)}>
                          {[s['register_name'], s['session_number'], s['cashier_name']]
                            .filter((v) => typeof v === 'string' && v)
                            .join(' · ')}
                        </option>
                      ))}
                    </select>
                  </Field>
                  {drawersError && (
                    <LoadFailed
                      quiet
                      what="open tills"
                      error={drawersError}
                      onRetry={drawers.reload}
                    />
                  )}
                </>
              ) : (
                <Field label="Payment reference" hint="Optional: the card slip or transfer number.">
                  <TextInput
                    placeholder="TRF-20418"
                    value={form.reference}
                    autoComplete="off"
                    onChange={(e) => set('reference', e.target.value)}
                  />
                </Field>
              )}
            </>
          ) : (
            <Field
              label="Reason"
              required
              error={fieldError('reason')}
              hint="Recorded on the card’s ledger. Only a manager can give goodwill value."
            >
              <TextArea
                rows={2}
                value={form.reason}
                placeholder="Apology for a late delivery"
                onChange={(e) => set('reason', e.target.value)}
              />
            </Field>
          )}
          {error && <ErpFormError>{error}</ErpFormError>}
        </ErpStack>
      </Sheet>
      {prompt}
    </>
  );
}
