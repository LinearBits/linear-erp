import { forwardRef, type HTMLAttributes, type ReactNode } from 'react';
import { chromeText, cn } from '@linearbits/sdk/ui';

export interface NavMenuProps extends HTMLAttributes<HTMLElement> {
  readonly ariaLabel?: string | undefined;
  readonly children: ReactNode;
}

/**
 * NavMenu — horizontal underline sub-navigation strip for settings, finance
 * reports, and entity workspace sub-sections.
 *
 * Adapted from Supabase `packages/ui/src/components/NavMenu/index.tsx`
 * (Apache-2.0).
 */
export const NavMenu = forwardRef<HTMLElement, NavMenuProps>(
  ({ ariaLabel = 'Section navigation', className, children, ...props }, ref) => (
    <nav
      ref={ref}
      aria-label={ariaLabel}
      className={cn('overflow-x-auto border-b border-border-default', className)}
      {...props}
    >
      <ul className="flex items-center gap-5">{children}</ul>
    </nav>
  ),
);

NavMenu.displayName = 'NavMenu';

export interface NavMenuItemProps extends HTMLAttributes<HTMLLIElement> {
  readonly active: boolean;
  readonly children: ReactNode;
}

export const NavMenuItem = forwardRef<HTMLLIElement, NavMenuItemProps>(
  ({ active, className, children, ...props }, ref) => (
    <li
      ref={ref}
      data-state={active ? 'active' : 'inactive'}
      aria-current={active ? 'page' : undefined}
      className={cn(
        chromeText.sm,
        'inline-flex shrink-0 items-center justify-center border-b-2 whitespace-nowrap transition-colors',
        active
          ? 'border-ink font-medium text-ink'
          : 'border-transparent text-ink3 hover:text-ink',
        '*:inline-flex *:items-center *:gap-1.5 *:rounded-xs *:py-2 *:outline-none',
        '*:focus-visible:ring-2 *:focus-visible:ring-accent/70 *:focus-visible:ring-offset-2 *:focus-visible:ring-offset-bg',
        className,
      )}
      {...props}
    >
      {children}
    </li>
  ),
);

NavMenuItem.displayName = 'NavMenuItem';
