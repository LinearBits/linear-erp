import type { ReactNode } from 'react';
import { ActivityIcon, BarChart3Icon, GitCommitHorizontalIcon, InfoIcon } from 'lucide-react';
import { Chip, chromeText, cn, focusRing } from '@linearbits/sdk/ui';

export interface ChartHeaderStat {
  readonly label: string;
  readonly value: number;
  readonly tone: 'warning' | 'destructive';
}

export interface ChartHeaderThresholdWarning {
  readonly label: string;
  readonly badgeLabel?: string | undefined;
  readonly tooltip: string;
  readonly tone?: 'warn' | 'bad' | undefined;
}

export interface ChartHeaderProps {
  readonly title: string;
  readonly highlightedValue?: number | string | undefined;
  readonly highlightedLabel?: string | undefined;
  readonly formatValue?: ((value: number) => string) | undefined;
  readonly unit?: string | undefined;
  readonly minimalHeader?: boolean | undefined;
  readonly titleTooltip?: string | undefined;
  readonly showNewBadge?: boolean | undefined;
  readonly docsUrl?: string | undefined;
  readonly chartStyle?: 'bar' | 'line' | undefined;
  readonly onChartStyleChange?: ((next: 'bar' | 'line') => void) | undefined;
  readonly showMaxValue?: boolean | undefined;
  readonly onToggleMaxValue?: ((next: boolean) => void) | undefined;
  readonly headerStats?: readonly ChartHeaderStat[] | undefined;
  readonly thresholdWarning?: ChartHeaderThresholdWarning | undefined;
  readonly actions?: ReactNode | undefined;
  readonly className?: string | undefined;
}

/**
 * ChartHeader — monochrome metric chart header with highlighted figure/label,
 * threshold warning badge, inline stat counters, bar/line switcher, and limit
 * line toggle.
 *
 * Adapted from Supabase Studio `apps/studio/components/ui/Charts/ChartHeader.tsx`
 * (Apache-2.0).
 */
export function ChartHeader({
  title,
  highlightedValue,
  highlightedLabel,
  formatValue,
  unit,
  minimalHeader = false,
  titleTooltip,
  showNewBadge = false,
  docsUrl,
  chartStyle = 'bar',
  onChartStyleChange,
  showMaxValue = false,
  onToggleMaxValue,
  headerStats,
  thresholdWarning,
  actions,
  className,
}: ChartHeaderProps) {
  const formattedValue =
    highlightedValue === undefined
      ? null
      : typeof highlightedValue === 'number'
        ? formatValue
          ? formatValue(highlightedValue)
          : unit
            ? `${highlightedValue.toLocaleString()} ${unit}`
            : highlightedValue.toLocaleString()
        : highlightedValue;

  const titleNode = (
    <div className="flex min-w-0 items-center gap-1.5">
      <h3
        className={cn(
          minimalHeader ? chromeText.xs : chromeText.sm,
          'truncate font-medium text-ink2',
        )}
      >
        {title}
      </h3>
      {showNewBadge && (
        <Chip tone="good" icon={null}>
          New
        </Chip>
      )}
      {titleTooltip && (
        <span
          title={titleTooltip}
          aria-label={titleTooltip}
          className="inline-flex shrink-0 text-ink3"
        >
          <InfoIcon aria-hidden="true" className="size-3.5" />
        </span>
      )}
      {!titleTooltip && docsUrl && (
        <a
          href={docsUrl}
          target="_blank"
          rel="noreferrer"
          aria-label={`Read documentation for ${title}`}
          title="Read docs"
          className={cn(focusRing, 'inline-flex shrink-0 rounded text-ink3 hover:text-ink')}
        >
          <InfoIcon aria-hidden="true" className="size-3.5" />
        </a>
      )}
    </div>
  );

  if (minimalHeader) {
    return (
      <div className={cn('flex min-h-7 flex-wrap items-center justify-between gap-3', className)}>
        {titleNode}
        <div className="flex items-baseline gap-2 tabular-nums">
          {formattedValue !== null && (
            <span className="text-base font-medium text-ink">{formattedValue}</span>
          )}
          {highlightedLabel && (
            <span className={cn(chromeText.xs, 'text-ink3')}>{highlightedLabel}</span>
          )}
        </div>
      </div>
    );
  }

  return (
    <div className={cn('flex min-h-14 flex-wrap items-start justify-between gap-3', className)}>
      <div className="min-w-0 space-y-0.5">
        {titleNode}
        {formattedValue !== null && (
          <div className="text-2xl leading-tight font-normal text-ink tabular-nums">
            {formattedValue}
          </div>
        )}
        {highlightedLabel && (
          <p className={cn(chromeText.xs, 'text-ink3 tabular-nums')}>{highlightedLabel}</p>
        )}
      </div>

      <div className="flex flex-wrap items-center gap-2">
        {headerStats && headerStats.length > 0 && (
          <div className="me-1 flex items-end gap-4">
            {headerStats.map((stat) => (
              <div key={stat.label} className="flex flex-col items-end">
                <div className="flex items-center gap-1.5">
                  <span
                    aria-hidden="true"
                    className={cn(
                      'size-1.5 rounded-full',
                      stat.tone === 'warning' ? 'bg-warn' : 'bg-bad',
                    )}
                  />
                  <span className={cn(chromeText.tight, 'uppercase tracking-wide text-ink3')}>
                    {stat.label}
                  </span>
                </div>
                <span className="text-sm font-medium text-ink tabular-nums">
                  {stat.value.toLocaleString()}
                </span>
              </div>
            ))}
          </div>
        )}

        {thresholdWarning && (
          <span
            title={`${thresholdWarning.label} threshold crossed. ${thresholdWarning.tooltip}`}
            aria-label={`Warning: ${thresholdWarning.label}`}
          >
            <Chip tone={thresholdWarning.tone === 'bad' ? 'bad' : 'warn'} icon={null}>
              {thresholdWarning.badgeLabel ?? 'Threshold crossed'}
            </Chip>
          </span>
        )}

        {onChartStyleChange && (
          <button
            tabIndex={0}
            type="button"
            onClick={() => onChartStyleChange(chartStyle === 'bar' ? 'line' : 'bar')}
            aria-label={`View as ${chartStyle === 'bar' ? 'line' : 'bar'} chart`}
            title={`View as ${chartStyle === 'bar' ? 'line' : 'bar'} chart`}
            className={cn(
              focusRing,
              'inline-flex size-7 items-center justify-center rounded-[calc(var(--radius)-2px)] border border-border-default bg-surface-100 text-ink2 transition-colors hover:bg-surface-200 hover:text-ink',
            )}
          >
            {chartStyle === 'bar' ? (
              <ActivityIcon aria-hidden="true" className="size-3.5" />
            ) : (
              <BarChart3Icon aria-hidden="true" className="size-3.5" />
            )}
          </button>
        )}

        {onToggleMaxValue && (
          <button
            tabIndex={0}
            type="button"
            aria-pressed={showMaxValue}
            onClick={() => onToggleMaxValue(!showMaxValue)}
            aria-label={showMaxValue ? 'Hide limit line' : 'Show limit line'}
            title={showMaxValue ? 'Hide limit line' : 'Show limit line'}
            className={cn(
              focusRing,
              'inline-flex size-7 items-center justify-center rounded-[calc(var(--radius)-2px)] border text-ink2 transition-colors hover:bg-surface-200 hover:text-ink',
              showMaxValue
                ? 'border-border-control bg-surface-200 text-ink'
                : 'border-dashed border-border-default bg-transparent text-ink3',
            )}
          >
            <GitCommitHorizontalIcon aria-hidden="true" className="size-3.5" />
          </button>
        )}

        {actions}
      </div>
    </div>
  );
}
