import type { ReactNode } from 'react';
import { DeleteIcon } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import type { PadKey } from '../lib/keypad';

const KEYS: readonly PadKey[] = ['1', '2', '3', '4', '5', '6', '7', '8', '9', '.', '0', 'back'];

const KEY_CLASS = cn(
  chromeText.title,
  focusRing,
  'grid min-h-11 place-items-center rounded-[var(--radius)] border border-edge bg-panel tabular-nums text-ink',
  'transition-[color,background-color,border-color,transform] duration-150 ease-[cubic-bezier(0.23,1,0.32,1)] enabled:hover:border-[var(--eh-line)] enabled:hover:bg-panel2 enabled:active:scale-[0.96] disabled:bg-panel/60 disabled:opacity-45 motion-reduce:transition-none',
);

/**
 * The till's number keys. A key never takes focus from the field being typed
 * in, so a barcode scanner and a physical keyboard keep working beside it.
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
  /** False for whole numbers: the point key is off. */
  readonly decimals?: boolean | undefined;
  readonly disabled?: boolean | undefined;
  readonly className?: string | undefined;
  /** Buttons in a column of their own beside the digits. */
  readonly children?: ReactNode;
}) {
  return (
    <div
      role="group"
      aria-label={label}
      className={cn('grid gap-1.5', children ? 'grid-cols-[3fr_2fr]' : 'grid-cols-1', className)}
    >
      <div className="grid grid-cols-3 gap-1.5">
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
