import type { ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';

/** An inline accent link, the way empty states offer a way on. */
export function TextLink({ to, children }: { readonly to: string; readonly children: ReactNode }) {
  return (
    <Link
      to={to}
      className={cn(
        focusRing,
        chromeText.sm,
        'rounded-sm text-accent underline-offset-2 hover:underline',
      )}
    >
      {children}
    </Link>
  );
}
