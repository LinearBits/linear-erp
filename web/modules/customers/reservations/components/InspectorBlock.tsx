import type { ReactNode } from 'react';
import { ErpSection } from '@erp/components/PageKit';

/**
 * A titled part of the floor's side panel (the waitlist, the day's bookings):
 * a section drawn flush inside the inspector that folds on its own, remembered
 * for the screen.
 */
export function InspectorBlock({
  id,
  title,
  count,
  actions,
  children,
}: {
  /** Stable key for the remembered fold. */
  readonly id: string;
  readonly title: string;
  readonly count?: number | undefined;
  readonly actions?: ReactNode;
  readonly children: ReactNode;
}) {
  return (
    <ErpSection
      id={id}
      title={title}
      count={count}
      actions={actions}
      level={3}
      landmark
      flush
      className="min-w-0"
    >
      {children}
    </ErpSection>
  );
}
