import type { ReactNode } from 'react';
import { chromeText, cn } from '@linearbits/sdk/ui';

interface DetailItem {
  readonly label: string;
  readonly value: ReactNode;
  readonly mono?: boolean | undefined;
}

/**
 * Label / value pairs in two aligned columns (a record's facts in a sheet).
 * Falsy entries are skipped; an empty value shows a dash.
 */
export function DetailList({
  items,
  className,
}: {
  readonly items: readonly (DetailItem | false | null | undefined)[];
  readonly className?: string | undefined;
}) {
  return (
    <dl
      className={cn(
        chromeText.sm,
        'm-0 grid grid-cols-[minmax(7rem,auto)_minmax(0,1fr)] gap-x-4 gap-y-1.5',
        className,
      )}
    >
      {items.map((item) =>
        item ? (
          <div key={item.label} className="contents">
            <dt className="text-ink3">{item.label}</dt>
            <dd className={cn('m-0 min-w-0 break-words text-ink', item.mono && 'font-mono')}>
              {item.value === '' || item.value === null || item.value === undefined ? (
                <span className="text-ink3">—</span>
              ) : (
                item.value
              )}
            </dd>
          </div>
        ) : null,
      )}
    </dl>
  );
}
