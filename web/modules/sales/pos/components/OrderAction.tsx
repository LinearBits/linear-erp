import type { ReactNode } from 'react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';

/** One of the buttons under the order: discount, coupon, hold and the like. */
export function OrderAction({
  label,
  icon,
  active,
  title,
  shortcut,
  disabled = false,
  onClick,
}: {
  readonly label: string;
  readonly icon: ReactNode;
  /** Whether the order already carries one; undefined for a plain action. */
  readonly active?: boolean | undefined;
  readonly title?: string | undefined;
  readonly shortcut?: string | undefined;
  readonly disabled?: boolean | undefined;
  readonly onClick: () => void;
}) {
  return (
    <button
      type="button"
      tabIndex={disabled ? -1 : 0}
      disabled={disabled}
      title={title}
      aria-keyshortcuts={shortcut}
      onClick={onClick}
      className={cn(
        chromeText.xs,
        focusRing,
        'flex min-h-11 min-w-fit flex-1 touch-manipulation flex-col items-center justify-center gap-1 rounded-[var(--radius)] border px-1.5 py-1.5 font-medium transition-[color,background-color,border-color,transform] duration-150 ease-[cubic-bezier(0.23,1,0.32,1)] enabled:active:scale-[0.97] disabled:opacity-40 motion-reduce:transition-none',
        active
          ? 'border-[var(--eh-line)] bg-[var(--eh-soft)] text-[var(--eh-ink)]'
          : 'border-edge bg-panel text-ink2 enabled:hover:border-[var(--eh-line)] enabled:hover:bg-panel2 enabled:hover:text-ink',
      )}
    >
      {icon}
      <span className="whitespace-nowrap">{label}</span>
    </button>
  );
}
