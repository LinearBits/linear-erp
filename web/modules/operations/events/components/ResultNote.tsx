import type { ReactNode } from 'react';
import type { LucideIcon } from 'lucide-react';
import { chromeText, cn } from '@linearbits/sdk/ui';

/** The outcome of the last sale or scan, announced to screen readers. */
export function ResultNote({
  tone,
  icon: Icon,
  children,
}: {
  readonly tone: 'good' | 'bad';
  readonly icon?: LucideIcon | undefined;
  readonly children: ReactNode;
}) {
  return (
    <p
      role="status"
      className={cn(
        chromeText.sm,
        'flex items-center gap-2 rounded-[calc(var(--radius)-2px)] border px-3 py-2',
        tone === 'good' ? 'border-good/40 bg-goodbg text-good' : 'border-bad/40 bg-badbg text-bad',
      )}
    >
      {Icon && <Icon aria-hidden="true" className="size-4 shrink-0" />}
      <span className="min-w-0 flex-1">{children}</span>
    </p>
  );
}
