import { cn } from '@linearbits/sdk/ui';

const BARS = ['h-2', 'h-4', 'h-3', 'h-6', 'h-5', 'h-7', 'h-4', 'h-6'] as const;
const ROWS = ['w-full', 'w-3/5', 'w-2/5'] as const;
const FILL = 'rounded-[2px] bg-[var(--eh-line)]';
const FAINT = 'rounded-[2px] bg-edge';

/** A sketch of how a widget type draws its answer. Decoration only. */
export function WidgetTypePicture({ type }: { readonly type: string }) {
  return (
    <span
      aria-hidden="true"
      className="flex h-12 min-w-0 items-center gap-2 rounded-[var(--radius)] border border-edge bg-panel2 px-2.5"
    >
      {type === 'chart-timeseries' ? (
        <span className="flex h-7 w-full items-end gap-1">
          {BARS.map((height, index) => (
            <span key={index} className={cn('flex-1', height, FILL)} />
          ))}
        </span>
      ) : type === 'pivot-chart' ? (
        <span className="flex w-full flex-col gap-1.5">
          {ROWS.map((width) => (
            <span key={width} className={cn('h-1.5', width, FILL)} />
          ))}
        </span>
      ) : type === 'kpi-metric' || type === 'kpi-grid' ? (
        <span className="flex w-full flex-col gap-1.5">
          <span className={cn('h-3.5 w-2/5', FILL)} />
          <span className={cn('h-1.5 w-3/5', FAINT)} />
        </span>
      ) : (
        <span className="flex w-full flex-col gap-1.5">
          {ROWS.map((width) => (
            <span key={width} className="flex items-center justify-between gap-2">
              <span className={cn('h-1.5 w-1/2', FAINT)} />
              <span className={cn('h-1.5', type === 'alert-list' ? 'w-1/5' : 'w-1/4', FILL)} />
            </span>
          ))}
        </span>
      )}
    </span>
  );
}
