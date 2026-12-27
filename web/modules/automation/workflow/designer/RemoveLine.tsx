import { XIcon } from 'lucide-react';
import { cn, focusRing, RADIUS_CTRL } from '@linearbits/sdk/ui';

/** Takes one line off a list in the settings of a step. */
export function RemoveLine({
  label,
  className,
  onRemove,
}: {
  readonly label: string;
  readonly className?: string | undefined;
  readonly onRemove: () => void;
}) {
  return (
    <button
      tabIndex={0}
      type="button"
      aria-label={label}
      data-remove-line=""
      onClick={onRemove}
      className={cn(
        focusRing,
        RADIUS_CTRL,
        'grid size-7 shrink-0 place-items-center text-ink3 hover:bg-badbg hover:text-bad',
        className,
      )}
    >
      <XIcon aria-hidden="true" className="size-3.5" />
    </button>
  );
}
