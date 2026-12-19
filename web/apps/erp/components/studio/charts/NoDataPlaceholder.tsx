import { BarChart2Icon } from 'lucide-react';
import { chromeText, cn } from '@linearbits/sdk/ui';
import { ChartHeader } from './ChartHeader';

const CHART_SIZE_HEIGHT: Readonly<Record<'small' | 'normal' | 'large', number>> = {
  small: 100,
  normal: 160,
  large: 240,
};

export interface NoDataPlaceholderProps {
  readonly attribute?: string | undefined;
  readonly message?: string | undefined;
  readonly description?: string | undefined;
  readonly size?: 'small' | 'normal' | 'large' | undefined;
  readonly isFullHeight?: boolean | undefined;
  readonly titleTooltip?: string | undefined;
  readonly docsUrl?: string | undefined;
  readonly hideTotalPlaceholder?: boolean | undefined;
  readonly className?: string | undefined;
}

/**
 * NoDataPlaceholder — dashed empty-chart state with consistent chart sizing
 * and optional `ChartHeader` title bar.
 *
 * Adapted from Supabase Studio
 * `apps/studio/components/ui/Charts/NoDataPlaceholder.tsx` (Apache-2.0).
 */
export function NoDataPlaceholder({
  attribute,
  message = 'No data to show',
  description,
  size = 'normal',
  isFullHeight = false,
  titleTooltip,
  docsUrl,
  hideTotalPlaceholder = false,
  className,
}: NoDataPlaceholderProps) {
  const minHeight = CHART_SIZE_HEIGHT[size] + 20;

  return (
    <div className={cn(isFullHeight && 'flex h-full flex-col')}>
      {attribute !== undefined && (
        <ChartHeader
          title={attribute}
          highlightedValue={hideTotalPlaceholder ? undefined : 0}
          titleTooltip={titleTooltip}
          docsUrl={docsUrl}
        />
      )}
      <div
        role="status"
        className={cn(
          'flex w-full grow flex-col items-center justify-center gap-2 rounded-[var(--radius)] border border-dashed border-border-control bg-surface-75/50 px-4 text-center',
          isFullHeight && 'h-full',
          className,
        )}
        style={{ minHeight }}
      >
        <BarChart2Icon aria-hidden="true" className="size-5 text-ink3" />
        <div className="space-y-0.5">
          <p className={cn(chromeText.xs, 'font-medium text-ink2')}>{message}</p>
          {description && <p className={cn(chromeText.xs, 'text-ink3')}>{description}</p>}
        </div>
      </div>
    </div>
  );
}
