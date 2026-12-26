import { useState, type FormEvent } from 'react';
import { BoxesIcon } from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, focusRing, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { dayMediumLabel } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { countOf, formatDateTime } from '@erp/kit/format';
import { str } from '@erp/kit/supplyStock';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed, SearchField } from '@erp/components/HubParts';
import { ErpSection, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { CELL, TextLink } from '../components/links';
import { recordsById } from '../lib/stockNames';
import { BatchTraceView } from './BatchTraceParts';

const FIELDS = ['id', 'batch_number', 'product_id', 'expiry_date', 'quantity', 'created_at'];

async function findBatches(
  options: { readonly number: string } | null,
  signal: AbortSignal,
): Promise<{ readonly items: readonly ErpRecord[]; readonly names: Map<string, ErpRecord> }> {
  const page = await listEntities('Batch', {
    size: options ? 50 : 8,
    sort: '-created_at',
    ...(options ? { filter: { batch_number: options.number } } : {}),
    fields: FIELDS,
    signal,
  });
  const names = await recordsById(
    'Product',
    page.items.map((b) => str(b['product_id'])),
    ['id', 'name'],
    signal,
  );
  return { items: page.items, names };
}

/**
 * `/erp/inventory/batch-trace?batch=`: look a batch up by its number (typed or
 * scanned) and follow it: the supplier that sent it, where its units are now,
 * and every customer who received some, which is the list a recall needs.
 */
export default function BatchTracePage() {
  const [query, setQuery] = useQueryParam('batch', '');
  const [chosenId, setChosenId] = useQueryParam('id', '');
  const [text, setText] = useState(query);
  const [shownQuery, setShownQuery] = useState(query);
  if (shownQuery !== query) {
    setShownQuery(query);
    setText(query);
  }
  const found = useErpResource(
    query && !chosenId ? `entity:Batch:trace:${query}` : null,
    (signal) => findBatches({ number: query }, signal),
  );
  const recent = useErpResource(query || chosenId ? null : 'entity:Batch:trace-recent', (signal) =>
    findBatches(null, signal),
  );
  const matches = found.data?.items ?? [];
  const batchId = chosenId || (matches.length === 1 ? String(matches[0]?.id) : '');

  const trace = (number: string) => {
    setQuery(number || null, { push: true });
    setChosenId(null, { push: true });
  };
  const submit = (event: FormEvent) => {
    event.preventDefault();
    trace(text.trim());
  };
  const list = (label: string, data: NonNullable<typeof found.data>) => (
    <ul className="divide-y divide-edge" aria-label={label}>
      {data.items.map((b) => (
        <li key={String(b.id)}>
          <button
            type="button"
            tabIndex={0}
            onClick={() => setChosenId(String(b.id), { push: true })}
            className={cn(
              focusRing,
              chromeText.sm,
              CELL,
              'flex min-h-8 w-full items-center justify-between gap-2 text-start hover:bg-panel2',
            )}
          >
            <span className="min-w-0 truncate text-ink">
              <span className="font-mono">{str(b['batch_number'])}</span>
              {` · ${str(data.names.get(str(b['product_id']))?.['name']) || 'Product'}`}
            </span>
            <span className={cn(chromeText.xs, 'shrink-0 text-ink3')}>
              {b['expiry_date']
                ? `Expires ${dayMediumLabel(str(b['expiry_date']).slice(0, 10))}`
                : `Received ${formatDateTime(str(b['created_at']))}`}
            </span>
          </button>
        </li>
      ))}
    </ul>
  );

  return (
    <ErpPage
      size="default"
      icon={BoxesIcon}
      eyebrow="Inventory"
      title="Trace a batch"
      description="Find a batch by its number and see which supplier sent it, where it is now, and which customers received it."
    >
      <ErpStack>
        <form onSubmit={submit} className="max-w-xl" role="search">
          <ErpToolbar
            label="Find a batch"
            start={
              <SearchField
                value={text}
                onChange={setText}
                label="Batch number"
                placeholder="Type or scan a batch number"
                className="flex-1 font-mono"
                slashFocus
              />
            }
            end={
              <Btn variant="primary" type="submit" disabled={!text.trim()}>
                Trace
              </Btn>
            }
          />
        </form>

        {batchId ? (
          <BatchTraceView key={batchId} batchId={batchId} />
        ) : !query ? (
          <ErpSection title="Recently received" count={recent.data?.items.length || undefined}>
            {recent.error && !recent.data ? (
              <LoadFailed
                title="Could not load batches"
                error={recent.error}
                onRetry={recent.reload}
                bare
              />
            ) : !recent.data ? (
              <div className="p-[var(--erp-panel-pad,0.75rem)]">
                <Skeleton className="h-20" />
              </div>
            ) : recent.data.items.length === 0 ? (
              <EmptyState
                icon={<BoxesIcon />}
                title="No batches yet"
                hint="Products that track batches record them when goods are received."
              />
            ) : (
              list('Recently received batches', recent.data)
            )}
          </ErpSection>
        ) : found.error && !found.data ? (
          <LoadFailed
            title="Could not look the batch up"
            error={found.error}
            onRetry={found.reload}
          />
        ) : !found.data ? (
          <Skeleton className="h-40" ariaLabel="Looking the batch up" />
        ) : matches.length === 0 ? (
          <EmptyState
            icon={<BoxesIcon />}
            title={`No batch has the number ${query}`}
            hint="Batch numbers match exactly; check the characters, or find it in the batches list."
            action={
              <span className="flex flex-wrap items-center justify-center gap-3">
                <TextLink
                  to={`${erpModulePath('inventory', 'batches')}?q=${encodeURIComponent(query)}`}
                  size="sm"
                >
                  Search the list
                </TextLink>
                <Btn variant="quiet" onClick={() => trace('')}>
                  Clear the search
                </Btn>
              </span>
            }
          />
        ) : (
          <ErpSection
            title={`${countOf(matches.length, 'product')} have a batch with this number`}
            description="Pick the one to trace"
          >
            {list('Batches with this number', found.data)}
          </ErpSection>
        )}
      </ErpStack>
    </ErpPage>
  );
}
