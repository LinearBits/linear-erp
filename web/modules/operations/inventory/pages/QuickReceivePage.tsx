import { useEffect, useId, useMemo, useRef, useState, type FormEvent } from 'react';
import { useNavigate } from 'react-router-dom';
import { PackagePlusIcon, PlusIcon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  DialogStepFooter,
  DialogStepTabs,
  dialogTabPanelProps,
  Field,
  Sheet,
  SheetCancel,
  TextInput,
  useDialogTabs,
  useToast,
} from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { isIsoDay } from '@erp/kit/days';
import { formatMoney } from '@erp/kit/format';
import { priceIn, useItemUnits } from '@erp/kit/itemUnits';
import { num } from '@erp/kit/supplyStock';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useErpCompany } from '@erp/hooks/useErpSession';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { ErpPage } from '@erp/components/ErpPage';
import { RefPicker } from '@erp/components/RefPicker';
import { ReceivedPanel } from '../components/ReceivedPanel';
import { refreshStock } from '../lib/fields';
import {
  buildQuickReceivePayload,
  companyReceiptDay,
  EMPTY_ENTRY,
  quickAmount,
  type QuickLine,
  type ReceiveField,
  type ReceiveProblem,
  type Tracked,
} from '../lib/receive';
import { QuickLineRow } from './QuickLineRow';
import { TRACKING_UNKNOWN, useTracking } from '@erp/components/productTracking';

interface QuickResult {
  readonly receipt_id?: string;
  readonly receipt_number?: string;
  readonly bill_id?: string;
  readonly total?: number;
  readonly already_received?: boolean;
}

const newLine = (): QuickLine => ({
  key: `line-${crypto.randomUUID()}`,
  productId: '',
  variantId: '',
  unitCost: '',
  entry: EMPTY_ENTRY,
});

/**
 * `/erp/inventory/quick-receive`: goods from a supplier without a purchase
 * order (receiving `quickReceive`): one goods receipt, the stock at the
 * typed costs, and a draft supplier bill.
 */
export default function QuickReceivePage() {
  const toast = useToast();
  const navigate = useNavigate();
  const formId = useId();
  const company = useErpCompany();
  const today = companyReceiptDay(company?.timezone);
  const currency = company?.currency;
  const [start, setStart] = useState(() => ({
    supplierId: '',
    warehouseId: '',
    date: today,
  }));
  const [supplierId, setSupplierId] = useState(start.supplierId);
  const [warehouseId, setWarehouseId] = useState(start.warehouseId);
  const [date, setDate] = useState(start.date);
  const [reference, setReference] = useState('');
  const [notes, setNotes] = useState('');
  const [lines, setLines] = useState<readonly QuickLine[]>(() => [newLine()]);
  const [removed, setRemoved] = useState<{ line: QuickLine; index: number } | null>(null);
  const [defaults, setDefaults] = useState<ReadonlyMap<string, number | null>>(new Map());
  const [error, setError] = useState<string | null>(null);
  const [problem, setProblem] = useState<ReceiveProblem | null>(null);
  const [failedTries, setFailedTries] = useState(0);
  const [saving, setSaving] = useState(false);
  const [result, setResult] = useState<QuickResult | null>(null);
  const attempt = useRef(crypto.randomUUID());
  const submitting = useRef(false);
  const formRef = useRef<HTMLFormElement>(null);
  const addLineRef = useRef<HTMLButtonElement>(null);
  const focusKey = useRef<string | null>(null);
  const itemInputs = useRef(new Map<string, HTMLInputElement>());
  const tabIds = useMemo(() => ['header', 'items'] as const, []);
  const tabs = useDialogTabs(tabIds);
  const dirty =
    !result &&
    Boolean(
      supplierId !== start.supplierId ||
      warehouseId !== start.warehouseId ||
      date !== start.date ||
      reference.trim() ||
      notes.trim() ||
      lines.length > 1 ||
      lines.some(
        (l) =>
          l.productId ||
          l.unitCost.trim() ||
          l.entry.quantity.trim() ||
          l.entry.serials.trim() ||
          l.entry.batch.trim(),
      ),
    );
  const problemAt = (field: ReceiveField, line?: string) =>
    problem?.field === field && problem.line === line ? problem.error : undefined;
  const clearProblem = (field: ReceiveField | null, line?: string) => {
    if (problem && (problem.field === field || (line !== undefined && problem.line === line)))
      setProblem(null);
  };

  useEffect(() => {
    if (failedTries > 0) focusFirstInvalid(formRef.current);
  }, [failedTries]);

  useEffect(() => {
    const key = focusKey.current;
    if (key === null) return;
    focusKey.current = null;
    if (key === 'add') addLineRef.current?.focus();
    else if (key === 'form') formRef.current?.querySelector<HTMLElement>('input')?.focus();
    else itemInputs.current.get(key)?.focus();
  });

  const { of: tracking, failed: trackingFailed } = useTracking(
    lines.map((l) => l.productId),
    lines.map((l) => l.variantId),
  );
  const units = useItemUnits(
    lines.map((line) => ({ product: line.productId, variant: line.variantId })),
  );
  const trackingOf = (line: QuickLine): Tracked =>
    tracking ? tracking(line.productId, line.variantId) : { serial: false, batch: false };
  const withDefaults = lines.map((l) => {
    const fallback = defaults.get(l.key);
    return l.unitCost.trim() || fallback === null || fallback === undefined
      ? l
      : { ...l, unitCost: priceIn(String(fallback), null, l.entry.pack ?? null) };
  });
  const total = withDefaults.reduce((s, l) => s + quickAmount(l, trackingOf(l)), 0);

  const update = (key: string, patch: Partial<QuickLine>) => {
    setLines((prev) => prev.map((l) => (l.key === key ? { ...l, ...patch } : l)));
    clearProblem(null, key);
  };

  const reset = () => {
    setRemoved(null);
    setStart({ supplierId, warehouseId, date });
    setLines([newLine()]);
    setDefaults(new Map());
    setReference('');
    setNotes('');
    setResult(null);
    setProblem(null);
    tabs.setActiveTab('header');
    focusKey.current = 'form';
  };
  const addLine = () => {
    const line = newLine();
    focusKey.current = line.key;
    setLines((prev) => [...prev, line]);
  };
  const removeLine = (key: string) => {
    const index = lines.findIndex((line) => line.key === key);
    const line = lines[index];
    if (!line || submitting.current) return;
    setRemoved({ line, index });
    setDefaults((prev) => {
      const next = new Map(prev);
      next.delete(key);
      return next;
    });
    focusKey.current = 'add';
    setLines((prev) => prev.filter((l) => l.key !== key));
    clearProblem(null, key);
  };

  const duplicateLine = (source: QuickLine) => {
    const copy = {
      ...source,
      key: newLine().key,
      entry: { ...EMPTY_ENTRY, pack: source.entry.pack },
    };
    focusKey.current = copy.key;
    setLines((prev) => [...prev, copy]);
  };

  const undoRemoval = () => {
    if (!removed) return;
    const { line, index } = removed;
    setLines((prev) => [...prev.slice(0, index), line, ...prev.slice(index)]);
    setRemoved(null);
    focusKey.current = line.key;
  };

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (saving || submitting.current || result) return;
    if (!tracking) {
      setError(
        trackingFailed
          ? TRACKING_UNKNOWN
          : 'Still checking which items track serial numbers or batches.',
      );
      return;
    }
    if (!isIsoDay(date) || date > today) {
      setProblem({
        ok: false,
        field: 'date',
        error: 'Choose a valid receipt date on or before today.',
      });
      setError(null);
      tabs.setActiveTab('header');
      setFailedTries((n) => n + 1);
      return;
    }
    const built = buildQuickReceivePayload({
      receiptId: attempt.current,
      supplierId,
      warehouseId,
      date: date === today ? '' : date,
      reference,
      notes,
      lines: withDefaults,
      trackingOf,
    });
    if (!built.ok) {
      setProblem(built.field ? built : null);
      setError(built.field ? null : built.error);
      if (built.field) {
        if (built.field === 'supplier' || built.field === 'date') tabs.setActiveTab('header');
        else tabs.setActiveTab('items');
        setFailedTries((n) => n + 1);
      }
      return;
    }
    submitting.current = true;
    setSaving(true);
    setError(null);
    setProblem(null);
    try {
      const response = await callErpFunction<QuickResult>('quickReceive', built.payload);
      attempt.current = crypto.randomUUID();
      refreshStock();
      invalidateErpResources('entity:GoodsReceipt:');
      if (response?.bill_id) invalidateErpResources('entity:Invoice:');
      toast.push(
        response?.already_received ? 'This delivery was already received' : 'Goods received',
        response?.already_received ? 'info' : 'success',
      );
      setResult(response ?? {});
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'The goods were not received.');
    } finally {
      submitting.current = false;
      setSaving(false);
    }
  };

  const filledItems = lines.filter((l) => Boolean(l.productId)).length;
  const stepTabItems = [
    {
      id: 'header' as const,
      label: 'From & into',
      description: supplierId ? 'Supplier ready' : '1 required',
      status:
        problem?.field === 'supplier'
          ? ('error' as const)
          : supplierId
            ? ('complete' as const)
            : ('pending' as const),
    },
    {
      id: 'items' as const,
      label: 'Items',
      description: `${filledItems} of ${lines.length} picked`,
      status:
        problem && problem.field !== 'supplier'
          ? ('error' as const)
          : filledItems > 0
            ? ('complete' as const)
            : ('pending' as const),
    },
  ];
  const back = () => void navigate(erpModulePath('inventory', 'receipts'));

  return (
    <ErpPage
      size="default"
      icon={PackagePlusIcon}
      eyebrow="Inventory"
      title="Receive without an order"
      description="Receive stock at the costs you enter. Your purchasing settings determine whether a draft bill is created."
    >
      <Sheet
        open
        size="lg"
        title="Receive without an order"
        subtitle="Receive stock at the costs you enter; optionally creates a draft supplier bill."
        leading={
          <span aria-hidden="true" className="erp-chip size-8 text-accent">
            <PackagePlusIcon className="size-4" strokeWidth={1.6} />
          </span>
        }
        scrollResetKey={result ? 'done' : tabs.activeTab}
        tabs={
          result ? undefined : (
            <DialogStepTabs
              idPrefix={formId}
              surface="overlay"
              aria-label="Quick receive sections"
              items={stepTabItems}
              value={tabs.activeTab}
              onChange={tabs.setActiveTab}
            />
          )
        }
        dirty={dirty}
        busy={saving}
        onClose={back}
        footer={
          result ? (
            <SheetCancel>Close</SheetCancel>
          ) : (
            <DialogStepFooter
              stepIndex={tabs.stepIndex}
              stepCount={tabs.stepCount}
              nextStepLabel={tabs.nextTabId === 'items' ? 'Items' : undefined}
              onBack={tabs.goBack}
              onNext={tabs.goNext}
              cancel={<SheetCancel />}
              formId={formId}
              leading={
                <span className={cn(chromeText.sm, 'text-ink2')}>
                  Total{' '}
                  <span className="erp-num font-semibold text-ink">
                    {formatMoney(total, currency)}
                  </span>
                </span>
              }
              submitLabel="Receive goods"
              submittingLabel="Receiving…"
              submitDisabled={!tracking}
              submitting={saving}
              allowEarlySubmit={Boolean(tracking && supplierId && filledItems > 0)}
            />
          )
        }
      >
        {result ? (
          <ReceivedPanel
            message={`${result.receipt_number || 'Goods receipt'} posted for ${formatMoney(num(result.total), currency)}.`}
            receiptId={result.receipt_id}
            billId={result.bill_id}
            againLabel="Receive another delivery"
            onAgain={reset}
          />
        ) : (
          <form
            id={formId}
            ref={formRef}
            onSubmit={(e) => void submit(e)}
            className="flex flex-col gap-4"
          >
            {error && <ErpFormError>{error}</ErpFormError>}
            {trackingFailed}
            {!tracking && !trackingFailed && (
              <p role="status">Checking serial and batch requirements…</p>
            )}
            <fieldset disabled={saving} className="m-0 min-w-0 border-0 p-0">
              {tabs.activeTab === 'header' ? (
                <div
                  className="grid grid-cols-1 gap-x-5 gap-y-4 sm:grid-cols-2"
                  {...dialogTabPanelProps(formId, 'header')}
                >
                  <Field label="Supplier" required error={problemAt('supplier')}>
                    <RefPicker
                      entity="Vendor"
                      name="supplier_id"
                      label="Supplier"
                      required
                      value={supplierId}
                      onChange={(id) => {
                        setSupplierId(id);
                        clearProblem('supplier');
                      }}
                    />
                  </Field>
                  <Field
                    label="Warehouse"
                    hint="Leave blank to use the company’s receiving warehouse."
                  >
                    <RefPicker
                      entity="Warehouse"
                      name="warehouse_id"
                      value={warehouseId}
                      onChange={setWarehouseId}
                    />
                  </Field>
                  <Field label="Received on" error={problemAt('date')}>
                    <TextInput
                      type="date"
                      value={date}
                      max={today}
                      onChange={(e) => {
                        setDate(e.target.value);
                        clearProblem('date');
                      }}
                    />
                  </Field>
                  <Field label="Supplier reference" hint="Their delivery note or invoice number.">
                    <TextInput
                      placeholder="Delivery note 4471"
                      value={reference}
                      onChange={(e) => setReference(e.target.value)}
                    />
                  </Field>
                  <Field label="Note" className="sm:col-span-2">
                    <TextInput
                      placeholder="One carton was wet."
                      value={notes}
                      onChange={(e) => setNotes(e.target.value)}
                    />
                  </Field>
                </div>
              ) : (
                <div
                  className="flex flex-col overflow-hidden rounded-md border border-edge bg-surface-75"
                  {...dialogTabPanelProps(formId, 'items')}
                >
                  <ul className="divide-y divide-edge" aria-label="Items received">
                    {lines.map((line, index) => (
                      <QuickLineRow
                        key={line.key}
                        line={line}
                        index={index}
                        tracked={trackingOf(line)}
                        units={units.unitsOf(line.productId, line.variantId)}
                        own={units.ownUnitOf(line.productId, line.variantId)}
                        currency={currency}
                        canRemove={lines.length > 1}
                        onDuplicate={() => duplicateLine(line)}
                        onChange={(patch) => update(line.key, patch)}
                        onRemove={() => removeLine(line.key)}
                        problemAt={(field) => problemAt(field, line.key)}
                        itemRef={(el) => {
                          if (el) itemInputs.current.set(line.key, el);
                          else itemInputs.current.delete(line.key);
                        }}
                        onDefaultCost={(cost) =>
                          setDefaults((prev) =>
                            prev.get(line.key) === cost ? prev : new Map(prev).set(line.key, cost),
                          )
                        }
                      />
                    ))}
                  </ul>
                  <div className="flex flex-wrap gap-2 border-t border-edge px-3 py-2">
                    <Btn
                      ref={addLineRef}
                      variant="ghost"
                      size="xs"
                      icon={<PlusIcon className="size-3.5" />}
                      onClick={addLine}
                    >
                      Add an item
                    </Btn>
                    {removed && (
                      <Btn type="button" variant="quiet" size="xs" onClick={undoRemoval}>
                        Undo removal
                      </Btn>
                    )}
                  </div>
                </div>
              )}
            </fieldset>
          </form>
        )}
      </Sheet>
    </ErpPage>
  );
}
