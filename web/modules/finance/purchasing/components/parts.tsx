import type { ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { ArrowLeftIcon } from 'lucide-react';
import { chromeText, cn, focusRing, Skeleton } from '@linearbits/sdk/ui';
import { LoadFailed } from '@erp/components/HubParts';

const PANEL_PAD = 'p-[var(--erp-panel-pad,0.75rem)]';

/** One row of a divided list inside a section body. */
export const LIST_ROW = 'flex items-center gap-2 px-[var(--erp-panel-pad,0.75rem)] py-2';

/** A hued text link in a section header or a status line ("All quotations"). */
export function PanelLink({
  to,
  children,
  'data-print': print,
}: {
  readonly to: string;
  readonly children: ReactNode;
  /** `hide` keeps a link that only leads elsewhere off paper. */
  readonly 'data-print'?: 'hide' | undefined;
}) {
  return (
    <Link
      to={to}
      data-print={print}
      className={cn(
        chromeText.xs,
        focusRing,
        'font-medium text-[var(--eh-ink,var(--accent))] hover:underline',
      )}
    >
      {children}
    </Link>
  );
}

/** The quiet "← Suppliers" link above a record page's content. */
export function BackLink({ to, children }: { readonly to: string; readonly children: ReactNode }) {
  return (
    <Link
      to={to}
      className={cn(
        chromeText.xs,
        focusRing,
        'inline-flex w-fit items-center gap-1 text-ink3 hover:text-ink',
      )}
    >
      <ArrowLeftIcon aria-hidden="true" className="size-3.5 rtl:-scale-x-100" />
      {children}
    </Link>
  );
}

/**
 * A section body that failed to load ("Could not load {what}."), with a way
 * to try again. `quiet` when the page already announced the same failure;
 * leave out `onRetry` when that announcement already offers the retry.
 */
export function PanelFailed({
  what,
  error,
  onRetry,
  quiet = false,
}: {
  readonly what: string;
  readonly error: string;
  readonly onRetry?: (() => void) | undefined;
  readonly quiet?: boolean | undefined;
}) {
  return (
    <LoadFailed
      bare
      quiet={quiet}
      title={`Could not load ${what}.`}
      error={error}
      onRetry={onRetry}
    />
  );
}

/** A section body still loading. */
export function PanelSkeleton({ className }: { readonly className: string }) {
  return (
    <div className={PANEL_PAD}>
      <Skeleton className={className} />
    </div>
  );
}

/** One row of a two-column list of facts. */
export function Term({
  label,
  children,
}: {
  readonly label: string;
  readonly children: ReactNode;
}) {
  return (
    <>
      <dt className="text-ink3">{label}</dt>
      <dd className="m-0 min-w-0 text-ink">{children}</dd>
    </>
  );
}
