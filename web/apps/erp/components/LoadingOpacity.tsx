import type { ReactNode } from 'react';
import { Loader2Icon } from 'lucide-react';
import { cn } from '@linearbits/sdk/ui';

/**
 * Stale-while-revalidating opacity overlay with optional centered spinner
 * (ported from archived linear-erp Supabase `LoadingOpacity`, V03-V04 / AC11).
 * Keeps existing table/card content visible while a page, filter, or sort refetch runs.
 */
export function LoadingOpacity({
  loading = false,
  showSpinner = true,
  label = 'Refreshing…',
  className,
  children,
}: {
  readonly loading?: boolean | undefined;
  readonly showSpinner?: boolean | undefined;
  readonly label?: string | undefined;
  readonly className?: string | undefined;
  readonly children: ReactNode;
}) {
  return (
    <div
      className={cn('relative', loading && 'pointer-events-none select-none', className)}
      aria-busy={loading || undefined}
    >
      <div
        className={cn('transition-opacity duration-150', loading ? 'opacity-50' : 'opacity-100')}
      >
        {children}
      </div>
      {loading && showSpinner && (
        <div
          role="status"
          aria-live="polite"
          className="pointer-events-none absolute inset-0 flex items-center justify-center"
        >
          <span className="inline-flex items-center gap-1.5 rounded-full border border-edge bg-panel/95 px-2.5 py-1 text-xs font-medium text-ink2 shadow-sm">
            <Loader2Icon
              aria-hidden="true"
              className="size-3.5 animate-spin text-[var(--eh-ink)]"
            />
            <span>{label}</span>
          </span>
        </div>
      )}
    </div>
  );
}
