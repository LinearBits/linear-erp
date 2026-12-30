import { useMemo, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { ClipboardCheckIcon, ListChecksIcon, PlayIcon } from 'lucide-react';
import { Btn, chromeText, cn, Field, Skeleton, TextArea, TextInput } from '@linearbits/sdk/ui';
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
import {
  ErpColumns,
  ErpEmpty,
  ErpSection,
  ErpStack,
  ErpSwitch,
  ErpToolbar,
} from '@erp/components/PageKit';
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

  const start = async () => {
    if (!canStart || starting) return;
    if (!warehouse) {
      setError('Choose the warehouse you are counting.');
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
      <ErpStack>
        <ErpSection
          title="Being counted"
          landmark
          count={open.data ? visible.length : undefined}
          description="Join one, or go on where you stopped"
          actions={
            <RefreshButton
              loading={open.loading}
              updatedAt={open.updatedAt}
              onClick={open.reload}
            />
          }
        >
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
            <div className="p-[var(--erp-panel-pad,0.75rem)]">
              <LoadFailed
                what="the counts in progress"
                error={open.error}
                onRetry={open.reload}
                retryLabel="Retry"
              />
            </div>
          ) : !open.data ? (
            <div className="p-[var(--erp-panel-pad,0.75rem)]">
              <Skeleton className="h-12" ariaLabel="Loading the counts in progress" />
            </div>
          ) : open.data.counts.length === 0 ? (
            <ErpEmpty className="py-3" title="Nobody is counting now" />
          ) : visible.length === 0 ? (
            <NoMatches query={search} onClear={clearFilters} title="No matching counts" bare />
          ) : (
            <ul className="divide-y divide-edge">
              {visible.map((count) => (
                <li
                  key={count.id}
                  className="flex flex-wrap items-center gap-x-3 gap-y-1 px-[var(--erp-panel-pad,0.75rem)] py-2"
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
                      guard(() => void navigate(erpModulePath('inventory', `count/${count.id}`)));
                    }}
                  >
                    Continue counting
                  </ButtonLink>
                </li>
              ))}
            </ul>
          )}
          {open.data?.more && (
            <p className="px-[var(--erp-panel-pad,0.75rem)] py-2">
              <TextLink to={`${erpModulePath('inventory', 'counts')}?status=in_progress`}>
                See all of them
              </TextLink>
            </p>
          )}
        </ErpSection>
        <ErpSection title="Start a count" padded collapsible={false}>
          <ErpStack
            tight
            as="form"
            onSubmit={(e) => {
              e.preventDefault();
              void start();
            }}
          >
            {warehouse && nearby.length > 0 && (
              <div className="flex flex-wrap items-center gap-2">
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
                  }}
                >
                  Show those counts
                </Btn>
              </div>
            )}
            <ErpColumns
              from="md"
              template="minmax(0, 20rem) minmax(0, 1fr)"
              className="gap-[var(--erp-gap,0.5rem)]"
            >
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
                  className="max-w-40"
                  autoComplete="off"
                  maxLength={40}
                  value={bins}
                  onChange={(e) => setBins(e.target.value)}
                />
              </Field>
            </ErpColumns>
            <Field label="Notes">
              <TextArea
                placeholder="Monthly count of the fast sellers."
                rows={2}
                value={notes}
                onChange={(e) => setNotes(e.target.value)}
              />
            </Field>
            {error && <ErpFormError>{error}</ErpFormError>}
            <ErpToolbar
              label="Start the count"
              className="border-t border-edge pt-[var(--erp-gap,0.5rem)]"
              start={
                <span className={cn(chromeText.xs, 'text-ink3')}>
                  You can keep selling while you count.
                </span>
              }
              end={
                <Btn
                  type="submit"
                  variant="primary"
                  loading={starting}
                  disabled={!canStart}
                  icon={<PlayIcon className="size-3.5" />}
                >
                  Start counting
                </Btn>
              }
            />
          </ErpStack>
        </ErpSection>
      </ErpStack>
      {prompt}
    </ErpPage>
  );
}
