import type { ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';

const textLinkCls = cn(
  chromeText.xs,
  focusRing,
  'text-[var(--eh-ink,var(--accent))] hover:underline',
);

/**
 * A plain left click on a link, the kind that leaves this page; a modified
 * click (a new tab or window) leaves the draft here untouched.
 */
export const isPlainClick = (
  event: Pick<MouseEvent, 'button' | 'metaKey' | 'ctrlKey' | 'shiftKey' | 'altKey'>,
) => event.button === 0 && !event.metaKey && !event.ctrlKey && !event.shiftKey && !event.altKey;

/** An inline hued text link (a panel's "see all"). */
export function TextLink({
  to,
  className,
  children,
}: {
  readonly to: string;
  readonly className?: string | undefined;
  readonly children: ReactNode;
}) {
  return (
    <Link to={to} className={cn(textLinkCls, className)}>
      {children}
    </Link>
  );
}
