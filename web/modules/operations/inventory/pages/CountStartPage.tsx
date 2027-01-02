import { useId, useMemo, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { ClipboardCheckIcon, ListChecksIcon, PlayIcon } from 'lucide-react';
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
  TextInput,
  useDialogTabs,
} from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { labelFields, pickRecordLabel } from '@erp/kit/entity';
import { createRetryKey } from '@erp/kit/retryKey';
import { str } from '@erp/kit/supplyStock';
import { matchTerms } from '@erp/kit/termSearch';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { useErpCan } from '@erp/hooks/useErpSession';
import { ButtonLink } from '@erp/components/ButtonLink';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpPage } from '@erp/components/ErpPage';
import { LogicFlowButton } from '@erp/components/LogicFlowButton';
import { ErpEmpty, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import { NoMatches, SearchField } from '@erp/components/HubParts';
import { RefreshButton } from '@erp/components/RefreshButton';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { RefPicker } from '@erp/components/RefPicker';
import { Segments } from '@erp/components/Segments';
import { Timestamp } from '@erp/components/Timestamp';
import { TextLink } from '../components/links';
import { COUNT_TYPES, isCountType, type CountType } from '../lib/countSheet';
import { recordsById } from '../lib/stockNames';
import { COUNT_TYPE_LABEL } from './CountReviewParts';

interface OpenCount {
  readonly id: string;
  readonly number: string;
  readonly warehouse: string;
  readonly warehouseId: string;
  readonly scope: string;
  readonly type: string;
  readonly startedAt: string;
}

async function loadOpenCounts(signal: AbortSignal): Promise<{
  readonly counts: readonly OpenCount[];
  readonly more: boolean;
}> {
  const page = await listEntities('StockCount', {
    size: 50,
    sort: '-created_at',
    filter: { status: 'in_progress' },
    fields: ['id', 'count_number', 'warehouse_id', 'count_type', 'created_at', 'part'],
    signal,
  });
  const warehouses = await recordsById(
    'Warehouse',
    page.items.map((row) => str(row['warehouse_id'])),
    labelFields('Warehouse') ?? ['name'],
    signal,
  );
  return {
    more: page.hasMore === true || page.total > page.items.length,
    counts: page.items.map((row) => {
      const warehouse = warehouses.get(str(row['warehouse_id']));
      const part = row['part'] as
        | { category_name?: string; category_id?: string; bin_prefix?: string }
        | undefined;
      const scope = [
        str(part?.category_name) || (part?.category_id ? 'Selected category' : ''),
        part?.bin_prefix ? `Bins starting with ${part.bin_prefix}` : '',
      ]
        .filter(Boolean)
        .join(' · ');
      return {
        id: String(row.id),
        number: str(row['count_number']) || 'Stock count',
        warehouse: warehouse ? pickRecordLabel(warehouse) : '',
        warehouseId: str(row['warehouse_id']),
        scope: scope || 'Whole warehouse',
        type: COUNT_TYPE_LABEL[str(row['count_type'])] ?? '',
        startedAt: str(row['created_at']),
      };
    }),
  };
}

/**
 * `/erp/inventory/count?warehouse=&type=`: starts a stock count, of a whole
 * warehouse or of a category or some of its bins, and lists the counts people
 * are working on so that anyone can join or go on with one.
 */
export default function CountStartPage() {
  const navigate = useNavigate();
  const canStart = useErpCan()('stockcount:create');
  const formId = useId();
  const [warehouse, setWarehouse] = useQueryParam('warehouse', '');
  const [rawType, setType] = useQueryParam<CountType>('type', 'full_count');
  const type: CountType = isCountType(rawType) ? rawType : 'full_count';
  const [category, setCategory] = useState('');
  const [bins, setBins] = useState('');
  const [notes, setNotes] = useState('');
  const [search, setSearch] = useState('');
  const [hereOnly, setHereOnly] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [starting, setStarting] = useState(false);
  const retry = useRef(createRetryKey());
  const open = useErpResource('entity:StockCount:in-progress', loadOpenCounts);
  const typeHint = useMemo(() => COUNT_TYPES.find((t) => t.value === type)?.hint ?? '', [type]);
  const dirty = Boolean(category || bins.trim() || notes.trim());
  const { guard, prompt } = useUnsavedChanges(dirty && !starting, {
    body: 'The category, bins and notes for this new count have not been saved.',
  });
  const counts = open.data?.counts ?? [];
  const nearby = counts.filter((count) => count.warehouseId === warehouse);
  const matches = matchTerms(search);
  const visible = counts.filter(
    (count) =>
      (!hereOnly || !warehouse || count.warehouseId === warehouse) &&
      matches(count.number, count.warehouse, count.type, count.scope),
  );
  const clearFilters = () => {
    setHereOnly(false);
    setSearch('');
  };
  const tabIds = useMemo(() => ['start', 'active'] as const, []);
  const tabs = useDialogTabs(tabIds);
  const goBack = () => void navigate(erpModulePath('inventory', 'counts'));

  const start = async () => {
    if (!canStart || starting) return;
    if (!warehouse) {
      setError('Choose the warehouse you are counting.');
      tabs.setActiveTab('start');
      return;
    }
    const request = {
      warehouse_id: warehouse,
      count_type: type,
      ...(category ? { category_id: category } : {}),
      ...(bins.trim() ? { bin_prefix: bins.trim() } : {}),
      ...(notes.trim() ? { notes: notes.trim() } : {}),
    };
    setStarting(true);
    setError(null);
    try {
      const started = await callErpFunction<{ readonly stock_count_id: string }>(
        'startStockCount',
        // The same id when it is sent again, so that one count is started.
        { id: retry.current.keyFor(JSON.stringify(request)), ...request },
      );
      retry.current.settle();
      invalidateErpResources('entity:StockCount:');
      void navigate(erpModulePath('inventory', `count/${started.stock_count_id}`));
    } catch (err) {
      retry.current.settle(err);
      setError(err instanceof Error && err.message ? err.message : 'The count was not started.');
      setStarting(false);
    }
  };

  const stepTabItems = [
    {
      id: 'start' as const,
      label: 'New count',
      description: warehouse ? 'Warehouse selected' : '1 required',
      status: warehouse ? ('complete' as const) : ('pending' as const),
    },
    {
      id: 'active' as const,
      label: 'Being counted',
      description: open.data ? `${counts.length} in progress` : 'Loading…',
      status: counts.length > 0 ? ('warning' as const) : ('optional' as const),
    },
  ];

  return (
    <ErpPage
      size="default"
      icon={ClipboardCheckIcon}
      eyebrow="Inventory"
      title="Count stock"
      description="Several people can count together. What each one counts is saved as they go."
      actions={
        <ButtonLink
          to={erpModulePath('inventory', 'counts')}
          icon={<ListChecksIcon className="size-3.5" />}
        >
          Stock counts
        </ButtonLink>
      }
    >
      <Sheet
        open
        size="lg"
        title="Count stock"
        subtitle="Start a physical stock count or join one already underway."
        leading={
          <span aria-hidden="true" className="erp-chip size-8 text-accent">
            <ClipboardCheckIcon className="size-4" strokeWidth={1.6} />
          </span>
        }
        headerActions={
          <>
            <LogicFlowButton
              target={{
                kind: 'rule',
                id: 'inventory.adjustment_policy',
                title: 'Stock adjustment policy',
              }}
            >
              Adjustment policy flow
            </LogicFlowButton>
            <ButtonLink
              size="sm"
              variant="quiet"
              to={erpModulePath('inventory', 'counts')}
              icon={<ListChecksIcon className="size-3.5" />}
            >
              Stock counts
            </ButtonLink>
          </>
        }
        scrollResetKey={tabs.activeTab}
        tabs={
          <DialogStepTabs
            idPrefix={formId}
            surface="overlay"
            aria-label="Stock count sections"
            items={stepTabItems}
            value={tabs.activeTab}
            onChange={tabs.setActiveTab}
          />
        }
        busy={starting}
        onClose={() => guard(goBack)}
        footer={
          <DialogStepFooter
            stepIndex={tabs.stepIndex}
            stepCount={tabs.stepCount}
            nextStepLabel={tabs.nextTabId === 'active' ? 'Being counted' : undefined}
            onBack={tabs.goBack}
            onNext={tabs.goNext}
            cancel={<SheetCancel />}
            formId={formId}
            leading={
              <span className={cn(chromeText.xs, 'text-ink3')}>
                You can keep selling while you count.
              </span>
            }
            submitLabel="Start counting"
            submittingLabel="Starting…"
            submitIcon={<PlayIcon className="size-3.5" />}
            submitDisabled={!canStart}
            submitting={starting}
            allowEarlySubmit={canStart}
          />
        }
      >
        <form
          id={formId}
          onSubmit={(e) => {
            e.preventDefault();
            void start();
          }}
        >
          {error && <ErpFormError className="mb-3">{error}</ErpFormError>}
          {tabs.activeTab === 'start' ? (
            <div className="flex flex-col gap-4" {...dialogTabPanelProps(formId, 'start')}>
              {warehouse && nearby.length > 0 && (
                <div className="flex flex-wrap items-center gap-2 rounded-md border border-warn/35 bg-warn/10 px-3 py-2">
                  <span className={cn(chromeText.sm, 'text-warn')}>
                    {nearby.length === 1 ? 'A count is' : `${nearby.length} counts are`} already
                    underway in this warehouse.
                  </span>
                  <Btn
                    type="button"
                    variant="quiet"
                    size="xs"
                    onClick={() => {
                      setSearch('');
                      setHereOnly(true);
                      tabs.setActiveTab('active');
                    }}
                  >
                    Show those counts
                  </Btn>
                </div>
              )}
              <div className="grid grid-cols-1 gap-x-5 gap-y-4 sm:grid-cols-2">
                <Field label="Warehouse" required>
                  <RefPicker
                    entity="Warehouse"
                    name="warehouse_id"
                    label="Warehouse"
                    autoSelect="default"
                    required
                    value={warehouse}
                    onChange={(id) => setWarehouse(id || null)}
                  />
                </Field>
                <div className="flex flex-col gap-1">
                  <span className={cn(chromeText.xs, 'font-medium text-ink2')}>Kind of count</span>
                  <Segments
                    label="Kind of count"
                    options={COUNT_TYPES}
                    value={type}
                    onChange={(next) => setType(next === 'full_count' ? null : next)}
                  />
                  <span className={cn(chromeText.xs, 'text-ink3')}>{typeHint}</span>
                </div>
                <Field label="Only this category" hint="With what is under it. Blank for all.">
                  <RefPicker
                    entity="Category"
                    name="category_id"
                    label="Only this category"
                    allowCreate={false}
                    value={category}
                    onChange={setCategory}
                  />
                </Field>
                <Field
                  label="Only bins that start with"
                  hint="“A-” counts A-1, A-2 and so on. Blank for every bin."
                >
                  <TextInput
                    placeholder="A-"
                    autoComplete="off"
                    maxLength={40}
                    value={bins}
                    onChange={(e) => setBins(e.target.value)}
                  />
                </Field>
              </div>
              <Field label="Notes">
                <TextArea
                  placeholder="Monthly count of the fast sellers."
                  rows={2}
                  value={notes}
                  onChange={(e) => setNotes(e.target.value)}
                />
              </Field>
            </div>
          ) : (
            <div className="flex flex-col gap-3" {...dialogTabPanelProps(formId, 'active')}>
              <div className="flex flex-wrap items-center justify-between gap-2">
                <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
                  Join one, or go on where you stopped.
                </p>
                <RefreshButton
                  loading={open.loading}
                  updatedAt={open.updatedAt}
                  onClick={open.reload}
                />
              </div>
              {open.data && open.lastError && (
                <LoadFailed
                  quiet
                  what="the latest counts in progress"
                  error={open.lastError}
                  onRetry={open.reload}
                />
              )}
              {counts.length > 0 && (
                <ErpToolbar
                  label="Find counts in progress"
                  start={
                    <>
                      <SearchField
                        label="Search open counts"
                        placeholder="Count, warehouse, category or bin"
                        value={search}
                        onChange={setSearch}
                        onClear={() => setSearch('')}
                        className="w-64 max-w-full"
                        slashFocus
                      />
                      {warehouse && (
                        <ErpSwitch
                          label="Selected warehouse only"
                          checked={hereOnly}
                          onChange={setHereOnly}
                        />
                      )}
                    </>
                  }
                />
              )}
              {open.error && !open.data ? (
                <LoadFailed
                  what="the counts in progress"
                  error={open.error}
                  onRetry={open.reload}
                  retryLabel="Retry"
                />
              ) : !open.data ? (
                <Skeleton className="h-12" ariaLabel="Loading the counts in progress" />
              ) : open.data.counts.length === 0 ? (
                <ErpEmpty className="py-6" title="Nobody is counting now" />
              ) : visible.length === 0 ? (
                <NoMatches query={search} onClear={clearFilters} title="No matching counts" bare />
              ) : (
                <ul className="divide-y divide-edge rounded-md border border-edge bg-surface-75">
                  {visible.map((count) => (
                    <li
                      key={count.id}
                      className="flex flex-wrap items-center gap-x-3 gap-y-1 px-3 py-2.5"
                    >
                      <span className="min-w-0 flex-1">
                        <span className={cn(chromeText.sm, 'block text-ink')}>
                          {[count.number, count.warehouse].filter(Boolean).join(' · ')}
                        </span>
                        <span className={cn(chromeText.xs, 'text-ink3')}>
                          {count.type && `${count.type} · `}
                          {count.scope} · Started <Timestamp value={count.startedAt} />
                        </span>
                      </span>
                      <ButtonLink
                        to={erpModulePath('inventory', `count/${count.id}`)}
                        aria-label={`Continue counting ${count.number}`}
                        onClick={(event) => {
                          if (
                            !dirty ||
                            event.ctrlKey ||
                            event.metaKey ||
                            event.shiftKey ||
                            event.altKey
                          )
                            return;
                          event.preventDefault();
                          guard(
                            () => void navigate(erpModulePath('inventory', `count/${count.id}`)),
                          );
                        }}
                      >
                        Continue counting
                      </ButtonLink>
                    </li>
                  ))}
                </ul>
              )}
              {open.data?.more && (
                <p className="m-0">
                  <TextLink to={`${erpModulePath('inventory', 'counts')}?status=in_progress`}>
                    See all of them
                  </TextLink>
                </p>
              )}
            </div>
          )}
        </form>
      </Sheet>
      {prompt}
    </ErpPage>
  );
}
