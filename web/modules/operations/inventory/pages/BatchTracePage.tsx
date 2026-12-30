import { useState, type FormEvent } from 'react';
import { BoxesIcon } from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, focusRing, Pager, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { dayMediumLabel } from '@erp/kit/days';
import { countOf, formatDateTime, formatQuantity } from '@erp/kit/format';
import { str } from '@erp/kit/supplyStock';
import { listEntities } from '@erp-platform/api/client';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed, SearchField } from '@erp/components/HubParts';
import { ErpSection, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { CELL, TextLink } from '../components/links';
import { batchProducts } from '../lib/batchReads';
import { BatchTraceView } from './BatchTraceParts';

const FIELDS = ['id', 'batch_number', 'product_id', 'expiry_date', 'quantity', 'created_at'];
const PAGE_SIZE = 50;

async function findBatches(
  options: { readonly number: string; readonly page: number } | null,
  signal: AbortSignal,
  canSeeProducts: boolean,
) {
  const page = await listEntities('Batch', {
    size: options ? PAGE_SIZE : 8,
    page: options?.page ?? 1,
    sort: '-created_at',
    ...(options ? { filter: { batch_number: options.number } } : {}),
    fields: FIELDS,
    signal,
  });
  const names = await batchProducts(
    page.items.map((b) => str(b['product_id'])),
    signal,
    canSeeProducts,
  );
  return { items: page.items, names, total: page.total, hasMore: page.hasMore };
}

/**
 * `/erp/inventory/batch-trace?batch=`: look a batch up by its number (typed or
 * scanned) and follow it: the supplier that sent it, where its units are now,
 * and every customer who received some, which is the list a recall needs.
 */
export default function BatchTracePage() {
  const [query, setQuery] = useQueryParam('batch', '');
  const [chosenId, setChosenId] = useQueryParam('id', '');
  const [pageParam, setPage] = useQueryParam('page', '');
  const requested = Number(pageParam);
  const page = Number.isSafeInteger(requested) && requested > 0 ? requested : 1;
  const canSeeProducts = useErpCan()('product:view');
  const visibility = canSeeProducts ? 'names' : 'ids';
  const [text, setText] = useState(query);
  const [shownQuery, setShownQuery] = useState(query);
  if (shownQuery !== query) {
    setShownQuery(query);
    setText(query);
  }
  const found = useReviewResource(
    query && !chosenId ? `entity:Batch:trace:${visibility}:${page}:${query}` : null,
    (signal) => findBatches({ number: query, page }, signal, canSeeProducts),
  );
  const recent = useReviewResource(
    query || chosenId ? null : `entity:Batch:trace-recent:${visibility}`,
    (signal) => findBatches(null, signal, canSeeProducts),
  );
  const matches = found.data?.items ?? [];
  const pages = Math.max(
    1,
    Math.ceil((found.data?.total ?? 0) / PAGE_SIZE),
    found.data?.hasMore ? page + 1 : 1,
  );
  const unique = page === 1 && pages === 1 && matches.length === 1 && found.data?.total === 1;
  const batchId =
    chosenId || (unique && !found.lastError && !found.error ? str(matches[0]?.id) : '');

  const trace = (number: string) => {
    setQuery(number || null, { push: true, resets: ['id', 'page', 'show'] });
    if (number === query && !chosenId) (number ? found : recent).reload();
  };
  const submit = (event: FormEvent) => {
    event.preventDefault();
    trace(text.trim());
  };
  const list = (label: string, data: NonNullable<typeof found.data>) => (
    <ul className="divide-y divide-edge" aria-label={label}>
      {data.items.map((b) => {
        const product = data.names.get(str(b['product_id']));
        return (
          <li key={String(b.id)}>
            <button
              type="button"
              tabIndex={0}
              onClick={() => setChosenId(String(b.id), { push: true, resets: ['show'] })}
              className={cn(
                focusRing,
                chromeText.sm,
                CELL,
                'flex min-h-8 w-full items-center justify-between gap-2 text-start hover:bg-panel2',
              )}
            >
              <span className="min-w-0 break-words text-ink">
                <span className="font-mono">{str(b['batch_number'])}</span>
                {` · ${str(product?.['name']) || str(b['product_id']) || 'Product'}`}
                {str(product?.['sku']) && ` · ${str(product?.['sku'])}`}
                {b['quantity'] != null && ` · ${formatQuantity(Number(b['quantity']))} on hand`}
              </span>
              <span className={cn(chromeText.xs, 'shrink-0 text-ink3')}>
                {b['expiry_date']
                  ? `Expires ${dayMediumLabel(str(b['expiry_date']).slice(0, 10))}`
                  : `Received ${formatDateTime(str(b['created_at']))}`}
              </span>
            </button>
          </li>
        );
      })}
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
            {recent.error || recent.lastError ? (
              <LoadFailed
                title="Could not load batches"
                error={recent.lastError || recent.error || ''}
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
        ) : found.error || found.lastError ? (
          <LoadFailed
            title="Could not look the batch up"
            error={found.lastError || found.error || ''}
            onRetry={found.reload}
          />
        ) : !found.data ? (
          <Skeleton className="h-40" ariaLabel="Looking the batch up" />
        ) : page > 1 && matches.length === 0 ? (
          <EmptyState
            icon={<BoxesIcon />}
            title="No batches on this page"
            action={<Btn onClick={() => setPage(null)}>First page</Btn>}
          />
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
            title={`${countOf(found.data.total, 'batch')} with this number`}
            description="Pick the one to trace"
          >
            {list('Batches with this number', found.data)}
            {pages > 1 && (
              <Pager
                page={page - 1}
                pageCount={pages}
                onPageChange={(next) => setPage(next > 0 ? String(next + 1) : null, { push: true })}
              />
            )}
          </ErpSection>
        )}
      </ErpStack>
    </ErpPage>
  );
}
