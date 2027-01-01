import type { MouseEventHandler, ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';

/** Cell padding that follows the screen density, for hand-built tables. */
export const CELL = 'px-[var(--erp-cell-x,0.625rem)] py-[var(--erp-cell-y,0.4rem)]';

/** An inline link in the module's hue (panel actions, card footers, empty states). */
export function TextLink({
  to,
  children,
  size = 'xs',
  className,
  onClick,
}: {
  readonly to: string;
  readonly children: ReactNode;
  readonly size?: 'xs' | 'sm';
  readonly className?: string | undefined;
  readonly onClick?: MouseEventHandler<HTMLAnchorElement> | undefined;
}) {
  return (
    <Link
      to={to}
      onClick={onClick}
      className={cn(
        chromeText[size],
        focusRing,
        'text-[var(--eh-ink,var(--accent))] hover:underline',
        className,
      )}
    >
      {children}
    </Link>
  );
}

/** A small hued card link: a next step after a task is done. */
export function CardLink({ to, children }: { readonly to: string; readonly children: ReactNode }) {
  return (
    <Link
      to={to}
      className={cn(
        chromeText.sm,
        focusRing,
        'erp-card inline-flex min-h-8 items-center rounded-[var(--radius)] border px-2.5 py-1 text-ink',
      )}
    >
      {children}
    </Link>
  );
}
