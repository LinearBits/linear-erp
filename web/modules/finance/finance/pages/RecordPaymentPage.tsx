import { useEffect, useId, useRef, useState, type FormEvent } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import { BanknoteIcon } from 'lucide-react';
import { Btn, chromeText, cn, Field, useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { coerceFormValue, inputValueOf } from '@erp/kit/entity';
import { currencyMinorUnits, formatMoney } from '@erp/kit/format';
import { isIsoDay } from '@erp/kit/days';
import type { DepositDocument } from '@erp/kit/deposits';
import { callErpFunction, createEntity, getEntity } from '@erp-platform/api/client';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { FieldInput } from '@erp/components/EntityForm';
import { focusFirstInvalid } from '@erp/components/ErpFormError';
import { ErpPage, ErpPanel } from '@erp/components/ErpPage';
import { ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { RecordAutomationBar } from '@erp/components/RecordAutomationBar';
import { Segments } from '@erp/components/Segments';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import {
  accountField,
  ALLOC_AMOUNT,
  AMOUNT,
  CREDIT_NOTE_REF,
  documentField,
  INVOICE_REF,
  KINDS,
  METHOD,
  MODE_VALUES,
  MODES,
  PAID_AT,
  partyField,
  paymentAmount,
  PAYMENT_REF,
  REFERENCE,
  sameDraft,
  STATUS,
  type Draft,
  type Kind,
  type Mode,
} from '../lib/paymentForm';
import { LEDGER_CACHES } from '../lib/ledgerCaches';
import type { WithholdingField } from '../lib/withholding';
import { reconciliationReturnPath } from '../lib/links';
import { MoneyAccountSelect } from '../components/MoneyAccountSelect';
import { createPaymentAttempt } from '../lib/paymentAttempt';
import { DepositPayment, useDepositDocuments } from '../components/DepositPayment';
import { Notice } from '../components/Notice';
import { OpenDocumentSelect, openDocumentAmount } from '../components/OpenDocumentSelect';
import { PaymentWithholdingFields } from '../components/PaymentWithholdingFields';
import { usePaymentWithholding } from '../components/usePaymentWithholding';
import { useRetryKey } from '../components/useRetryKey';

/** What a payment or an allocation changes, so the screens reading it refresh. */
const PAYMENT_INVALIDATES = [
  'entity:Payment:',
  'entity:Invoice:',
  'fn:getOpenItems:',
  'fn:getARAgingReport:',
  'fn:getAPAgingReport:',
  'fn:getBankReconciliation:',
  'fn:getWithholdingReport:',
  ...LEDGER_CACHES,
] as const;

const FORM_PAD = 'p-[var(--erp-panel-pad,0.75rem)]';

/**
 * Records a customer receipt or a supplier payment. A payment needs its party,
 * or the invoice or bill it pays (the server takes the party from it); one on
 * an invoice is sent with `reference_type: invoice` so it is applied there.
 */
export default function RecordPaymentPage() {
  const toast = useToast();
  const can = useErpCan();
  const navigate = useNavigate();
  const errorId = useId();
  const formRef = useRef<HTMLFormElement>(null);
  const submitting = useRef(false);
  const retry = useRetryKey();
  const [attempt] = useState(createPaymentAttempt);
  // `?mode=&kind=&party=&invoice=&amount=` (from receivables and payables) and
  // `account`, `method`, `date`, `reference` (from a bank statement line) fill the form in.
  const [params] = useSearchParams();
  const [asked, setMode] = useQueryParam<Mode>('mode', 'record', { allowed: MODE_VALUES });
  const depositDocuments = useDepositDocuments();
  const mode = asked === 'deposit' && depositDocuments.length === 0 ? 'record' : asked;
  const [deposit, setDeposit] = useState<{ document: DepositDocument; id: string }>(() => ({
    document: params.get('quotation') ? 'quotation' : (depositDocuments[0] ?? 'order'),
    id: params.get('quotation') ?? params.get('order') ?? '',
  }));
  const [depositDirty, setDepositDirty] = useState(false);
  const [kind, setKind] = useState<Kind>(() =>
    params.get('kind') === 'disbursement' ? 'disbursement' : 'receipt',
  );
  const [initial] = useState<{ readonly record: Draft; readonly alloc: Draft }>(() => {
    const linkedKind = params.get('kind') === 'disbursement' ? 'disbursement' : 'receipt';
    const party = params.get('party') ?? '';
    const amount = Number(params.get('amount'));
    const day = params.get('date');
    return {
      record: {
        paid_at: day
          ? isIsoDay(day)
            ? `${day}T12:00`
            : ''
          : inputValueOf(PAID_AT, new Date().toISOString()),
        amount: Number.isFinite(amount) && amount > 0 ? String(amount) : '',
        payment_method: params.get('method') || 'cash',
        payment_account_id: params.get('account') ?? '',
        reference_number: params.get('reference') ?? '',
        status: 'completed',
        customer_id: linkedKind === 'receipt' ? party : '',
        supplier_id: linkedKind === 'disbursement' ? party : '',
        reference_id: params.get('invoice') ?? '',
      },
      alloc: {
        payment_id: params.get('payment') ?? '',
        credit_note_id: params.get('creditNote') ?? '',
        invoice_id: params.get('invoice') ?? '',
        alloc_amount: '',
      },
    };
  });
  const [allocDraft, setAllocDraft] = useState<Draft>(initial.alloc);
  const [draft, setDraft] = useState<Draft>(initial.record);
  const companyCurrency = useErpCurrency();
  const documentId = draft['reference_id']?.trim() ?? '';
  const target =
    mode === 'record'
      ? documentId
      : mode === 'deposit'
        ? ''
        : (allocDraft['invoice_id']?.trim() ?? '');
  const document = useReviewResource(target ? `entity:Invoice:payment:${target}` : null, (signal) =>
    getEntity('Invoice', target, signal),
  );
  const paymentCurrency = target
    ? String(
        document.data?.['currency'] ||
          (target === params.get('invoice') && params.get('currency')) ||
          '',
      )
    : companyCurrency;
  const documentError = document.lastError ?? document.error;
  const canSubmit = can(
    mode === 'allocate'
      ? 'payment:edit'
      : mode === 'credit-note'
        ? 'invoice:edit'
        : 'payment:create',
  );
  const blocked =
    !canSubmit || Boolean(target && (documentError || document.loading || !document.data));
  const rawBalance = document.data?.['balance_due'];
  const balance =
    rawBalance === null || rawBalance === undefined || rawBalance === '' ? NaN : Number(rawBalance);
  const digits = currencyMinorUnits(paymentCurrency);
  const scale = 10 ** digits;
  const amount = paymentAmount(
    (mode === 'record' ? draft['amount'] : allocDraft['alloc_amount']) ?? '',
    paymentCurrency,
  );
  const amountField = {
    ...AMOUNT,
    label: paymentCurrency ? `Amount (${paymentCurrency})` : 'Amount in document currency',
  };
  const [error, setError] = useState<string | null>(null);
  const [fieldError, setFieldError] = useState<{
    readonly key: string;
    readonly message: string;
  } | null>(null);
  const [taxError, setTaxError] = useState<{
    readonly field: WithholdingField;
    readonly error: string;
  } | null>(null);
  const [saving, setSaving] = useState(false);
  const [saved, setSaved] = useState(false);
  const dirty =
    !saved &&
    (depositDirty || !sameDraft(draft, initial.record) || !sameDraft(allocDraft, initial.alloc));
  const { guard, prompt } = useUnsavedChanges(dirty, {
    body: 'The payment details you entered have not been saved.',
  });
  const leave = (path: string) => guard(() => void navigate(path));
  const errorOf = (key: string) => (fieldError?.key === key ? fieldError.message : undefined);

  useEffect(() => {
    if (fieldError || taxError) focusFirstInvalid(formRef.current);
  }, [fieldError, taxError]);
  const party = partyField(kind);
  const doc = documentField(kind);
  const withholding = usePaymentWithholding({
    enabled: mode === 'record',
    kind,
    amount: amount ?? 0,
    currency: paymentCurrency || companyCurrency,
    documentId,
    partyId: draft[party.key]?.trim() ?? '',
  });
  const account = accountField(kind);
  const back = reconciliationReturnPath(params) ?? erpModulePath('finance', 'payments');
  const settles = (key: string) =>
    setFieldError((current) =>
      current?.key === key || (current?.key === party.key && key === 'reference_id')
        ? null
        : current,
    );
  const set = (key: string) => (value: string | boolean) => {
    settles(key);
    setError(null);
    setDraft((d) => ({
      ...d,
      ...(key === party.key && value !== d[key] && d['reference_id']
        ? { reference_id: '', amount: '' }
        : {}),
      ...(key === 'reference_id' && value !== d[key] ? { amount: '' } : {}),
      [key]: String(value),
    }));
  };

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (saving || saved || submitting.current || blocked) return;
    const partyId = draft[party.key]?.trim() ?? '';
    if (!partyId && !documentId) {
      setFieldError({
        key: party.key,
        message:
          kind === 'receipt'
            ? 'Choose the customer who paid, or the invoice the payment is for.'
            : 'Choose the supplier you paid, or the bill the payment is for.',
      });
      return;
    }
    if (!draft['paid_at'] || !Number.isFinite(Date.parse(draft['paid_at']))) {
      setFieldError({ key: 'paid_at', message: 'Choose the payment date and time.' });
      return;
    }
    if (amount === null) {
      setFieldError({
        key: 'amount',
        message: 'Enter a positive amount in whole currency units or valid fractions.',
      });
      return;
    }
    if (withholding.error) {
      setError('Refresh the withholding calculation before recording this payment.');
      return;
    }
    if (withholding.pending) {
      setError('The tax to deduct is still being worked out. Try again in a moment.');
      return;
    }
    if ('field' in withholding.payload) {
      setTaxError(withholding.payload);
      return;
    }
    setTaxError(null);
    const payload: Record<string, unknown> = {
      payment_type: kind,
      paid_at: coerceFormValue(PAID_AT, draft['paid_at'] ?? ''),
      amount,
      payment_method: draft['payment_method'],
      status: draft['status'],
      ...(draft['payment_account_id'] ? { payment_account_id: draft['payment_account_id'] } : {}),
      ...(draft['reference_number']?.trim()
        ? { reference_number: draft['reference_number'].trim() }
        : {}),
      ...(paymentCurrency ? { currency: paymentCurrency } : {}),
      ...(partyId ? { [party.key]: partyId } : {}),
      ...(documentId ? { reference_id: documentId, reference_type: 'invoice' } : {}),
      ...withholding.payload.payload,
    };
    submitting.current = true;
    setSaving(true);
    setError(null);
    setFieldError(null);
    try {
      const sent = attempt.payload(payload);
      const payment = await createEntity('Payment', sent, attempt.headerKey(sent));
      attempt.settle();
      setSaved(true);
      for (const prefix of PAYMENT_INVALIDATES) invalidateErpResources(prefix);
      // A supplier payment saved completed that an approval chain covers is kept pending for it.
      toast.push(
        payment['status'] !== 'pending'
          ? 'Payment recorded'
          : payload['status'] === 'completed'
            ? 'Payment sent for approval'
            : 'Payment saved as pending',
        'success',
      );
      void navigate(back);
    } catch (err) {
      attempt.settle(err);
      setError(err instanceof Error && err.message ? err.message : 'Could not record the payment.');
    } finally {
      submitting.current = false;
      setSaving(false);
    }
  };

  const submitAllocation = async (event: FormEvent) => {
    event.preventDefault();
    if (saving || saved || submitting.current || blocked) return;
    const invoiceId = allocDraft['invoice_id']?.trim() ?? '';
    const amountVal = amount;
    const hasAmount = Boolean(allocDraft['alloc_amount']?.trim());
    if (hasAmount && amountVal === null) {
      setFieldError({
        key: 'alloc_amount',
        message: 'Enter a positive amount or leave it blank to apply the open balance.',
      });
      return;
    }
    const firstKey = mode === 'allocate' ? 'payment_id' : 'credit_note_id';
    if (!allocDraft[firstKey]?.trim() || !invoiceId) {
      setFieldError({
        key: allocDraft[firstKey]?.trim() ? 'invoice_id' : firstKey,
        message:
          mode === 'allocate'
            ? 'Select both a payment and the invoice to allocate it to.'
            : 'Select both a credit note and the target invoice.',
      });
      return;
    }
    submitting.current = true;
    setSaving(true);
    setError(null);
    setFieldError(null);
    try {
      if (mode === 'allocate') {
        const paymentId = allocDraft['payment_id']?.trim() ?? '';
        await callErpFunction('allocatePayment', {
          payment_id: paymentId,
          invoice_id: invoiceId,
          ...(hasAmount ? { amount: amountVal } : {}),
          idempotency_key: retry.keyFor(['allocate', paymentId, invoiceId, hasAmount && amountVal]),
        });
        toast.push('Payment allocated to invoice', 'success');
      } else {
        const creditNoteId = allocDraft['credit_note_id']?.trim() ?? '';
        await callErpFunction('applyCreditNote', {
          credit_note_id: creditNoteId,
          invoice_id: invoiceId,
          ...(hasAmount ? { amount: amountVal } : {}),
          idempotency_key: retry.keyFor([
            'credit',
            creditNoteId,
            invoiceId,
            hasAmount && amountVal,
          ]),
        });
        toast.push('Credit note applied to invoice', 'success');
      }
      retry.settled();
      setSaved(true);
      for (const prefix of PAYMENT_INVALIDATES) invalidateErpResources(prefix);
      void navigate(erpModulePath('finance', 'receivables'));
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'Allocation failed.');
    } finally {
      submitting.current = false;
      setSaving(false);
    }
  };

  const balanceMinor = Math.round(balance * scale);
  const remainder = amount === null ? null : balanceMinor - Math.round(amount * scale);
  const fillAmount = (minor: number) => {
    const value = (minor / scale).toFixed(digits);
    if (mode === 'record') set('amount')(value);
    else {
      settles('alloc_amount');
      setAllocDraft((current) => ({ ...current, alloc_amount: value }));
    }
  };
  const balancePreview = target &&
    paymentCurrency &&
    !blocked &&
    Number.isSafeInteger(balanceMinor) &&
    balanceMinor >= 0 && (
      <div className={cn(chromeText.sm, 'flex flex-wrap items-center gap-2 text-ink2')}>
        <span role="status">
          Open balance {formatMoney(balance, paymentCurrency)}
          {remainder !== null &&
            (remainder < 0
              ? ` · Above balance by ${formatMoney(-remainder / scale, paymentCurrency)}`
              : ` · Remaining after payment ${formatMoney(remainder / scale, paymentCurrency)}`)}
        </span>
        {balanceMinor > 0 && (
          <Btn
            type="button"
            size="sm"
            variant="quiet"
            disabled={saving}
            onClick={() => fillAmount(balanceMinor)}
          >
            Use full balance
          </Btn>
        )}
        {balanceMinor > 1 && (
          <Btn
            type="button"
            size="sm"
            variant="quiet"
            disabled={saving}
            onClick={() => fillAmount(Math.round(balanceMinor / 2))}
          >
            Use half
          </Btn>
        )}
      </div>
    );

  return (
    <ErpPage
      size="default"
      icon={BanknoteIcon}
      eyebrow="Finance"
      title="Payments & allocations"
      description="Record a new receipt or supplier disbursement, take a deposit on an order, allocate an unapplied payment to an invoice, or apply a credit note."
      actions={<RecordAutomationBar entity="Payment" />}
    >
      <ErpStack>
        <ErpToolbar
          label="Payment operations"
          start={
            <Segments<Mode>
              label="Payment operation"
              options={MODES.filter((m) =>
                m.value === 'deposit'
                  ? depositDocuments.length > 0
                  : m.value === 'allocate'
                    ? can('payment:edit')
                    : m.value === 'credit-note'
                      ? can('invoice:edit')
                      : true,
              )}
              value={mode}
              onChange={(next) => {
                if (saving) return;
                setMode(next, { push: true });
                setError(null);
                setFieldError(null);
              }}
            />
          }
        />
        {!canSubmit && <Notice>You need permission for this payment operation.</Notice>}
        {documentError && (
          <Notice>
            {documentError}{' '}
            <Btn size="sm" variant="quiet" onClick={document.reload}>
              Retry
            </Btn>
          </Notice>
        )}
        {mode === 'deposit' ? (
          <DepositPayment
            documents={depositDocuments}
            document={deposit.document}
            id={deposit.id}
            accountId={params.get('account') ?? ''}
            reference={params.get('reference') ?? ''}
            onDocument={(document) => setDeposit({ document, id: '' })}
            onPick={(id) => setDeposit((current) => ({ ...current, id }))}
            onDirty={setDepositDirty}
            onCancel={() => leave(back)}
            onTaken={() => {
              setSaved(true);
              void navigate(back);
            }}
          />
        ) : mode === 'record' ? (
          <ErpPanel className="max-w-xl">
            <ErpStack
              as="form"
              tight
              ref={formRef}
              className={FORM_PAD}
              onSubmit={(e) => void submit(e)}
              aria-describedby={error ? errorId : undefined}
            >
              <Segments
                label="Payment type"
                options={KINDS}
                value={kind}
                onChange={(next) => {
                  if (saving) return;
                  setKind(next);
                  setFieldError(null);
                  setDraft((d) => ({
                    ...d,
                    reference_id: '',
                    payment_account_id: '',
                    ...(d['reference_id'] ? { amount: '' } : {}),
                  }));
                }}
              />
              {error && <Notice id={errorId}>{error}</Notice>}
              {[party, doc, PAID_AT, amountField, METHOD, account, REFERENCE, STATUS].map(
                (field) => (
                  <Field
                    key={field.key}
                    label={field.label}
                    required={field.required === true}
                    error={errorOf(field.key)}
                    hint={field.hint}
                  >
                    {field === doc ? (
                      <OpenDocumentSelect
                        side={kind === 'receipt' ? 'receivable' : 'payable'}
                        partyId={draft[party.key]?.trim() ?? ''}
                        value={documentId}
                        fallbackLabel={String(document.data?.['invoice_number'] ?? '')}
                        onChange={(id, item) => {
                          settles('reference_id');
                          setDraft((d) => ({
                            ...d,
                            reference_id: id,
                            amount: item ? String(openDocumentAmount(item).amount) : '',
                          }));
                        }}
                      />
                    ) : field === account ? (
                      <MoneyAccountSelect
                        use={kind}
                        value={draft['payment_account_id'] ?? ''}
                        empty="The usual account for this method"
                        onChange={set('payment_account_id')}
                      />
                    ) : (
                      <FieldInput
                        field={field}
                        value={draft[field.key] ?? ''}
                        onChange={set(field.key)}
                      />
                    )}
                  </Field>
                ),
              )}
              <PaymentWithholdingFields
                kind={kind}
                currency={paymentCurrency || companyCurrency}
                state={withholding}
                invalid={taxError}
              />
              {balancePreview}
              <Btn
                type="button"
                size="sm"
                variant="quiet"
                className="self-start"
                disabled={saving}
                onClick={() => set('paid_at')(inputValueOf(PAID_AT, new Date().toISOString()))}
              >
                Use current time
              </Btn>
              <div className="flex justify-end gap-2 pt-1">
                <Btn variant="ghost" onClick={() => leave(back)} disabled={saving}>
                  Cancel
                </Btn>
                <Btn variant="primary" type="submit" loading={saving} disabled={blocked || saved}>
                  {saving ? 'Recording…' : 'Record payment'}
                </Btn>
              </div>
            </ErpStack>
          </ErpPanel>
        ) : (
          <ErpPanel className="max-w-xl">
            <ErpStack
              as="form"
              tight
              ref={formRef}
              className={FORM_PAD}
              onSubmit={(e) => void submitAllocation(e)}
              aria-describedby={error ? errorId : undefined}
            >
              {error && <Notice id={errorId}>{error}</Notice>}
              {[mode === 'allocate' ? PAYMENT_REF : CREDIT_NOTE_REF, INVOICE_REF, ALLOC_AMOUNT].map(
                (field) => (
                  <Field
                    key={field.key}
                    label={
                      field === ALLOC_AMOUNT && paymentCurrency
                        ? `Amount (${paymentCurrency})`
                        : field.label
                    }
                    required={field.required === true}
                    error={errorOf(field.key)}
                    hint={field.hint}
                  >
                    <FieldInput
                      field={field}
                      value={allocDraft[field.key] ?? ''}
                      onChange={(val) => {
                        settles(field.key);
                        setAllocDraft((prev) => ({
                          ...prev,
                          ...(field === INVOICE_REF && prev[field.key] !== val
                            ? { alloc_amount: '' }
                            : {}),
                          [field.key]: String(val),
                        }));
                      }}
                    />
                  </Field>
                ),
              )}
              {balancePreview}
              <div className="flex justify-end gap-2 pt-1">
                <Btn
                  variant="ghost"
                  disabled={saving}
                  onClick={() => leave(erpModulePath('finance', 'receivables'))}
                >
                  Cancel
                </Btn>
                <Btn variant="primary" type="submit" loading={saving} disabled={blocked || saved}>
                  {saving
                    ? 'Applying…'
                    : mode === 'allocate'
                      ? 'Allocate payment'
                      : 'Apply credit note'}
                </Btn>
              </div>
            </ErpStack>
          </ErpPanel>
        )}
      </ErpStack>
      {prompt}
    </ErpPage>
  );
}
