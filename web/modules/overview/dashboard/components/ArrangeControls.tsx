import type { LucideIcon } from 'lucide-react';
import { announce, chromeText, cn, focusRing, RADIUS_CTRL } from '@linearbits/sdk/ui';
import { formatCount } from '@erp/kit/format';
import { spanName, WIDGET_SPANS, type WidgetSpan } from '../lib/dashboardLayout';

/** Says where a moved widget landed: the move itself happens away from the arrow that made it. */
export function announceMove(title: string, position: number, total: number) {
  announce(`${title} moved to position ${formatCount(position)} of ${formatCount(total)}`);
}

/**
 * Moving a widget can re-insert its node, which drops focus: put it back on
 * the arrow that moved it, or on its partner once that arrow is disabled.
 */
function keepFocusOn(button: HTMLButtonElement) {
  requestAnimationFrame(() => {
    const active = document.activeElement;
    if (active !== null && active !== document.body && active !== button) return;
    const target = button.disabled
      ? button.parentElement?.querySelector<HTMLButtonElement>(
          'button[data-control="move"]:not(:disabled)',
        )
      : button;
    if (target && target !== active) target.focus();
  });
}

/** A small icon-only control with its name as label and tooltip. */
export function IconButton({
  label,
  icon: Icon,
  disabled = false,
  mirror = false,
  control,
  onClick,
}: {
  readonly label: string;
  readonly icon: LucideIcon;
  readonly disabled?: boolean;
  /** Flips a left/right arrow in right-to-left layouts, where the board flows the other way. */
  readonly mirror?: boolean;
  /**
   * What it does to its widget, for focus to find it again: a `move` keeps
   * focus on itself (or its partner arrow) after the move.
   */
  readonly control?: 'move' | 'hide' | undefined;
  readonly onClick: () => void;
}) {
  return (
    <button
      tabIndex={disabled ? -1 : 0}
      type="button"
      aria-label={label}
      title={label}
      disabled={disabled}
      data-control={control}
      onClick={(event) => {
        const button = event.currentTarget;
        onClick();
        if (control === 'move') keepFocusOn(button);
      }}
      className={cn(
        'grid size-8 shrink-0 place-items-center text-ink3 hover:bg-panel2 hover:text-ink disabled:pointer-events-none disabled:opacity-30',
        RADIUS_CTRL,
        focusRing,
      )}
    >
      <Icon aria-hidden="true" className={cn('size-3.5', mirror && 'rtl:-scale-x-100')} />
    </button>
  );
}

/** Small S / M / L width picker for one widget. */
export function SpanPicker({
  title,
  value,
  onChange,
}: {
  readonly title: string;
  readonly value: WidgetSpan;
  readonly onChange: (span: WidgetSpan) => void;
}) {
  return (
    <span
      role="group"
      aria-label={`Width of ${title}`}
      className="inline-flex shrink-0 rounded-[calc(var(--radius)-2px)] border border-edge bg-panel2 p-px"
    >
      {WIDGET_SPANS.map((option) => (
        <button
          tabIndex={0}
          key={option.value}
          type="button"
          aria-pressed={value === option.value}
          aria-label={spanName(option.value)}
          title={spanName(option.value)}
          onClick={() => onChange(option.value)}
          className={cn(
            chromeText.tight,
            focusRing,
            'min-w-6 rounded-[calc(var(--radius)-3px)] px-1 py-0.5 font-semibold pointer-coarse:min-h-8 pointer-coarse:min-w-8',
            value === option.value
              ? 'bg-[var(--eh-soft-2)] text-[var(--eh-ink)]'
              : 'text-ink3 hover:text-ink',
          )}
        >
          {option.label}
        </button>
      ))}
    </span>
  );
}
