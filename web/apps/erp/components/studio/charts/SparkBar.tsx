import { chromeText, cn } from '@linearbits/sdk/ui';

export interface SparkBarProps {
  readonly value: number;
  readonly max?: number | undefined;
  readonly type?: 'horizontal' | 'vertical' | undefined;
  readonly labelTop?: string | undefined;
  readonly labelBottom?: string | undefined;
  readonly barClassName?: string | undefined;
  readonly trackClassName?: string | undefined;
  readonly ariaLabel?: string | undefined;
  readonly className?: string | undefined;
}

/**
 * SparkBar — ultra-compact proportional horizontal or vertical fill gauge for
 * KPI cells, inventory stock ratios, budget burn, and capacity rows.
 *
 * Adapted from Supabase Studio `apps/studio/components/ui/SparkBar.tsx`
 * (Apache-2.0).
 */
export function SparkBar({
  value,
  max = 100,
  type = 'horizontal',
  labelTop,
  labelBottom,
  barClassName = 'bg-ink',
  trackClassName = 'bg-surface-200',
  ariaLabel,
  className,
}: SparkBarProps) {
  const safeMax = max > 0 ? max : 1;
  const pct = Math.max(0, Math.min(100, (value / safeMax) * 100));

  if (type === 'vertical') {
    const heightPx = Math.max(2, Math.round((pct / 100) * 35));
    return (
      <div
        role="progressbar"
        aria-label={ariaLabel ?? labelBottom ?? 'Spark bar'}
        aria-valuenow={Math.round(value)}
        aria-valuemin={0}
        aria-valuemax={safeMax}
        className={cn('relative w-4 overflow-hidden rounded-xs', trackClassName, className)}
        style={{ height: 35 }}
      >
        <div
          className={cn(
            'absolute inset-x-0 bottom-0 rounded-t-xs transition-all duration-200 motion-reduce:transition-none',
            barClassName,
          )}
          style={{ height: heightPx }}
        />
      </div>
    );
  }

  return (
    <div className={cn('flex w-full flex-col gap-1', className)}>
      {(labelBottom || labelTop) && (
        <div className="flex items-baseline justify-between gap-4">
          <span className={cn(chromeText.xs, 'min-w-0 truncate text-ink tabular-nums')}>
            {labelBottom}
          </span>
          {labelTop && (
            <span className={cn(chromeText.xs, 'shrink-0 text-ink3 tabular-nums')}>{labelTop}</span>
          )}
        </div>
      )}
      <div
        role="progressbar"
        aria-label={ariaLabel ?? labelBottom ?? 'Spark bar'}
        aria-valuenow={Math.round(value)}
        aria-valuemin={0}
        aria-valuemax={safeMax}
        className={cn('relative h-1.5 w-full overflow-hidden rounded-xs', trackClassName)}
      >
        <div
          className={cn(
            'h-full rounded-xs transition-all duration-200 motion-reduce:transition-none',
            barClassName,
          )}
          style={{ width: `${pct}%` }}
        />
      </div>
    </div>
  );
}
