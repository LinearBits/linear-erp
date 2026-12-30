import { useId, useState } from 'react';
import { Link } from 'react-router-dom';
import { Btn, chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { niceTicks } from '@erp/kit/trendChart';
import { rangeTitle } from '../lib/periods';
import { financePath } from '../lib/links';
import type { RevenueExpensePoint } from '../lib/statements';

/**
 * Revenue beside costs (cost of sales plus operating expenses) for each
 * month or quarter, as paired bars. A visually hidden table carries every
 * figure for screen readers.
 */
export function RevenueExpenseChart({
  points,
  formatValue,
  formatAxis,
}: {
  readonly points: readonly RevenueExpensePoint[];
  readonly formatValue: (value: number) => string;
  readonly formatAxis: (value: number) => string;
}) {
  const id = useId();
  const [active, setActive] = useState<number | null>(null);
  const [showPeriods, setShowPeriods] = useState(false);
  const max = Math.max(0, ...points.flatMap((p) => [p.revenue, p.expenses]));
  const ticks = niceTicks(0, max, 3);
  const top = ticks[ticks.length - 1] || 1;
  const pct = (value: number) => `${Math.max(0, Math.min(100, (value / top) * 100))}%`;
  const sparse = points.length > 8;
  const activePoint = active === null ? undefined : points[active];

  return (
    <figure className="m-0 flex min-w-0 flex-col gap-2" aria-labelledby={`${id}-caption`}>
      <figcaption id={`${id}-caption`} className="sr-only">
        Revenue and costs per period
      </figcaption>
      <div className={cn(chromeText.xs, 'flex flex-wrap items-center gap-3 text-ink3')}>
        <span className="inline-flex items-center gap-1.5">
          <span aria-hidden="true" className="size-2.5 rounded-sm bg-[var(--eh,var(--accent))]" />
          Revenue
        </span>
        <span className="inline-flex items-center gap-1.5">
          <span aria-hidden="true" className="size-2.5 rounded-sm bg-warn" />
          Costs
        </span>
        <span className="ms-auto min-h-4 text-ink2" aria-live="polite">
          {activePoint
            ? `${rangeTitle(activePoint.from, activePoint.to)}: revenue ${formatValue(activePoint.revenue)}, costs ${formatValue(activePoint.expenses)}, net ${formatValue(activePoint.net)}`
            : ''}
        </span>
      </div>
      <div className="flex gap-2" aria-hidden="true">
        <div className="relative w-12 shrink-0">
          {ticks.map((tick) => (
            <span
              key={tick}
              className={cn(chromeText.tight, 'absolute end-0 translate-y-1/2 text-ink3')}
              style={{ bottom: pct(tick) }}
            >
              {formatAxis(tick)}
            </span>
          ))}
        </div>
        <div className="relative h-44 min-w-0 flex-1 border-b border-edge2">
          {ticks.slice(1).map((tick) => (
            <span
              key={tick}
              className="absolute inset-x-0 border-t border-dashed border-edge"
              style={{ bottom: pct(tick) }}
            />
          ))}
          <div className="absolute inset-0 flex items-end gap-[2%] px-[1%]">
            {points.map((point, i) => (
              <div
                key={point.key}
                className={cn(
                  'flex h-full min-w-0 flex-1 items-end justify-center gap-[8%] rounded-t-sm transition-colors motion-reduce:transition-none',
                  active === i && 'bg-[var(--eh-soft,var(--panel2))]',
                )}
                onPointerEnter={() => setActive(i)}
                onPointerLeave={() => setActive(null)}
              >
                <span
                  className="w-[42%] max-w-6 rounded-t-sm bg-[linear-gradient(180deg,var(--eh-2,var(--accent)),var(--eh,var(--accent)))]"
                  style={{ height: pct(point.revenue) }}
                />
                <span
                  className="w-[42%] max-w-6 rounded-t-sm bg-warn/80"
                  style={{ height: pct(point.expenses) }}
                />
              </div>
            ))}
          </div>
        </div>
      </div>
      <div className="ms-14 flex gap-[2%] px-[1%]" aria-hidden="true">
        {points.map((point, i) => (
          <span
            key={point.key}
            className={cn(
              chromeText.tight,
              'min-w-0 flex-1 truncate text-center text-ink3',
              sparse && i % 2 === 1 && i !== points.length - 1 && 'invisible',
            )}
          >
            {point.label}
          </span>
        ))}
      </div>
      <div>
        <Btn
          size="sm"
          variant="quiet"
          aria-expanded={showPeriods}
          onClick={() => setShowPeriods(!showPeriods)}
        >
          {showPeriods ? 'Hide period details' : 'Show period details'}
        </Btn>
      </div>
      <div className={showPeriods ? 'overflow-x-auto' : 'sr-only'}>
        <table className={cn(chromeText.sm, 'w-full text-end tabular-nums')}>
          <caption className="sr-only">Revenue, costs, and net profit per period</caption>
          <thead>
            <tr>
              <th scope="col" className="text-start">
                Period
              </th>
              <th scope="col">Revenue</th>
              <th scope="col">Costs</th>
              <th scope="col">Net profit</th>
            </tr>
          </thead>
          <tbody>
            {points.map((point) => (
              <tr key={point.key} className="border-t border-edge">
                <th scope="row" className="py-2 text-start font-normal">
                  {showPeriods ? (
                    <Link
                      className={cn(focusRing, 'text-[var(--eh-ink)] hover:underline')}
                      to={financePath('profit-loss', { from: point.from, to: point.to })}
                    >
                      {rangeTitle(point.from, point.to)}
                    </Link>
                  ) : (
                    rangeTitle(point.from, point.to)
                  )}
                </th>
                <td>{formatValue(point.revenue)}</td>
                <td>{formatValue(point.expenses)}</td>
                <td>{formatValue(point.net)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </figure>
  );
}
