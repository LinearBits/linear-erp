import type { ReactNode } from 'react';
import { Btn, chromeText, cn } from '@linearbits/sdk/ui';

export interface TableRowNoResultsProps {
  readonly colSpan: number;
  readonly search?: string | undefined;
  readonly title?: string | undefined;
  readonly onReset?: (() => void) | undefined;
  readonly resetLabel?: string | undefined;
  readonly className?: string | undefined;
  readonly children?: ReactNode | undefined;
}

/**
 * TableRowNoResults — inline table row empty state when search or filters
 * eliminate all rows, with an optional reset button.
 *
 * Adapted from Supabase Studio `apps/studio/components/ui/TableRowNoResults.tsx`
 * (Apache-2.0).
 */
export function TableRowNoResults({
  colSpan,
  search,
  title = 'No results found',
  onReset,
  resetLabel = 'Reset filters',
  className,
  children,
}: TableRowNoResultsProps) {
  return (
    <tr className={cn('border-b border-border-default', className)}>
      <td colSpan={colSpan} className="px-4 py-8 text-center">
        {children ?? (
          <div className="mx-auto flex max-w-md flex-col items-center gap-1.5">
            <p className={cn(chromeText.sm, 'font-medium text-ink')}>{title}</p>
            <p className={cn(chromeText.xs, 'text-ink3')}>
              {search?.trim()
                ? `Your search for “${search.trim()}” did not return any results.`
                : 'No records match the current filters.'}
            </p>
            {onReset && (
              <Btn type="button" size="xs" variant="quiet" className="mt-1" onClick={onReset}>
                {resetLabel}
              </Btn>
            )}
          </div>
        )}
      </td>
    </tr>
  );
}
