import { useId, useMemo, useState, type PointerEvent } from 'react';
import { chromeText, cn } from '@linearbits/sdk/ui';
import { canUseCanvas2d } from './canvasSupport';
import { UPlotSeriesCanvas } from './UPlotSeriesCanvas';
import { dayLongLabel, isIsoDay } from '@erp/kit/days';
import { formatCount } from '@erp/kit/format';
import { labelIndices, nearestIndex, trendGeometry, type TrendPoint } from '@erp/kit/trendChart';

function pointLongLabel(point: TrendPoint): string {
  return isIsoDay(point.date) ? dayLongLabel(point.date) : point.date || point.label;
}

function periodAriaWord(periodLabel: string): string {
  if (periodLabel === 'hour') return 'hourly';
  if (periodLabel === 'week') return 'weekly';
  if (periodLabel === 'day') return 'daily';
  return periodLabel.toLowerCase();
}

function periodColumnHeader(periodLabel: string): string {
  if (periodLabel === 'hour') return 'Hour';
  if (periodLabel === 'week') return 'Week';
  if (periodLabel === 'day') return 'Day';
  return periodLabel;
}

/**
 * One series over hours, days, or weeks as an inline SVG area. Labels and the
 * hover readout are HTML over the stretched plot; a visually hidden table carries every value.
 */
export function TrendChart({
  points,
  title,
  description,
  valueLabel,
  formatValue,
  formatAxis,
  periodLabel = 'day',
}: {
  readonly points: readonly TrendPoint[];
  readonly title: string;
  readonly description: string;
  readonly valueLabel: string;
  readonly formatValue: (value: number) => string;
  readonly formatAxis: (value: number) => string;
  /** Bucket noun for screen-reader labels and the hidden table header (`day`, `hour`, `week`). */
  readonly periodLabel?: string | undefined;
}) {
  const id = useId();
  const geometry = useMemo(() => trendGeometry(points), [points]);
  const labels = useMemo(() => labelIndices(points.length), [points.length]);
  const compactLabels = useMemo(() => labelIndices(points.length, 3), [points.length]);
  const [hovered, setHovered] = useState<number | null>(null);
  const [keyboardIndex, setKeyboardIndex] = useState<number | null>(null);
  const [keyboardFocused, setKeyboardFocused] = useState(false);
  const lastIndex = Math.max(0, points.length - 1);
  const index = Math.min(keyboardIndex ?? lastIndex, lastIndex);
  const keyedPoint = points[index];
  const active = keyboardFocused ? index : hovered;
  const activePoint = active === null ? undefined : points[active];
  const activeX = active === null ? 0 : (geometry.xs[active] ?? 0);
  const activeY = active === null ? 0 : (geometry.ys[active] ?? 0);
  const useInteractiveCanvas = canUseCanvas2d() && points.length > 1;

  const onMove = (event: PointerEvent<HTMLDivElement>) => {
    const rect = event.currentTarget.getBoundingClientRect();
    if (rect.width > 0)
      setHovered(nearestIndex(points.length, (event.clientX - rect.left) / rect.width));
  };

  return (
    <figure className="erp-trend @container/trend m-0 min-w-0">
      <div className="flex gap-2" dir="ltr">
        <div aria-hidden="true" className="relative w-10 shrink-0 @min-[26rem]/trend:w-14">
          {geometry.ticks.map((tick) => (
            <span
              key={tick.value}
              className={cn(
                chromeText.tight,
                'absolute right-0 -translate-y-1/2 whitespace-nowrap text-ink3',
              )}
              style={{ top: `${tick.y}%` }}
            >
              {formatAxis(tick.value)}
            </span>
          ))}
        </div>
        <div
          className="relative h-32 min-w-0 flex-1 touch-pan-y text-[var(--eh-ink,var(--ink))] focus-within:outline-2 focus-within:outline-offset-4 focus-within:outline-current @min-[26rem]/trend:h-40"
          onPointerMove={onMove}
          onPointerDown={onMove}
          onPointerLeave={() => setHovered(null)}
          onPointerCancel={() => setHovered(null)}
        >
          {keyedPoint && points.length > 1 && (
            <input
              type="range"
              className="sr-only"
              min={0}
              max={lastIndex}
              value={index}
              aria-label={`Explore ${periodAriaWord(periodLabel)} ${valueLabel.toLowerCase()}`}
              aria-valuetext={`${pointLongLabel(keyedPoint)}, ${formatValue(keyedPoint.value)}`}
              onFocus={() => setKeyboardFocused(true)}
              onBlur={() => setKeyboardFocused(false)}
              onChange={(event) => setKeyboardIndex(event.currentTarget.valueAsNumber)}
            />
          )}
          {useInteractiveCanvas ? (
            <>
              <div aria-hidden="true" className="pointer-events-none absolute inset-0">
                {geometry.ticks.map((tick) => (
                  <span
                    key={tick.value}
                    className={cn(
                      'absolute inset-x-0 border-t',
                      tick.value === 0 ? 'border-edge2' : 'border-dashed border-edge',
                    )}
                    style={{ top: `${tick.y}%` }}
                  />
                ))}
              </div>
              <UPlotSeriesCanvas
                bare
                labels={points.map((p) => p.label)}
                series={[
                  {
                    label: valueLabel,
                    stroke: 'var(--eh-ink, var(--ink))',
                    fill: 'color-mix(in srgb, var(--eh-ink, var(--ink)) 10%, transparent)',
                    values: points.map((p) => p.value),
                  },
                ]}
                yDomain={[
                  geometry.ticks[0]?.value ?? 0,
                  geometry.ticks[geometry.ticks.length - 1]?.value ?? 1,
                ]}
                ariaLabel={title}
                formatAxis={formatAxis}
              />
            </>
          ) : (
            <svg
              role="img"
              aria-labelledby={`${id}-title`}
              aria-describedby={`${id}-desc`}
              viewBox="0 0 100 100"
              preserveAspectRatio="none"
              className="absolute inset-0 size-full overflow-visible"
            >
              <title id={`${id}-title`}>{title}</title>
              <desc id={`${id}-desc`}>{description}</desc>
              {geometry.ticks.map((tick) => (
                <line
                  key={tick.value}
                  x1={0}
                  x2={100}
                  y1={tick.y}
                  y2={tick.y}
                  strokeWidth={1}
                  vectorEffect="non-scaling-stroke"
                  className={tick.value === 0 ? 'stroke-edge2' : 'stroke-edge'}
                  strokeDasharray={tick.value === 0 ? undefined : '3 3'}
                />
              ))}
              <path d={geometry.area} className="fill-current opacity-10" />
              <path
                d={geometry.line}
                fill="none"
                strokeWidth={2}
                strokeLinejoin="round"
                strokeLinecap="round"
                vectorEffect="non-scaling-stroke"
                className="stroke-current"
              />
            </svg>
          )}
          {activePoint && (
            <>
              <span
                aria-hidden="true"
                className="pointer-events-none absolute inset-y-0 w-px bg-edge2"
                style={{ left: `${activeX}%` }}
              />
              <span
                aria-hidden="true"
                className="pointer-events-none absolute size-2.5 -translate-x-1/2 -translate-y-1/2 rounded-full border-2 border-panel bg-current"
                style={{ left: `${activeX}%`, top: `${activeY}%` }}
              />
              <div
                aria-hidden="true"
                className={cn(
                  'pointer-events-none absolute top-0 z-[1] max-w-full rounded-[var(--radius)] border border-edge bg-panelup px-2 py-1.5 shadow-md',
                  activeX > 50 ? 'left-0' : 'right-0',
                )}
              >
                <p className={cn(chromeText.xs, 'whitespace-nowrap text-ink3')}>
                  {pointLongLabel(activePoint)}
                </p>
                <p className={cn(chromeText.sm, 'whitespace-nowrap font-semibold text-ink')}>
                  {formatValue(activePoint.value)}
                </p>
                <p className={cn(chromeText.xs, 'whitespace-nowrap text-ink3')}>
                  {formatCount(activePoint.count)} {activePoint.count === 1 ? 'sale' : 'sales'}
                </p>
              </div>
            </>
          )}
        </div>
      </div>
      <div
        aria-hidden="true"
        className="relative mt-1 ml-12 h-4 @min-[26rem]/trend:ml-16"
        dir="ltr"
      >
        {[...new Set([...labels, ...compactLabels])].map((index) => (
          <span
            key={index}
            className={cn(
              chromeText.tight,
              'absolute whitespace-nowrap text-ink3',
              !compactLabels.includes(index) && 'hidden @min-[26rem]/trend:inline',
              !labels.includes(index) && '@min-[26rem]/trend:hidden',
              index === 0
                ? 'translate-x-0'
                : index === lastIndex
                  ? '-translate-x-full'
                  : '-translate-x-1/2',
            )}
            style={{ left: `${geometry.xs[index] ?? 0}%` }}
          >
            {points[index]?.label}
          </span>
        ))}
      </div>
      <table className="sr-only">
        <caption>{title}</caption>
        <thead>
          <tr>
            <th scope="col">{periodColumnHeader(periodLabel)}</th>
            <th scope="col">{valueLabel}</th>
            <th scope="col">Sales</th>
          </tr>
        </thead>
        <tbody>
          {points.map((point, pointIndex) => (
            <tr key={`${point.date}-${pointIndex}`}>
              <th scope="row">{pointLongLabel(point)}</th>
              <td>{formatValue(point.value)}</td>
              <td>{formatCount(point.count)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </figure>
  );
}
