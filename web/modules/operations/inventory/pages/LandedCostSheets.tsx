import { useEffect, useId, useMemo, useRef, useState, type FormEvent } from 'react';
import { CheckCircle2Icon, PlusIcon, Trash2Icon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  DialogStepFooter,
  DialogStepTabs,
  dialogTabPanelProps,
  EmptyState,
  Field,
  INPUT_CLS,
  TextInput,
  useDialogTabs,
  useToast,
  type DialogStepTabItem,
} from '@linearbits/sdk/ui';
import { labelFields, pickRecordLabel, type ErpRecord } from '@erp/kit/entity';
import { countOf, formatDate, formatMoney, formatPercent } from '@erp/kit/format';
import { num, str } from '@erp/kit/supplyStock';
import { callErpFunction, fetchEntitiesById } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { focusLanding } from '@erp/components/focusRescue';
import { ErpStack } from '@erp/components/PageKit';
import { Sheet } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { refreshStock } from '../lib/fields';
import {
  buildLandedCostPayload,
  currencyDecimals,
  draftTotal,
  EMPTY_LINE,
  LANDED_COST_METHODS,
  LANDED_COST_TYPES,
  methodLabel,
  readLandedCostDetail,
  type LandedCostDetail,
  type LandedCostDraft,
  type LandedCostLineDraft,
  type LandedCostMethod,
  type LandedCostType,
} from '../lib/landedCost';
import type { ReceiptCosts } from '../lib/landedCostReads';

/** A day for display ("—" when it does not parse). */
export const dateOf = (value: string) => formatDate(value) || '—';

/** A draft cost line with a key that survives removing the lines before it. */
interface KeyedLine extends LandedCostLineDraft {
  readonly key: string;
}

interface KeyedDraft extends Omit<LandedCostDraft, 'lines'> {
  readonly lines: readonly KeyedLine[];
}

const blankLine = (): KeyedLine => ({ ...EMPTY_LINE, key: crypto.randomUUID() });
const hasContent = (line: LandedCostLineDraft) =>
  line.amount.trim() !== '' || line.description.trim() !== '';

/** How an allocation was spread: each received line's share, amount, and cost per unit. */
export function AllocationTable({
  detail,
  money,
}: {
  readonly detail: LandedCostDetail;
  readonly money: (n: number) => string;
}) {
  const ids = [...new Set(detail.allocations.map((a) => a.productId).filter(Boolean))].sort();
  const names = useReviewResource(
    ids.length ? `entity:Product:labels:${ids.join(',')}` : null,
    async (signal) => {
      const rows = await fetchEntitiesById('Product', ids, signal, labelFields('Product'));
      return new Map(rows.map((r) => [String(r.id), pickRecordLabel(r)]));
    },
  );
  if (detail.allocations.length === 0) {
    return <EmptyState title="No line shares were recorded" />;
  }
  return (
    <table className={cn(chromeText.sm, 'w-full border-collapse text-start')}>
      <caption className="sr-only">How the costs were spread over the receipt</caption>
      <thead>
        <tr className={cn(chromeText.xs, 'text-ink3')}>
          <th scope="col" className="py-1 pe-2 font-medium">
            Item
          </th>
          <th scope="col" className="erp-num py-1 pe-2 font-medium">
            Share
          </th>
          <th scope="col" className="erp-num py-1 pe-2 font-medium">
            Added
          </th>
          <th scope="col" className="erp-num py-1 font-medium">
            Per unit
          </th>
        </tr>
      </thead>
      <tbody>
        {detail.allocations.map((a, i) => (
          <tr key={`${a.productId}:${a.variantId}:${i}`} className="border-t border-edge">
            <td className="py-1.5 pe-2">
              <span className="block truncate text-ink">
                {names.data?.get(a.productId) ?? 'Item'}
              </span>
              {!a.capitalized && a.allocated > 0 && (
                <span className={cn(chromeText.xs, 'text-ink3')}>Booked to cost of sales</span>
              )}
            </td>
            <td className="erp-num py-1.5 pe-2">{formatPercent(a.ratio * 100)}</td>
            <td className="erp-num py-1.5 pe-2">{money(a.allocated)}</td>
            <td className="erp-num py-1.5">{money(a.perUnit)}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}

/** Spreads freight, duty and other costs over one received delivery (`allocateLandedCosts`). */
export function AllocateSheet({
  open,
  onClose,
  receipts,
  costs,
  initialReceipt,
  currency,
  blocked,
  references,
}: {
  readonly open: boolean;
  readonly onClose: () => void;
  readonly receipts: readonly ErpRecord[];
  /** The landed costs each receipt already carries. */
  readonly costs: ReadonlyMap<string, ReceiptCosts>;
  readonly initialReceipt: string;
  readonly currency: string | undefined;
  readonly blocked: boolean;
  readonly references: readonly { readonly receiptId: string; readonly reference: string }[];
}) {
  const toast = useToast();
  const money = (value: number) => formatMoney(value, currency);
  const [startReceipt] = useState(() =>
    receipts.some((r) => r.id === initialReceipt) ? initialReceipt : '',
  );
  const [draft, setDraft] = useState<KeyedDraft>(() => ({
    receiptId: startReceipt,
    method: 'by_value',
    reference: '',
    lines: [blankLine()],
  }));
  const attempt = useRef(crypto.randomUUID());
  const sending = useRef(false);
  const [approvedDuplicate, setApprovedDuplicate] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [badLine, setBadLine] = useState<string | null>(null);
  const [failedTries, setFailedTries] = useState(0);
  const [saving, setSaving] = useState(false);
  const [result, setResult] = useState<LandedCostDetail | null>(null);
  const [doneLabel, setDoneLabel] = useState('');
  const [postedTotal, setPostedTotal] = useState(0);
  const decimals = currencyDecimals(currency);
  const total = draftTotal(draft.lines, decimals);
  const receipt = receipts.find((r) => r.id === draft.receiptId);
  const already = costs.get(draft.receiptId);
  const reference = draft.reference.trim().toLowerCase();
  const duplicate =
    reference &&
    (already?.references?.some((bill) => bill.toLowerCase() === reference) ||
      references.some(
        (row) =>
          row.receiptId === draft.receiptId && row.reference.trim().toLowerCase() === reference,
      ));
  const duplicateKey = JSON.stringify([draft.receiptId, reference]);
  const needsApproval = duplicate && approvedDuplicate !== duplicateKey;
  const waiting = receipts.filter((r) => !costs.has(String(r.id)));
  const costed = receipts.filter((r) => costs.has(String(r.id)));
  const errorId = useId();
  const formRef = useRef<HTMLElement>(null);
  const addCostRef = useRef<HTMLButtonElement>(null);
  const doneRef = useRef<HTMLParagraphElement>(null);
  const focusAdd = useRef(false);
  const dirty =
    !result &&
    (draft.receiptId !== startReceipt ||
      draft.method !== 'by_value' ||
      draft.reference.trim() !== '' ||
      draft.lines.length > 1 ||
      draft.lines.some(hasContent));
  const { guard, prompt } = useUnsavedChanges(dirty);
  const close = () => guard(onClose);
  const tabIds = useMemo(() => ['delivery', 'costs'] as const, []);
  const tabs = useDialogTabs(tabIds, { resetKey: `${open}:${initialReceipt}` });

  useEffect(() => {
    if (failedTries > 0) focusFirstInvalid(formRef.current);
  }, [failedTries]);
  useEffect(() => {
    if (result && doneRef.current) focusLanding(doneRef.current);
  }, [result]);
  useEffect(() => {
    if (!focusAdd.current) return;
    focusAdd.current = false;
    addCostRef.current?.focus();
  });

  const setLine = (key: string, patch: Partial<LandedCostLineDraft>) => {
    setDraft((d) => ({
      ...d,
      lines: d.lines.map((l) => (l.key === key ? { ...l, ...patch } : l)),
    }));
    if (badLine === key) setBadLine(null);
  };
  const addLine = () => {
    const line = blankLine();
    setDraft((d) => ({ ...d, lines: [...d.lines, line] }));
    window.requestAnimationFrame(() =>
      formRef.current?.querySelector<HTMLElement>(`[data-cost-type="${line.key}"]`)?.focus(),
    );
  };
  const removeLine = (key: string) => {
    setDraft((d) => ({ ...d, lines: d.lines.filter((l) => l.key !== key) }));
    if (badLine === key) setBadLine(null);
    focusAdd.current = true;
  };

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (saving || sending.current || blocked || needsApproval || !receipt) return;
    const built = buildLandedCostPayload(draft, decimals);
    if (!built.ok) {
      const bad = built.line === undefined ? undefined : draft.lines[built.line];
      setError(built.error);
      setBadLine(bad?.key ?? null);
      tabs.setActiveTab(built.line !== undefined ? 'costs' : 'delivery');
      if (bad) setFailedTries((n) => n + 1);
      return;
    }
    sending.current = true;
    setSaving(true);
    setError(null);
    setBadLine(null);
    try {
      const response = await callErpFunction<Record<string, unknown>>('allocateLandedCosts', {
        id: attempt.current,
        ...built.payload,
      });
      setDoneLabel(str(receipt?.['receipt_number']) || 'Receipt');
      setResult(readLandedCostDetail(response));
      setPostedTotal(response?.['total_cost'] != null ? num(response['total_cost']) : total);
      invalidateErpResources('entity:LandedCost:');
      invalidateErpResources('entity:GoodsReceipt:landed');
      refreshStock();
      toast.push('Landed costs allocated', 'success');
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'The costs were not allocated.');
    } finally {
      sending.current = false;
      setSaving(false);
    }
  };

  const costLineCount = draft.lines.filter(hasContent).length;
  const stepTabItems: readonly DialogStepTabItem<'delivery' | 'costs'>[] = [
    {
      id: 'delivery',
      label: 'Delivery & Method',
      description: needsApproval
        ? 'Confirm duplicate'
        : receipt
          ? str(receipt['receipt_number']) || 'Selected'
          : 'Required',
      status: needsApproval ? 'warning' : receipt ? 'complete' : 'pending',
    },
    {
      id: 'costs',
      label: 'Cost Lines',
      description: badLine
        ? '1 error'
        : total > 0
          ? money(total)
          : costLineCount > 0
            ? countOf(costLineCount, 'line')
            : 'Add costs',
      status: badLine ? 'error' : total > 0 ? 'complete' : 'pending',
    },
  ];
  const canAllocate = !blocked && Boolean(receipt) && !needsApproval;

  return (
    <>
      <Sheet
        size="lg"
        open={open}
        onClose={saving ? () => undefined : close}
        title={result ? 'Costs allocated' : 'Allocate landed costs'}
        subtitle={
          result
            ? `${doneLabel} · ${methodLabel(result.method)}`
            : 'Capitalized into the received items’ average cost and posted to the books. Add each bill when it arrives.'
        }
        scrollResetKey={!result ? tabs.activeTab : undefined}
        tabs={
          !result ? (
            <DialogStepTabs
              idPrefix="landed-cost-form"
              surface="overlay"
              aria-label="Landed cost sections"
              items={stepTabItems}
              value={tabs.activeTab}
              onChange={tabs.setActiveTab}
            />
          ) : undefined
        }
        shortcutHint={!result ? null : undefined}
        footer={
          result ? (
            <Btn variant="primary" onClick={onClose}>
              Done
            </Btn>
          ) : (
            <DialogStepFooter
              stepIndex={tabs.stepIndex}
              stepCount={tabs.stepCount}
              nextStepLabel={tabs.nextTabId === 'costs' ? 'Cost Lines' : undefined}
              onBack={tabs.goBack}
              onNext={tabs.goNext}
              onCancel={close}
              formId="landed-cost-form"
              submitLabel={`Allocate ${money(total)}`}
              submittingLabel="Allocating…"
              submitDisabled={!canAllocate}
              submitting={saving}
              allowEarlySubmit={canAllocate && total > 0}
            />
          )
        }
      >
        {result ? (
          <ErpStack>
            <p
              ref={doneRef}
              tabIndex={-1}
              className={cn(chromeText.sm, 'flex items-center gap-2 text-good outline-none')}
            >
              <CheckCircle2Icon aria-hidden="true" className="size-4" />
              {`${money(postedTotal)} spread over ${countOf(result.allocations.length, 'line')}.`}
            </p>
            <AllocationTable detail={result} money={money} />
          </ErpStack>
        ) : (
          <ErpStack as="form" id="landed-cost-form" ref={formRef} onSubmit={(e) => void submit(e)}>
            {error && <ErpFormError id={errorId}>{error}</ErpFormError>}
            {blocked && <ErpFormError>Refresh the receipt costs before allocating.</ErpFormError>}
            {initialReceipt && !receipt && (
              <ErpFormError>
                The requested receipt is unavailable. Choose a received delivery.
              </ErpFormError>
            )}
            <fieldset disabled={saving} className="m-0 flex min-w-0 flex-col gap-3 border-0 p-0">
              {tabs.activeTab === 'delivery' ? (
                <div
                  className="flex flex-col gap-3"
                  {...dialogTabPanelProps('landed-cost-form', 'delivery')}
                >
                  <Field label="Goods receipt" required>
                    <select
                      className={INPUT_CLS}
                      required
                      value={draft.receiptId}
                      onChange={(e) => {
                        setApprovedDuplicate('');
                        setDraft((d) => ({ ...d, receiptId: e.target.value }));
                      }}
                    >
                      <option value="">Choose a received delivery…</option>
                      {[
                        { label: 'No landed costs yet', list: waiting },
                        { label: 'With landed costs', list: costed },
                      ].map(
                        (group) =>
                          group.list.length > 0 && (
                            <optgroup key={group.label} label={group.label}>
                              {group.list.map((r) => (
                                <option key={String(r.id)} value={String(r.id)}>
                                  {[
                                    str(r['receipt_number']) || 'Receipt',
                                    str(r['supplier_name']),
                                    dateOf(str(r['received_at'])),
                                  ]
                                    .filter(Boolean)
                                    .join(' · ')}
                                </option>
                              ))}
                            </optgroup>
                          ),
                      )}
                    </select>
                  </Field>
                  {already && (
                    <p role="status" className={cn(chromeText.xs, 'text-ink3')}>
                      {`This receipt already carries ${countOf(already.count, 'landed cost')}, ${money(already.total)} in all. What you enter here is added to it.`}
                    </p>
                  )}
                  <Field
                    label="Bill number"
                    hint="The carrier’s or customs bill, if you have it. A later credit on that bill is then booked correctly."
                  >
                    <TextInput
                      placeholder="FR-88120"
                      value={draft.reference}
                      maxLength={200}
                      onChange={(e) => {
                        setApprovedDuplicate('');
                        setDraft((d) => ({ ...d, reference: e.target.value }));
                      }}
                    />
                  </Field>
                  {duplicate && (
                    <label className={cn(chromeText.sm, 'flex items-start gap-2 text-warn')}>
                      <input
                        type="checkbox"
                        checked={!needsApproval}
                        onChange={(event) =>
                          setApprovedDuplicate(event.target.checked ? duplicateKey : '')
                        }
                      />
                      This bill already has costs on this receipt. Confirm this is another charge.
                    </label>
                  )}
                  <Field
                    label="Spread the costs"
                    hint="By line value suits most deliveries; by quantity when every unit costs the same to ship."
                  >
                    <select
                      className={INPUT_CLS}
                      value={draft.method}
                      onChange={(e) =>
                        setDraft((d) => ({ ...d, method: e.target.value as LandedCostMethod }))
                      }
                    >
                      {LANDED_COST_METHODS.map((m) => (
                        <option key={m.value} value={m.value}>
                          {m.label}
                        </option>
                      ))}
                    </select>
                  </Field>
                </div>
              ) : (
                <div
                  className="flex flex-col gap-3"
                  {...dialogTabPanelProps('landed-cost-form', 'costs')}
                >
                  <fieldset className="flex flex-col gap-2">
                    <legend className={cn(chromeText.sm, 'mb-1 font-medium text-ink')}>
                      Costs
                    </legend>
                    {draft.lines.map((line, index) => (
                      <div
                        key={line.key}
                        className="grid grid-cols-[minmax(0,1fr)_auto] gap-2 rounded-[var(--radius)] border border-edge p-2 sm:grid-cols-[8rem_minmax(0,1fr)_7rem_auto] sm:items-center sm:border-0 sm:p-0"
                      >
                        <select
                          data-cost-type={line.key}
                          aria-label={`Cost ${index + 1} type`}
                          className={INPUT_CLS}
                          value={line.type}
                          onChange={(e) =>
                            setLine(line.key, { type: e.target.value as LandedCostType })
                          }
                        >
                          {LANDED_COST_TYPES.map((t) => (
                            <option key={t.value} value={t.value}>
                              {t.label}
                            </option>
                          ))}
                        </select>
                        <TextInput
                          aria-label={`Cost ${index + 1} description`}
                          placeholder="Description"
                          className="col-span-2 sm:col-span-1"
                          value={line.description}
                          onChange={(e) => setLine(line.key, { description: e.target.value })}
                        />
                        <TextInput
                          aria-label={`Cost ${index + 1} amount`}
                          type="number"
                          min={0}
                          step="any"
                          inputMode="decimal"
                          placeholder="0.00"
                          aria-invalid={badLine === line.key || undefined}
                          aria-describedby={badLine === line.key && error ? errorId : undefined}
                          value={line.amount}
                          onChange={(e) => setLine(line.key, { amount: e.target.value })}
                        />
                        <Btn
                          variant="quiet"
                          aria-label={`Remove cost ${index + 1}`}
                          disabled={draft.lines.length === 1}
                          icon={<Trash2Icon className="size-3.5" />}
                          onClick={() => removeLine(line.key)}
                        />
                      </div>
                    ))}
                    <div>
                      <Btn
                        ref={addCostRef}
                        variant="ghost"
                        size="xs"
                        icon={<PlusIcon className="size-3.5" />}
                        onClick={addLine}
                      >
                        Add a cost
                      </Btn>
                    </div>
                  </fieldset>
                  <p
                    className={cn(
                      chromeText.sm,
                      'flex justify-between border-t border-edge pt-2 text-ink',
                    )}
                  >
                    <span>Total to allocate</span>
                    <span className="erp-num font-semibold">{money(total)}</span>
                  </p>
                  {already && total > 0 && (
                    <p className={cn(chromeText.sm, 'flex justify-between text-ink2')}>
                      <span>Receipt costs after allocation</span>
                      <span className="erp-num">{money(already.total + total)}</span>
                    </p>
                  )}
                </div>
              )}
            </fieldset>
          </ErpStack>
        )}
      </Sheet>
      {prompt}
    </>
  );
}
