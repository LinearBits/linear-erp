import type { ReactNode } from 'react';
import { DeleteIcon } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import type { PadKey } from '../lib/keypad';

const KEYS: readonly PadKey[] = ['1', '2', '3', '4', '5', '6', '7', '8', '9', '.', '0', 'back'];

const KEY_CLASS = cn(
  chromeText.sm,
  focusRing,
  'grid min-h-9 place-items-center rounded-[var(--radius)] border border-edge bg-panel font-semibold tabular-nums text-ink pointer-coarse:min-h-11',
  'transition-[color,background-color,border-color,transform] duration-150 ease-[cubic-bezier(0.23,1,0.32,1)] enabled:hover:border-[var(--eh-line)] enabled:hover:bg-panel2 enabled:active:scale-[0.96] disabled:bg-panel/60 disabled:opacity-45 motion-reduce:transition-none',
);

/**
 * The till's compact number pad. Keys never steal focus from the search box so
 * barcode scanners and physical keyboards keep working seamlessly.
 */
export function NumberPad({
  label,
  onKey,
  decimals = true,
  disabled = false,
  className,
  children,
}: {
  readonly label: string;
  readonly onKey: (key: PadKey) => void;
  readonly decimals?: boolean | undefined;
  readonly disabled?: boolean | undefined;
  readonly className?: string | undefined;
  readonly children?: ReactNode;
}) {
  return (
    <div
      role="group"
      aria-label={label}
      className={cn('grid gap-1.5', children ? 'grid-cols-[3fr_2fr]' : 'grid-cols-1', className)}
    >
      <div className="grid grid-cols-3 gap-1">
        {KEYS.map((key) => (
          <button
            tabIndex={0}
            key={key}
            type="button"
            disabled={disabled || (key === '.' && !decimals)}
            aria-label={key === 'back' ? 'Delete the last digit' : key === '.' ? 'Point' : key}
            className={KEY_CLASS}
            onMouseDown={(event) => event.preventDefault()}
            onClick={() => onKey(key)}
          >
            {key === 'back' ? (
              <DeleteIcon aria-hidden="true" className="size-4 rtl:-scale-x-100" />
            ) : (
              key
            )}
          </button>
        ))}
      </div>
      {children}
    </div>
  );
}
