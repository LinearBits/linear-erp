import { Link } from 'react-router-dom';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { formatPercent } from '@erp/kit/format';

const BUCKET_CLASSES = [
  'bg-good',
  'bg-[var(--eh,var(--accent))]',
  'bg-warn/70',
  'bg-warn',
  'bg-bad',
];

/**
 * One side's open balance split by how late it is, as a stacked bar with the
 * amounts under it. The legend carries every figure; the bar is decoration.
 */
export function AgingMiniBar({
  title,
  labels,
  buckets,
  to,
  formatValue,
}: {
  readonly title: string;
  readonly labels: readonly string[];
  readonly buckets: readonly number[];
  readonly to: string;
  readonly formatValue: (value: number) => string;
}) {
  const positive = buckets.map((v) => Math.max(0, v));
  const total = positive.reduce((s, v) => s + v, 0);
  const overdue = positive.slice(1).reduce((s, v) => s + v, 0);
  return (
    <Link
      to={to}
      className={cn(
        focusRing,
        'flex flex-col gap-1.5 rounded-[var(--radius)] px-2 py-1.5 hover:bg-panel2',
      )}
    >
      <span className={cn(chromeText.sm, 'flex items-baseline justify-between gap-2')}>
        <span className="font-semibold text-ink">{title}</span>
        <span className="tabular-nums text-ink2">
          {formatValue(buckets.reduce((s, v) => s + v, 0))}
        </span>
      </span>
      <span
        aria-hidden="true"
        className="flex h-2 w-full overflow-hidden rounded-full bg-[color-mix(in_oklab,var(--text)_8%,transparent)]"
      >
        {total > 0 &&
          positive.map((value, i) =>
            value > 0 ? (
              <span
                key={labels[i] ?? i}
                className={cn('h-full', BUCKET_CLASSES[Math.min(i, BUCKET_CLASSES.length - 1)])}
                style={{ width: `${(value / total) * 100}%` }}
              />
            ) : null,
          )}
      </span>
      <span className={cn(chromeText.tight, 'flex flex-wrap gap-x-2.5 gap-y-0.5 text-ink3')}>
        {labels.map((label, i) => (
          <span key={label} className="inline-flex items-center gap-1">
            <span
              aria-hidden="true"
              className={cn(
                'size-1.5 rounded-full',
                BUCKET_CLASSES[Math.min(i, BUCKET_CLASSES.length - 1)],
              )}
            />
            {label} {formatValue(buckets[i] ?? 0)}
          </span>
        ))}
      </span>
      {total > 0 && (
        <span className={cn(chromeText.tight, overdue > 0 ? 'text-warn' : 'text-good')}>
          {overdue > 0
            ? `${formatPercent((overdue / total) * 100, 0)} past due`
            : 'Nothing past due'}
        </span>
      )}
    </Link>
  );
}
