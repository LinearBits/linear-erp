import type { AnchorHTMLAttributes, ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { Button, cn } from '@linearbits/sdk/ui';

/**
 * An in-app link drawn as a button ("New appointment", "Open the import
 * wizard"). Anchor attributes (an `aria-label`, `title`, `target`) pass through.
 */
export function ButtonLink({
  to,
  children,
  variant = 'ghost',
  size = 'sm',
  icon,
  className,
  ...anchor
}: Omit<
  AnchorHTMLAttributes<HTMLAnchorElement>,
  'href' | 'children' | 'className' | 'dangerouslySetInnerHTML'
> & {
  readonly to: string;
  readonly children: ReactNode;
  readonly variant?: 'primary' | 'ghost' | 'quiet';
  readonly size?: 'xs' | 'sm';
  readonly icon?: ReactNode;
  readonly className?: string | undefined;
}) {
  return (
    <Button
      asChild
      variant={variant}
      size={size}
      className={cn('shared-btn', `shared-btn--${variant}`, `shared-btn--${size}`, className)}
    >
      <Link {...anchor} to={to}>
        {icon && <span className="shared-btn__icon">{icon}</span>}
        {children}
      </Link>
    </Button>
  );
}
