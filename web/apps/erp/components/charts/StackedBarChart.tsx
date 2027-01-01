import { useId, useMemo, useState } from 'react';
import { chromeText, cn } from '@linearbits/sdk/ui';
import { canUseCanvas2d } from './canvasSupport';
import { LazyEChartCanvas, type LazyEChartOption } from './LazyEChartCanvas';

export interface StackedSeries {
  readonly id: string;
  readonly label: string;
  readonly color: string;
  readonly values: readonly number[];
}

export interface StackedBarChartProps {
  readonly title: string;
  readonly description: string;
  readonly categories: readonly string[];
  readonly series: readonly StackedSeries[];
  readonly formatValue: (value: number) => string;
  readonly onSelectCategory?: ((index: number, category: string) => void) | undefined;
  readonly className?: string | undefined;
}

/**
 * Zero-dependency accessible stacked bar chart built with pure SVG and CSS
 * design tokens. Supports click/keyboard drill-down and sr-only data table.
 */
export function StackedBarChart({
  title,
  description,
  categories,
  series,
  formatValue,
  onSelectCategory,
  className,
}: StackedBarChartProps) {
  const id = useId();
  const [active, setActive] = useState<number | null>(null);

  const totals = useMemo(
    () =>
      categories.map((_, ci) => series.reduce((sum, s) => sum + Math.max(0, s.values[ci] ?? 0), 0)),
    [categories, series],
  );
  const maxTotal = useMemo(() => Math.max(1, ...totals), [totals]);
  const canvasReady = canUseCanvas2d();
  const echartOption = useMemo<LazyEChartOption>(
    () => ({
      tooltip: { trigger: 'axis', axisPointer: { type: 'shadow' } },
      grid: { left: 10, right: 16, top: 8, bottom: 8, containLabel: true },
      xAxis: { type: 'value' },
      yAxis: { type: 'category', data: [...categories], inverse: true },
      series: series.map((s) => ({
        name: s.label,
        type: 'bar',
        stack: 'total',
        data: categories.map((_, ci) => Math.max(0, s.values[ci] ?? 0)),
      })),
    }),
    [categories, series],
  );

  return (
    <figure className={cn('m-0 flex min-w-0 flex-col gap-2', className)}>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <figcaption className={cn(chromeText.xs, 'font-medium text-ink2')}>{title}</figcaption>
        <div className="flex flex-wrap gap-2">
          {series.map((s) => (
            <span
              key={s.id}
              className={cn(chromeText.xs, 'inline-flex items-center gap-1 text-ink3')}
            >
              <span
                aria-hidden="true"
                className="size-2 rounded-[2px]"
                style={{ backgroundColor: s.color }}
              />
              {s.label}
            </span>
          ))}
        </div>
      </div>

      {canvasReady && categories.length > 0 ? (
        <LazyEChartCanvas
          option={echartOption}
          heightClass="h-44"
          ariaLabel={title}
          onSelectIndex={onSelectCategory}
        />
      ) : (
        <div
          role="list"
          aria-label={title}
          aria-describedby={`${id}-desc`}
          className="flex flex-col gap-2"
        >
          <span id={`${id}-desc`} className="sr-only">
            {description}
          </span>
          {categories.map((category, ci) => {
            const total = totals[ci] ?? 0;
            const pctWidth = Math.max(0, Math.min(100, (total / maxTotal) * 100));
            const isActive = active === ci;
            const rowContent = (
              <div className="flex w-full flex-col gap-1">
                <div className="flex items-center justify-between gap-2">
                  <span className={cn(chromeText.xs, 'truncate font-medium text-ink')}>
                    {category}
                  </span>
                  <span className={cn(chromeText.xs, 'shrink-0 tabular-nums text-ink2')}>
                    {formatValue(total)}
                  </span>
                </div>
                <div className="flex h-3 w-full overflow-hidden rounded-full bg-panel2">
                  <div
                    className="flex h-full overflow-hidden rounded-full transition-[width] motion-reduce:transition-none"
                    style={{ width: `${pctWidth}%` }}
                  >
                    {series.map((s) => {
                      const value = Math.max(0, s.values[ci] ?? 0);
                      const seg = total > 0 ? (value / total) * 100 : 0;
                      if (seg <= 0) return null;
                      return (
                        <span
                          key={s.id}
                          title={`${s.label}: ${formatValue(value)}`}
                          style={{ width: `${seg}%`, backgroundColor: s.color }}
                          className="h-full"
                        />
                      );
                    })}
                  </div>
                </div>
                {isActive && (
                  <div className="flex flex-wrap gap-x-3 gap-y-0.5 pt-0.5">
                    {series.map((s) => (
                      <span key={s.id} className={cn(chromeText.tight, 'text-ink3 tabular-nums')}>
                        {s.label}: {formatValue(s.values[ci] ?? 0)}
                      </span>
                    ))}
                  </div>
                )}
              </div>
            );

            return (
              <div key={`${category}-${ci}`} role="listitem">
                {onSelectCategory ? (
                  <button
                    type="button"
                    tabIndex={0}
                    onMouseEnter={() => setActive(ci)}
                    onMouseLeave={() => setActive(null)}
                    onFocus={() => setActive(ci)}
                    onBlur={() => setActive(null)}
                    onClick={() => onSelectCategory(ci, category)}
                    className="w-full rounded-[var(--radius-sm)] border border-transparent px-1.5 py-1 text-start transition-colors hover:border-edge hover:bg-panel2/50 focus-visible:border-edge2 focus-visible:outline-none"
                  >
                    {rowContent}
                  </button>
                ) : (
                  <div
                    tabIndex={0}
                    onMouseEnter={() => setActive(ci)}
                    onMouseLeave={() => setActive(null)}
                    onFocus={() => setActive(ci)}
                    onBlur={() => setActive(null)}
                    className="rounded-[var(--radius-sm)] px-1.5 py-1 focus-visible:outline-2 focus-visible:outline-[var(--eh-ink,var(--ink))]"
                  >
                    {rowContent}
                  </div>
                )}
              </div>
            );
          })}
        </div>
      )}

      <table className="sr-only">
        <caption>{title}</caption>
        <thead>
          <tr>
            <th scope="col">Category</th>
            {series.map((s) => (
              <th key={s.id} scope="col">
                {s.label}
              </th>
            ))}
            <th scope="col">Total</th>
          </tr>
        </thead>
        <tbody>
          {categories.map((category, ci) => (
            <tr key={`${category}-${ci}`}>
              <th scope="row">{category}</th>
              {series.map((s) => (
                <td key={s.id}>{formatValue(s.values[ci] ?? 0)}</td>
              ))}
              <td>{formatValue(totals[ci] ?? 0)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </figure>
  );
}
