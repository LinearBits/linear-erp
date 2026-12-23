import type { ReactNode } from 'react';
import { cn, focusRing, RADIUS_CTRL } from '@linearbits/sdk/ui';

const BUTTON = cn(
  focusRing,
  RADIUS_CTRL,
  'inline-flex h-8 shrink-0 items-center justify-center gap-1.5 border transition-colors motion-reduce:transition-none',
);

const TONES = {
  quiet: 'border-edge bg-panel text-ink3 hover:bg-panel2 hover:text-ink',
  accent:
    'border-[var(--eh-line)] bg-[var(--eh-soft)] text-[var(--eh-ink)] hover:bg-[var(--eh-soft-2)]',
  live: 'border-good/30 bg-goodbg text-good',
} as const;

type ToolButtonTone = keyof typeof TONES;

/** A tool's controls in its page header, sized and spaced like the header's own buttons. */
export function ToolActions({ children }: { readonly children: ReactNode }) {
  return (
    <div className="header-actions flex flex-wrap items-center justify-end gap-1.5">{children}</div>
  );
}

/**
 * An icon-only header control: `label` is its accessible name, `title` its
 * tooltip, and `keyshortcuts` the board key that does the same.
 */
export function ToolIconButton({
  label,
  title,
  onClick,
  keyshortcuts,
  tone = 'quiet',
  className,
  children,
}: {
  readonly label: string;
  readonly title: string;
  readonly onClick: () => void;
  readonly keyshortcuts?: string | undefined;
  readonly tone?: ToolButtonTone;
  readonly className?: string | undefined;
  readonly children: ReactNode;
}) {
  return (
    <button
      tabIndex={0}
      type="button"
      aria-label={label}
      aria-keyshortcuts={keyshortcuts}
      title={title}
      onClick={onClick}
      className={cn(BUTTON, 'icon-button w-8', TONES[tone], className)}
    >
      {children}
    </button>
  );
}

/** A labelled header control; on phones it shrinks to its icon and the text stays its name. */
export function ToolTextButton({
  onClick,
  keyshortcuts,
  tone = 'quiet',
  className,
  children,
}: {
  readonly onClick: () => void;
  readonly keyshortcuts?: string | undefined;
  readonly tone?: ToolButtonTone;
  readonly className?: string | undefined;
  readonly children: ReactNode;
}) {
  return (
    <button
      tabIndex={0}
      type="button"
      aria-keyshortcuts={keyshortcuts}
      onClick={onClick}
      className={cn(
        BUTTON,
        'px-3 text-[11px] font-semibold max-[620px]:w-8 max-[620px]:px-0 max-[620px]:text-[0px]',
        TONES[tone],
        className,
      )}
    >
      {children}
    </button>
  );
}

/** The tool's current value at a glance, hidden on narrow headers. */
export function ToolChip({
  className,
  children,
}: {
  readonly className?: string | undefined;
  readonly children: ReactNode;
}) {
  return (
    <span
      className={cn(
        'inline-flex h-8 items-center gap-2 rounded-full border border-edge bg-panel2 px-3 font-mono text-[10px] font-semibold text-ink3 tabular-nums max-[820px]:hidden',
        className,
      )}
    >
      <i
        aria-hidden="true"
        className="size-2 rounded-full bg-good shadow-[0_0_0_4px_color-mix(in_srgb,var(--good)_14%,transparent)]"
      />
      {children}
    </span>
  );
}
