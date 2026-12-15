import { chromeText, cn, Skeleton } from '@linearbits/sdk/ui';
import { ErpStack } from '@erp/components/PageKit';

/** A figure table's cell padding, following the density. */
export const CELL = 'px-[var(--erp-cell-x,0.625rem)] py-[var(--erp-cell-y,0.4rem)]';

/** A figure table's header row. */
export const HEAD_ROW = cn(chromeText.xs, 'border-b border-edge text-start text-ink3');

/** Placeholder rows while a table or list loads. */
export function RowsSkeleton({
  count = 3,
  label,
  className,
}: {
  readonly count?: number;
  readonly label: string;
  readonly className?: string | undefined;
}) {
  return (
    <ErpStack tight role="status" aria-label={label} className={className}>
      {Array.from({ length: count }, (_, i) => (
        <Skeleton key={i} className="h-8 w-full" />
      ))}
    </ErpStack>
  );
}
