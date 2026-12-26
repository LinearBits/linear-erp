import type { ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';

const TEXT_LINK = cn(chromeText.sm, focusRing, 'text-accent underline-offset-2 hover:underline');

/** An inline accent link, as in an empty state's way forward. */
export function TextLink({ to, children }: { readonly to: string; readonly children: ReactNode }) {
  return (
    <Link to={to} className={TEXT_LINK}>
      {children}
    </Link>
  );
}
