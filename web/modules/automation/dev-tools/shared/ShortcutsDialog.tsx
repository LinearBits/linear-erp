import { useRef } from 'react';
import { KeyboardIcon, XIcon } from 'lucide-react';
import { useFocusTrap } from '@linearbits/sdk/ui';
import { COPY_BUTTON } from './board';

/** A board's keyboard shortcuts: focus moves in on open, stays inside, and returns on close. */
export function ShortcutsDialog({
  open,
  onClose,
  shortcuts,
}: {
  readonly open: boolean;
  readonly onClose: () => void;
  readonly shortcuts: readonly (readonly [keys: string, label: string])[];
}) {
  const panelRef = useRef<HTMLDivElement>(null);
  useFocusTrap(open, panelRef, { onEscape: onClose });
  if (!open) return null;
  return (
    <div
      className="erp-backdrop fixed inset-0 z-[var(--z-modal)] grid place-items-center p-4"
      onClick={onClose}
    >
      <div
        ref={panelRef}
        role="dialog"
        aria-modal="true"
        aria-label="Keyboard shortcuts"
        className="w-full max-w-[340px] rounded-2xl border border-edge bg-panel p-5 shadow-2xl"
        onClick={(event) => event.stopPropagation()}
      >
        <div className="flex items-center justify-between">
          <h2 className="inline-flex items-center gap-2 text-sm font-bold">
            <KeyboardIcon size={15} /> Keyboard shortcuts
          </h2>
          <button
            tabIndex={0}
            className={COPY_BUTTON}
            type="button"
            onClick={onClose}
            aria-label="Close shortcuts"
          >
            <XIcon size={14} />
          </button>
        </div>
        <dl className="mt-4 grid gap-2.5">
          {shortcuts.map(([keys, label]) => (
            <div className="flex items-center justify-between gap-3" key={keys}>
              <dt className="text-[12px] text-ink2">{label}</dt>
              <dd>
                <kbd className="rounded-md border border-edge bg-panel2 px-1.5 py-0.5 font-mono text-[12px] font-bold text-ink2">
                  {keys}
                </kbd>
              </dd>
            </div>
          ))}
        </dl>
      </div>
    </div>
  );
}
