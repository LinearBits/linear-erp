import { cn, focusRing } from '@linearbits/sdk/ui';
import './tableSwitch.css';

export function TableSwitch({
  checked,
  label,
  title,
  busy = false,
  disabled = false,
  readOnly = false,
  onChange,
}: {
  readonly checked: boolean;
  readonly label: string;
  readonly title?: string;
  readonly busy?: boolean;
  readonly disabled?: boolean;
  readonly readOnly?: boolean;
  readonly onChange: (next: boolean) => void;
}) {
  return (
    <button
      type="button"
      tabIndex={disabled ? -1 : 0}
      role="switch"
      aria-label={label}
      aria-checked={checked}
      aria-busy={busy || undefined}
      aria-disabled={readOnly || busy || undefined}
      disabled={disabled}
      title={title}
      className={cn(
        focusRing,
        'erp-switch erp-table-switch inline-flex min-h-10 min-w-11 items-center justify-center rounded-full align-middle pointer-coarse:min-h-11',
        disabled || readOnly ? 'cursor-not-allowed opacity-60' : 'cursor-pointer',
        busy && 'cursor-progress opacity-70',
      )}
      onKeyDown={(event) => {
        if (event.key === 'Enter' || event.key === ' ') event.stopPropagation();
      }}
      onClick={(event) => {
        event.stopPropagation();
        if (!disabled && !readOnly && !busy) onChange(!checked);
      }}
    >
      <span aria-hidden="true" />
    </button>
  );
}
