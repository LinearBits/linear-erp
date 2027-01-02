import { useMemo } from 'react';
import {
  ArrowDownToLineIcon,
  ArrowLeftRightIcon,
  ArrowUpFromLineIcon,
  FileSpreadsheetIcon,
  HistoryIcon,
  KeyboardIcon,
  LockIcon,
  MonitorSmartphoneIcon,
  PauseCircleIcon,
  PercentIcon,
  PlusCircleIcon,
  ReceiptTextIcon,
  RotateCcwIcon,
  ScanSearchIcon,
  ShieldCheckIcon,
  UserCheckIcon,
  VaultIcon,
  Volume2Icon,
} from 'lucide-react';
import type { PosPaletteAction } from './PosCommandPalette';
import type { SellPanel } from './SellPanels';

/** Builds the live action catalog for `PosCommandPalette` (`⌘K` / `Ctrl+K`). */
export function useSellPaletteActions({
  hasLines,
  hasLastReceipt,
  canAccessPos,
  canMoveCash,
  canCloseTill,
  canSwitchTill,
  soundEnabled,
  cartSide,
  onSetPanel,
  onPark,
  onOpenDrawer,
  onOpenDisplay,
  onToggleSound,
  onToggleCartSide,
  onSwitchTill,
}: {
  readonly hasLines: boolean;
  readonly hasLastReceipt: boolean;
  readonly canAccessPos: boolean;
  readonly canMoveCash: boolean;
  readonly canCloseTill: boolean;
  readonly canSwitchTill: boolean;
  readonly soundEnabled: boolean;
  readonly cartSide: 'left' | 'right';
  readonly onSetPanel: (panel: SellPanel) => void;
  readonly onPark: () => void;
  readonly onOpenDrawer: () => void;
  readonly onOpenDisplay: () => void;
  readonly onToggleSound: () => void;
  readonly onToggleCartSide: () => void;
  readonly onSwitchTill: () => void;
}): readonly PosPaletteAction[] {
  return useMemo(() => {
    const ic = 'size-3.5';
    return [
      {
        id: 'price-check',
        label: 'Price check & multi-warehouse stock',
        group: 'Lookup',
        keywords: 'scan barcode stock inventory warehouse',
        shortcut: 'F3',
        icon: <ScanSearchIcon className={ic} />,
        run: () => onSetPanel({ kind: 'price-check' }),
      },
      {
        id: 'customer-360',
        label: 'Customer 360 lookup & reorder',
        group: 'Lookup',
        keywords: 'loyalty points store credit history',
        shortcut: 'F2',
        icon: <UserCheckIcon className={ic} />,
        run: () => onSetPanel({ kind: 'customer-360' }),
      },
      {
        id: 'custom-item',
        label: 'Add custom / open-price item',
        group: 'Cart',
        keywords: 'misc fee delivery gift wrap alteration',
        icon: <PlusCircleIcon className={ic} />,
        run: () => onSetPanel({ kind: 'custom-item' }),
      },
      {
        id: 'cart-discount',
        label: 'Apply order-level discount',
        group: 'Cart',
        keywords: 'percent off promo markdown',
        shortcut: 'F5',
        disabled: !hasLines,
        icon: <PercentIcon className={ic} />,
        run: () => onSetPanel({ kind: 'cart-discount' }),
      },
      {
        id: 'tax-exempt',
        label: 'Order tax-exempt override (Manager PIN)',
        group: 'Cart',
        keywords: 'vat tax free certificate diplomatic',
        disabled: !hasLines,
        icon: <ShieldCheckIcon className={ic} />,
        run: () => onSetPanel({ kind: 'tax-exempt' }),
      },
      {
        id: 'park',
        label: 'Park current order & start new',
        group: 'Cart',
        keywords: 'hold suspend cart',
        shortcut: 'F4',
        disabled: !hasLines,
        icon: <PauseCircleIcon className={ic} />,
        run: onPark,
      },
      {
        id: 'return',
        label: 'Take a return or 1-click exchange',
        group: 'Cart',
        keywords: 'refund rma exchange receipt',
        shortcut: 'F6',
        disabled: !canAccessPos,
        icon: <RotateCcwIcon className={ic} />,
        run: () => onSetPanel({ kind: 'return' }),
      },
      {
        id: 'shift-sales',
        label: 'Recent shift sales & gift receipts',
        group: 'Lookup',
        keywords: 'reprint share whatsapp gift receipt history',
        icon: <HistoryIcon className={ic} />,
        run: () => onSetPanel({ kind: 'shift-sales' }),
      },
      {
        id: 'last-receipt',
        label: 'View or reprint last receipt',
        group: 'Lookup',
        shortcut: 'F8',
        disabled: !hasLastReceipt,
        icon: <ReceiptTextIcon className={ic} />,
        run: () => onSetPanel({ kind: 'last-receipt' }),
      },
      {
        id: 'cash-out',
        label: 'Safe drop / Pay cash out',
        group: 'Drawer',
        keywords: 'drop safe cash out',
        shortcut: 'F7',
        disabled: !canMoveCash,
        icon: <ArrowUpFromLineIcon className={ic} />,
        run: () => onSetPanel({ kind: 'cash', direction: 'out' }),
      },
      {
        id: 'cash-in',
        label: 'Pay cash in (float)',
        group: 'Drawer',
        disabled: !canMoveCash,
        icon: <ArrowDownToLineIcon className={ic} />,
        run: () => onSetPanel({ kind: 'cash', direction: 'in' }),
      },
      {
        id: 'open-drawer',
        label: 'Kick open cash drawer',
        group: 'Drawer',
        shortcut: 'F10',
        icon: <VaultIcon className={ic} />,
        run: onOpenDrawer,
      },
      {
        id: 'x-report',
        label: 'Shift report (X-Report)',
        group: 'Drawer',
        shortcut: 'F12',
        icon: <FileSpreadsheetIcon className={ic} />,
        run: () => onSetPanel({ kind: 'x-report' }),
      },
      {
        id: 'close-till',
        label: 'Close till & count drawer',
        group: 'Drawer',
        disabled: !canCloseTill,
        icon: <LockIcon className={ic} />,
        run: () => onSetPanel({ kind: 'close' }),
      },
      {
        id: 'switch-till',
        label: 'Switch register / Open another till',
        group: 'View',
        disabled: !canSwitchTill,
        icon: <ArrowLeftRightIcon className={ic} />,
        run: onSwitchTill,
      },
      {
        id: 'customer-display',
        label: 'Open customer display screen',
        group: 'View',
        icon: <MonitorSmartphoneIcon className={ic} />,
        run: onOpenDisplay,
      },
      {
        id: 'swap-side',
        label: cartSide === 'left' ? 'Move cart to right side' : 'Move cart to left side',
        group: 'View',
        keywords: 'handedness layout flip',
        icon: <ArrowLeftRightIcon className={ic} />,
        run: onToggleCartSide,
      },
      {
        id: 'toggle-sound',
        label: soundEnabled
          ? 'Mute scan & checkout audio cues'
          : 'Enable scan & checkout audio cues',
        group: 'View',
        icon: <Volume2Icon className={ic} />,
        run: onToggleSound,
      },
      {
        id: 'shortcuts',
        label: 'Show all keyboard shortcuts',
        group: 'View',
        shortcut: '?',
        icon: <KeyboardIcon className={ic} />,
        run: () => onSetPanel({ kind: 'shortcuts' }),
      },
    ];
  }, [
    canAccessPos,
    canCloseTill,
    canMoveCash,
    canSwitchTill,
    cartSide,
    hasLastReceipt,
    hasLines,
    onOpenDisplay,
    onOpenDrawer,
    onPark,
    onSetPanel,
    onSwitchTill,
    onToggleCartSide,
    onToggleSound,
    soundEnabled,
  ]);
}
