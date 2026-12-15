import { useId, useState } from 'react';
import { chromeText, cn } from '@linearbits/sdk/ui';
import { niceTicks } from '@erp/kit/trendChart';
import type { PlanPoint } from '../lib/budgetGrid';

/**
 * Budget beside actual for each month, with the forecast drawn as a dashed
 * bar where a month has not closed. A visually hidden table carries every
 * figure for screen readers.
 */
export function PlanChart({
  points,
  formatValue,
  formatAxis,
}: {
  readonly points: readonly PlanPoint[];
  readonly formatValue: (value: number) => string;
  readonly formatAxis: (value: number) => string;
}) {
  const id = useId();
  const [active, setActive] = useState<number | null>(null);
  const max = Math.max(0, ...points.flatMap((p) => [p.budget, p.actual ?? 0, p.forecast ?? 0]));
  const ticks = niceTicks(0, max, 3);
  const top = ticks[ticks.length - 1] || 1;
  const pct = (value: number) => `${Math.max(0, Math.min(100, (value / top) * 100))}%`;
  const activePoint = active === null ? undefined : points[active];

  return (
    <figure className="m-0 flex min-w-0 flex-col gap-2" aria-labelledby={`${id}-caption`}>
      <figcaption id={`${id}-caption`} className="sr-only">
        Budget, actual, and forecast per month
      </figcaption>
      <div className={cn(chromeText.xs, 'flex flex-wrap items-center gap-3 text-ink3')}>
        <span className="inline-flex items-center gap-1.5">
          <span
            aria-hidden="true"
            className="size-2.5 rounded-sm border border-[var(--eh-line)] bg-[var(--eh-soft)]"
          />
          Budget
        </span>
        <span className="inline-flex items-center gap-1.5">
          <span aria-hidden="true" className="size-2.5 rounded-sm bg-[var(--eh,var(--accent))]" />
          Actual
        </span>
        <span className="inline-flex items-center gap-1.5">
          <span
            aria-hidden="true"
            className="size-2.5 rounded-sm border border-dashed border-warn bg-warn/20"
          />
          Forecast
        </span>
        <span className="ms-auto min-h-4 text-ink2" aria-live="polite">
          {activePoint
            ? `${activePoint.label}: budget ${formatValue(activePoint.budget)}${activePoint.actual !== null ? `, actual ${formatValue(activePoint.actual)}` : ''}${activePoint.forecast !== null ? `, forecast ${formatValue(activePoint.forecast)}` : ''}`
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
          <div className="absolute inset-0 flex items-end gap-[1.5%] px-[1%]">
            {points.map((point, i) => {
              const second = point.actual !== null && point.forecast === null ? point.actual : null;
              return (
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
                    className="w-[42%] max-w-6 rounded-t-sm border border-b-0 border-[var(--eh-line)] bg-[var(--eh-soft)]"
                    style={{ height: pct(point.budget) }}
                  />
                  {second !== null ? (
                    <span
                      className="w-[42%] max-w-6 rounded-t-sm bg-[linear-gradient(180deg,var(--eh-2,var(--accent)),var(--eh,var(--accent)))]"
                      style={{ height: pct(second) }}
                    />
                  ) : (
                    <span
                      className="relative w-[42%] max-w-6"
                      style={{ height: pct(point.forecast ?? 0) }}
                    >
                      <span className="absolute inset-0 rounded-t-sm border border-b-0 border-dashed border-warn bg-warn/15" />
                      {point.actual !== null && (
                        <span
                          className="absolute inset-x-0 bottom-0 rounded-t-sm bg-[var(--eh,var(--accent))]"
                          style={{
                            height: `${point.forecast ? Math.min(100, (point.actual / point.forecast) * 100) : 0}%`,
                          }}
                        />
                      )}
                    </span>
                  )}
                </div>
              );
            })}
          </div>
        </div>
      </div>
      <div className="ms-14 flex gap-[1.5%] px-[1%]" aria-hidden="true">
        {points.map((point) => (
          <span
            key={point.key}
            className={cn(chromeText.tight, 'min-w-0 flex-1 truncate text-center text-ink3')}
          >
            {point.label}
          </span>
        ))}
      </div>
      <table className="sr-only">
        <caption>Budget, actual, and forecast per month</caption>
        <thead>
          <tr>
            <th scope="col">Month</th>
            <th scope="col">Budget</th>
            <th scope="col">Actual</th>
            <th scope="col">Forecast</th>
          </tr>
        </thead>
        <tbody>
          {points.map((point) => (
            <tr key={point.key}>
              <th scope="row">{point.label}</th>
              <td>{formatValue(point.budget)}</td>
              <td>{point.actual === null ? '—' : formatValue(point.actual)}</td>
              <td>{point.forecast === null ? '—' : formatValue(point.forecast)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </figure>
  );
}
