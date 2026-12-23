import type { ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { FileTextIcon } from 'lucide-react';
import { Chip, chromeText, cn, EmptyState, focusRing, Skeleton } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { LoadFailed, noMatchesEmpty } from '@erp/components/HubParts';
import { Timestamp } from '@erp/components/Timestamp';
import { textOf } from '../lib/records';

interface Hit {
  readonly id: string;
  readonly title: string;
  readonly category: string;
  readonly updated: string;
  readonly to: string;
}

/** A search result that opens at `to`, titled by the record's `titleKey`. */
export function hitOf(record: ErpRecord, titleKey: string, to: string): Hit {
  return {
    id: String(record.id),
    title: textOf(record, titleKey) || 'Untitled article',
    category: textOf(record, 'category'),
    updated: textOf(record, 'updated_at'),
    to,
  };
}

/**
 * Search results of one source, with its loading, failed and empty states: a
 * search that found nothing offers to clear it, and `empty` (with
 * `emptyAction`) says there is nothing published yet.
 */
export function HitList({
  label,
  hits,
  loading,
  error,
  onRetry,
  query,
  onClear,
  empty,
  emptyAction,
}: {
  readonly label: string;
  readonly hits: readonly Hit[];
  readonly loading: boolean;
  readonly error: string | null;
  readonly onRetry: () => void;
  /** The search sent; '' before any. */
  readonly query: string;
  readonly onClear: () => void;
  readonly empty: string;
  /** What to do when nothing is found (write the first article…). */
  readonly emptyAction?: ReactNode;
}) {
  if (error) {
    return (
      <LoadFailed
        title={`Could not search ${label.toLowerCase()}`}
        error={error}
        onRetry={onRetry}
        bare
      />
    );
  }
  if (loading && hits.length === 0) {
    return (
      <div className="flex flex-col gap-2 p-3" aria-busy="true">
        <Skeleton className="h-4 w-3/4" ariaLabel={`Searching ${label.toLowerCase()}`} />
        <Skeleton className="h-4 w-2/3" />
        <Skeleton className="h-4 w-1/2" />
      </div>
    );
  }
  if (hits.length === 0 && query) {
    return <EmptyState {...noMatchesEmpty({ query, onClear, clearLabel: 'Clear search' })} />;
  }
  if (hits.length === 0) {
    return (
      <EmptyState
        icon={<FileTextIcon />}
        title={empty}
        {...(emptyAction ? { action: emptyAction } : {})}
      />
    );
  }
  return (
    <ul aria-label={label} className="divide-y divide-edge">
      {hits.map((hit) => (
        <li key={hit.id}>
          <Link
            to={hit.to}
            className={cn(
              focusRing,
              'flex min-w-0 items-start gap-2 px-3 py-2 hover:bg-[var(--eh-soft,var(--panel2))]',
            )}
          >
            <FileTextIcon
              aria-hidden="true"
              className="mt-0.5 size-3.5 shrink-0 text-[var(--eh,var(--accent))]"
            />
            <span className="min-w-0 flex-1">
              <span className={cn(chromeText.sm, 'block truncate font-medium text-ink')}>
                {hit.title}
              </span>
              <span className={cn(chromeText.xs, 'flex flex-wrap items-center gap-1.5 text-ink3')}>
                {hit.category && (
                  <Chip tone="accent" icon={null}>
                    {hit.category}
                  </Chip>
                )}
                {hit.updated && (
                  <span>
                    Updated <Timestamp value={hit.updated} show="relative" />
                  </span>
                )}
              </span>
            </span>
          </Link>
        </li>
      ))}
    </ul>
  );
}
