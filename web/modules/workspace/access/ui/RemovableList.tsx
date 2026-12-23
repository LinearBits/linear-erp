import { useRef, type RefObject } from 'react';
import { XIcon } from 'lucide-react';
import { announce, chromeText, cn, focusRing, RADIUS_CTRL } from '@linearbits/sdk/ui';
import { useFocusRescue } from '@erp/components/focusRescue';

export interface RemovableItem {
  readonly key: string;
  readonly label: string;
  readonly detail?: string | undefined;
}

/** A list whose rows can be taken out; focus moves to the next row, then to `fallback`. */
export function RemovableList({
  label,
  empty,
  items,
  disabled = false,
  fallback,
  onRemove,
}: {
  readonly label: string;
  readonly empty: string;
  readonly items: readonly RemovableItem[];
  readonly disabled?: boolean;
  readonly fallback: RefObject<HTMLElement | null>;
  readonly onRemove: (key: string) => void;
}) {
  const ref = useRef<HTMLUListElement>(null);
  useFocusRescue(ref, { rows: 'li', fallback });
  if (items.length === 0) return <p className={cn(chromeText.xs, 'text-ink3')}>{empty}</p>;
  return (
    <ul
      ref={ref}
      aria-label={label}
      className="m-0 list-none divide-y divide-edge rounded-[var(--radius)] border border-edge p-0"
    >
      {items.map((item) => (
        <li
          key={item.key}
          className="flex items-center justify-between gap-2 px-[var(--erp-cell-x,0.75rem)] py-0.5"
        >
          <span className="min-w-0 flex-1">
            <span className={cn(chromeText.sm, 'block text-ink')}>{item.label}</span>
            {item.detail && (
              <span className={cn(chromeText.xs, 'block text-ink3')}>{item.detail}</span>
            )}
          </span>
          <button
            type="button"
            tabIndex={disabled ? -1 : 0}
            disabled={disabled}
            onClick={() => {
              onRemove(item.key);
              announce(`Removed ${item.label}`);
            }}
            className={cn(
              focusRing,
              RADIUS_CTRL,
              'grid size-11 shrink-0 place-items-center text-ink3 hover:bg-badbg hover:text-bad sm:size-8',
            )}
            aria-label={`Remove ${item.label}`}
            title={`Remove ${item.label}`}
          >
            <XIcon className="size-3.5" aria-hidden="true" />
          </button>
        </li>
      ))}
    </ul>
  );
}
