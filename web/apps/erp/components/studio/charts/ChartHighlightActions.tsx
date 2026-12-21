import { type ReactNode } from 'react';
import { ArrowRightIcon, XIcon } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';

export interface ChartHighlightActionContext {
  readonly start: string;
  readonly end: string;
  readonly clear: () => void;
}

export interface ChartHighlightAction {
  readonly id: string;
  readonly label: string | ((ctx: ChartHighlightActionContext) => string);
  readonly icon?: ReactNode | undefined;
  readonly disabled?: boolean | ((ctx: ChartHighlightActionContext) => boolean) | undefined;
  readonly onSelect: (ctx: ChartHighlightActionContext) => void;
}

export interface ChartHighlightActionsProps {
  readonly start: string | null;
  readonly end: string | null;
  readonly onClear: () => void;
  readonly actions: readonly ChartHighlightAction[];
  readonly className?: string | undefined;
}

/**
 * ChartHighlightActions — contextual action menu bar appearing after dragging
 * to highlight a chart time range (e.g., "Zoom in", "Filter orders", "Export CSV").
 *
 * Adapted from Supabase Studio
 * `apps/studio/components/ui/Charts/ChartHighlightActions.tsx` (Apache-2.0).
 */
export function ChartHighlightActions({
  start,
  end,
  onClear,
  actions,
  className,
}: ChartHighlightActionsProps) {
  if (!start || !end) return null;
  const ctx: ChartHighlightActionContext = { start, end, clear: onClear };

  return (
    <div
      role="toolbar"
      aria-label="Selected chart range actions"
      className={cn(
        'inline-flex flex-wrap items-center gap-1 rounded-[var(--radius)] border border-border-overlay bg-overlay p-1 shadow-theme-md',
        className,
      )}
    >
      <span
        className={cn(
          chromeText.tight,
          'inline-flex items-center gap-1.5 px-2 font-mono text-ink2',
        )}
      >
        <span>{start}</span>
        <ArrowRightIcon aria-hidden="true" className="size-3 text-ink3" />
        <span>{end}</span>
      </span>
      <span aria-hidden="true" className="h-4 w-px bg-border-default" />
      {actions.map((action) => {
        const isDisabled =
          typeof action.disabled === 'function' ? action.disabled(ctx) : Boolean(action.disabled);
        const label = typeof action.label === 'function' ? action.label(ctx) : action.label;
        return (
          <button
            tabIndex={0}
            key={action.id}
            type="button"
            disabled={isDisabled}
            onClick={() => action.onSelect(ctx)}
            className={cn(
              focusRing,
              chromeText.xs,
              'inline-flex items-center gap-1.5 rounded-[calc(var(--radius)-2px)] px-2 py-1 font-medium text-ink transition-colors hover:bg-surface-200 disabled:cursor-not-allowed disabled:opacity-50',
            )}
          >
            {action.icon}
            <span>{label}</span>
          </button>
        );
      })}
      <button
        tabIndex={0}
        type="button"
        aria-label="Clear selected range"
        onClick={onClear}
        className={cn(
          focusRing,
          'inline-flex size-6 items-center justify-center rounded-[calc(var(--radius)-2px)] text-ink3 transition-colors hover:bg-surface-200 hover:text-ink',
        )}
      >
        <XIcon aria-hidden="true" className="size-3.5" />
      </button>
    </div>
  );
}
