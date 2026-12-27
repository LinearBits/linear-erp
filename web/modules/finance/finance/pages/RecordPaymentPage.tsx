import { useEffect, useId, useRef, useState, type FormEvent } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import { BanknoteIcon } from 'lucide-react';
import { Btn, Field, useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { coerceFormValue, inputValueOf } from '@erp/kit/entity';
import type { DepositDocument } from '@erp/kit/deposits';
import { callErpFunction, createEntity, getEntity } from '@erp-platform/api/client';
import { useErpCurrency } from '@erp/hooks/useErpSession';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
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
  const navigate = useNavigate();
  const errorId = useId();
  const formRef = useRef<HTMLFormElement>(null);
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
    const day = new Date(`${params.get('date') ?? ''}T12:00`);
    return {
      record: {
        paid_at: inputValueOf(
          PAID_AT,
          (Number.isNaN(day.getTime()) ? new Date() : day).toISOString(),
        ),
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
  const document = useErpResource(
    mode === 'record' && documentId ? `entity:Invoice:payment:${documentId}` : null,
    (signal) => getEntity('Invoice', documentId, signal),
  );
  const paymentCurrency = documentId
    ? String(
        document.data?.['currency'] ||
          (documentId === params.get('invoice') && params.get('currency')) ||
          '',
      )
    : companyCurrency;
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
    amount: Number(draft['amount']),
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
    setDraft((d) => ({
      ...d,
      ...(key === 'reference_id' && value !== d[key] ? { amount: '' } : {}),
      [key]: String(value),
    }));
  };

  const submit = async (event: FormEvent) => {
    event.preventDefault();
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
    const amount = Number(draft['amount']);
    if (!Number.isFinite(amount) || amount <= 0) {
      setFieldError({ key: 'amount', message: 'Enter an amount greater than zero.' });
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
      amount: coerceFormValue(AMOUNT, draft['amount'] ?? ''),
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
      setSaving(false);
    }
  };

  const submitAllocation = async (event: FormEvent) => {
    event.preventDefault();
    const invoiceId = allocDraft['invoice_id']?.trim() ?? '';
    const amountVal = Number(allocDraft['alloc_amount']);
    const hasAmount = Boolean(allocDraft['alloc_amount']?.trim());
    if (hasAmount && (!Number.isFinite(amountVal) || amountVal <= 0)) {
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
      setSaving(false);
    }
  };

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
              options={depositDocuments.length ? MODES : MODES.filter((m) => m.value !== 'deposit')}
              value={mode}
              onChange={(next) => {
                setMode(next, { push: true });
                setError(null);
                setFieldError(null);
              }}
            />
          }
        />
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
              <div className="flex justify-end gap-2 pt-1">
                <Btn variant="ghost" onClick={() => leave(back)}>
                  Cancel
                </Btn>
                <Btn variant="primary" type="submit" loading={saving}>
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
                    label={field.label}
                    required={field.required === true}
                    error={errorOf(field.key)}
                    hint={field.hint}
                  >
                    <FieldInput
                      field={field}
                      value={allocDraft[field.key] ?? ''}
                      onChange={(val) => {
                        settles(field.key);
                        setAllocDraft((prev) => ({ ...prev, [field.key]: String(val) }));
                      }}
                    />
                  </Field>
                ),
              )}
              <div className="flex justify-end gap-2 pt-1">
                <Btn variant="ghost" onClick={() => leave(erpModulePath('finance', 'receivables'))}>
                  Cancel
                </Btn>
                <Btn variant="primary" type="submit" loading={saving}>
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
