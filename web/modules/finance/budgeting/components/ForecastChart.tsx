import { useId, useMemo, useState, type PointerEvent } from 'react';
import { chromeText, cn } from '@linearbits/sdk/ui';
import { labelIndices, nearestIndex } from '@erp/kit/trendChart';
import { chartGeometry, type ChartPoint } from '../lib/forecastOutlook';

const LINE = {
  fill: 'none',
  strokeLinejoin: 'round',
  strokeLinecap: 'round',
  vectorEffect: 'non-scaling-stroke',
} as const;

function LegendItem({ swatch, children }: { readonly swatch: string; readonly children: string }) {
  return (
    <span className="inline-flex items-center gap-1.5">
      <span aria-hidden="true" className={swatch} />
      {children}
    </span>
  );
}

/**
 * Demand per period and the forecast that follows it, on one axis: the
 * history as a solid line, the forecast the method made for each past period
 * as a thin dashed one, and the predictions as a dashed line inside the range
 * their demand should fall in. A predicted period that has started carries a
 * dot for what it has sold so far. Labels and the hover readout are HTML over
 * the stretched plot; a visually hidden table carries every value.
 */
export function ForecastChart({
  points,
  coverage,
  formatValue,
}: {
  readonly points: readonly ChartPoint[];
  /** The share of periods the range is sized to contain, in percent. */
  readonly coverage: number;
  readonly formatValue: (value: number) => string;
}) {
  const id = useId();
  const geometry = useMemo(() => chartGeometry(points), [points]);
  const labels = useMemo(() => labelIndices(points.length), [points.length]);
  const [active, setActive] = useState<number | null>(null);
  const activePoint = active === null ? undefined : points[active];
  const activeX = active === null ? 0 : (geometry.xs[active] ?? 0);
  const hasFitted = geometry.fittedLine !== '';
  const hasRange = geometry.band !== '';
  const hasActual = points.some((p) => p.actual !== null);

  const onMove = (event: PointerEvent<HTMLDivElement>) => {
    const rect = event.currentTarget.getBoundingClientRect();
    if (rect.width > 0)
      setActive(nearestIndex(points.length, (event.clientX - rect.left) / rect.width));
  };

  const readout = (point: ChartPoint): readonly (readonly [string, string])[] =>
    point.future
      ? [
          ['Forecast', formatValue(point.predicted ?? 0)],
          ...(point.lower !== null && point.upper !== null
            ? [['Range', `${formatValue(point.lower)} – ${formatValue(point.upper)}`] as const]
            : []),
          ...(point.actual !== null ? [['Sold so far', formatValue(point.actual)] as const] : []),
        ]
      : [
          ['Demand', formatValue(point.demand ?? 0)],
          ...(point.fitted !== null
            ? [['Forecast made for it', formatValue(point.fitted)] as const]
            : []),
        ];

  return (
    <figure className="m-0 flex min-w-0 flex-col gap-2">
      <div className={cn(chromeText.xs, 'flex flex-wrap items-center gap-x-4 gap-y-1 text-ink3')}>
        <LegendItem swatch="h-0.5 w-4 rounded-full bg-accent">Demand</LegendItem>
        {hasFitted && (
          <LegendItem swatch="h-0 w-4 border-t border-dashed border-ink3">
            Forecast made for each past period
          </LegendItem>
        )}
        <LegendItem swatch="h-0 w-4 border-t-2 border-dashed border-accent">Forecast</LegendItem>
        {hasRange && (
          <LegendItem swatch="size-2.5 rounded-sm bg-accent/15">{`${coverage}% range`}</LegendItem>
        )}
        {hasActual && (
          <LegendItem swatch="size-2 rounded-full border-2 border-accent bg-panel">
            Sold so far
          </LegendItem>
        )}
      </div>
      <div dir="ltr" className="flex gap-2">
        <div aria-hidden="true" className="relative w-14 shrink-0">
          {geometry.ticks.map((tick) => (
            <span
              key={tick.value}
              className={cn(
                chromeText.tight,
                'absolute right-0 -translate-y-1/2 whitespace-nowrap text-ink3',
              )}
              style={{ top: `${tick.y}%` }}
            >
              {formatValue(tick.value)}
            </span>
          ))}
        </div>
        <div
          className="relative h-56 min-w-0 flex-1 touch-pan-y"
          onPointerMove={onMove}
          onPointerDown={onMove}
          onPointerLeave={() => setActive(null)}
        >
          <svg
            role="img"
            aria-labelledby={`${id}-title ${id}-desc`}
            viewBox="0 0 100 100"
            preserveAspectRatio="none"
            className="absolute inset-0 size-full overflow-visible"
          >
            <title id={`${id}-title`}>Demand and forecast per period</title>
            <desc id={`${id}-desc`}>
              Past demand, the forecast made for each past period, and the predicted periods with
              their range. The table below lists every value.
            </desc>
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
            {geometry.divider !== null && (
              <line
                x1={geometry.divider}
                x2={geometry.divider}
                y1={0}
                y2={100}
                strokeWidth={1}
                vectorEffect="non-scaling-stroke"
                className="stroke-edge2"
              />
            )}
            {hasRange && <path d={geometry.band} className="fill-accent/15" />}
            {hasFitted && (
              <path
                d={geometry.fittedLine}
                {...LINE}
                strokeWidth={1}
                strokeDasharray="2 3"
                className="stroke-ink3"
              />
            )}
            <path d={geometry.demandLine} {...LINE} strokeWidth={2} className="stroke-accent" />
            <path
              d={geometry.forecastLine}
              {...LINE}
              strokeWidth={2}
              strokeDasharray="5 4"
              className="stroke-accent"
            />
          </svg>
          {geometry.divider !== null && (
            <span
              aria-hidden="true"
              className={cn(
                chromeText.tight,
                'pointer-events-none absolute top-0 translate-x-1.5 whitespace-nowrap text-ink3',
              )}
              style={{ left: `${geometry.divider}%` }}
            >
              Forecast
            </span>
          )}
          {points.map((point, i) =>
            point.actual === null ? null : (
              <span
                key={point.key}
                aria-hidden="true"
                className="pointer-events-none absolute size-2.5 -translate-x-1/2 -translate-y-1/2 rounded-full border-2 border-accent bg-panel"
                style={{ left: `${geometry.xs[i] ?? 0}%`, top: `${geometry.yOf(point.actual)}%` }}
              />
            ),
          )}
          {activePoint && (
            <>
              <span
                aria-hidden="true"
                className="pointer-events-none absolute inset-y-0 w-px bg-edge2"
                style={{ left: `${activeX}%` }}
              />
              <div
                aria-hidden="true"
                className="pointer-events-none absolute top-0 z-[1] min-w-36 rounded-[var(--radius)] border border-edge bg-panelup px-2 py-1.5 shadow-md"
                style={{
                  left: `${activeX}%`,
                  transform:
                    activeX > 50 ? 'translateX(calc(-100% - 0.5rem))' : 'translateX(0.5rem)',
                }}
              >
                <p className={cn(chromeText.xs, 'whitespace-nowrap text-ink3')}>
                  {activePoint.label}
                </p>
                {readout(activePoint).map(([name, value], row) => (
                  <p
                    key={name}
                    className={cn(
                      'flex justify-between gap-3 whitespace-nowrap',
                      row === 0
                        ? cn(chromeText.sm, 'font-semibold text-ink')
                        : cn(chromeText.xs, 'text-ink2'),
                    )}
                  >
                    <span>{name}</span>
                    <span className="erp-num">{value}</span>
                  </p>
                ))}
              </div>
            </>
          )}
        </div>
      </div>
      <div dir="ltr" aria-hidden="true" className="relative pl-16 h-4">
        {labels.map((index, i) => (
          <span
            key={index}
            className={cn(
              chromeText.tight,
              'absolute whitespace-nowrap text-ink3',
              i === 0
                ? 'translate-x-0'
                : i === labels.length - 1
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
        <caption>Demand and forecast per period</caption>
        <thead>
          <tr>
            <th scope="col">Period</th>
            <th scope="col">Demand</th>
            <th scope="col">Forecast</th>
            <th scope="col">Range</th>
          </tr>
        </thead>
        <tbody>
          {points.map((point) => {
            const demand = point.future ? point.actual : point.demand;
            const forecast = point.future ? point.predicted : point.fitted;
            return (
              <tr key={point.key}>
                <th scope="row">{point.label}</th>
                <td>{demand === null ? '' : formatValue(demand)}</td>
                <td>{forecast === null ? '' : formatValue(forecast)}</td>
                <td>
                  {point.lower !== null && point.upper !== null
                    ? `${formatValue(point.lower)} to ${formatValue(point.upper)}`
                    : ''}
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </figure>
  );
}
