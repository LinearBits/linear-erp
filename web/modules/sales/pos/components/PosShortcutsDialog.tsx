import { KeyboardIcon } from 'lucide-react';
import { chromeText, cn } from '@linearbits/sdk/ui';
import { ErpDialog, ErpDialogCancel } from '@erp/components/ErpDialog';

interface ShortcutGroup {
  readonly title: string;
  readonly items: readonly { readonly keys: string; readonly label: string }[];
}

const GROUPS: readonly ShortcutGroup[] = [
  {
    title: 'Checkout & Cart',
    items: [
      { keys: 'F9', label: 'Take payment (Cash / Card / Split)' },
      { keys: 'F4', label: 'Park current order & start new' },
      { keys: 'F5', label: 'Order-level discount' },
      { keys: 'F6', label: 'Take a return or 1-click exchange' },
      { keys: 'Alt + 1…9', label: 'Quick-add visible product 1–9' },
    ],
  },
  {
    title: 'Lookup & Navigation',
    items: [
      { keys: '⌘K / Ctrl+K', label: 'Open POS Command Palette' },
      { keys: '/', label: 'Focus barcode / product search' },
      { keys: 'F2', label: 'Customer 360 lookup & reorder' },
      { keys: 'F3', label: 'Price check & multi-warehouse stock' },
      { keys: '?', label: 'Show keyboard shortcuts' },
    ],
  },
  {
    title: 'Drawer & Shift',
    items: [
      { keys: 'F7', label: 'Safe drop / Pay cash out' },
      { keys: 'F8', label: 'View or reprint last receipt' },
      { keys: 'F10', label: 'Kick open cash drawer' },
      { keys: 'F12', label: 'Open Shift X-Report' },
      { keys: 'Esc', label: 'Close active dialog or drawer' },
    ],
  },
];

/** Compact interactive keyboard-cockpit HUD (`?`). */
export function PosShortcutsDialog({
  open,
  onClose,
}: {
  readonly open: boolean;
  readonly onClose: () => void;
}) {
  return (
    <ErpDialog
      open={open}
      onClose={onClose}
      size="medium"
      hue="emerald"
      title="POS keyboard shortcuts"
      subtitle="Zero-mouse register navigation & F-key bindings"
      leading={
        <span className="grid size-8 place-items-center rounded-[var(--radius)] bg-[var(--eh-soft)] text-[var(--eh-ink)]">
          <KeyboardIcon className="size-4" aria-hidden="true" />
        </span>
      }
      footer={<ErpDialogCancel>Close</ErpDialogCancel>}
    >
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        {GROUPS.map((group) => (
          <section
            key={group.title}
            className="flex flex-col gap-1.5 rounded-[var(--radius)] border border-edge bg-panel2/40 p-2.5 last:sm:col-span-2"
          >
            <h3 className={cn(chromeText.xs, 'm-0 font-semibold uppercase tracking-wide text-ink3')}>
              {group.title}
            </h3>
            <ul className="m-0 flex list-none flex-col gap-1 p-0">
              {group.items.map((item) => (
                <li
                  key={item.keys}
                  className="flex items-center justify-between gap-3 py-0.5"
                >
                  <span className={cn(chromeText.xs, 'text-ink2')}>{item.label}</span>
                  <kbd
                    className={cn(
                      chromeText.xs,
                      'shrink-0 rounded border border-edge bg-panel px-1.5 py-0.5 font-mono font-medium text-ink',
                    )}
                  >
                    {item.keys}
                  </kbd>
                </li>
              ))}
            </ul>
          </section>
        ))}
      </div>
    </ErpDialog>
  );
}

