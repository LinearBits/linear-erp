import { useState, type ReactNode } from 'react';
import {
  ArrowDownToLineIcon,
  ArrowLeftIcon,
  ArrowLeftRightIcon,
  ArrowUpFromLineIcon,
  ChevronDownIcon,
  CloudOffIcon,
  CommandIcon,
  DownloadIcon,
  FileSpreadsheetIcon,
  HistoryIcon,
  KeyboardIcon,
  LockIcon,
  Maximize2Icon,
  MenuIcon,
  Minimize2Icon,
  MonitorSmartphoneIcon,
  PackageCheckIcon,
  ReceiptTextIcon,
  RotateCcwIcon,
  ScanSearchIcon,
  VaultIcon,
  Volume2Icon,
  VolumeXIcon,
} from 'lucide-react';
import { Btn, chromeText, cn, focusRing, useToast } from '@linearbits/sdk/ui';
import { formatCount } from '@erp/kit/format';
import { ErpMenu } from '@erp/components/ErpMenu';
import { errorText } from '../lib/errors';
import { printerManager } from '../lib/hardware/printerManager';
import type { ParkedCart } from '../lib/parked';
import { useFullScreen } from '../lib/useFullScreen';
import { ParkedOrdersDialog } from './ParkedOrdersDialog';
import { RegisterOrderTabs } from './RegisterOrderTabs';

/** The cashier on a paired terminal, and the way to hand the till over. */
export interface RegisterStation {
  readonly cashier: string;
  readonly onLock: () => void;
  readonly onInstall?: (() => void) | undefined;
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
              chromeText.xs,
              focusRing,
              'flex min-h-9 w-full items-center gap-2.5 rounded px-2.5 text-start font-medium text-ink hover:bg-panel2',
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
            {item.detail && <span className="font-mono text-ink3">{item.detail}</span>}
          </button>
        </li>
      ))}
    </ul>
  );
}

/**
 * Slim 44px Precision Retail Cockpit bar: register switcher, live Shift Pulse,
 * parked order tabs + modal, quick Price Check / Shift Sales / Return / Sound
 * / ⌘K Command triggers, and the Till menu.
 */
export function RegisterBar({
  register,
  detail,
  station,
  onExit,
  onSwitchTill,
  shiftPulse,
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
  onPriceCheck,
  onShiftSales,
  onReturn,
  onCommandPalette,
  onShortcuts,
  soundEnabled,
  onToggleSound,
  cartSide,
  onToggleCartSide,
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
  readonly onExit: () => void;
  readonly onSwitchTill?: (() => void) | undefined;
  readonly shiftPulse?: ReactNode;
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
  readonly onlineOrders?: ReactNode;
  readonly onPriceCheck?: (() => void) | undefined;
  readonly onShiftSales?: (() => void) | undefined;
  readonly onReturn: (() => void) | null;
  readonly onCommandPalette?: (() => void) | undefined;
  readonly onShortcuts?: (() => void) | undefined;
  readonly soundEnabled?: boolean | undefined;
  readonly onToggleSound?: (() => void) | undefined;
  readonly cartSide?: 'left' | 'right' | undefined;
  readonly onToggleCartSide?: (() => void) | undefined;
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
  const [parkedOpen, setParkedOpen] = useState(false);
  const icon = 'size-3.5';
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
            label: 'Pay cash out / Safe drop',
            detail: 'F7',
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
            detail: 'F10',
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
      label: 'Shift report (X-Report)',
      detail: 'F12',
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
            detail: 'F8',
            icon: <ReceiptTextIcon className={icon} />,
            run: onLastReceipt,
          },
        ]
      : []),
    ...(onShiftSales
      ? [
          {
            key: 'shift-sales',
            label: 'Recent shift sales',
            icon: <HistoryIcon className={icon} />,
            run: onShiftSales,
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
    ...(onToggleCartSide
      ? [
          {
            key: 'swap-side',
            label: cartSide === 'right' ? 'Move cart to left' : 'Move cart to right',
            icon: <ArrowLeftRightIcon className={icon} />,
            run: onToggleCartSide,
          },
        ]
      : []),
    ...(onShortcuts
      ? [
          {
            key: 'shortcuts',
            label: 'Keyboard shortcuts',
            detail: '?',
            icon: <KeyboardIcon className={icon} />,
            run: onShortcuts,
          },
        ]
      : []),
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
    <>
      <header className="pos-elev-1 relative z-10 flex min-h-11 shrink-0 items-center gap-1.5 border-b border-edge bg-panel px-2 sm:gap-2 sm:px-2.5">
        {!station && (
          <Btn
            size="xs"
            variant="quiet"
            className="h-8 shrink-0 pointer-coarse:min-h-10 pointer-coarse:min-w-10"
            icon={<ArrowLeftIcon className="size-4 rtl:-scale-x-100" />}
            aria-label="Leave the register"
            title="Leave the register"
            onClick={onExit}
          />
        )}
        <div className="min-w-0 max-w-44 shrink-0 max-sm:sr-only">
          {onSwitchTill && !station ? (
            <button
              tabIndex={0}
              type="button"
              onClick={onSwitchTill}
              title="Switch register or open another till"
              className={cn(
                focusRing,
                'flex max-w-full items-center gap-1.5 rounded-[var(--radius)] px-1.5 py-0.5 text-start transition-colors hover:bg-panel2',
              )}
            >
              <div className="min-w-0">
                <h1 className={cn(chromeText.sm, 'm-0 truncate font-semibold text-ink')}>
                  <bdi dir="auto">{register}</bdi>
                </h1>
                <p className={cn(chromeText.xs, 'm-0 truncate text-ink3')}>
                  <bdi dir="auto">{detail}</bdi>
                </p>
              </div>
              <ChevronDownIcon className="size-3.5 shrink-0 text-ink3" aria-hidden="true" />
            </button>
          ) : (
            <>
              <h1 className={cn(chromeText.sm, 'm-0 truncate font-semibold text-ink')}>
                <bdi dir="auto">{register}</bdi>
              </h1>
              <p className={cn(chromeText.xs, 'm-0 truncate text-ink3')}>
                <bdi dir="auto">{station ? station.cashier : detail}</bdi>
              </p>
            </>
          )}
        </div>
        {shiftPulse}
        <span aria-hidden="true" className="h-5 w-px shrink-0 bg-edge max-sm:hidden" />
        <RegisterOrderTabs
          carts={carts}
          title={orderTitle}
          count={orderCount}
          money={money}
          onNew={onNewOrder}
          onResume={onResume}
          onDrop={onDrop}
          onOpenAllParked={() => setParkedOpen(true)}
        />
        {(!online || offlinePending > 0) && (
          <Btn
            size="xs"
            variant="ghost"
            className="h-8 shrink-0 text-warn pointer-coarse:min-h-10"
            icon={<CloudOffIcon className="size-3.5" />}
            onClick={onOfflineQueue}
          >
            {offlinePending > 0
              ? `${online ? 'To send' : 'Offline'} · ${formatCount(offlinePending)}`
              : 'Offline'}
          </Btn>
        )}
        {onlineOrders}
        {onPriceCheck && (
          <Btn
            size="xs"
            variant="ghost"
            className="h-8 shrink-0 pointer-coarse:min-h-10"
            icon={<ScanSearchIcon className="size-3.5" />}
            title="Price check & multi-warehouse stock (F3)"
            onClick={onPriceCheck}
          >
            <span className="max-xl:sr-only">Price check</span>
          </Btn>
        )}
        {onReturn && (
          <Btn
            size="xs"
            variant="ghost"
            className="h-8 shrink-0 pointer-coarse:min-h-10"
            icon={<RotateCcwIcon className="size-3.5" />}
            title="Take a return or exchange (F6)"
            onClick={onReturn}
          >
            <span className="max-lg:sr-only">Return</span>
          </Btn>
        )}
        {onToggleSound && (
          <button
            tabIndex={0}
            type="button"
            aria-pressed={Boolean(soundEnabled)}
            aria-label={soundEnabled ? 'Mute scan sounds' : 'Enable scan sounds'}
            title={soundEnabled ? 'Scan & checkout audio on' : 'Scan & checkout audio muted'}
            onClick={onToggleSound}
            className={cn(
              focusRing,
              'hidden size-8 shrink-0 place-items-center rounded-[var(--radius)] border transition-colors md:grid',
              soundEnabled
                ? 'border-[var(--eh-line)] bg-[var(--eh-soft)] text-[var(--eh-ink)]'
                : 'border-edge bg-panel text-ink3 hover:border-[var(--eh-line)] hover:text-ink',
            )}
          >
            {soundEnabled ? (
              <Volume2Icon className="size-3.5" aria-hidden="true" />
            ) : (
              <VolumeXIcon className="size-3.5" aria-hidden="true" />
            )}
          </button>
        )}
        {onCommandPalette && (
          <button
            tabIndex={0}
            type="button"
            onClick={onCommandPalette}
            title="POS Command Palette (⌘K / Ctrl+K)"
            aria-label="Open POS command palette"
            className={cn(
              chromeText.xs,
              focusRing,
              'hidden h-8 shrink-0 items-center gap-1 rounded-[var(--radius)] border border-edge bg-panel px-2 font-medium text-ink2 transition-colors hover:border-[var(--eh-line)] hover:text-ink lg:inline-flex',
            )}
          >
            <CommandIcon className="size-3" aria-hidden="true" />
            <kbd className="font-mono text-xs text-ink3">K</kbd>
          </button>
        )}
        {station && (
          <Btn
            size="xs"
            variant="ghost"
            className="h-8 shrink-0 pointer-coarse:min-h-10"
            icon={<LockIcon className="size-3.5" />}
            title="Lock the till or switch cashier"
            onClick={station.onLock}
          >
            <span className="max-lg:sr-only">Lock</span>
          </Btn>
        )}
        <div className="pos-register__menu shrink-0">
          <ErpMenu label="Till menu" icon={<MenuIcon className="size-3.5" />} text="Till">
            {(close) => (
              <div className="flex w-64 flex-col divide-y divide-edge">
                <MenuGroup label="Drawer" items={drawer} close={close} />
                <MenuGroup label="Register" items={screen} close={close} />
              </div>
            )}
          </ErpMenu>
        </div>
      </header>
      <ParkedOrdersDialog
        open={parkedOpen}
        carts={carts}
        money={money}
        onResume={onResume}
        onDrop={onDrop}
        onClose={() => setParkedOpen(false)}
      />
    </>
  );
}
