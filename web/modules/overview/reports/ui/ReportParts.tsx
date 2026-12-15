import type { ReactNode } from 'react';
import { chromeText, cn, EmptyState, INPUT_CLS, Skeleton } from '@linearbits/sdk/ui';
import { KpiStripSkeleton } from '@erp/components/CommerceBlocks';
import { ErpStack } from '@erp/components/PageKit';

/** Small pieces every report screen shares: placeholders, notices, bars and inline fields. */

export const SELECT_CLS = cn(INPUT_CLS, 'erp-select');

/** A report that is still reading: its summary tiles and its body. */
export function ReportLoading({
  label,
  tiles,
  children,
}: {
  readonly label: string;
  readonly tiles: number;
  readonly children?: ReactNode;
}) {
  return (
    <ErpStack>
      <KpiStripSkeleton count={tiles} />
      <ErpStack role="status" aria-label={label}>
        {children ?? <Skeleton className="h-64" />}
      </ErpStack>
    </ErpStack>
  );
}

/** Nothing to show for the current choice, in a dashed panel. */
export function EmptyPanel({
  icon,
  title,
  hint,
  action,
}: {
  readonly icon: ReactNode;
  readonly title: string;
  readonly hint?: string | undefined;
  readonly action?: ReactNode;
}) {
  return (
    <div className="rounded-[var(--radius)] border border-dashed border-edge2 bg-panel">
      <EmptyState
        className="py-12"
        icon={icon}
        title={title}
        {...(hint ? { hint } : {})}
        {...(action ? { action } : {})}
      />
    </div>
  );
}

/** A one-paragraph status line above a report (a cap was hit, a download finished). */
export function Notice({
  tone = 'neutral',
  children,
  'data-print': print,
}: {
  readonly tone?: 'neutral' | 'warn';
  readonly children: ReactNode;
  /** `'hide'` keeps a screen-only notice (a finished download) off paper. */
  readonly 'data-print'?: 'hide' | undefined;
}) {
  return (
    <p
      role="status"
      data-print={print}
      className={cn(
        chromeText.sm,
        'rounded-[var(--radius)] px-3 py-2',
        tone === 'warn' ? 'bg-warnbg text-warn' : 'bg-panel2 text-ink2',
      )}
    >
      {children}
    </p>
  );
}

/** A thin hued bar showing a share (0–1) of the largest value; decoration only. */
export function ShareBar({
  share,
  className,
}: {
  readonly share: number;
  readonly className?: string | undefined;
}) {
  const width = Math.round(Math.max(0, Math.min(1, share)) * 100);
  return (
    <span
      aria-hidden="true"
      className={cn('block h-1 overflow-hidden rounded-full bg-[var(--eh-soft-2)]', className)}
    >
      <span
        className="block h-full rounded-full bg-[linear-gradient(90deg,var(--eh),var(--eh-2))]"
        style={{ width: `${width}%` }}
      />
    </span>
  );
}

/** A labelled control on one line, so it sits level with the rest of a toolbar. */
export function InlineField({
  label,
  children,
  className,
}: {
  readonly label: string;
  readonly children: ReactNode;
  readonly className?: string | undefined;
}) {
  return (
    <label className={cn('inline-flex min-w-0 items-center gap-1.5', className)}>
      <span className={cn(chromeText.xs, 'shrink-0 font-medium text-ink3')}>{label}</span>
      {children}
    </label>
  );
}
