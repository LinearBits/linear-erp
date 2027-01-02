import { useEffect, useId, useMemo, useRef, useState, type FormEvent } from 'react';
import { CopyIcon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  DialogStepFooter,
  DialogStepTabs,
  dialogTabPanelProps,
  Field,
  INPUT_CLS,
  Meter,
  TextInput,
  useDialogTabs,
  useToast,
  type DialogStepTabItem,
} from '@linearbits/sdk/ui';
import { countOf, formatCount } from '@erp/kit/format';
import { createEntity } from '@erp-platform/api/client';
import { ErpApiError } from '@erp-platform/api/http';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { focusFirstInvalid } from '@erp/components/ErpFormError';
import { focusLanding } from '@erp/components/focusRescue';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { Sheet } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { writeTextToClipboard } from '@erp/components/CopyButton';
import { BATCH_LIMIT, batchPayload, generateCodes, type BatchDraft } from '../lib/coupons';

const EMPTY: BatchDraft = {
  prefix: '',
  count: '20',
  name: '',
  discountType: 'percentage',
  discountValue: '10',
  maxUses: '1',
  minOrder: '',
  validFrom: '',
  validTo: '',
};

const sameDraft = (a: BatchDraft, b: BatchDraft) =>
  (Object.keys(a) as (keyof BatchDraft)[]).every((key) => a[key] === b[key]);

interface FieldError {
  readonly field: keyof BatchDraft;
  readonly message: string;
}

/**
 * Makes a batch of single-use (or n-use) coupon codes that share one
 * discount: each is a coupon of its own, created one after another, so a
 * code the server refuses (already taken) is retried once with a new code.
 */
export function BatchCodesSheet({
  open,
  onClose,
  taken,
}: {
  readonly open: boolean;
  readonly onClose: () => void;
  /** Codes already stored, upper-case. */
  readonly taken: ReadonlySet<string>;
}) {
  const toast = useToast();
  const formId = useId();
  const [draft, setDraft] = useState<BatchDraft>(EMPTY);
  const [baseline, setBaseline] = useState<BatchDraft>(EMPTY);
  const [error, setError] = useState<FieldError | null>(null);
  const [progress, setProgress] = useState<{ done: number; total: number } | null>(null);
  const [made, setMade] = useState<readonly string[]>([]);
  const [failed, setFailed] = useState(0);
  const formRef = useRef<HTMLFormElement>(null);
  const resultRef = useRef<HTMLParagraphElement>(null);
  const tabIds = useMemo(() => ['batch', 'rules'] as const, []);
  const tabs = useDialogTabs(tabIds, { resetKey: open });
  const { guard, prompt } = useUnsavedChanges(
    open && made.length === 0 && !sameDraft(draft, baseline),
    { body: 'The batch settings you entered have not been used.' },
  );
  const set = (patch: Partial<BatchDraft>) => {
    setDraft((d) => ({ ...d, ...patch }));
    setError(null);
  };
  const errorFor = (field: keyof BatchDraft) =>
    error?.field === field ? error.message : undefined;

  useEffect(() => {
    if (error) focusFirstInvalid(formRef.current);
  }, [error]);
  useEffect(() => {
    if (made.length > 0 && resultRef.current) focusLanding(resultRef.current);
  }, [made]);

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    const result = batchPayload(draft);
    if (!result.ok) {
      setError({ field: result.field, message: result.error });
      if (result.field === 'prefix' || result.field === 'count' || result.field === 'name') {
        tabs.setActiveTab('batch');
      } else {
        tabs.setActiveTab('rules');
      }
      return;
    }
    const avoid = new Set(taken);
    const codes = generateCodes(draft.prefix, result.count, 6, avoid);
    const created: string[] = [];
    let misses = 0;
    // A refusal other than a taken code (permission, a field the server
    // rejects) would refuse every code alike: stop and say why.
    let stopped: unknown = null;
    setProgress({ done: 0, total: codes.length });
    for (const code of codes) {
      let saved = '';
      for (const attempt of [
        code,
        generateCodes(draft.prefix, 1, 6, new Set([...avoid, code]))[0],
      ]) {
        if (!attempt) continue;
        try {
          await createEntity('Coupon', { ...result.record, code: attempt });
          saved = attempt;
          break;
        } catch (err) {
          avoid.add(attempt);
          if (!(err instanceof ErpApiError && err.status === 409)) {
            stopped = err;
            break;
          }
        }
      }
      if (saved) {
        created.push(saved);
        avoid.add(saved);
      } else misses += 1;
      setProgress({ done: created.length + misses, total: codes.length });
      if (stopped) break;
    }
    setMade(created);
    setFailed(misses);
    setProgress(null);
    setBaseline(draft);
    invalidateErpResources('entity:Coupon:');
    const madeLabel = `${countOf(created.length, 'code')} made`;
    if (stopped) {
      const reason = stopped instanceof Error && stopped.message ? stopped.message : 'refused';
      toast.push(`${madeLabel}; stopped: ${reason}`, 'error');
      return;
    }
    toast.push(
      misses ? `${madeLabel}, ${countOf(misses, 'code')} refused` : madeLabel,
      misses ? 'error' : 'success',
    );
  };

  const close = () => {
    if (progress) return;
    setMade([]);
    setFailed(0);
    setError(null);
    onClose();
  };
  const leave = () => {
    if (progress) return;
    guard(() => {
      setDraft(baseline);
      close();
    });
  };

  const batchErr =
    error && (error.field === 'prefix' || error.field === 'count' || error.field === 'name');
  const rulesErr = Boolean(error && !batchErr);
  const stepTabItems: readonly DialogStepTabItem<'batch' | 'rules'>[] = [
    {
      id: 'batch',
      label: 'Batch & Code',
      description: batchErr
        ? '1 error'
        : draft.count.trim()
          ? `${draft.count.trim()} codes${draft.prefix.trim() ? ` · ${draft.prefix.trim()}-` : ''}`
          : 'Count required',
      status: batchErr ? 'error' : draft.count.trim() ? 'complete' : 'pending',
    },
    {
      id: 'rules',
      label: 'Discount & Rules',
      description: rulesErr
        ? '1 error'
        : draft.discountValue.trim()
          ? draft.discountType === 'percentage'
            ? `${draft.discountValue}% off`
            : `${draft.discountValue} off`
          : 'Value required',
      status: rulesErr ? 'error' : draft.discountValue.trim() ? 'complete' : 'pending',
    },
  ];
  const showingForm = made.length === 0;

  return (
    <>
      <Sheet
        size="lg"
        open={open}
        onClose={leave}
        title="Make a batch of codes"
        subtitle="Each code is its own coupon with the same discount."
        scrollResetKey={showingForm ? tabs.activeTab : undefined}
        tabs={
          showingForm ? (
            <DialogStepTabs
              idPrefix={formId}
              surface="overlay"
              aria-label="Coupon batch sections"
              items={stepTabItems}
              value={tabs.activeTab}
              onChange={tabs.setActiveTab}
            />
          ) : undefined
        }
        shortcutHint={showingForm ? null : undefined}
        footer={
          showingForm ? (
            <DialogStepFooter
              stepIndex={tabs.stepIndex}
              stepCount={tabs.stepCount}
              nextStepLabel={tabs.nextTabId === 'rules' ? 'Discount & Rules' : undefined}
              onBack={tabs.goBack}
              onNext={tabs.goNext}
              onCancel={leave}
              formId={formId}
              submitLabel="Make codes"
              submittingLabel={
                progress
                  ? `Saving ${formatCount(progress.done)} of ${formatCount(progress.total)}…`
                  : undefined
              }
              submitting={progress !== null}
              allowEarlySubmit
            />
          ) : undefined
        }
      >
        {made.length > 0 ? (
          <div className="flex flex-col gap-3">
            <p ref={resultRef} tabIndex={-1} className={cn(chromeText.sm, 'text-ink outline-none')}>
              {`${countOf(made.length, 'code')} ${made.length === 1 ? 'is' : 'are'} ready${failed ? `; ${countOf(failed, 'code')} could not be saved` : ''}.`}
            </p>
            <ol
              aria-label="New codes"
              className={cn(
                chromeText.sm,
                'grid max-h-80 grid-cols-2 gap-1 overflow-y-auto rounded border border-edge p-2 font-mono text-ink',
              )}
            >
              {made.map((code) => (
                <li key={code}>{code}</li>
              ))}
            </ol>
            <div className="flex flex-wrap gap-1.5">
              <Btn
                variant="ghost"
                icon={<CopyIcon className="size-3.5" />}
                onClick={() => {
                  void writeTextToClipboard(made.join('\n')).then((ok) =>
                    ok
                      ? toast.push('Codes copied', 'success')
                      : toast.push('Could not copy the codes. Download the CSV instead.', 'error'),
                  );
                }}
              >
                Copy all
              </Btn>
              <ReportCsvButton
                title={`Coupon codes ${draft.prefix || 'batch'}`}
                header={['Code']}
                rows={() => made.map((code) => [code])}
                label="Download CSV"
                accessibleLabel="Download CSV of the new codes"
              />
              <Btn variant="primary" onClick={close}>
                Done
              </Btn>
            </div>
          </div>
        ) : (
          <form
            ref={formRef}
            id={formId}
            onSubmit={(e) => void submit(e)}
            className="flex flex-col gap-3"
          >
            {tabs.activeTab === 'batch' ? (
              <div className="flex flex-col gap-3" {...dialogTabPanelProps(formId, 'batch')}>
                <div className="grid grid-cols-2 gap-3">
                  <Field label="Prefix" hint="Optional, e.g. XMAS" error={errorFor('prefix')}>
                    <TextInput
                      placeholder="SPRING"
                      value={draft.prefix}
                      maxLength={12}
                      autoComplete="off"
                      spellCheck={false}
                      onChange={(e) => set({ prefix: e.target.value.toUpperCase() })}
                      className="font-mono"
                    />
                  </Field>
                  <Field
                    label="How many"
                    hint={`Up to ${BATCH_LIMIT}`}
                    required
                    error={errorFor('count')}
                  >
                    <TextInput
                      placeholder="100"
                      inputMode="numeric"
                      value={draft.count}
                      onChange={(e) => set({ count: e.target.value })}
                    />
                  </Field>
                </div>
                <Field label="Name" hint="Shown to staff, e.g. the campaign">
                  <TextInput
                    placeholder="Spring mailing"
                    value={draft.name}
                    autoComplete="off"
                    onChange={(e) => set({ name: e.target.value })}
                  />
                </Field>
              </div>
            ) : (
              <div className="grid grid-cols-2 gap-3" {...dialogTabPanelProps(formId, 'rules')}>
                <Field label="Discount">
                  <select
                    className={cn(INPUT_CLS, 'erp-select')}
                    value={draft.discountType}
                    onChange={(e) =>
                      set({
                        discountType:
                          e.target.value === 'fixed_amount' ? 'fixed_amount' : 'percentage',
                      })
                    }
                  >
                    <option value="percentage">Percent off</option>
                    <option value="fixed_amount">Amount off</option>
                  </select>
                </Field>
                <Field
                  label={draft.discountType === 'percentage' ? 'Percent' : 'Amount'}
                  required
                  error={errorFor('discountValue')}
                >
                  <TextInput
                    inputMode="decimal"
                    value={draft.discountValue}
                    onChange={(e) => set({ discountValue: e.target.value })}
                  />
                </Field>
                <Field label="Uses per code" hint="0 means unlimited" error={errorFor('maxUses')}>
                  <TextInput
                    placeholder="1"
                    inputMode="numeric"
                    value={draft.maxUses}
                    onChange={(e) => set({ maxUses: e.target.value })}
                  />
                </Field>
                <Field label="Minimum purchase" error={errorFor('minOrder')}>
                  <TextInput
                    placeholder="50.00"
                    inputMode="decimal"
                    value={draft.minOrder}
                    onChange={(e) => set({ minOrder: e.target.value })}
                  />
                </Field>
                <Field label="First day">
                  <TextInput
                    type="date"
                    value={draft.validFrom}
                    onChange={(e) => set({ validFrom: e.target.value })}
                  />
                </Field>
                <Field label="Last day" error={errorFor('validTo')}>
                  <TextInput
                    type="date"
                    value={draft.validTo}
                    onChange={(e) => set({ validTo: e.target.value })}
                  />
                </Field>
              </div>
            )}
            {progress && (
              <Meter
                value={progress.done}
                max={progress.total}
                tone="accent"
                label={`${formatCount(progress.done)} of ${countOf(progress.total, 'code')} saved`}
              />
            )}
          </form>
        )}
      </Sheet>
      {prompt}
    </>
  );
}
