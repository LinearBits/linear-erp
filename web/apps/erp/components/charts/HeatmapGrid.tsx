import { useMemo } from 'react';
import { chromeText, cn } from '@linearbits/sdk/ui';

export interface HeatmapRow {
  readonly id: string;
  readonly label: string;
  readonly values: readonly number[];
}

export interface HeatmapGridProps {
  readonly title: string;
  readonly columns: readonly string[];
  readonly rows: readonly HeatmapRow[];
  readonly formatValue: (value: number) => string;
  readonly tone?: 'accent' | 'warn' | 'bad' | undefined;
  readonly onSelectCell?: ((rowId: string, column: string, value: number) => void) | undefined;
  readonly className?: string | undefined;
}

const TONE_BASE: Readonly<Record<'accent' | 'warn' | 'bad', string>> = {
  accent: 'var(--accent, var(--eh-ink, #3ecf8e))',
  warn: 'var(--warn, #d97706)',
  bad: 'var(--bad, #dc2626)',
};

/**
 * Accessible aging/cohort heatmap matrix with token-derived intensity ramp,
 * keyboard-focusable drill-down cells, and an sr-only tabular twin.
 */
export function HeatmapGrid({
  title,
  columns,
  rows,
  formatValue,
  tone = 'accent',
  onSelectCell,
  className,
}: HeatmapGridProps) {
  const maxVal = useMemo(() => {
    let peak = 0;
    for (const row of rows) {
      for (const v of row.values) {
        if (Number.isFinite(v) && v > peak) peak = v;
      }
    }
    return peak || 1;
  }, [rows]);
  const color = TONE_BASE[tone];

  return (
    <figure className={cn('m-0 flex min-w-0 flex-col gap-2', className)}>
      <figcaption className={cn(chromeText.xs, 'font-medium text-ink2')}>{title}</figcaption>
      <div className="overflow-x-auto">
        <table className="w-full border-separate border-spacing-1 text-left">
          <thead>
            <tr>
              <th className={cn(chromeText.xs, 'pr-2 font-medium text-ink3')}>Item</th>
              {columns.map((col) => (
                <th
                  key={col}
                  scope="col"
                  className={cn(
                    chromeText.xs,
                    'min-w-[4.5rem] px-1 text-right font-medium text-ink3',
                  )}
                >
                  {col}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {rows.map((row) => (
              <tr key={row.id}>
                <th
                  scope="row"
                  className={cn(chromeText.xs, 'max-w-[12rem] truncate pr-2 font-medium text-ink')}
                >
                  {row.label}
                </th>
                {columns.map((col, ci) => {
                  const val = row.values[ci] ?? 0;
                  const pct =
                    val <= 0 ? 0 : Math.min(82, Math.max(12, Math.round((val / maxVal) * 82)));
                  const bg =
                    val <= 0
                      ? 'var(--panel2)'
                      : `color-mix(in srgb, ${color} ${pct}%, var(--panel))`;
                  const ariaLabel = `${row.label}, ${col}: ${formatValue(val)}`;
                  return (
                    <td key={col} className="p-0">
                      {onSelectCell ? (
                        <button
                          type="button"
                          tabIndex={0}
                          aria-label={ariaLabel}
                          title={ariaLabel}
                          onClick={() => onSelectCell(row.id, col, val)}
                          style={{ backgroundColor: bg }}
                          className={cn(
                            chromeText.tight,
                            'block w-full rounded-[var(--radius-sm)] border border-edge/60 px-2 py-1.5 text-right font-medium tabular-nums text-ink transition-transform hover:scale-[1.02] focus-visible:outline-2 focus-visible:outline-[var(--eh-ink,var(--ink))] motion-reduce:transition-none',
                          )}
                        >
                          {val > 0 ? formatValue(val) : '—'}
                        </button>
                      ) : (
                        <div
                          aria-label={ariaLabel}
                          title={ariaLabel}
                          style={{ backgroundColor: bg }}
                          className={cn(
                            chromeText.tight,
                            'rounded-[var(--radius-sm)] border border-edge/60 px-2 py-1.5 text-right font-medium tabular-nums text-ink',
                          )}
                        >
                          {val > 0 ? formatValue(val) : '—'}
                        </div>
                      )}
                    </td>
                  );
                })}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </figure>
  );
}
