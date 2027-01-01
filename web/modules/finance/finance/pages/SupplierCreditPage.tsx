import {
  useEffect,
  useRef,
  useState,
  type Dispatch,
  type FormEvent,
  type SetStateAction,
} from 'react';
import { useNavigate } from 'react-router-dom';
import { ReceiptTextIcon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  Field,
  Sheet,
  SheetCancel,
  SkeletonText,
  TextArea,
  TextInput,
} from '@linearbits/sdk/ui';
import { dayMediumLabel, localIsoDay } from '@erp/kit/days';
import { formatMoney } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { ButtonLink } from '@erp/components/ButtonLink';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { focusFirstInvalid } from '@erp/components/ErpFormError';
import { ErpPage, ErpPanel } from '@erp/components/ErpPage';
import { ErpGrid, ErpStack } from '@erp/components/PageKit';
import { RefPicker } from '@erp/components/RefPicker';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { LEDGER_CACHES } from '../lib/ledgerCaches';
import { financePath, recordPath } from '../lib/links';
import {
  creditShare,
  creditEstimate,
  creditOutcomeText,
  creditProblem,
  creditRequest,
  type CreditForm,
  type CreditProblem,
  type SupplierCreditPreview,
  type SupplierCreditResult,
} from '../lib/supplierCredit';
import { Notice } from '../components/Notice';
import { useRetryKey } from '../components/useRetryKey';

const emptyForm = (): CreditForm => ({
  amounts: {},
  reason: '',
  reference: '',
  date: localIsoDay(),
});

/**
 * A credit a supplier gave on one of their bills: a price correction, a
 * rebate, a charge taken back. The person says how much of which line; the
 * server adds the tax that line was charged, books it back where the line was
 * booked and settles the supplier's open bills with it. Goods sent back go
 * through Return to supplier, which drafts its own credit note.
 */
export default function SupplierCreditPage() {
  const [billId, setBillId] = useQueryParam('bill', '');
  return <SupplierCreditForm key={billId} billId={billId} setBillId={setBillId} />;
}

function SupplierCreditForm({
  billId,
  setBillId,
}: {
  readonly billId: string;
  readonly setBillId: (id: string) => void;
}) {
  const can = useErpCan();
  const navigate = useNavigate();
  const [initial] = useState<CreditForm>(emptyForm);
  const [form, setForm] = useState(initial);
  const [saving, setSaving] = useState<'issue' | 'draft' | null>(null);
  const preview = useReviewResource<SupplierCreditPreview>(
    billId ? `entity:Invoice:supplier-credit:${billId}` : null,
    (signal) =>
      callErpFunction<SupplierCreditPreview>(
        'previewSupplierCreditNote',
        { bill_id: billId },
        signal,
      ),
  );
  const [result, setResult] = useState<SupplierCreditResult | null>(null);
  const dirty =
    !result &&
    (form.reason.trim() !== '' ||
      form.reference.trim() !== '' ||
      form.date !== initial.date ||
      Object.values(form.amounts).some((amount) => amount.trim() !== ''));
  const { guard, prompt } = useUnsavedChanges(dirty && saving === null, {
    body: 'The credit note has not been saved.',
  });
  const choose = (id: string) => {
    if (id !== billId && !saving) guard(() => setBillId(id));
  };
  const refreshError = preview.lastError ?? preview.error;
  const canCreate = can('invoice:create');

  return (
    <ErpPage
      icon={ReceiptTextIcon}
      eyebrow="Finance"
      title="Enter a supplier credit note"
      description="For a price correction, a rebate or a charge taken back. Goods you send back get their credit note from Return to supplier."
      actions={
        <ButtonLink size="sm" variant="quiet" to={financePath('supplier-credits')}>
          Supplier credit notes
        </ButtonLink>
      }
    >
      <Sheet
        open
        size="lg"
        title="Enter a supplier credit note"
        subtitle="Price correction, rebate, or charge taken back against a supplier bill."
        leading={
          <span aria-hidden="true" className="erp-chip size-8 text-accent">
            <ReceiptTextIcon className="size-4" strokeWidth={1.6} />
          </span>
        }
        headerActions={
          <ButtonLink size="sm" variant="quiet" to={financePath('supplier-credits')}>
            Supplier credit notes
          </ButtonLink>
        }
        dirty={dirty && saving === null}
        busy={saving !== null}
        discardBody="The credit note has not been saved."
        onClose={() => void navigate(financePath('supplier-credits'))}
        footer={<SheetCancel>{result ? 'Close' : 'Cancel'}</SheetCancel>}
      >
        <ErpStack>
          <ErpPanel padded title="The bill" collapsible={false}>
            <Field label="Supplier bill" required>
              <fieldset disabled={saving !== null} className="m-0 min-w-0 border-0 p-0">
                <RefPicker
                  name="bill_id"
                  label="Supplier bill"
                  entity="Invoice"
                  filter={{ invoice_type: 'purchase' }}
                  value={billId}
                  allowCreate={false}
                  onChange={choose}
                />
              </fieldset>
            </Field>
          </ErpPanel>
          {result ? (
            <CreditRecorded result={result} onAnother={() => choose('')} />
          ) : refreshError && !preview.data ? (
            <LoadFailed what="the bill" error={refreshError} onRetry={preview.reload} />
          ) : billId && !preview.data ? (
            <div role="status" aria-label="Loading the bill">
              <SkeletonText lines={5} />
            </div>
          ) : preview.data ? (
            <>
              {refreshError && (
                <LoadFailed
                  what="the latest bill balance"
                  error={refreshError}
                  onRetry={preview.reload}
                />
              )}
              {!canCreate && <Notice>You need permission to create supplier credit notes.</Notice>}
              <CreditEntry
                preview={preview.data}
                form={form}
                setForm={setForm}
                saving={saving}
                setSaving={setSaving}
                canSave={canCreate && !refreshError && !preview.loading}
                onRecorded={setResult}
              />
            </>
          ) : null}
          {prompt}
        </ErpStack>
      </Sheet>
    </ErpPage>
  );
}

function CreditRecorded({
  result,
  onAnother,
}: {
  readonly result: SupplierCreditResult;
  readonly onAnother: () => void;
}) {
  const money = (value: number) => formatMoney(value, result.currency);
  const draft = result.status === 'draft';
  return (
    <ErpPanel
      padded
      title={draft ? 'Draft credit note saved' : 'Credit note recorded'}
      collapsible={false}
    >
      <div className="flex flex-col gap-3">
        <p role="status" className="m-0 text-ink">
          {draft
            ? `${money(result.total)} with tax. Nothing changes until you issue it.`
            : `${result.credit_note_number ?? 'The credit note'} is for ${money(result.total)} with tax. ${creditOutcomeText(result, money)} Remaining balance on ${result.bill_number} is ${money(result.bill_balance)}.`}
        </p>
        <div className="flex flex-wrap gap-2">
          <ButtonLink
            variant="primary"
            to={recordPath('finance', 'supplier-credits', result.credit_note_id)}
          >
            Open the credit note
          </ButtonLink>
          <Btn onClick={onAnother}>Enter another</Btn>
        </div>
      </div>
    </ErpPanel>
  );
}

function CreditEntry({
  preview,
  form,
  setForm,
  saving,
  setSaving,
  canSave,
  onRecorded,
}: {
  readonly preview: SupplierCreditPreview;
  readonly form: CreditForm;
  readonly setForm: Dispatch<SetStateAction<CreditForm>>;
  readonly saving: 'issue' | 'draft' | null;
  readonly setSaving: (value: 'issue' | 'draft' | null) => void;
  readonly canSave: boolean;
  readonly onRecorded: (result: SupplierCreditResult) => void;
}) {
  const [problem, setProblem] = useState<CreditProblem | null>(null);
  const [error, setError] = useState<string | null>(null);
  const submitting = useRef(false);
  const formRef = useRef<HTMLFormElement>(null);
  const retry = useRetryKey();
  const money = (value: number) => formatMoney(value, preview.currency);
  useEffect(() => {
    if (problem) focusFirstInvalid(formRef.current);
  }, [problem]);

  const set = (patch: Partial<CreditForm>) => {
    setForm((current) => ({ ...current, ...patch }));
    setProblem(null);
    setError(null);
  };
  const nothingLeft = preview.lines.every((line) => line.left <= 0);
  const validation = creditProblem(preview, form, money);
  const estimate = !validation || validation.line === 'reason' ? creditEstimate(preview, form) : 0;

  const save = async (draft: boolean) => {
    if (!canSave || saving || submitting.current) return;
    setProblem(validation);
    if (validation) return;
    submitting.current = true;
    setSaving(draft ? 'draft' : 'issue');
    setError(null);
    try {
      const request = creditRequest(preview, form, draft);
      const result = await callErpFunction<SupplierCreditResult>('createSupplierCreditNote', {
        ...request,
        idempotency_key: retry.keyFor(request),
      });
      retry.settled();
      for (const key of [
        'entity:Invoice:',
        'entity:Vendor:',
        'entity:FixedAsset:',
        'fn:getOpenItems:',
        'fn:getAPAgingReport:',
        ...LEDGER_CACHES,
      ])
        invalidateErpResources(key);
      onRecorded(result);
    } catch (failure) {
      setError(
        failure instanceof Error && failure.message
          ? failure.message
          : 'The credit note was not saved. Try again.',
      );
    } finally {
      submitting.current = false;
      setSaving(null);
    }
  };
  const submit = (event: FormEvent) => {
    event.preventDefault();
    void save(false);
  };

  return (
    <ErpPanel
      padded
      title={`${preview.bill_number}${preview.supplier_name ? ` from ${preview.supplier_name}` : ''}`}
      collapsible={false}
    >
      <form ref={formRef} noValidate onSubmit={submit} className="flex flex-col gap-4">
        <p className={cn(chromeText.sm, 'm-0 text-ink2')}>
          {[
            dayMediumLabel(preview.bill_date),
            `${money(preview.total)} billed`,
            preview.credited > 0 ? `${money(preview.credited)} credited before` : '',
            `${money(preview.balance_due)} still owed`,
          ]
            .filter(Boolean)
            .join(' · ')}
        </p>
        {preview.drafts.map((note) => (
          <Notice key={note.id} tone="warn">
            A draft credit note of {money(note.total)} for this bill is waiting to be issued.{' '}
            <ButtonLink
              size="xs"
              variant="quiet"
              to={recordPath('finance', 'supplier-credits', note.id)}
            >
              Open it
            </ButtonLink>
          </Notice>
        ))}
        {nothingLeft ? (
          <p className={cn(chromeText.sm, 'm-0 text-ink')}>
            Everything on this bill is already credited.
          </p>
        ) : (
          <>
            <ul aria-label="Lines to credit" className="m-0 flex list-none flex-col gap-3 p-0">
              {preview.lines.map((line) => (
                <li
                  key={line.line}
                  className="flex flex-wrap items-start justify-between gap-3 border-t border-edge pt-3 first:border-t-0 first:pt-0"
                >
                  <div className="min-w-0 flex-1 basis-48">
                    <p className="m-0 break-words font-medium text-ink">{line.description}</p>
                    <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
                      {[
                        `${money(line.amount)} before tax`,
                        line.tax > 0 ? `${money(line.tax)} tax` : 'no tax',
                        line.booked_to ?? '',
                      ]
                        .filter(Boolean)
                        .join(' · ')}
                    </p>
                  </div>
                  <Field
                    label="Credit before tax"
                    className="w-40"
                    hint={line.left > 0 ? `Up to ${money(line.left)}` : 'Fully credited'}
                    error={problem?.line === line.line ? problem.text : undefined}
                  >
                    <TextInput
                      inputMode="decimal"
                      aria-label={`Credit before tax, ${line.description}`}
                      disabled={line.left <= 0}
                      value={form.amounts[line.line] ?? ''}
                      onChange={(event) =>
                        set({ amounts: { ...form.amounts, [line.line]: event.target.value } })
                      }
                    />
                  </Field>
                </li>
              ))}
            </ul>
            {problem?.line === 'lines' && <Notice>{problem.text}</Notice>}
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex flex-wrap gap-2">
                {[25, 50, 100].map((percent) => (
                  <Btn
                    key={percent}
                    variant="quiet"
                    type="button"
                    onClick={() => set({ amounts: creditShare(preview, percent) })}
                  >
                    {percent === 100 ? 'Credit all of it' : `Credit ${percent}% of remaining`}
                  </Btn>
                ))}
                <Btn type="button" variant="quiet" onClick={() => set({ amounts: {} })}>
                  Clear amounts
                </Btn>
              </div>
              {estimate > 0 && (
                <p className={cn(chromeText.sm, 'erp-num m-0 text-ink')}>
                  With tax, about {money(estimate)} · Estimated bill balance{' '}
                  {money(Math.max(0, preview.balance_due - estimate))}
                  {estimate > preview.balance_due &&
                    ` · Excess credit ${money(estimate - preview.balance_due)}`}
                </p>
              )}
            </div>
            <Field
              label="Reason"
              required
              error={problem?.line === 'reason' ? problem.text : undefined}
            >
              <TextArea
                rows={2}
                maxLength={1000}
                value={form.reason}
                placeholder="For example: billed at the old price"
                onChange={(event) => set({ reason: event.target.value })}
              />
            </Field>
            <ErpGrid min="11rem" fit>
              <Field label="Supplier’s credit note number">
                <TextInput
                  placeholder="CN-20418"
                  autoComplete="off"
                  value={form.reference}
                  onChange={(event) => set({ reference: event.target.value })}
                />
              </Field>
              <Field label="Date" hint="Decides the period and tax return it counts in.">
                <TextInput
                  type="date"
                  min={preview.bill_date}
                  value={form.date}
                  onChange={(event) => set({ date: event.target.value })}
                />
              </Field>
            </ErpGrid>
            {error && <Notice>{error}</Notice>}
            <div className="flex flex-wrap justify-end gap-2">
              <Btn
                loading={saving === 'draft'}
                disabled={!canSave || saving === 'issue'}
                onClick={() => void save(true)}
              >
                Save as draft
              </Btn>
              <Btn
                type="submit"
                variant="primary"
                loading={saving === 'issue'}
                disabled={!canSave || saving === 'draft'}
              >
                Record credit note
              </Btn>
            </div>
          </>
        )}
      </form>
    </ErpPanel>
  );
}
