import { cn, Skeleton } from '@linearbits/sdk/ui';

/** Placeholder rows while a list loads, announced once by `label`. */
export function ListSkeleton({
  label,
  rows = 4,
  rowClassName = 'h-10',
  className,
}: {
  readonly label: string;
  readonly rows?: number;
  readonly rowClassName?: string;
  readonly className?: string | undefined;
}) {
  return (
    <div
      role="status"
      aria-label={label}
      aria-busy="true"
      className={cn('flex flex-col gap-[var(--erp-gap,0.5rem)]', className)}
    >
      {Array.from({ length: rows }, (_, i) => (
        <Skeleton key={i} className={cn('w-full', rowClassName)} />
      ))}
    </div>
  );
}
