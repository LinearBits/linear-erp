import type { ErpRecord } from '@erp/kit/entity';
import { OnlineOrdersButton } from './OnlineOrderNotes';
import { RegisterBar, type RegisterStation } from './RegisterBar';
import { ShiftPulsePill } from './ShiftPulsePill';
import type { SellConfirming } from './SellConfirm';
import type { SellPanel } from './SellPanels';
import type { useOnlineOrders } from './useOnlineOrders';
import type { useOrderInHand } from './useOrderInHand';
import type { useSellCockpit } from './useSellCockpit';
import type { useSaleParking } from '../lib/useSaleParking';

/** Bridges `SellPage` state to the slim `RegisterBar` and live `ShiftPulsePill`. */
export function SellHeaderBar({
  session,
  register,
  station,
  terminalRegisterId,
  currency,
  count,
  shopperName,
  tableLabel,
  order,
  parking,
  web,
  cockpit,
  online,
  offlinePendingCount,
  lastSaleId,
  keypadShown,
  can,
  money,
  onExit,
  onToggleKeypad,
  onOpenDisplay,
  onSetPanel,
  onConfirm,
}: {
  readonly session: ErpRecord;
  readonly register: string;
  readonly station?: RegisterStation | undefined;
  readonly terminalRegisterId?: string | undefined;
  readonly currency: string;
  readonly count: number;
  readonly shopperName: string;
  readonly tableLabel?: string | undefined;
  readonly order: ReturnType<typeof useOrderInHand>;
  readonly parking: ReturnType<typeof useSaleParking>;
  readonly web: ReturnType<typeof useOnlineOrders>;
  readonly cockpit: ReturnType<typeof useSellCockpit>;
  readonly online: boolean;
  readonly offlinePendingCount: number;
  readonly lastSaleId: string;
  readonly keypadShown: boolean;
  readonly can: (perm: string) => boolean;
  readonly money: (n: number) => string;
  readonly onExit: () => void;
  readonly onToggleKeypad: () => void;
  readonly onOpenDisplay: () => void;
  readonly onSetPanel: (panel: SellPanel) => void;
  readonly onConfirm: (confirming: SellConfirming) => void;
}) {
  return (
    <RegisterBar
      register={register}
      detail={String(session['cashier_name'] ?? '').trim()}
      station={station}
      onExit={onExit}
      onSwitchTill={!terminalRegisterId ? () => cockpit.setSwitcherOpen(true) : undefined}
      shiftPulse={
        <ShiftPulsePill
          session={session}
          currency={currency}
          safeDropThreshold={cockpit.prefs.safeDropThreshold}
          canEditThreshold={can('pos:admin') || can('pos:approve')}
          onSaveThreshold={cockpit.setSafeDropThreshold}
          onSafeDrop={
            can('cash_movements:create')
              ? () => onSetPanel({ kind: 'cash', direction: 'out' })
              : null
          }
          onShiftReport={() => onSetPanel({ kind: 'x-report' })}
        />
      }
      orderTitle={tableLabel || order.onlineOrder?.number || shopperName || 'This order'}
      orderCount={count}
      carts={parking.carts}
      money={money}
      onNewOrder={order.lines.length > 0 ? () => void parking.park() : null}
      onResume={(id) => void parking.resume(id)}
      onDrop={(cart) => onConfirm({ kind: 'drop', cart })}
      online={online}
      offlinePending={offlinePendingCount}
      onOfflineQueue={() => onSetPanel({ kind: 'offline-queue' })}
      onlineOrders={
        <OnlineOrdersButton web={web} onOpen={() => onSetPanel({ kind: 'online-orders' })} />
      }
      onPriceCheck={() => onSetPanel({ kind: 'price-check' })}
      onShiftSales={() => onSetPanel({ kind: 'shift-sales' })}
      onReturn={can('pos:access') ? () => onSetPanel({ kind: 'return' }) : null}
      onCommandPalette={() => onSetPanel({ kind: 'command-palette' })}
      onShortcuts={() => onSetPanel({ kind: 'shortcuts' })}
      soundEnabled={cockpit.prefs.soundEnabled}
      onToggleSound={() => cockpit.setSoundEnabled(!cockpit.prefs.soundEnabled)}
      cartSide={cockpit.prefs.cartSide}
      onToggleCartSide={() =>
        cockpit.setCartSide(cockpit.prefs.cartSide === 'left' ? 'right' : 'left')
      }
      onOrders={can('pos:access') ? () => onSetPanel({ kind: 'orders' }) : null}
      onCash={
        can('cash_movements:create') ? (direction) => onSetPanel({ kind: 'cash', direction }) : null
      }
      onLastReceipt={lastSaleId ? () => onSetPanel({ kind: 'last-receipt' }) : null}
      onShiftReport={() => onSetPanel({ kind: 'x-report' })}
      onCloseTill={can('cashier_sessions:edit') ? () => onSetPanel({ kind: 'close' }) : null}
      onCustomerDisplay={onOpenDisplay}
      keypadShown={keypadShown}
      onToggleKeypad={onToggleKeypad}
    />
  );
}
