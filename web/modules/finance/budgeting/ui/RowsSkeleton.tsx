import { Skeleton } from '@linearbits/sdk/ui';

/** Placeholder rows while a list or grid loads, padded like the panel's rows. */
export function RowsSkeleton({
  label,
  rows = 4,
}: {
  readonly label: string;
  readonly rows?: number;
}) {
  return (
    <div
      role="status"
      aria-label={label}
      className="flex flex-col gap-3 p-[var(--erp-panel-pad,0.75rem)]"
    >
      {Array.from({ length: rows }, (_, i) => (
        <div key={i} aria-hidden="true" className="flex items-center gap-3">
          <Skeleton className="h-3.5 flex-1" />
          <Skeleton className="h-3.5 w-20" />
        </div>
      ))}
    </div>
  );
}
