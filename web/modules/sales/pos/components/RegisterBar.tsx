import type { ReactNode } from 'react';
import {
  ArrowDownToLineIcon,
  ArrowLeftIcon,
  ArrowUpFromLineIcon,
  CloudOffIcon,
  DownloadIcon,
  FileSpreadsheetIcon,
  LockIcon,
  Maximize2Icon,
  MenuIcon,
  Minimize2Icon,
  MonitorSmartphoneIcon,
  PackageCheckIcon,
  PlusIcon,
  ReceiptTextIcon,
  RotateCcwIcon,
  Trash2Icon,
  VaultIcon,
} from 'lucide-react';
import { Btn, chromeText, cn, focusRing, useToast } from '@linearbits/sdk/ui';
import { countOf, formatCount, formatTime } from '@erp/kit/format';
import { ErpMenu } from '@erp/components/ErpMenu';
import { itemsInCart } from '../lib/cart';
import { errorText } from '../lib/errors';
import { printerManager } from '../lib/hardware/printerManager';
import { parkedTitle, type ParkedCart } from '../lib/parked';
import { useFullScreen } from '../lib/useFullScreen';

/** The cashier on a paired terminal, and the way to hand the till over. */
export interface RegisterStation {
  readonly cashier: string;
  readonly onLock: () => void;
  /** Installs the till as an app; absent once it is one. */
  readonly onInstall?: (() => void) | undefined;
}

/**
 * The orders open on this register, one tap apart: the one in hand, then the
 * parked ones. Opening a parked order parks the one in hand.
 */
function OrderTabs({
  carts,
  title,
  count,
  money,
  onNew,
  onResume,
  onDrop,
}: {
  readonly carts: readonly ParkedCart[];
  /** Who or what the order in hand is for. */
  readonly title: string;
  readonly count: number;
  readonly money: (n: number) => string;
  /** Parks the order in hand and starts another; null while there is nothing to park. */
  readonly onNew: (() => void) | null;
  readonly onResume: (id: string) => void;
  readonly onDrop: (cart: ParkedCart) => void;
}) {
  const tab = cn(
    chromeText.sm,
    focusRing,
    'flex min-h-10 min-w-0 max-w-44 touch-manipulation items-center gap-2 rounded-[var(--radius)] border px-3 font-medium transition-[color,background-color,border-color,transform] duration-150 ease-[cubic-bezier(0.23,1,0.32,1)] pointer-coarse:min-h-11 motion-reduce:transition-none',
  );
  return (
    <nav aria-label="Open orders" className="flex min-w-0 flex-1 items-center gap-1.5">
      <ul className="pos-scroll m-0 flex min-w-0 list-none items-center gap-1.5 overflow-x-auto p-0.5">
        <li className="shrink-0">
          <span
            aria-current="true"
            className={cn(tab, 'border-[var(--eh-line)] bg-[var(--eh-soft)] text-ink')}
          >
            <bdi dir="auto" className="truncate">
              {title}
            </bdi>
            {count > 0 && (
              <span
                className={cn(
                  chromeText.xs,
                  'min-w-5 shrink-0 rounded-full bg-[var(--eh-soft-2)] px-1.5 py-0.5 text-center leading-none font-semibold tabular-nums text-[var(--eh-ink)]',
                )}
              >
                {formatCount(count)}
              </span>
            )}
          </span>
        </li>
        {carts.map((cart) => {
          const name = parkedTitle(cart);
          const detail = [
            countOf(itemsInCart(cart.lines), 'item'),
            cart.server && cart.server.total > 0 ? money(cart.server.total) : '',
            formatTime(cart.parkedAt) ? `parked ${formatTime(cart.parkedAt)}` : '',
          ]
            .filter(Boolean)
            .join(' · ');
          return (
            <li key={cart.id} className="flex shrink-0 items-center">
              <button
                tabIndex={0}
                type="button"
                title={detail}
                aria-label={`Open ${name}, ${detail}`}
                onClick={() => onResume(cart.id)}
                className={cn(
                  tab,
                  'rounded-e-none border-edge bg-panel text-ink2 hover:border-[var(--eh-line)] hover:text-ink active:scale-[0.98]',
                )}
              >
                <bdi dir="auto" className="truncate">
                  {name}
                </bdi>
              </button>
              <button
                tabIndex={0}
                type="button"
                aria-label={`Discard ${name}`}
                title={`Discard ${name}`}
                onClick={() => onDrop(cart)}
                className={cn(
                  focusRing,
                  'grid min-h-10 min-w-9 touch-manipulation place-items-center rounded-e-[var(--radius)] border border-s-0 border-edge bg-panel text-ink3 transition-[color,background-color,border-color,transform] duration-150 hover:bg-badbg/40 hover:text-bad active:scale-[0.96] pointer-coarse:min-h-11 pointer-coarse:min-w-11 motion-reduce:transition-none',
                )}
              >
                <Trash2Icon aria-hidden="true" className="size-3.5" />
              </button>
            </li>
          );
        })}
      </ul>
      {onNew && (
        <Btn
          variant="ghost"
          className="min-h-10 shrink-0 pointer-coarse:min-h-11"
          icon={<PlusIcon className="size-4" />}
          title="Park this order and start another (F4)"
          onClick={onNew}
        >
          <span className="max-lg:sr-only">New order</span>
        </Btn>
      )}
    </nav>
  );
}

interface MenuItem {
  readonly key: string;
  readonly label: string;
  readonly detail?: string | undefined;
  readonly icon: ReactNode;
  readonly run: () => void;
}

function MenuGroup({
  label,
  items,
  close,
}: {
  readonly label: string;
  readonly items: readonly MenuItem[];
  readonly close: () => void;
}) {
  if (items.length === 0) return null;
  return (
    <ul aria-label={label} className="m-0 flex list-none flex-col p-1">
      {items.map((item) => (
        <li key={item.key}>
          <button
            tabIndex={0}
            type="button"
            className={cn(
              chromeText.sm,
              focusRing,
              'flex min-h-11 w-full items-center gap-3 rounded px-2.5 text-start text-ink hover:bg-panel2',
            )}
            onClick={() => {
              close();
              item.run();
            }}
          >
            <span aria-hidden="true" className="text-ink3">
              {item.icon}
            </span>
            <span className="flex-1">{item.label}</span>
            {item.detail && <span className="text-ink3">{item.detail}</span>}
          </button>
        </li>
      ))}
    </ul>
  );
}

/**
 * The register's one bar: the way out, the till, the open orders, a return,
 * and everything used a few times a day behind one menu. A missing handler
 * means the role may not do it.
 */
export function RegisterBar({
  register,
  detail,
  station,
  onExit,
  orderTitle,
  orderCount,
  carts,
  money,
  onNewOrder,
  onResume,
  onDrop,
  online,
  offlinePending,
  onOfflineQueue,
  onlineOrders,
  onReturn,
  onOrders,
  onCash,
  onLastReceipt,
  onShiftReport,
  onCloseTill,
  onCustomerDisplay,
  keypadShown,
  onToggleKeypad,
}: {
  readonly register: string;
  readonly detail: string;
  readonly station?: RegisterStation | undefined;
  /** Leaves the register for the list of tills. */
  readonly onExit: () => void;
  readonly orderTitle: string;
  readonly orderCount: number;
  readonly carts: readonly ParkedCart[];
  readonly money: (n: number) => string;
  readonly onNewOrder: (() => void) | null;
  readonly onResume: (id: string) => void;
  readonly onDrop: (cart: ParkedCart) => void;
  readonly online: boolean;
  readonly offlinePending: number;
  readonly onOfflineQueue: () => void;
  /** The way to the orders guests sent, on a till that gets them. */
  readonly onlineOrders?: ReactNode;
  readonly onReturn: (() => void) | null;
  /** Money for sales orders, and goods set aside. */
  readonly onOrders: (() => void) | null;
  readonly onCash: ((direction: 'in' | 'out') => void) | null;
  readonly onLastReceipt: (() => void) | null;
  readonly onShiftReport: () => void;
  readonly onCloseTill: (() => void) | null;
  readonly onCustomerDisplay: () => void;
  readonly keypadShown: boolean;
  readonly onToggleKeypad: () => void;
}) {
  const toast = useToast();
  const fullScreen = useFullScreen();
  const icon = 'size-4';
  const drawer: MenuItem[] = [
    ...(onOrders
      ? [
          {
            key: 'orders',
            label: 'Deposits and layaways',
            icon: <PackageCheckIcon className={icon} />,
            run: onOrders,
          },
        ]
      : []),
    ...(onCash
      ? [
          {
            key: 'in',
            label: 'Pay cash in',
            icon: <ArrowDownToLineIcon className={icon} />,
            run: () => onCash('in'),
          },
          {
            key: 'out',
            label: 'Pay cash out',
            icon: <ArrowUpFromLineIcon className={icon} />,
            run: () => onCash('out'),
          },
        ]
      : []),
    ...(printerManager.isConnected()
      ? [
          {
            key: 'kick',
            label: 'Open the cash drawer',
            icon: <VaultIcon className={icon} />,
            run: () => {
              void printerManager
                .openDrawer('pin2')
                .then(() => toast.push('Cash drawer opened', 'success'))
                .catch((e: unknown) =>
                  toast.push(errorText(e, 'Could not open the cash drawer.'), 'error'),
                );
            },
          },
        ]
      : []),
    {
      key: 'x-report',
      label: 'Shift report',
      icon: <FileSpreadsheetIcon className={icon} />,
      run: onShiftReport,
    },
    ...(onCloseTill
      ? [
          {
            key: 'close',
            label: 'Close the till',
            icon: <LockIcon className={icon} />,
            run: onCloseTill,
          },
        ]
      : []),
  ];
  const screen: MenuItem[] = [
    ...(onLastReceipt
      ? [
          {
            key: 'receipt',
            label: 'Last receipt',
            icon: <ReceiptTextIcon className={icon} />,
            run: onLastReceipt,
          },
        ]
      : []),
    {
      key: 'offline',
      label: 'Offline sales',
      detail: offlinePending > 0 ? formatCount(offlinePending) : undefined,
      icon: <CloudOffIcon className={icon} />,
      run: onOfflineQueue,
    },
    {
      key: 'display',
      label: 'Customer display',
      icon: <MonitorSmartphoneIcon className={icon} />,
      run: onCustomerDisplay,
    },
    {
      key: 'keypad',
      label: keypadShown ? 'Hide the number pad' : 'Show the number pad',
      icon: <MenuIcon className={icon} />,
      run: onToggleKeypad,
    },
    ...(fullScreen.supported
      ? [
          {
            key: 'full',
            label: fullScreen.active ? 'Leave full screen' : 'Full screen',
            icon: fullScreen.active ? (
              <Minimize2Icon className={icon} />
            ) : (
              <Maximize2Icon className={icon} />
            ),
            run: fullScreen.toggle,
          },
        ]
      : []),
    ...(station?.onInstall
      ? [
          {
            key: 'install',
            label: 'Install on this device',
            icon: <DownloadIcon className={icon} />,
            run: station.onInstall,
          },
        ]
      : []),
  ];
  return (
    <header className="flex min-h-14 shrink-0 items-center gap-2 border-b border-edge bg-panel px-2 sm:gap-3 sm:px-3">
      {!station && (
        <Btn
          variant="quiet"
          className="min-h-10 shrink-0 pointer-coarse:min-h-11 pointer-coarse:min-w-11"
          icon={<ArrowLeftIcon className="size-4 rtl:-scale-x-100" />}
          aria-label="Leave the register"
          title="Leave the register"
          onClick={onExit}
        />
      )}
      <div className="min-w-0 max-w-44 shrink-0 max-sm:sr-only">
        <h1 className={cn(chromeText.title, 'm-0 truncate text-ink')}>
          <bdi dir="auto">{register}</bdi>
        </h1>
        <p className={cn(chromeText.xs, 'm-0 truncate text-ink3')}>
          <bdi dir="auto">{station ? station.cashier : detail}</bdi>
        </p>
      </div>
      <span aria-hidden="true" className="h-6 w-px shrink-0 bg-edge max-sm:hidden" />
      <OrderTabs
        carts={carts}
        title={orderTitle}
        count={orderCount}
        money={money}
        onNew={onNewOrder}
        onResume={onResume}
        onDrop={onDrop}
      />
      {(!online || offlinePending > 0) && (
        <Btn
          variant="ghost"
          className="min-h-10 shrink-0 text-warn pointer-coarse:min-h-11"
          icon={<CloudOffIcon className="size-4" />}
          onClick={onOfflineQueue}
        >
          {offlinePending > 0
            ? `${online ? 'To send' : 'Offline'} · ${formatCount(offlinePending)}`
            : 'Offline'}
        </Btn>
      )}
      {onlineOrders}
      {onReturn && (
        <Btn
          variant="ghost"
          className="min-h-10 shrink-0 pointer-coarse:min-h-11"
          icon={<RotateCcwIcon className="size-4" />}
          title="Take a return or exchange"
          onClick={onReturn}
        >
          <span className="max-lg:sr-only">Return</span>
        </Btn>
      )}
      {station && (
        <Btn
          variant="ghost"
          className="min-h-10 shrink-0 pointer-coarse:min-h-11"
          icon={<LockIcon className="size-4" />}
          title="Lock the till or switch cashier"
          onClick={station.onLock}
        >
          <span className="max-lg:sr-only">Lock</span>
        </Btn>
      )}
      <div className="pos-register__menu shrink-0">
        <ErpMenu label="Till menu" icon={<MenuIcon className="size-4" />} text="Till">
          {(close) => (
            <div className="flex w-60 flex-col divide-y divide-edge">
              <MenuGroup label="Drawer" items={drawer} close={close} />
              <MenuGroup label="Register" items={screen} close={close} />
            </div>
          )}
        </ErpMenu>
      </div>
    </header>
  );
}
