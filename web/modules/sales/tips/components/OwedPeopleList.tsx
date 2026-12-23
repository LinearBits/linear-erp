import type { RefObject } from 'react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { dayMediumLabel } from '@erp/kit/days';
import { countOf } from '@erp/kit/format';
import type { useListCursor } from '@erp/components/pageKeys';
import type { Owed } from '../lib/pool';

/**
 * Everyone owed tips, largest first; picking a person fills in the payout
 * form. `rowProps` marks the keyboard cursor's person (`j` / `k`) and scrolls
 * it into view.
 */
export function OwedPeopleList({
  owed,
  selectedId,
  rowProps,
  listRef,
  names,
  money,
  onSelect,
}: {
  readonly owed: readonly Owed[];
  readonly selectedId: string;
  readonly rowProps: ReturnType<typeof useListCursor>['rowProps'];
  readonly listRef: RefObject<HTMLUListElement | null>;
  readonly names: ReadonlyMap<string, string>;
  readonly money: (n: number) => string;
  readonly onSelect: (employeeId: string) => void;
}) {
  return (
    <ul
      ref={listRef}
      aria-label="People owed tips"
      className="m-0 flex list-none flex-col divide-y divide-edge p-0"
    >
      {owed.map((o) => {
        const selected = o.employeeId === selectedId;
        return (
          <li key={o.employeeId} data-row-key={o.employeeId}>
            <button
              type="button"
              aria-pressed={selected}
              tabIndex={0}
              {...rowProps(o.employeeId)}
              onClick={() => onSelect(o.employeeId)}
              className={cn(
                focusRing,
                'erp-cursor-row flex min-h-8 w-full items-center gap-3 px-[var(--erp-cell-x,0.75rem)] py-[var(--erp-cell-y,0.5rem)] text-start hover:bg-panel2',
                selected && 'bg-[var(--eh-soft)]',
              )}
            >
              <span className="min-w-0 flex-1">
                <span className={cn(chromeText.sm, 'block truncate text-ink')}>
                  {names.get(o.employeeId) ?? 'Employee'}
                </span>
                <span className={cn(chromeText.xs, 'block text-ink3')}>
                  {countOf(o.count, 'tip')}
                  {o.oldest ? ` · since ${dayMediumLabel(o.oldest)}` : ''}
                </span>
              </span>
              <span className={cn(chromeText.sm, 'erp-num font-medium text-ink')}>
                {money(o.total)}
              </span>
            </button>
          </li>
        );
      })}
    </ul>
  );
}
