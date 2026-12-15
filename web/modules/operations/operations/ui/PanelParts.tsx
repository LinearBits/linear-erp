import { useRef, type ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { chromeText, cn, focusRing, Skeleton } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { FieldValue, type FieldValueContext } from '@erp/components/FieldValue';
import { HEADING_CONTROL, useFocusRescue, type FocusTarget } from '@erp/components/focusRescue';
import { ErpStack } from '@erp/components/PageKit';
import { IMPORT_STATUS_FIELD } from '../lib/importMonitor';

/** A quiet text link in a section header ("Open the inbox"). */
export function PanelLink({ to, children }: { readonly to: string; readonly children: ReactNode }) {
  return (
    <Link to={to} className={cn(chromeText.xs, focusRing, 'text-[var(--eh-ink)] hover:underline')}>
      {children}
    </Link>
  );
}

/** The one line a section shows when it has nothing to list, with where to go next. */
export function PanelEmpty({ children }: { readonly children: ReactNode }) {
  return (
    <p
      className={cn(chromeText.xs, 'px-[var(--erp-panel-pad,0.75rem)] py-5 text-center text-ink3')}
    >
      {children}
    </p>
  );
}

/** Placeholder rows while a section's list loads. */
export function PanelSkeleton({
  label,
  rows = 3,
}: {
  readonly label: string;
  readonly rows?: number;
}) {
  return (
    <ErpStack tight role="status" aria-label={label} className="p-[var(--erp-panel-pad,0.75rem)]">
      {Array.from({ length: rows }, (_, i) => (
        <Skeleton key={i} className="h-8 w-full" />
      ))}
    </ErpStack>
  );
}

/**
 * A refresh that failed over data still on screen: the quiet one-line notice
 * and its retry while `error` (the resource's `lastError`) is set. When the
 * line leaves with focus on its retry (the next read succeeded), focus moves to
 * `landing`, else to the fold button of the section around it.
 */
export function RefreshFailed({
  what,
  error,
  onRetry,
  landing,
  className,
}: {
  readonly what: string;
  readonly error: string | null | undefined;
  readonly onRetry: () => void;
  readonly landing?: FocusTarget;
  readonly className?: string | undefined;
}) {
  const ref = useRef<HTMLDivElement>(null);
  useFocusRescue(ref, {
    fallback:
      landing ??
      (() => ref.current?.closest('.erp-section')?.querySelector<HTMLElement>(HEADING_CONTROL)),
  });
  return (
    <div ref={ref} className="contents">
      {error ? (
        <LoadFailed quiet what={what} error={error} onRetry={onRetry} className={className} />
      ) : null}
    </div>
  );
}

const STATUS_CONTEXT: FieldValueContext = {
  refLabels: new Map(),
  fallbackCurrency: undefined,
};

/** An import's status as its toned chip (Queued, Running, Partly imported…). */
export function ImportStatus({ record }: { readonly record: ErpRecord }) {
  return <FieldValue field={IMPORT_STATUS_FIELD} record={record} context={STATUS_CONTEXT} />;
}
