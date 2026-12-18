import type { ReactNode } from 'react';
import {
  ArrowDownToLine,
  ArrowUpFromLine,
  CloudOff,
  FileSpreadsheet,
  Lock,
  Maximize2,
  Minimize2,
  MonitorSmartphone,
  PauseCircle,
  Play,
  ReceiptText,
  RotateCcw,
  Trash2,
  Vault,
  Wallet,
} from 'lucide-react';
import { Btn, chromeText, cn, focusRing, useToast } from '@linearbits/sdk/ui';
import { plural } from '@/lib/utils/plural';
import { formatCount, formatPercent, formatQuantity, formatTime } from '@erp/kit/format';
import { ErpMenu } from '@erp/components/ErpMenu';
import { printerManager } from '../lib/hardware/printerManager';
import { parkedTitle, type ParkedCart } from '../lib/parked';
import { errorText } from '../lib/errors';

/** Carts parked on this register in this browser, newest first. */
function ParkedMenu({
  carts,
  money,
  onResume,
  onDrop,
}: {
  readonly carts: readonly ParkedCart[];
  readonly money: (n: number) => string;
  readonly onResume: (id: string) => void;
  readonly onDrop: (cart: ParkedCart) => void;
}) {
  return (
    <ErpMenu
      label="Parked carts"
      icon={<PauseCircle className="size-3.5" />}
      text={`Parked · ${formatCount(carts.length)}`}
    >
      {(close) =>
        carts.length === 0 ? (
          <p className={cn(chromeText.sm, 'w-64 px-3 py-2 text-ink3')}>
            No parked cart. Park one to serve the next shopper; it waits here on this register.
          </p>
        ) : (
          <ul aria-label="Parked carts" className="flex w-72 flex-col">
            {carts.map((cart) => {
              const items = cart.lines.reduce((n, l) => n + l.quantity, 0);
              return (
                <li key={cart.id} className="flex items-center gap-1">
                  <button
                    type="button"
                    className={cn(
                      focusRing,
                      'flex min-h-8 min-w-0 flex-1 items-center gap-2 rounded px-2 py-1.5 text-start hover:bg-panel2',
                    )}
                    onClick={() => {
                      onResume(cart.id);
                      close();
                    }}
                  >
                    <Play aria-hidden="true" className="size-3 shrink-0 text-[var(--eh-ink)]" />
                    <span className="min-w-0 flex-1">
                      <span className={cn(chromeText.sm, 'block truncate text-ink')}>
                        {parkedTitle(cart)}
                      </span>
                      <span className={cn(chromeText.xs, 'block text-ink3 tabular-nums')}>
                        {`${formatQuantity(items)} ${plural(items, 'item')}`}
                        {formatTime(cart.parkedAt) ? ` · ${formatTime(cart.parkedAt)}` : ''}
                        {cart.discount
                          ? ` · ${cart.discount.kind === 'percent' ? formatPercent(cart.discount.value, 2) : money(cart.discount.value)} off`
                          : ''}
                      </span>
                    </span>
                  </button>
                  <Btn
                    size="xs"
                    variant="quiet"
                    aria-label={`Discard ${parkedTitle(cart)}`}
                    title={`Discard ${parkedTitle(cart)}`}
                    icon={<Trash2 className="size-3" />}
                    onClick={() => {
                      close();
                      onDrop(cart);
                    }}
                  />
                </li>
              );
            })}
          </ul>
        )
      }
    </ErpMenu>
  );
}

interface DrawerItem {
  readonly key: string;
  readonly label: string;
  readonly icon: ReactNode;
  readonly run: () => void;
}

/** The drawer's actions at the till: cash in and out, the last receipt, a drawer kick, closing. */
function DrawerMenu({ items }: { readonly items: readonly DrawerItem[] }) {
  return (
    <ErpMenu label="Drawer" icon={<Wallet className="size-3.5" />} text="Drawer">
      {(closeMenu) => (
        <ul aria-label="Drawer" className="flex w-48 flex-col">
          {items.map((item) => (
            <li key={item.key}>
              <button
                type="button"
                className={cn(
                  chromeText.sm,
                  focusRing,
                  'flex min-h-8 w-full items-center gap-2 rounded px-2 py-1.5 text-start text-ink hover:bg-panel2',
                )}
                onClick={() => {
                  closeMenu();
                  item.run();
                }}
              >
                <span aria-hidden="true" className="text-ink3">
                  {item.icon}
                </span>
                {item.label}
              </button>
            </li>
          ))}
        </ul>
      )}
    </ErpMenu>
  );
}

/**
 * The Sell screen's header actions while a till is open: parked carts, the
 * offline queue, a return, the drawer menu, the customer display, and a way
 * back to the till picker. A missing handler means the role may not do it.
 */
export function SellActions({
  carts,
  money,
  onResume,
  onDrop,
  offlinePending,
  onOfflineQueue,
  onReturn,
  onCash,
  onLastReceipt,
  onShiftReport = null,
  onCloseTill,
  onCustomerDisplay,
  onChangeTill,
  terminalMode = false,
  onToggleTerminalMode,
}: {
  readonly carts: readonly ParkedCart[];
  readonly money: (n: number) => string;
  readonly onResume: (id: string) => void;
  readonly onDrop: (cart: ParkedCart) => void;
  readonly offlinePending: number;
  readonly onOfflineQueue: () => void;
  readonly onReturn: (() => void) | null;
  readonly onCash: ((direction: 'in' | 'out') => void) | null;
  readonly onLastReceipt: (() => void) | null;
  readonly onShiftReport?: (() => void) | null | undefined;
  readonly onCloseTill: (() => void) | null;
  readonly onCustomerDisplay: () => void;
  readonly onChangeTill: () => void;
  readonly terminalMode?: boolean | undefined;
  readonly onToggleTerminalMode?: (() => void) | undefined;
}) {
  const toast = useToast();
  const drawerItems: DrawerItem[] = [];
  if (onCash) {
    drawerItems.push(
      {
        key: 'in',
        label: 'Pay in',
        icon: <ArrowDownToLine className="size-3.5" />,
        run: () => onCash('in'),
      },
      {
        key: 'out',
        label: 'Pay out',
        icon: <ArrowUpFromLine className="size-3.5" />,
        run: () => onCash('out'),
      },
    );
  }
  if (onLastReceipt) {
    drawerItems.push({
      key: 'receipt',
      label: 'Last receipt',
      icon: <ReceiptText className="size-3.5" />,
      run: onLastReceipt,
    });
  }
  if (onShiftReport) {
    drawerItems.push({
      key: 'x-report',
      label: 'Shift X-Report',
      icon: <FileSpreadsheet className="size-3.5" />,
      run: onShiftReport,
    });
  }
  if (printerManager.isConnected()) {
    drawerItems.push({
      key: 'kick-drawer',
      label: 'Open cash drawer (ESC/POS)',
      icon: <Vault className="size-3.5" />,
      run: () => {
        void printerManager
          .openDrawer('pin2')
          .then(() => toast.push('Cash drawer opened', 'success'))
          .catch((e) => toast.push(errorText(e, 'Could not open cash drawer.'), 'error'));
      },
    });
  }
  if (onCloseTill) {
    drawerItems.push({
      key: 'close',
      label: 'Close till',
      icon: <Lock className="size-3.5" />,
      run: onCloseTill,
    });
  }

  return (
    <>
      <ParkedMenu carts={carts} money={money} onResume={onResume} onDrop={onDrop} />
      <Btn
        variant={offlinePending > 0 ? 'primary' : 'quiet'}
        icon={<CloudOff className="size-3.5" />}
        onClick={onOfflineQueue}
      >
        {offlinePending > 0 ? `Offline (${formatCount(offlinePending)})` : 'Offline queue'}
      </Btn>
      {onReturn && (
        <Btn variant="ghost" icon={<RotateCcw className="size-3.5" />} onClick={onReturn}>
          Return
        </Btn>
      )}
      <DrawerMenu items={drawerItems} />
      <Btn
        variant="ghost"
        icon={<MonitorSmartphone className="size-3.5" />}
        onClick={onCustomerDisplay}
      >
        Customer display
      </Btn>
      {onToggleTerminalMode && (
        <Btn
          variant={terminalMode ? 'primary' : 'quiet'}
          icon={
            terminalMode ? <Minimize2 className="size-3.5" /> : <Maximize2 className="size-3.5" />
          }
          onClick={onToggleTerminalMode}
        >
          {terminalMode ? 'Exit terminal' : 'Terminal'}
        </Btn>
      )}
      <Btn variant="quiet" onClick={onChangeTill}>
        Change till
      </Btn>
    </>
  );
}
