import { useId, useMemo, useState, type PointerEvent } from 'react';
import { chromeText, cn } from '@linearbits/sdk/ui';
import { canUseCanvas2d } from './canvasSupport';
import { UPlotSeriesCanvas } from './UPlotSeriesCanvas';

export interface ChartSeries {
  readonly id: string;
  readonly label: string;
  /** CSS color token expression, e.g. `var(--eh-ink, var(--ink))` or `var(--good)`. */
  readonly color: string;
  readonly values: readonly number[];
  readonly fill?: boolean | undefined;
}

export interface MultiSeriesChartProps {
  readonly title: string;
  readonly description: string;
  readonly labels: readonly string[];
  readonly series: readonly ChartSeries[];
  readonly formatValue: (value: number) => string;
  readonly formatAxis?: ((value: number) => string) | undefined;
  readonly onSelectIndex?: ((index: number, label: string) => void) | undefined;
  readonly className?: string | undefined;
}

function niceMax(raw: number): number {
  if (!Number.isFinite(raw) || raw <= 0) return 10;
  const pow = 10 ** Math.floor(Math.log10(raw));
  const scaled = raw / pow;
  if (scaled <= 1) return pow;
  if (scaled <= 2) return 2 * pow;
  if (scaled <= 5) return 5 * pow;
  return 10 * pow;
}

/**
 * Zero-dependency accessible multi-series SVG line/area chart with interactive
 * legend toggles, pointer & keyboard exploration, drill-down, and sr-only table.
 */
export function MultiSeriesChart({
  title,
  description,
  labels,
  series,
  formatValue,
  formatAxis = formatValue,
  onSelectIndex,
  className,
}: MultiSeriesChartProps) {
  const id = useId();
  const [hidden, setHidden] = useState<ReadonlySet<string>>(() => new Set());
  const [hovered, setHovered] = useState<number | null>(null);
  const [focused, setFocused] = useState(false);
  const [keyIndex, setKeyIndex] = useState(0);

  const visible = useMemo(() => series.filter((item) => !hidden.has(item.id)), [hidden, series]);
  const maxValue = useMemo(() => {
    let peak = 0;
    for (const s of visible) {
      for (const v of s.values) {
        if (Number.isFinite(v) && v > peak) peak = v;
      }
    }
    return niceMax(peak);
  }, [visible]);

  const count = labels.length;
  const lastIndex = Math.max(0, count - 1);
  const xFor = (i: number) => (count <= 1 ? 50 : (i / lastIndex) * 100);
  const yFor = (v: number) => 94 - (Math.max(0, v) / maxValue) * 86;
  const ticks = [0, 0.5, 1].map((t) => ({ value: maxValue * t, y: yFor(maxValue * t) }));

  const active = focused ? Math.min(keyIndex, lastIndex) : hovered;
  const activeLabel = active === null ? undefined : labels[active];
  const useInteractiveCanvas = canUseCanvas2d() && labels.length > 1;

  const toggle = (seriesId: string) => {
    setHidden((prev) => {
      const next = new Set(prev);
      if (next.has(seriesId)) next.delete(seriesId);
      else if (next.size < series.length - 1) next.add(seriesId);
      return next;
    });
  };

  const onPointer = (event: PointerEvent<HTMLDivElement>) => {
    if (count === 0) return;
    const rect = event.currentTarget.getBoundingClientRect();
    if (rect.width <= 0) return;
    const ratio = Math.max(0, Math.min(1, (event.clientX - rect.left) / rect.width));
    setHovered(Math.round(ratio * lastIndex));
  };

  const labelStep = count <= 6 ? 1 : Math.ceil(count / 6);

  return (
    <figure className={cn('@container m-0 flex min-w-0 flex-col gap-2', className)}>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <figcaption className={cn(chromeText.xs, 'font-medium text-ink2')}>{title}</figcaption>
        <div role="group" aria-label={`${title} series`} className="flex flex-wrap gap-1.5">
          {series.map((item) => {
            const off = hidden.has(item.id);
            return (
              <button
                key={item.id}
                type="button"
                tabIndex={0}
                aria-pressed={!off}
                onClick={() => toggle(item.id)}
                className={cn(
                  chromeText.xs,
                  'inline-flex items-center gap-1.5 rounded-full border px-2 py-0.5 transition-opacity motion-reduce:transition-none',
                  off
                    ? 'border-edge bg-panel text-ink3 opacity-55'
                    : 'border-edge2 bg-panel2 text-ink',
                )}
              >
                <span
                  aria-hidden="true"
                  className="size-2 rounded-full"
                  style={{ backgroundColor: item.color }}
                />
                {item.label}
              </button>
            );
          })}
        </div>
      </div>

      <div className="flex gap-2" dir="ltr">
        <div aria-hidden="true" className="relative w-12 shrink-0">
          {ticks.map((tick) => (
            <span
              key={tick.value}
              className={cn(chromeText.tight, 'absolute right-0 -translate-y-1/2 text-ink3')}
              style={{ top: `${tick.y}%` }}
            >
              {formatAxis(tick.value)}
            </span>
          ))}
        </div>

        <div
          className={cn(
            'relative h-44 min-w-0 flex-1 touch-pan-y focus-within:outline-2 focus-within:outline-offset-4 focus-within:outline-[var(--eh-ink,var(--ink))]',
            onSelectIndex && 'cursor-pointer',
          )}
          onPointerMove={onPointer}
          onPointerDown={onPointer}
          onPointerLeave={() => setHovered(null)}
          onClick={() => {
            if (onSelectIndex && active !== null && activeLabel !== undefined) {
              onSelectIndex(active, activeLabel);
            }
          }}
        >
          {count > 1 && (
            <input
              type="range"
              className="sr-only"
              min={0}
              max={lastIndex}
              value={Math.min(keyIndex, lastIndex)}
              aria-label={`Explore ${title}`}
              aria-valuetext={
                labels[Math.min(keyIndex, lastIndex)]
                  ? `${labels[Math.min(keyIndex, lastIndex)]}: ${visible
                      .map(
                        (s) =>
                          `${s.label} ${formatValue(s.values[Math.min(keyIndex, lastIndex)] ?? 0)}`,
                      )
                      .join(', ')}`
                  : ''
              }
              onFocus={() => setFocused(true)}
              onBlur={() => setFocused(false)}
              onChange={(event) => setKeyIndex(event.currentTarget.valueAsNumber)}
            />
          )}

          {useInteractiveCanvas ? (
            <>
              <div aria-hidden="true" className="pointer-events-none absolute inset-0">
                {ticks.map((tick) => (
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
                labels={labels}
                series={visible.map((s) => ({
                  label: s.label,
                  stroke: s.color,
                  values: s.values,
                }))}
                yDomain={[-(6 / 86) * maxValue, (94 / 86) * maxValue]}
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
              {ticks.map((tick) => (
                <line
                  key={tick.value}
                  x1={0}
                  x2={100}
                  y1={tick.y}
                  y2={tick.y}
                  vectorEffect="non-scaling-stroke"
                  strokeWidth={1}
                  strokeDasharray={tick.value === 0 ? undefined : '3 3'}
                  className={tick.value === 0 ? 'stroke-edge2' : 'stroke-edge'}
                />
              ))}
              {visible.map((s) => {
                const coords = labels.map((_, idx) => `${xFor(idx)},${yFor(s.values[idx] ?? 0)}`);
                const linePath = coords.length > 0 ? `M ${coords.join(' L ')}` : '';
                const areaPath =
                  s.fill && coords.length > 1
                    ? `${linePath} L ${xFor(lastIndex)},94 L ${xFor(0)},94 Z`
                    : '';
                return (
                  <g key={s.id}>
                    {areaPath && <path d={areaPath} style={{ fill: s.color }} opacity={0.1} />}
                    <path
                      d={linePath}
                      fill="none"
                      strokeWidth={2}
                      strokeLinejoin="round"
                      strokeLinecap="round"
                      vectorEffect="non-scaling-stroke"
                      style={{ stroke: s.color }}
                    />
                  </g>
                );
              })}
            </svg>
          )}

          {active !== null && activeLabel !== undefined && (
            <>
              <span
                aria-hidden="true"
                className="pointer-events-none absolute inset-y-0 w-px bg-edge2"
                style={{ left: `${xFor(active)}%` }}
              />
              {visible.map((s) => (
                <span
                  key={s.id}
                  aria-hidden="true"
                  className="pointer-events-none absolute size-2.5 -translate-x-1/2 -translate-y-1/2 rounded-full border-2 border-panel"
                  style={{
                    left: `${xFor(active)}%`,
                    top: `${yFor(s.values[active] ?? 0)}%`,
                    backgroundColor: s.color,
                  }}
                />
              ))}
              <div
                aria-hidden="true"
                className={cn(
                  'pointer-events-none absolute top-0 z-[1] rounded-[var(--radius)] border border-edge bg-panelup px-2.5 py-1.5 shadow-md',
                  xFor(active) > 55 ? 'left-0' : 'right-0',
                )}
              >
                <p className={cn(chromeText.xs, 'm-0 mb-0.5 font-medium text-ink2')}>
                  {activeLabel}
                </p>
                {visible.map((s) => (
                  <p
                    key={s.id}
                    className={cn(
                      chromeText.xs,
                      'm-0 flex items-center gap-1.5 whitespace-nowrap text-ink',
                    )}
                  >
                    <span className="size-1.5 rounded-full" style={{ backgroundColor: s.color }} />
                    <span className="text-ink3">{s.label}:</span>
                    <span className="font-semibold tabular-nums">
                      {formatValue(s.values[active] ?? 0)}
                    </span>
                  </p>
                ))}
              </div>
            </>
          )}
        </div>
      </div>

      <div aria-hidden="true" className="relative ml-14 h-4" dir="ltr">
        {labels.map((label, idx) =>
          idx % labelStep === 0 || idx === lastIndex ? (
            <span
              key={`${label}-${idx}`}
              className={cn(
                chromeText.tight,
                'absolute whitespace-nowrap text-ink3',
                idx === 0
                  ? 'translate-x-0'
                  : idx === lastIndex
                    ? '-translate-x-full'
                    : '-translate-x-1/2',
              )}
              style={{ left: `${xFor(idx)}%` }}
            >
              {label}
            </span>
          ) : null,
        )}
      </div>

      <table className="sr-only">
        <caption>{title}</caption>
        <thead>
          <tr>
            <th scope="col">Period</th>
            {series.map((s) => (
              <th key={s.id} scope="col">
                {s.label}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {labels.map((label, idx) => (
            <tr key={`${label}-${idx}`}>
              <th scope="row">{label}</th>
              {series.map((s) => (
                <td key={s.id}>{formatValue(s.values[idx] ?? 0)}</td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </figure>
  );
}
