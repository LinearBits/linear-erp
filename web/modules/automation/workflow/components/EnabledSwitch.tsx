import type { MouseEvent } from 'react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';

/** On/off switch for a workflow's triggers. */
export function EnabledSwitch({
  enabled,
  busy = false,
  disabled = false,
  label,
  showText = false,
  onChange,
}: {
  readonly enabled: boolean;
  readonly busy?: boolean;
  readonly disabled?: boolean;
  /** What is on or off, the same in both states: "Invoice reminders runs by itself". */
  readonly label: string;
  readonly showText?: boolean;
  readonly onChange: (next: boolean) => void;
}) {
  const click = (event: MouseEvent) => {
    event.stopPropagation();
    if (!busy && !disabled) onChange(!enabled);
  };
  return (
    <button
      tabIndex={disabled ? -1 : 0}
      type="button"
      role="switch"
      aria-checked={enabled}
      aria-label={label}
      aria-busy={busy || undefined}
      disabled={disabled}
      onClick={click}
      onKeyDown={(event) => event.stopPropagation()}
      className={cn(
        focusRing,
        'inline-flex items-center gap-2 rounded-full disabled:cursor-not-allowed disabled:opacity-50',
        busy && 'opacity-70',
      )}
    >
      <span
        aria-hidden="true"
        className={cn(
          'relative h-5 w-9 shrink-0 rounded-full border transition-colors motion-reduce:transition-none',
          enabled ? 'border-good bg-good' : 'border-edge2 bg-panel2',
        )}
      >
        <span
          className={cn(
            'absolute top-1/2 size-3.5 -translate-y-1/2 rounded-full shadow-sm transition-[inset-inline-start] motion-reduce:transition-none',
            enabled ? 'start-[1.125rem] bg-panel' : 'start-0.5 bg-ink3',
          )}
        />
      </span>
      {showText && (
        <span className={cn(chromeText.sm, enabled ? 'text-good' : 'text-ink3')}>
          {enabled ? 'On' : 'Off'}
        </span>
      )}
    </button>
  );
}
