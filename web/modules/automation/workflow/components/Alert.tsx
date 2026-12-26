import type { ReactNode } from 'react';
import { TriangleAlertIcon } from 'lucide-react';
import { chromeText, cn, RADIUS_CTRL } from '@linearbits/sdk/ui';

/** An inline error (announced) or warning line with its icon. */
export function Alert({
  tone,
  children,
}: {
  readonly tone: 'bad' | 'warn';
  readonly children: ReactNode;
}) {
  return (
    <p
      role={tone === 'bad' ? 'alert' : undefined}
      className={cn(
        chromeText.sm,
        RADIUS_CTRL,
        'flex items-start gap-1.5 px-2 py-1.5 break-words',
        tone === 'bad' ? 'bg-badbg text-bad' : 'bg-warnbg text-warn',
      )}
    >
      <TriangleAlertIcon aria-hidden="true" className="mt-0.5 size-3.5 shrink-0" />
      <span className="min-w-0">{children}</span>
    </p>
  );
}
