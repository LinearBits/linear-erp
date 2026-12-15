import type { ReactNode } from 'react';
import { chromeText, cn } from '@linearbits/sdk/ui';

const TONES = {
  bad: 'border-bad/40 bg-badbg text-bad',
  warn: 'border-warn/40 bg-warnbg text-warn',
} as const;

/**
 * A boxed message on a finance screen: an error (`bad`, announced at once) or
 * a warning (`warn`, announced politely).
 */
export function Notice({
  tone = 'bad',
  id,
  size = 'sm',
  className,
  children,
}: {
  readonly tone?: keyof typeof TONES | undefined;
  readonly id?: string | undefined;
  readonly size?: 'sm' | 'xs' | undefined;
  readonly className?: string | undefined;
  readonly children: ReactNode;
}) {
  return (
    <p
      id={id}
      role={tone === 'bad' ? 'alert' : 'status'}
      className={cn(
        chromeText[size],
        'm-0 rounded-[var(--radius)] border px-3 py-2',
        TONES[tone],
        className,
      )}
    >
      {children}
    </p>
  );
}
