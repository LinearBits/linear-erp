import { useId, type ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { ArrowDownRight, ArrowUpRight, type LucideIcon } from 'lucide-react';
import { chromeText, cn, focusRing, Meter, ProgressRingSvg, Skeleton } from '@linearbits/sdk/ui';
import { formatChange } from '@erp/kit/format';

export type TileTone = 'neutral' | 'good' | 'warn' | 'bad';

const TILE_VALUE_TONE: Record<TileTone, string> = {
  neutral: 'text-ink',
  good: 'text-good',
  warn: 'text-warn',
  bad: 'text-bad',
};

/** A tiny trend line under a figure; the values carry no axis, only shape. */
function Sparkline({
  values,
  className,
}: {
  readonly values: readonly number[];
  readonly className?: string | undefined;
}) {
  if (values.length < 2) return null;
  const max = Math.max(...values);
  const min = Math.min(...values);
  const span = max - min || 1;
  const step = 100 / (values.length - 1);
  const points = values.map((v, i) => [i * step, 28 - ((v - min) / span) * 24] as const);
  const line = points
    .map(([x, y], i) => `${i ? 'L' : 'M'}${x.toFixed(2)},${y.toFixed(2)}`)
    .join('');
  return (
    <svg
      aria-hidden="true"
      viewBox="0 0 100 30"
      preserveAspectRatio="none"
      className={cn('erp-stat__spark h-7 w-full', className)}
    >
      <path className="erp-stat__spark-fill" d={`${line}L100,30L0,30Z`} />
      <path d={line} fill="none" strokeWidth="1.6" vectorEffect="non-scaling-stroke" />
    </svg>
  );
}

/**
 * One headline figure: label, value, and either a change chip or a hint. The
 * value and hint may be elements (a `<Timestamp>` with its full-date tooltip).
 */
export function StatTile({
  label,
  value,
  hint,
  change,
  changeNote,
  tone = 'neutral',
  icon: Icon,
  spark,
  progress,
  to,
  footer,
  className,
}: {
  readonly label: string;
  readonly value: ReactNode;
  readonly hint?: ReactNode;
  /** Percent change against the previous period. */
  readonly change?: number | null | undefined;
  readonly changeNote?: string | undefined;
  readonly tone?: TileTone | undefined;
  readonly icon?: LucideIcon | undefined;
  /** A trend drawn under the figure (oldest first). */
  readonly spark?: readonly number[] | undefined;
  /** Optional 0–100 completion ratio rendered as an inline SVG progress ring. */
  readonly progress?: number | undefined;
  /** Drill-down: the whole tile links here. */
  readonly to?: string | undefined;
  readonly footer?: ReactNode;
  /** Layout on the tile itself (a column span in a KPI row). */
  readonly className?: string | undefined;
}) {
  const up = (change ?? 0) >= 0;
  const labelId = useId();
  const valueId = useId();
  const plainValue = typeof value === 'string' || typeof value === 'number';
  const ringTone = tone === 'neutral' ? 'accent' : tone;
  const body = (
    <>
      <dt className={cn(chromeText.xs, 'flex min-w-0 items-center gap-1.5 font-medium text-ink3')}>
        {Icon && (
          <span aria-hidden="true" className="erp-chip size-5">
            <Icon className="size-3" />
          </span>
        )}
        <span id={labelId} className="truncate">
          {label}
        </span>
      </dt>
      <dd className="m-0 flex min-w-0 flex-col gap-0.5">
        <div className="flex items-center justify-between gap-2">
          <div className="flex min-w-0 flex-wrap items-baseline gap-x-1.5 gap-y-0.5">
            <span
              id={valueId}
              className={cn(
                'truncate text-[length:var(--fs-lg,1.125rem)] leading-tight font-semibold tabular-nums',
                TILE_VALUE_TONE[tone],
              )}
            >
              {value}
            </span>
            {typeof change === 'number' && Number.isFinite(change) ? (
              <span
                className={cn(
                  chromeText.xs,
                  'inline-flex shrink-0 items-center gap-0.5 rounded-full px-1.5 py-px font-medium',
                  up ? 'bg-goodbg text-good' : 'bg-badbg text-bad',
                )}
              >
                {up ? (
                  <ArrowUpRight aria-hidden="true" className="size-3" />
                ) : (
                  <ArrowDownRight aria-hidden="true" className="size-3" />
                )}
                <span className="sr-only">{up ? 'Up' : 'Down'}</span>
                {formatChange(change)}
              </span>
            ) : null}
          </div>
          {progress !== undefined ? (
            <ProgressRingSvg value={progress} max={100} size={24} tone={ringTone} showLabel />
          ) : null}
        </div>
        {typeof change === 'number' && Number.isFinite(change) ? (
          changeNote ? (
            <span className={cn(chromeText.xs, 'min-w-0 truncate text-ink3')}>{changeNote}</span>
          ) : null
        ) : (
          hint && <span className={cn(chromeText.xs, 'line-clamp-2 break-words text-ink3')}>{hint}</span>
        )}
        {spark && <Sparkline values={spark} className="mt-0.5 h-5" />}
        {footer}
      </dd>
    </>
  );
  // Tiles sit in a `<dl>`, which only admits `div` groups, so a drill-down is
  // a link laid over the tile rather than a link around it.
  return (
    <div
      data-tone={tone}
      className={cn(
        'erp-stat flex min-w-0 flex-col gap-0.5 rounded-[var(--radius)] border border-edge bg-panel px-2.5 py-2',
        to && 'hover:border-[var(--eh,var(--border-strong))]',
        className,
      )}
    >
      {body}
      {to && (
        <Link
          to={to}
          aria-label={plainValue ? `${label}: ${value}` : undefined}
          aria-labelledby={plainValue ? undefined : `${labelId} ${valueId}`}
          className={cn(focusRing, 'absolute inset-0 rounded-[var(--radius)]')}
        />
      )}
    </div>
  );
}

export function StatTileSkeleton() {
  return (
    <div
      className="flex flex-col gap-2 rounded-[var(--radius)] border border-edge bg-panel p-3"
      aria-hidden="true"
    >
      <Skeleton className="h-3 w-20" />
      <Skeleton className="h-6 w-28" />
      <Skeleton className="h-3 w-24" />
    </div>
  );
}

/** A ranked list of named amounts, each with a bar against the largest. */
export function BreakdownList({
  label,
  rows,
  tone = 'accent',
}: {
  readonly label: string;
  readonly rows: readonly {
    readonly key: string;
    readonly name: string;
    readonly detail?: string | undefined;
    readonly value: string;
    /** 0–1 */
    readonly share: number;
  }[];
  readonly tone?: 'accent' | 'good' | 'warn' | undefined;
}) {
  return (
    <ol aria-label={label} className="erp-breakdown flex flex-col gap-2">
      {rows.map((row) => (
        <li key={row.key} className="flex min-w-0 flex-col gap-1">
          <div className="flex min-w-0 items-baseline gap-2">
            <span className={cn(chromeText.sm, 'min-w-0 flex-1 truncate text-ink')}>
              {row.name}
            </span>
            <span className={cn(chromeText.xs, 'shrink-0 tabular-nums text-ink3')}>
              {Math.round(row.share * 100)}%
            </span>
            <span className={cn(chromeText.sm, 'shrink-0 font-medium tabular-nums text-ink')}>
              {row.value}
            </span>
          </div>
          <Meter
            value={row.share}
            max={1}
            tone={tone}
            height={3}
            label={`${row.name}: ${row.value}`}
          />
          {row.detail && <span className={cn(chromeText.xs, 'text-ink3')}>{row.detail}</span>}
        </li>
      ))}
    </ol>
  );
}
