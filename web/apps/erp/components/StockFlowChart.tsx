import { useState } from 'react';
import { chromeText, cn } from '@linearbits/sdk/ui';
import { dayAxisLabel, dayLongLabel } from '@erp/kit/days';
import { countOf, formatCount, formatQuantity } from '@erp/kit/format';
import type { FlowDay } from '@erp/kit/supplyStock';

/**
 * Units into and out of stock per day as diverging bars: in above the line,
 * out below it. Pointing at a day reads it out; a visually hidden table
 * carries every value for screen readers.
 */
export function StockFlowChart({
  days,
  title,
}: {
  readonly days: readonly FlowDay[];
  readonly title: string;
}) {
  const [active, setActive] = useState<number | null>(null);
  const peak = Math.max(1, ...days.map((d) => Math.max(d.in, d.out)));
  const totalIn = days.reduce((s, d) => s + d.in, 0);
  const totalOut = days.reduce((s, d) => s + d.out, 0);
  const shown = active === null ? undefined : days[active];
  const labelEvery = Math.max(1, Math.ceil(days.length / 7));

  return (
    <figure className="m-0 flex min-w-0 flex-col gap-2">
      <figcaption className={cn(chromeText.xs, 'flex flex-wrap items-center gap-3 text-ink3')}>
        <span className="inline-flex items-center gap-1">
          <span aria-hidden="true" className="size-2 rounded-sm bg-good" />
          In {formatQuantity(totalIn)}
        </span>
        <span className="inline-flex items-center gap-1">
          <span aria-hidden="true" className="size-2 rounded-sm bg-warn" />
          Out {formatQuantity(totalOut)}
        </span>
        <span className="ms-auto min-h-4 tabular-nums text-ink2" aria-hidden="true">
          {shown
            ? `${dayLongLabel(shown.day)} · +${formatQuantity(shown.in)} / −${formatQuantity(shown.out)} · ${countOf(shown.count, 'move')}`
            : ''}
        </span>
      </figcaption>
      <div
        aria-hidden="true"
        className="relative flex h-40 items-stretch gap-[2px]"
        onPointerLeave={() => setActive(null)}
      >
        <span className="pointer-events-none absolute inset-x-0 top-1/2 h-px bg-edge2" />
        {days.map((d, i) => (
          <div
            key={d.day}
            className={cn(
              'flex min-w-0 flex-1 flex-col rounded-sm',
              active === i && 'bg-[var(--eh-soft,var(--surface-2))]',
            )}
            onPointerEnter={() => setActive(i)}
            onPointerDown={() => setActive(i)}
          >
            <div className="flex flex-1 items-end justify-center">
              <span
                className="w-full max-w-5 rounded-t-sm bg-good/85"
                style={{ height: `${(d.in / peak) * 100}%` }}
              />
            </div>
            <div className="flex flex-1 items-start justify-center">
              <span
                className="w-full max-w-5 rounded-b-sm bg-warn/85"
                style={{ height: `${(d.out / peak) * 100}%` }}
              />
            </div>
          </div>
        ))}
      </div>
      <div aria-hidden="true" className="flex gap-[2px]">
        {days.map((d, i) => (
          <span
            key={d.day}
            className={cn(chromeText.tight, 'min-w-0 flex-1 truncate text-center text-ink3')}
          >
            {i % labelEvery === 0 ? dayAxisLabel(d.day, days.length) : ''}
          </span>
        ))}
      </div>
      <table className="sr-only">
        <caption>{title}</caption>
        <thead>
          <tr>
            <th scope="col">Day</th>
            <th scope="col">Units in</th>
            <th scope="col">Units out</th>
            <th scope="col">Movements</th>
          </tr>
        </thead>
        <tbody>
          {days.map((d) => (
            <tr key={d.day}>
              <th scope="row">{dayLongLabel(d.day)}</th>
              <td>{formatQuantity(d.in)}</td>
              <td>{formatQuantity(d.out)}</td>
              <td>{formatCount(d.count)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </figure>
  );
}
