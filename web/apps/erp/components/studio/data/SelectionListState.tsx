import { chromeText, cn, Skeleton } from '@linearbits/sdk/ui';

export interface SelectionListStateProps {
  readonly className?: string | undefined;
  readonly emptyLabel?: string | undefined;
  readonly errorLabel?: string | undefined;
  readonly loadingLabel?: string | undefined;
  readonly isEmpty?: boolean | undefined;
  readonly isError?: boolean | undefined;
  readonly isLoading?: boolean | undefined;
  readonly skeletonVariant?: 'command' | 'multi-select' | 'select' | undefined;
}

const SKELETON_ROWS: Readonly<Record<'command' | 'multi-select' | 'select', number>> = {
  command: 4,
  'multi-select': 3,
  select: 3,
};

/**
 * SelectionListState — accessible loading/empty/error status announcer paired
 * with skeleton placeholders for dropdowns, pickers, and command menus.
 *
 * Adapted from Supabase `packages/ui-patterns/src/SelectionListState/SelectionListState.tsx`
 * (Apache-2.0).
 */
export function SelectionListState({
  className,
  emptyLabel = 'No options available',
  errorLabel = 'Unable to load options',
  loadingLabel = 'Loading options',
  isEmpty = false,
  isError = false,
  isLoading = false,
  skeletonVariant = 'select',
}: SelectionListStateProps) {
  const statusLabel = isLoading
    ? loadingLabel
    : isError
      ? errorLabel
      : isEmpty
        ? emptyLabel
        : undefined;

  if (!statusLabel) return null;

  return (
    <>
      {isLoading && (
        <div aria-hidden="true" className={cn('flex w-full flex-col gap-1.5 p-2', className)}>
          {Array.from({ length: SKELETON_ROWS[skeletonVariant] }, (_, i) => (
            <Skeleton
              key={i}
              className={skeletonVariant === 'command' ? 'h-6 w-full' : 'h-5 w-full'}
            />
          ))}
        </div>
      )}
      <div
        role={isError ? 'alert' : 'status'}
        aria-live="polite"
        className={cn(
          chromeText.xs,
          'px-2 py-3',
          isError ? 'text-bad' : 'text-ink3',
          isLoading && 'sr-only',
          className,
        )}
      >
        {statusLabel}
      </div>
    </>
  );
}
