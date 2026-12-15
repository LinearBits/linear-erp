import type { ReactNode } from 'react';
import { navigateToAppUrl } from '@/lib/navigation/appRoute';

/**
 * A link to another app on this origin (Linear Jobs): a plain click moves the
 * shell there in place; a modified click keeps the browser's own behaviour.
 */
export function AppLink({
  href,
  title,
  className,
  children,
}: {
  readonly href: string;
  readonly title?: string | undefined;
  readonly className?: string | undefined;
  readonly children: ReactNode;
}) {
  return (
    <a
      href={href}
      title={title}
      className={className}
      onClick={(e) => {
        if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || e.button !== 0) return;
        e.preventDefault();
        navigateToAppUrl(href);
      }}
    >
      {children}
    </a>
  );
}
