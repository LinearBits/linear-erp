import { Link } from 'react-router-dom';
import { ChevronRightIcon, NetworkIcon, RefreshCwIcon } from 'lucide-react';
import { chromeText, cn, focusRing, RADIUS_CTRL, Skeleton } from '@linearbits/sdk/ui';
import type { RelatedSurface } from '@erp/kit/entityViews';
import { hueForCategory } from '@linearbits/sdk';
import { relatedListPath, useRelatedCount } from './relatedRecordLinks';
import { useRelatedSurfaces } from './ErpRegistry';

/** At most this many related screens: the sheet stays a summary, not a report. */
const MAX_RELATED = 16;

function RelatedLink({ related, id }: { readonly related: RelatedSurface; readonly id: string }) {
  const { module, surface, field } = related;
  const count = useRelatedCount(related, id);
  const Icon = module.icon;
  const total = count.data;
  // Screens with records first; empty ones sink to the end, dimmed.
  return (
    <li className="flex min-w-0 items-center gap-1" style={{ order: total ? 0 : 1 }}>
      <Link
        to={relatedListPath(related, id)}
        data-erp-hue={hueForCategory(module.category)}
        className={cn(
          RADIUS_CTRL,
          focusRing,
          'group flex min-w-0 flex-1 items-center gap-2 border border-edge px-2 py-2 hover:border-[var(--eh-line)] hover:bg-[var(--eh-soft)]',
        )}
      >
        <span className="erp-chip size-6">
          <Icon aria-hidden="true" className="size-3.5" />
        </span>
        <span className="min-w-0 flex-1">
          <span className={cn(chromeText.sm, 'block truncate font-medium text-ink')}>
            {surface.title}
          </span>
          <span className={cn(chromeText.xs, 'block truncate text-ink3')}>
            {module.title} · by {field.label.toLowerCase()}
          </span>
        </span>
        {count.loading && total === undefined ? (
          <Skeleton className="h-4 w-6" />
        ) : (
          <span
            className={cn(
              chromeText.sm,
              'min-w-6 rounded-full px-1.5 text-center font-semibold tabular-nums',
              total ? 'bg-[var(--eh-soft-2)] text-[var(--eh-ink)]' : 'text-ink3',
            )}
            aria-label={total === undefined ? 'Count unavailable' : `${total} records`}
          >
            {total === undefined ? '–' : total.toLocaleString()}
          </span>
        )}
        <ChevronRightIcon
          aria-hidden="true"
          className="size-3.5 text-ink3 transition-transform group-hover:translate-x-0.5"
        />
      </Link>
      {count.lastError && (
        <button
          tabIndex={count.loading ? -1 : 0}
          type="button"
          aria-label={`Retry ${surface.title} count`}
          title={`Retry ${surface.title} count`}
          disabled={count.loading}
          onClick={(event) => {
            event.currentTarget.parentElement?.querySelector('a')?.focus();
            count.reload();
          }}
          className={cn(
            focusRing,
            'inline-flex size-9 shrink-0 items-center justify-center rounded text-ink2 hover:bg-panel2',
          )}
        >
          <RefreshCwIcon
            aria-hidden="true"
            className={cn('size-3.5', count.loading && 'motion-safe:animate-spin')}
          />
        </button>
      )}
    </li>
  );
}

/**
 * The records elsewhere in the workspace that point at this one (a
 * customer's invoices, tickets, and loyalty account), each a count and a
 * link to that list filtered to this record.
 */
export function RelatedRecords({ entity, id }: { readonly entity: string; readonly id: string }) {
  const related = useRelatedSurfaces(entity).slice(0, MAX_RELATED);
  if (related.length === 0)
    return (
      <p className={cn(chromeText.sm, 'flex items-center gap-2 py-3 text-ink3')}>
        <NetworkIcon aria-hidden="true" className="size-4" />
        No related lists are available for this record.
      </p>
    );
  return (
    <section aria-label="Related records" className="mt-2">
      <ul className="grid gap-1.5 [grid-template-columns:repeat(auto-fit,minmax(min(100%,14rem),1fr))]">
        {related.map((item) => (
          <RelatedLink
            key={`${item.module.id}/${item.surface.id}/${item.field.key}`}
            related={item}
            id={id}
          />
        ))}
      </ul>
    </section>
  );
}
