import { useEffect, useId, useMemo, useRef, useState, type FormEvent } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import { ArrowLeftRightIcon, PlusIcon } from 'lucide-react';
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
  Skeleton,
  TextArea,
  useDialogTabs,
  useToast,
} from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { collectPages } from '@erp/kit/collectPages';
import type { ErpRecord } from '@erp/kit/entity';
import { countOf, formatQuantity, showingOf } from '@erp/kit/format';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useBins } from '@erp/hooks/useBins';
import { useRefLabels } from '@erp/hooks/useRefLabels';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { SearchField } from '@erp/components/HubParts';
import { ErpPage } from '@erp/components/ErpPage';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { ErpSwitch } from '@erp/components/PageKit';
import { RefPicker } from '@erp/components/RefPicker';
import { ConfirmDialog } from '@erp/components/Sheet';
import { readTransferLink } from '@erp/kit/transferDraft';
import { PRODUCT_REF, refreshStock, VARIANT_REF } from '../lib/fields';
import {
  availableQuantity,
  firstOverdrawnLine,
  firstRepeatedSerial,
  type TransferTake,
} from '../lib/stockInsights';
import { TRACKING_UNKNOWN, useTracking } from '@erp/components/productTracking';
import { text } from './tracking';
import { TransferLineRow, type TransferLine, type TransferProblem } from './TransferLineRow';
import {
  blankTransferLine as blankLine,
  FIRST_TRANSFER_LINE as FIRST_LINE,
  transferLinesAskedFor as linesAskedFor,
} from './transferHelpers';

const STOCK_PAGES = 10;
const LINE_REFS = [PRODUCT_REF, VARIANT_REF];

/**
 * A transfer's header and lines, sent as one `createStockTransfer`; the server
 * holds the lines' stock in the source warehouse until it ships. Lines pick
 * from what the source warehouse has available. Another page can open it filled
 * in (`transferLink`): the reorder suggestions do.
 */
export default function NewTransferPage() {
  const toast = useToast();
  const navigate = useNavigate();
  const [query] = useSearchParams();
  const [asked, setAsked] = useState(() => readTransferLink(query));
  const [from, setFrom] = useState(asked?.from ?? '');
  const [to, setTo] = useState(asked?.to ?? '');
  const [suggestions, setSuggestions] = useState({ missing: 0, reduced: 0 });
  const [search, setSearch] = useState('');
  const [autoFrom, setAutoFrom] = useState('');
  const [autoTo, setAutoTo] = useState('');
  const routeAutoApplied = useRef({ from: false, to: false });
  const [lines, setLines] = useState<readonly TransferLine[]>(FIRST_LINE);
  const [notes, setNotes] = useState('');
  const [receiveNow, setReceiveNow] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [invalid, setInvalid] = useState<TransferProblem | null>(null);
  const [failedTries, setFailedTries] = useState(0);
  const [saving, setSaving] = useState(false);
  const [pendingFrom, setPendingFrom] = useState<string | null>(null);
  const idBase = useId();
  // Kept across retries: a retry of a transfer already recorded returns it.
  const attempt = useRef(crypto.randomUUID());
  const submitting = useRef(false);
  const formRef = useRef<HTMLFormElement>(null);
  const addLineRef = useRef<HTMLButtonElement>(null);
  const tabIds = useMemo(() => ['route', 'items', 'notes'] as const, []);
  const tabs = useDialogTabs(tabIds);
  const dirty = Boolean(
    from !== autoFrom ||
    to !== autoTo ||
    notes.trim() ||
    receiveNow ||
    lines.length > 1 ||
    lines.some((l) => l.stockId || l.quantity.trim() || l.serials.length || l.batch),
  );
  const back = () => void navigate(erpModulePath('inventory', 'transfers'));

  useEffect(() => {
    if (failedTries > 0) focusFirstInvalid(formRef.current);
  }, [failedTries]);

  const activeWarehouses = useErpResource('entity:Warehouse:transfer-active', (signal) =>
    listEntities('Warehouse', {
      size: 10,
      sort: 'name',
      filter: { is_active: true },
      fields: ['id', 'name', 'warehouse_type', 'is_active', 'archived'],
      signal,
    }),
  );
  useEffect(() => {
    const active = (activeWarehouses.data?.items ?? []).filter(
      (w) => w['is_active'] !== false && !w['archived'] && typeof w.id === 'string',
    );
    if (active.length < 2) return;
    if (!from && !routeAutoApplied.current.from) {
      const main =
        active.find((w) => w['warehouse_type'] === 'main') ??
        (active.length === 2 ? active[0] : undefined);
      if (main && typeof main.id === 'string' && main.id !== to) {
        routeAutoApplied.current.from = true;
        setAutoFrom(main.id);
        setFrom(main.id);
      }
      return;
    }
    if (from && !to && active.length === 2 && !routeAutoApplied.current.to) {
      const other = active.find((w) => w.id !== from);
      if (other && typeof other.id === 'string') {
        routeAutoApplied.current.to = true;
        if (from === autoFrom) setAutoTo(other.id);
        setTo(other.id);
      }
    }
  }, [activeWarehouses.data, autoFrom, from, to]);

  // Most available first, so a long list cut off leaves out empty rows.
  const stock = useErpResource(from ? `entity:StockLevel:transfer:${from}` : null, (signal) =>
    collectPages(
      (page, size) =>
        listEntities('StockLevel', {
          page,
          size,
          sort: '-quantity_available',
          filter: { warehouse_id: from },
          signal,
        }),
      { maxPages: STOCK_PAGES },
    ),
  );
  const stockRows = useMemo(
    () => (stock.data?.items ?? []).filter((row) => availableQuantity(row) > 0),
    [stock.data],
  );
  if (asked && stock.data) {
    const wanted = linesAskedFor(asked.items, stockRows);
    setAsked(null);
    setSuggestions({ missing: wanted.missing, reduced: wanted.reduced });
    if (wanted.lines.length > 0) setLines(wanted.lines);
  }
  const labels = useRefLabels(LINE_REFS, stockRows);
  const stockById = useMemo(
    () => new Map(stockRows.map((row) => [String(row.id), row])),
    [stockRows],
  );
  const { of: tracking, failed: trackingFailed } = useTracking(
    stockRows.map((row) => text(row, 'product_id')),
    stockRows.map((row) => text(row, 'product_variant_id')),
  );
  const binOf = useBins(
    from,
    lines.map((line) => text(stockById.get(line.stockId) ?? {}, 'product_id')),
  );
  const trackingOf = (row: ErpRecord | undefined) =>
    row && tracking ? tracking(text(row, 'product_id'), text(row, 'product_variant_id')) : null;

  const itemName = (row: ErpRecord) => {
    const product = labels.get(text(row, 'product_id')) ?? 'Product';
    const variantId = text(row, 'product_variant_id');
    const variant = variantId ? ` · ${labels.get(variantId) ?? 'variant'}` : '';
    return `${product}${variant}`;
  };
  const stockLabel = (row: ErpRecord) =>
    `${itemName(row)} — ${formatQuantity(availableQuantity(row))} available`;
  const term = search.trim().toLowerCase();
  const matches = term
    ? stockRows.filter((row) => itemName(row).toLowerCase().includes(term))
    : stockRows;
  const quantities = lines.map((line) =>
    trackingOf(stockById.get(line.stockId))?.serial ? line.serials.length : Number(line.quantity),
  );
  const requested = quantities.map((amount) =>
    Number.isFinite(amount) && amount > 0 ? amount : 0,
  );
  const totals = new Map<string, number>();
  for (const [index, line] of lines.entries()) {
    totals.set(line.stockId, (totals.get(line.stockId) ?? 0) + (requested[index] ?? 0));
  }

  const resetSource = (id: string) => {
    setFrom(id);
    setLines(FIRST_LINE);
    setAsked(null);
    setSuggestions({ missing: 0, reduced: 0 });
    setSearch('');
    setInvalid(null);
  };

  const changeFrom = (id: string) => {
    if (id === from) return;
    if (lines.some((line) => line.stockId || line.quantity)) {
      setPendingFrom(id);
      return;
    }
    resetSource(id);
  };

  const updateLine = (key: number, patch: Partial<Omit<TransferLine, 'key'>>) => {
    setLines((prev) => prev.map((line) => (line.key === key ? { ...line, ...patch } : line)));
    if (invalid?.line === key) setInvalid(null);
  };
  const lineProblem = (key: number) => (invalid?.line === key ? invalid : null);
  const addLine = () => {
    setLines((prev) => [...prev, blankLine(Math.max(...prev.map((l) => l.key)) + 1)]);
    window.requestAnimationFrame(() => {
      const items = formRef.current?.querySelectorAll<HTMLElement>('[data-line-item]');
      items?.[items.length - 1]?.focus();
    });
  };
  const removeLine = (key: number) => {
    setLines((prev) => prev.filter((l) => l.key !== key));
    if (invalid?.line === key) setInvalid(null);
    window.requestAnimationFrame(() => addLineRef.current?.focus());
  };

  const buildItems = (): Record<string, unknown>[] | TransferProblem => {
    if (!from || !to) return { message: 'Pick the warehouse stock leaves and the one it goes to.' };
    if (from === to) return { message: 'The two warehouses must be different.', field: 'to' };
    if (!tracking)
      return {
        message: trackingFailed
          ? TRACKING_UNKNOWN
          : 'Still checking which items track serial numbers or batches.',
      };
    const items: Record<string, unknown>[] = [];
    const takes: TransferTake[] = [];
    for (const [index, line] of lines.entries()) {
      const row = stockById.get(line.stockId);
      const tracked = trackingOf(row);
      const quantity = quantities[index] ?? 0;
      if (!row || !Number.isFinite(quantity) || quantity <= 0) {
        return tracked?.serial
          ? { message: `Line ${index + 1}: tick the serial number of each unit that moves.` }
          : {
              message: `Line ${index + 1} needs an item and a quantity above zero.`,
              line: line.key,
              field: row ? 'quantity' : 'item',
            };
      }
      if (quantity > availableQuantity(row))
        return {
          message: `Line ${index + 1} asks for more than is available.`,
          line: line.key,
          field: 'quantity',
        };
      if (tracked?.batch && !line.batch)
        return {
          message: `Line ${index + 1}: choose the batch it comes from.`,
          line: line.key,
          field: 'batch',
        };
      takes.push({
        stockId: line.stockId,
        quantity,
        serials: tracked?.serial ? line.serials : undefined,
      });
      const variantId = text(row, 'product_variant_id');
      items.push({
        product_id: text(row, 'product_id'),
        ...(variantId ? { variant_id: variantId } : {}),
        quantity,
        ...(tracked?.serial ? { serial_numbers: line.serials } : {}),
        ...(tracked?.batch ? { batch_number: line.batch } : {}),
      });
    }
    const repeated = firstRepeatedSerial(takes);
    if (repeated)
      return {
        message: `Line ${repeated.index + 1}: serial number ${repeated.serial} is already on another line.`,
      };
    const over = firstOverdrawnLine(takes, (id) => {
      const row = stockById.get(id);
      return row ? availableQuantity(row) : 0;
    });
    if (over)
      return {
        message: `Line ${over.index + 1}: with the lines above, this item asks for ${formatQuantity(over.asked)}; only ${formatQuantity(over.available)} available.`,
        line: lines[over.index]?.key,
        field: 'quantity',
      };
    return items;
  };

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (saving || submitting.current) return;
    const items = buildItems();
    if (!Array.isArray(items)) {
      setInvalid(items.field ? items : null);
      setError(items.field ? null : items.message);
      if (items.field === 'to') tabs.setActiveTab('route');
      else if (items.field) tabs.setActiveTab('items');
      if (items.field) setFailedTries((n) => n + 1);
      return;
    }
    submitting.current = true;
    setSaving(true);
    setError(null);
    setInvalid(null);
    try {
      await callErpFunction('createStockTransfer', {
        id: attempt.current,
        from_warehouse_id: from,
        to_warehouse_id: to,
        items,
        ...(notes.trim() ? { notes: notes.trim() } : {}),
        ...(receiveNow ? { receive_now: true } : {}),
      });
      attempt.current = crypto.randomUUID();
      invalidateErpResources('entity:StockTransfer:');
      refreshStock();
      toast.push(receiveNow ? 'Transfer recorded and received' : 'Transfer created', 'success');
      void navigate(erpModulePath('inventory', 'transfers'));
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'The transfer was not created.');
    } finally {
      submitting.current = false;
      setSaving(false);
    }
  };

  const routeReady = Boolean(from && to && from !== to);
  const pickedCount = lines.filter((l) => Boolean(l.stockId)).length;
  const stepTabItems = [
    {
      id: 'route' as const,
      label: 'Route',
      description: routeReady ? 'Ready' : from === to && from ? 'Must differ' : '2 required',
      status:
        invalid?.field === 'to'
          ? ('error' as const)
          : routeReady
            ? ('complete' as const)
            : ('pending' as const),
    },
    {
      id: 'items' as const,
      label: 'Items',
      description: `${pickedCount} of ${lines.length} picked`,
      status:
        invalid && invalid.field !== 'to'
          ? ('error' as const)
          : pickedCount > 0
            ? ('complete' as const)
            : ('pending' as const),
    },
    {
      id: 'notes' as const,
      label: 'Notes',
      description: receiveNow ? 'Receive now' : notes.trim() ? 'Note added' : 'Optional',
      status: receiveNow || notes.trim() ? ('complete' as const) : ('optional' as const),
    },
  ];
  const nextLabel =
    tabs.nextTabId === 'items' ? 'Items' : tabs.nextTabId === 'notes' ? 'Notes' : undefined;

  return (
    <ErpPage
      size="default"
      icon={ArrowLeftRightIcon}
      eyebrow="Inventory"
      title="New transfer"
      description="Move stock from one warehouse to another. It leaves the source when shipped and arrives when received."
    >
      <Sheet
        open
        size="lg"
        title="New transfer"
        subtitle="Move stock from one warehouse to another. Stock is held in the source until it ships."
        leading={
          <span aria-hidden="true" className="erp-chip size-8 text-accent">
            <ArrowLeftRightIcon className="size-4" strokeWidth={1.6} />
          </span>
        }
        scrollResetKey={tabs.activeTab}
        tabs={
          <DialogStepTabs
            idPrefix={idBase}
            surface="overlay"
            aria-label="Transfer sections"
            items={stepTabItems}
            value={tabs.activeTab}
            onChange={tabs.setActiveTab}
          />
        }
        dirty={dirty}
        busy={saving}
        onClose={back}
        footer={
          <DialogStepFooter
            stepIndex={tabs.stepIndex}
            stepCount={tabs.stepCount}
            nextStepLabel={nextLabel}
            onBack={tabs.goBack}
            onNext={tabs.goNext}
            cancel={<SheetCancel />}
            formId={idBase}
            submitLabel="Create transfer"
            submittingLabel="Creating…"
            submitting={saving}
            allowEarlySubmit={routeReady && pickedCount > 0}
          />
        }
      >
        <form
          id={idBase}
          ref={formRef}
          noValidate
          onSubmit={(e) => void submit(e)}
          className="flex flex-col gap-4"
        >
          {error && <ErpFormError>{error}</ErpFormError>}
          <fieldset disabled={saving} className="m-0 min-w-0 border-0 p-0">
            {tabs.activeTab === 'route' ? (
              <div
                className="grid grid-cols-1 gap-x-5 gap-y-4 sm:grid-cols-2"
                {...dialogTabPanelProps(idBase, 'route')}
              >
                <Field label="From warehouse" required>
                  <RefPicker
                    entity="Warehouse"
                    name="from_warehouse_id"
                    label="From warehouse"
                    required
                    value={from}
                    onChange={changeFrom}
                  />
                </Field>
                <Field
                  label="To warehouse"
                  required
                  error={invalid?.field === 'to' ? invalid.message : undefined}
                >
                  <RefPicker
                    entity="Warehouse"
                    name="to_warehouse_id"
                    label="To warehouse"
                    required
                    value={to}
                    onChange={(id) => {
                      setTo(id);
                      if (invalid?.field === 'to') setInvalid(null);
                    }}
                  />
                </Field>
              </div>
            ) : tabs.activeTab === 'items' ? (
              <div className="flex flex-col gap-3" {...dialogTabPanelProps(idBase, 'items')}>
                {!from && (
                  <p className={cn(chromeText.xs, 'text-ink3')}>
                    Pick the source warehouse to see what it has.
                  </p>
                )}
                {from && stock.error && !stock.data && (
                  <LoadFailed
                    what="what this warehouse holds"
                    error={stock.error}
                    onRetry={stock.reload}
                    retryLabel="Retry"
                  />
                )}
                {from && trackingFailed}
                {from && !stock.data && !stock.error && (
                  <Skeleton className="h-9" ariaLabel="Loading what this warehouse holds" />
                )}
                {suggestions.missing > 0 && (
                  <p
                    role="status"
                    className={cn(chromeText.xs, 'text-ink3')}
                  >{`${countOf(suggestions.missing, 'suggested item')} no longer available here, so left out.`}</p>
                )}
                {suggestions.reduced > 0 && (
                  <p
                    role="status"
                    className={cn(chromeText.xs, 'text-ink3')}
                  >{`Reduced ${countOf(suggestions.reduced, 'suggested quantity', 'suggested quantities')} to the available stock.`}</p>
                )}
                {from && stockRows.length > 1 && (
                  <SearchField
                    label="Search transfer items"
                    placeholder="Product or variant"
                    value={search}
                    onChange={setSearch}
                    onClear={() => setSearch('')}
                  />
                )}
                {from && term && stockRows.length > 0 && matches.length === 0 && (
                  <p role="status" className={cn(chromeText.xs, 'text-ink3')}>
                    No matching items in the loaded stock.
                  </p>
                )}
                {from && stock.data && stockRows.length === 0 && (
                  <p className={cn(chromeText.xs, 'text-ink3')}>
                    Nothing is available in this warehouse.
                  </p>
                )}
                {from &&
                  lines.map((line, index) => {
                    const row = stockById.get(line.stockId);
                    return (
                      <TransferLineRow
                        key={line.key}
                        line={line}
                        index={index}
                        idBase={idBase}
                        warehouseId={from}
                        row={row}
                        bin={
                          row ? binOf(text(row, 'product_id'), text(row, 'product_variant_id')) : ''
                        }
                        tracked={trackingOf(row)}
                        stockRows={matches}
                        otherQuantity={(totals.get(line.stockId) ?? 0) - (requested[index] ?? 0)}
                        stockLabel={stockLabel}
                        problem={lineProblem(line.key)}
                        canRemove={lines.length > 1}
                        onChange={(patch) => updateLine(line.key, patch)}
                        onRemove={() => removeLine(line.key)}
                      />
                    );
                  })}
                {from && (
                  <div>
                    <Btn
                      ref={addLineRef}
                      variant="ghost"
                      icon={<PlusIcon className="size-3.5" />}
                      onClick={addLine}
                    >
                      Add item
                    </Btn>
                  </div>
                )}
                {stock.data?.truncated && (
                  <p
                    className={cn(chromeText.xs, 'text-ink3')}
                  >{`${showingOf(stockRows.length, stock.data?.total ?? 0, 'stocked item')} of this warehouse.`}</p>
                )}
              </div>
            ) : (
              <div className="flex flex-col gap-4" {...dialogTabPanelProps(idBase, 'notes')}>
                <Field label="Notes">
                  <TextArea
                    placeholder="Stock for the weekend market."
                    rows={3}
                    value={notes}
                    onChange={(e) => setNotes(e.target.value)}
                  />
                </Field>
                <ErpSwitch
                  label="It has already arrived: ship and receive it now"
                  hint="The stock leaves the source and lands in the destination in one step."
                  checked={receiveNow}
                  onChange={setReceiveNow}
                />
              </div>
            )}
          </fieldset>
        </form>
      </Sheet>
      <ConfirmDialog
        open={pendingFrom !== null}
        title="Change the source warehouse?"
        body="The items you added come from the current warehouse. Changing it clears them."
        confirmLabel="Change and clear items"
        cancelLabel="Keep this warehouse"
        onConfirm={() => {
          if (pendingFrom !== null) resetSource(pendingFrom);
          setPendingFrom(null);
        }}
        onClose={() => setPendingFrom(null)}
      />
    </ErpPage>
  );
}
