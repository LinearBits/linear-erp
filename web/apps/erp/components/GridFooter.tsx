import { XIcon } from 'lucide-react';
import { chromeText, cn, focusRing, Pager } from '@linearbits/sdk/ui';

export interface GridFooterProps {
  readonly shownCount: number;
  readonly total: number;
  readonly selectedCount?: number | undefined;
  readonly isFiltered?: boolean | undefined;
  readonly onResetFilters?: (() => void) | undefined;
  readonly page: number;
  readonly pageSize: number;
  readonly pageSizes: readonly number[];
  readonly pageCount: number;
  readonly label: string;
  readonly showPageSize?: boolean | undefined;
  readonly onPageSizeChange: (size: number) => void;
  readonly onPageChange: (page: number) => void;
  readonly className?: string | undefined;
}

/**
 * Supabase-Studio-style table footer status strip with live row range/count,
 * selection summary, quick filter reset, page size selector, and pager
 * (ported from archived linear-erp `GridFooter`, G09-G11 / AC12 / SP-15).
 */
export function GridFooter({
  shownCount,
  total,
  selectedCount = 0,
  isFiltered = false,
  onResetFilters,
  page,
  pageSize,
  pageSizes,
  pageCount,
  label,
  showPageSize = true,
  onPageSizeChange,
  onPageChange,
  className,
}: GridFooterProps) {
  if (total === 0 && !isFiltered && selectedCount === 0) return null;

  const start = total > 0 ? page * pageSize + 1 : 0;
  const end = total > 0 ? Math.min(total, start + Math.max(shownCount, 0) - 1) : 0;

  return (
    <div
      data-testid="grid-footer"
      className={cn(
        'mt-2 mb-14 flex flex-wrap items-center justify-between gap-2 rounded-[var(--radius)] border border-border-default bg-surface-75 px-3 py-1.5 sm:mb-0',
        className,
      )}
    >
      <div
        className={cn(chromeText.xs, 'flex flex-wrap items-center gap-2.5 text-ink3 tabular-nums')}
      >
        <span aria-live="polite" aria-atomic="true">
          {total === 0
            ? '0 rows'
            : pageCount > 1
              ? `Showing ${start.toLocaleString()}–${end.toLocaleString()} of ${total.toLocaleString()} rows`
              : `${total.toLocaleString()} ${total === 1 ? 'row' : 'rows'}`}
        </span>
        {selectedCount > 0 && (
          <span className="font-medium text-ink">{selectedCount.toLocaleString()} selected</span>
        )}
        {isFiltered && onResetFilters && (
          <button
            tabIndex={0}
            type="button"
            onClick={onResetFilters}
            className={cn(
              focusRing,
              'inline-flex items-center gap-1 rounded px-1.5 py-0.5 font-medium text-[var(--eh-ink)] hover:bg-surface-100',
            )}
          >
            <XIcon aria-hidden="true" className="size-3" />
            Reset filters
          </button>
        )}
      </div>

      <div className="flex flex-wrap items-center gap-2.5">
        {showPageSize && (
          <label className={cn(chromeText.xs, 'flex items-center gap-1.5 text-ink2')}>
            <span>Rows per page</span>
            <select
              value={pageSize}
              onChange={(event) => onPageSizeChange(Number(event.target.value))}
              className="rounded-[calc(var(--radius)-2px)] border border-border-control bg-field px-1.5 py-0.5 text-ink hover:border-border-control-hover focus-visible:ring-2 focus-visible:ring-accent/70 focus-visible:outline-none"
            >
              {pageSizes.map((size) => (
                <option key={size} value={size}>
                  {size}
                </option>
              ))}
            </select>
          </label>
        )}
        {pageCount > 1 && (
          <Pager
            page={page}
            pageCount={pageCount}
            onPageChange={onPageChange}
            label={`${label} pages`}
          />
        )}
      </div>
    </div>
  );
}
