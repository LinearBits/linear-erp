import { Link } from 'react-router-dom';
import { ChevronRight } from 'lucide-react';
import { chromeText, cn, focusRing, RADIUS_CTRL, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { FILTER_PARAM_PREFIX, type RelatedSurface } from '@erp/kit/entityViews';
import { hueForCategory } from '@linearbits/sdk';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useRelatedSurfaces } from './ErpRegistry';

/** At most this many related screens: the sheet stays a summary, not a report. */
const MAX_RELATED = 16;

/** The filtered list of one related screen: every status, this record only. */
function relatedListPath({ module, surface, field }: RelatedSurface, id: string): string {
  const params = new URLSearchParams({ [`${FILTER_PARAM_PREFIX}${field.key}`]: id });
  if (surface.statusTabs?.length) params.set('status', 'all');
  return `${erpModulePath(module.id, surface.id)}?${params.toString()}`;
}

function RelatedLink({ related, id }: { readonly related: RelatedSurface; readonly id: string }) {
  const { module, surface, field } = related;
  const count = useErpResource(
    `entity:${surface.entity}:related:${surface.id}:${field.key}:${id}`,
    async (signal) =>
      (
        await listEntities(surface.entity, {
          page: 1,
          size: 1,
          filter: { ...surface.baseFilter, [field.key]: id },
          fields: ['id'],
          signal,
        })
      ).total,
  );
  const Icon = module.icon;
  const total = count.data;
  // Screens with records first; empty ones sink to the end, dimmed.
  return (
    <li style={{ order: total ? 0 : 1 }}>
      <Link
        to={relatedListPath(related, id)}
        data-erp-hue={hueForCategory(module.category)}
        className={cn(
          RADIUS_CTRL,
          focusRing,
          'group flex items-center gap-2 border border-edge bg-panel px-2 py-1.5 hover:border-[var(--eh-line)] hover:bg-[var(--eh-soft)]',
          total === 0 && 'opacity-60',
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
        <ChevronRight
          aria-hidden="true"
          className="size-3.5 text-ink3 transition-transform group-hover:translate-x-0.5"
        />
      </Link>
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
  if (related.length === 0) return null;
  return (
    <section aria-label="Related records" className="mt-4">
      <h3 className={cn(chromeText.xs, 'mb-1.5 font-semibold tracking-wide text-ink3 uppercase')}>
        Related
      </h3>
      <ul className="grid gap-1.5 sm:grid-cols-2">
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
