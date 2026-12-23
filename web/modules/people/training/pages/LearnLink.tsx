import type { ReactNode } from 'react';
import { ExternalLinkIcon } from 'lucide-react';
import { cn, focusRing } from '@linearbits/sdk/ui';
import { navigateToAppUrl } from '@/lib/navigation/appRoute';

/** A link into Linear Learn, opened in the app's own router on a plain click. */
export function LearnLink({
  href,
  children,
  className,
}: {
  readonly href: string;
  readonly children: ReactNode;
  readonly className?: string | undefined;
}) {
  return (
    <a
      href={href}
      onClick={(e) => {
        if (!e.metaKey && !e.ctrlKey && !e.shiftKey && !e.altKey && e.button === 0) {
          e.preventDefault();
          navigateToAppUrl(href);
        }
      }}
      className={cn(
        focusRing,
        'inline-flex items-center gap-1 font-semibold text-[var(--eh-ink)] hover:underline',
        className,
      )}
    >
      {children}
      <ExternalLinkIcon aria-hidden="true" className="size-3 rtl:-scale-x-100" />
    </a>
  );
}
