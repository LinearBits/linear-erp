import type { ReactNode } from 'react';
import { chromeText, cn } from '@linearbits/sdk/ui';
import { dayLongLabel } from '@erp/kit/days';
import { shortDay, utcDay } from '../lib/format';

/** A quiet note in a section header, such as the date window it covers. */
export function HeaderNote({ children }: { readonly children: ReactNode }) {
  return <span className={cn(chromeText.xs, 'text-ink3')}>{children}</span>;
}

/** A footnote under a list or chart. */
export function FootNote({
  children,
  className,
}: {
  readonly children: ReactNode;
  readonly className?: string | undefined;
}) {
  return <p className={cn(chromeText.xs, 'text-ink3', className)}>{children}</p>;
}

/**
 * A date as "Nov 30" in a `<time>` whose tooltip is the full day; an empty
 * span of the same class when unreadable, so a column of dates keeps its width.
 */
export function ShortDay({
  value,
  className,
}: {
  readonly value: unknown;
  readonly className?: string | undefined;
}) {
  const day = utcDay(value);
  if (!day) return <span className={className} />;
  return (
    <time dateTime={day} title={dayLongLabel(day)} className={className}>
      {shortDay(day)}
    </time>
  );
}
