import type { ReactNode } from 'react';
import { chromeText, cn } from '@linearbits/sdk/ui';

/** A small hued heading for a group of fields, pieces, or results. */
export function GroupTitle({ children }: { readonly children: ReactNode }) {
  return (
    <h3 className={cn(chromeText.xs, 'font-semibold tracking-wide text-[var(--eh-ink)] uppercase')}>
      {children}
    </h3>
  );
}
