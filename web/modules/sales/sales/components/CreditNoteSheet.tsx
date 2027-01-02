import { useEffect, useId, useMemo, useRef, useState, type FormEvent } from 'react';
import {
  Btn,
  chromeText,
  cn,
  DialogStepFooter,
  DialogStepTabs,
  dialogTabPanelProps,
  Field,
  Skeleton,
  TextArea,
  TextInput,
  useDialogTabs,
  useToast,
  type DialogStepTabItem,
} from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { currencyMinorUnits, formatMinorUnits, formatMoney, formatQuantity } from '@erp/kit/format';
import { NO_PICKS } from '@erp/kit/trackingPicks';
import { callErpFunction } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { LoadFailed } from '@erp/components/HubParts';
import { TrackingPicker } from '@erp/components/SellableTracking';
import { Sheet } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import {
  checkCreditDraft,
  minorInput,
  creditNoteRequest,
  creditOutcome,
  emptyCreditDraft,
  fullCreditDraft,
  issuedCreditText,
  leftNet,
  MAX_REASON,
  quantityInput,
  returnable,
  returnedUnits,
  withQuantity,
  type CreditNotePreview,
  type CreditableLine,
  type CreditDraftLine,
  type CreditLineError,
  type IssuedCreditNote,
} from '../lib/creditNote';
import { num, text } from '../lib/documents';
import { errorText } from '../lib/format';

function useEditedCreditPreview(id: string, request: string) {
  const [settled, setSettled] = useState('');
  useEffect(() => {
    const timer = setTimeout(() => setSettled(request), 180);
    return () => clearTimeout(timer);
  }, [request]);
  const key = request && request === settled ? `sales:credit-preview:${id}:${request}` : null;
  return useErpResource(key, (signal) =>
    callErpFunction<CreditNotePreview>('previewCreditNote', JSON.parse(request), signal),
  );
}

/**
 * "Issue credit note" on a sales invoice: each line prefilled with what is
 * left to credit, to lower by quantity or amount, a reason, and where the
 * credit will go. The server prices, numbers, posts and applies the note, or
 * keeps it as a draft for somebody else to issue.
 */
export function CreditNoteSheet({
  invoice,
  currency: companyCurrency,
  onClose,
  onIssued,
}: {
  readonly invoice: ErpRecord;
  readonly currency: string | undefined;
  readonly onClose: () => void;
  readonly onIssued: (result: IssuedCreditNote) => void;
}) {
  const id = typeof invoice.id === 'string' ? invoice.id : '';
  const number = text(invoice['invoice_number']) || 'this invoice';
  const currency = text(invoice['currency']) || companyCurrency;
  const digits = currencyMinorUnits(currency);
  const minor = (value: number) => formatMinorUnits(value, currency);
  const toast = useToast();
  const formId = useId();
  const formRef = useRef<HTMLFormElement>(null);
  const notes = useErpResource(id ? `sales:credit-notes-of:${id}` : null, (signal) =>
    callErpFunction<CreditNotePreview>('previewCreditNote', { invoice_id: id }, signal),
  );
  const lines = notes.data?.lines;
  const [edited, setEdited] = useState<readonly CreditDraftLine[] | null>(null);
  const [reason, setReason] = useState('');
  const [attempt, setAttempt] = useState(0);
  const [serverError, setServerError] = useState<string | null>(null);
  const [saving, setSaving] = useState<'draft' | 'issue' | null>(null);
  const busy = saving !== null;
  const { guard, prompt } = useUnsavedChanges(!busy && (edited !== null || reason.trim() !== ''), {
    body: 'The credit note has not been issued.',
  });

  const draft = edited ?? (lines ? fullCreditDraft(lines, digits) : []);
  const check = lines ? checkCreditDraft(lines, draft, reason, digits, minor) : null;
  const request =
    edited && check?.planned.length && !Object.keys(check.lineErrors).length
      ? JSON.stringify(creditNoteRequest(id, '', check.planned, digits))
      : '';
  const preview = useEditedCreditPreview(id, request);
  const current = edited ? preview.data : notes.data;
  const estimate = notes.data?.estimate;
  const nothingLeft =
    !!lines && (lines.every((l) => leftNet(l) <= 0) || estimate?.leftToCredit === 0);

  useEffect(() => {
    if (attempt > 0) focusFirstInvalid(formRef.current);
  }, [attempt]);

  const setLine = (index: number, next: CreditDraftLine) => {
    setEdited(draft.map((line, i) => (i === index ? next : line)));
    setServerError(null);
  };

  const tabIds = useMemo(() => ['lines', 'summary'] as const, []);
  const tabs = useDialogTabs(tabIds, { resetKey: String(invoice.id ?? number) });
  const save = async (asDraft: boolean) => {
    if (!check || busy) return;
    const hasLineErr = Object.keys(check.lineErrors).length > 0;
    if (check.reasonError || check.formError || hasLineErr) {
      if (hasLineErr) tabs.setActiveTab('lines');
      else if (check.reasonError) tabs.setActiveTab('summary');
      setAttempt((n) => n + 1);
      return;
    }
    if (!current || preview.error) return;
    setSaving(asDraft ? 'draft' : 'issue');
    setServerError(null);
    try {
      const result =
        (await callErpFunction<IssuedCreditNote | null>(
          'issueCreditNote',
          creditNoteRequest(
            id,
            reason,
            check.planned.map((line) => {
              const suggested = current.lines[line.line]?.defaultAmount;
              return line.amount === undefined && suggested !== undefined
                ? { ...line, amount: suggested }
                : line;
            }),
            digits,
            asDraft,
          ),
        )) ?? {};
      toast.push(
        asDraft
          ? 'Draft credit note saved. It credits nothing until it is issued.'
          : issuedCreditText(result, (value) => formatMoney(value, currency)),
        'success',
      );
      onIssued(result);
    } catch (err) {
      setServerError(
        errorText(
          err,
          asDraft
            ? 'The credit note was not saved. Try again.'
            : 'The credit note was not issued. Try again.',
        ),
      );
      setAttempt((n) => n + 1);
    } finally {
      setSaving(null);
    }
  };

  const submit = (event: FormEvent) => {
    event.preventDefault();
    void save(false);
  };

  const close = () => {
    if (!busy) guard(onClose);
  };
  const shown = attempt > 0;
  const cannotSave = !lines || nothingLeft || (!!request && (!current || !!preview.error));
  const creditedLines = lines
    ? lines.filter((line) => Number(draft[line.index]?.quantity ?? 0) > 0).length
    : 0;
  const lineErrCount = check ? Object.keys(check.lineErrors).length : 0;
  const reasonErr = shown && Boolean(check?.reasonError);
  const showTabs = Boolean(lines && check && estimate && !nothingLeft && !notes.error);
  const stepTabItems: readonly DialogStepTabItem<'lines' | 'summary'>[] = [
    {
      id: 'lines',
      label: 'Lines',
      description:
        lineErrCount > 0
          ? `${lineErrCount} ${lineErrCount === 1 ? 'error' : 'errors'}`
          : creditedLines > 0
            ? `${creditedLines} of ${lines?.length ?? 0} selected`
            : 'Choose lines',
      status: lineErrCount > 0 ? 'error' : creditedLines > 0 ? 'complete' : 'pending',
    },
    {
      id: 'summary',
      label: 'Reason & Summary',
      description: reasonErr
        ? '1 error'
        : reason.trim()
          ? current
            ? minor(current.estimate.total)
            : 'Ready'
          : 'Reason required',
      status: reasonErr ? 'error' : reason.trim() ? 'complete' : 'pending',
    },
  ];

  return (
    <>
      <Sheet
        size="lg"
        open
        onClose={close}
        title="Issue credit note"
        subtitle={[`Invoice ${number}`, text(invoice['customer_name'])].filter(Boolean).join(' · ')}
        scrollResetKey={showTabs ? tabs.activeTab : undefined}
        tabs={
          showTabs ? (
            <DialogStepTabs
              idPrefix={formId}
              surface="overlay"
              aria-label="Credit note sections"
              items={stepTabItems}
              value={tabs.activeTab}
              onChange={tabs.setActiveTab}
            />
          ) : undefined
        }
        shortcutHint={showTabs ? null : undefined}
        footer={
          showTabs ? (
            <DialogStepFooter
              stepIndex={tabs.stepIndex}
              stepCount={tabs.stepCount}
              nextStepLabel={tabs.nextTabId === 'summary' ? 'Reason & Summary' : undefined}
              onBack={tabs.goBack}
              onNext={tabs.goNext}
              onCancel={close}
              leading={
                <Btn
                  size="sm"
                  variant="ghost"
                  loading={saving === 'draft'}
                  disabled={cannotSave || saving === 'issue'}
                  onClick={() => void save(true)}
                >
                  Save as draft
                </Btn>
              }
              formId={formId}
              submitLabel="Issue credit note"
              submitDisabled={cannotSave || saving === 'draft'}
              submitting={saving === 'issue'}
              allowEarlySubmit={!cannotSave && saving !== 'draft'}
            />
          ) : (
            <>
              <Btn variant="quiet" disabled={busy} onClick={close}>
                Cancel
              </Btn>
              <Btn
                loading={saving === 'draft'}
                disabled={cannotSave || saving === 'issue'}
                onClick={() => void save(true)}
              >
                Save as draft
              </Btn>
              <Btn
                type="submit"
                form={formId}
                variant="primary"
                loading={saving === 'issue'}
                disabled={cannotSave || saving === 'draft'}
              >
                Issue credit note
              </Btn>
            </>
          )
        }
      >
        {notes.error ? (
          <LoadFailed
            title="Could not load the credit notes already issued for this invoice."
            error={notes.error}
            onRetry={notes.reload}
          />
        ) : !lines || !check || !estimate ? (
          <div role="status" aria-label="Loading the invoice lines" className="flex flex-col gap-2">
            <Skeleton className="h-20 w-full" />
            <Skeleton className="h-20 w-full" />
          </div>
        ) : (
          <form
            id={formId}
            ref={formRef}
            noValidate
            onSubmit={submit}
            className="flex flex-col gap-3"
          >
            {serverError && <ErpFormError>{serverError}</ErpFormError>}
            {shown && check.formError && <ErpFormError>{check.formError}</ErpFormError>}
            <p className={cn(chromeText.sm, 'text-ink2')}>
              {`Invoiced ${formatMoney(num(invoice['total']), currency)}`}
              {estimate.creditedBefore > 0 &&
                ` · credited before ${minor(estimate.creditedBefore)}`}
              {` · left to credit ${minor(estimate.leftToCredit)}`}
            </p>
            {nothingLeft ? (
              <p className={cn(chromeText.sm, 'text-ink')}>
                {`Everything on ${number} is already credited.`}
              </p>
            ) : tabs.activeTab === 'lines' ? (
              <div className="flex flex-col gap-3" {...dialogTabPanelProps(formId, 'lines')}>
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <p className={cn(chromeText.xs, 'text-ink3')}>
                    Lower a quantity to credit part of a line, or the amount to lower its price.
                  </p>
                  <div className="flex gap-1">
                    <Btn variant="quiet" onClick={() => setEdited(fullCreditDraft(lines, digits))}>
                      Credit all
                    </Btn>
                    <Btn variant="quiet" onClick={() => setEdited(emptyCreditDraft(lines))}>
                      Clear
                    </Btn>
                  </div>
                </div>
                <ul aria-label="Lines to credit" className="flex flex-col gap-2">
                  {lines.map((line) => (
                    <CreditLineRow
                      key={line.index}
                      line={line}
                      entry={
                        draft[line.index] ?? {
                          quantity: '0',
                          amount: '',
                          restock: false,
                        }
                      }
                      error={check.lineErrors[line.index]}
                      suggestion={current?.lines[line.index]?.defaultAmount}
                      digits={digits}
                      money={(value) => formatMoney(value, currency)}
                      minor={minor}
                      onChange={(next) => setLine(line.index, next)}
                    />
                  ))}
                </ul>
              </div>
            ) : (
              <div className="flex flex-col gap-3" {...dialogTabPanelProps(formId, 'summary')}>
                <Field
                  label="Reason"
                  hint="Printed on the credit note."
                  required
                  error={shown ? (check.reasonError ?? undefined) : undefined}
                >
                  <TextArea
                    rows={2}
                    maxLength={MAX_REASON}
                    value={reason}
                    placeholder="For example: two items arrived damaged"
                    onChange={(e) => {
                      setReason(e.target.value);
                      setServerError(null);
                    }}
                  />
                </Field>
                {request && preview.error ? (
                  <LoadFailed
                    title="Could not update the credit preview."
                    error={preview.error}
                    onRetry={preview.reload}
                  />
                ) : current ? (
                  <CreditTotals
                    invoice={invoice}
                    number={number}
                    lines={current.estimate.lines}
                    discount={current.estimate.discount}
                    total={current.estimate.total}
                    digits={digits}
                    minor={minor}
                  />
                ) : request ? (
                  <p role="status">Updating credit preview…</p>
                ) : null}
              </div>
            )}
          </form>
        )}
      </Sheet>
      {prompt}
    </>
  );
}

function CreditLineRow({
  line,
  entry,
  error,
  suggestion,
  digits,
  money,
  minor,
  onChange,
}: {
  readonly line: CreditableLine;
  readonly entry: CreditDraftLine;
  readonly error: CreditLineError | undefined;
  readonly suggestion: number | undefined;
  readonly digits: number;
  readonly money: (value: number) => string;
  readonly minor: (value: number) => string;
  readonly onChange: (next: CreditDraftLine) => void;
}) {
  const left = leftNet(line);
  const credited = Number(entry.quantity) > 0;
  const units = credited && entry.restock ? returnable(line) : null;
  return (
    <li className="rounded-[var(--radius)] border border-edge p-2.5">
      <div className="flex items-baseline justify-between gap-2">
        <div className="min-w-0">
          <p className={cn(chromeText.sm, 'truncate font-medium text-ink')}>{line.name}</p>
          {line.detail && <p className={cn(chromeText.xs, 'truncate text-ink3')}>{line.detail}</p>}
        </div>
        <p className={cn(chromeText.xs, 'shrink-0 text-ink2 tabular-nums')}>
          {`${formatQuantity(line.quantity)} × ${money(line.unitPrice)} · ${minor(line.net)}`}
        </p>
      </div>
      {line.creditedNet > 0 && (
        <p className={cn(chromeText.xs, 'text-ink3')}>
          {`Credited before: ${minor(line.creditedNet)}`}
        </p>
      )}
      {left <= 0 ? (
        <p className={cn(chromeText.xs, 'mt-1 font-medium text-ink2')}>Fully credited</p>
      ) : (
        <div className="mt-2 grid grid-cols-2 gap-2 sm:grid-cols-[1fr_1fr_auto] sm:items-start">
          <Field
            dense
            label="Quantity"
            hint={`Up to ${quantityInput(line.creditableQty)}`}
            error={error?.quantity}
          >
            <TextInput
              inputMode="decimal"
              autoComplete="off"
              aria-label={`Quantity to credit, ${line.name}`}
              value={entry.quantity}
              onChange={(e) => onChange(withQuantity(entry, e.target.value))}
            />
          </Field>
          <Field
            dense
            label="Amount before tax"
            hint={`Up to ${minor(left)}`}
            error={error?.amount}
          >
            <TextInput
              inputMode="decimal"
              autoComplete="off"
              aria-label={`Amount before tax to credit, ${line.name}`}
              value={
                entry.automatic && suggestion !== undefined
                  ? minorInput(suggestion, digits)
                  : entry.amount
              }
              disabled={!credited}
              onChange={(e) => onChange({ ...entry, amount: e.target.value, automatic: false })}
            />
          </Field>
          {line.isProduct && (
            <label
              className={cn(
                chromeText.sm,
                'col-span-2 flex items-center gap-1.5 text-ink2 sm:col-span-1 sm:mt-6',
              )}
            >
              <input
                type="checkbox"
                aria-label={`Put back in stock, ${line.name}`}
                checked={entry.restock}
                disabled={!credited}
                onChange={(e) => onChange({ ...entry, restock: e.target.checked })}
              />
              Put back in stock
            </label>
          )}
        </div>
      )}
      {units && (
        <TrackingPicker
          name={line.name}
          options={units}
          quantity={Number(entry.quantity)}
          picks={entry.picks ?? NO_PICKS}
          chosen={returnedUnits(units, entry)}
          error={error?.units}
          onChange={(picks) => onChange({ ...entry, picks })}
        />
      )}
    </li>
  );
}

function CreditTotals({
  invoice,
  number,
  lines,
  discount,
  total,
  digits,
  minor,
}: {
  readonly invoice: ErpRecord;
  readonly number: string;
  readonly lines: number;
  readonly discount: number;
  readonly total: number;
  readonly digits: number;
  readonly minor: (value: number) => string;
}) {
  const { offInvoice, toCustomer } = creditOutcome(invoice, total, digits);
  const row = 'flex justify-between gap-3 tabular-nums';
  return (
    <div
      className={cn(chromeText.sm, 'flex flex-col gap-1 rounded-[var(--radius)] bg-panel2 p-2.5')}
    >
      <p className={row}>
        <span className="text-ink2">Lines before tax</span>
        <span className="text-ink">{minor(lines)}</span>
      </p>
      {discount > 0 && (
        <p className={row}>
          <span className="text-ink2">Share of the invoice discount</span>
          <span className="text-ink">{`−${minor(discount)}`}</span>
        </p>
      )}
      <p className={cn(row, 'font-semibold')}>
        <span className="text-ink">Credit with tax, about</span>
        <span className="text-ink">{minor(total)}</span>
      </p>
      <p className={cn(chromeText.xs, 'text-ink3')}>
        {total <= 0
          ? 'Enter what to credit to see where it goes.'
          : offInvoice <= 0
            ? `${number} is paid, so the credit goes to the customer's other open invoices or stays on their account. You can apply it from the credit note later.`
            : toCustomer <= 0
              ? `It comes off what ${number} still owes.`
              : `${minor(offInvoice)} comes off what ${number} still owes; the other ${minor(toCustomer)} goes to the customer's other open invoices or stays on their account.`}
      </p>
    </div>
  );
}
