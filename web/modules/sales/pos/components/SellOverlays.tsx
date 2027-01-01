import type { ComponentProps, ReactNode } from 'react';
import type { ErpRecord } from '@erp/kit/entity';
import { SaleAgeCheck } from './AgeCheckSheet';
import { OnlineOrdersSheet } from './OnlineOrdersSheet';
import { SellConfirm, type SellConfirming } from './SellConfirm';
import { SellPanels, type SellPanel } from './SellPanels';
import { TillCommandDialog } from './TillCommandDialog';
import type { useAgeCheck } from './useAgeCheck';
import { heldFor, type useOnlineOrders } from './useOnlineOrders';
import type { useOrderInHand } from './useOrderInHand';
import type { useSellCockpit } from './useSellCockpit';
import { VariantPickerDialog } from './VariantPickerDialog';
import type { ParkedCart } from '../lib/parked';
import type { useSaleParking } from '../lib/useSaleParking';

type PanelsProps = ComponentProps<typeof SellPanels>;

export function SellOverlays({
  panel,
  picked,
  sessionId,
  registerId,
  lines,
  order,
  online,
  tipsOn,
  giftCardsOn,
  selectedTable,
  pricing,
  checkout,
  cockpit,
  lineUnits,
  stockOf,
  web,
  parking,
  confirming,
  asksAge,
  age,
  notice,
  money,
  onPickTill,
  onOpenPayShare,
  onSetQuantity,
  onWeighed,
  onPicks,
  onAddGiftCard,
  onAddBooking,
  onNewSale,
  onSetPanel,
  onTillClosed,
  onOfflineCount,
  onSelectTable,
  onClearTable,
  onDropCart,
  onClearCart,
  onCloseConfirm,
  restoreFocusTo,
  onFocusSearch,
}: {
  readonly panel: SellPanel | null;
  readonly picked: PanelsProps['session'];
  readonly sessionId: string;
  readonly registerId: string;
  readonly lines: PanelsProps['lines'];
  readonly order: ReturnType<typeof useOrderInHand>;
  readonly online: boolean;
  readonly tipsOn: boolean;
  readonly giftCardsOn: boolean;
  readonly selectedTable: PanelsProps['selectedTable'];
  readonly pricing: PanelsProps['pricing'];
  readonly checkout: PanelsProps['checkout'];
  readonly cockpit: ReturnType<typeof useSellCockpit>;
  readonly lineUnits: PanelsProps['units'];
  readonly stockOf: PanelsProps['stockOf'];
  readonly web: ReturnType<typeof useOnlineOrders>;
  readonly parking: ReturnType<typeof useSaleParking>;
  readonly confirming: SellConfirming | null;
  readonly asksAge: boolean;
  readonly age: ReturnType<typeof useAgeCheck>;
  readonly notice: ReactNode;
  readonly money: PanelsProps['money'];
  readonly onPickTill: (next: ErpRecord) => void;
  readonly onOpenPayShare: PanelsProps['onOpenPayShare'];
  readonly onSetQuantity: (key: string, quantity: number) => void;
  readonly onWeighed: PanelsProps['onWeighed'];
  readonly onPicks: PanelsProps['onPicks'];
  readonly onAddGiftCard: PanelsProps['onAddGiftCard'];
  readonly onAddBooking: PanelsProps['onAddBooking'];
  readonly onNewSale: PanelsProps['onNewSale'];
  readonly onSetPanel: (panel: SellPanel | null) => void;
  readonly onTillClosed: PanelsProps['onTillClosed'];
  readonly onOfflineCount: PanelsProps['onOfflineCount'];
  readonly onSelectTable: PanelsProps['onSelectTable'];
  readonly onClearTable: PanelsProps['onClearTable'];
  readonly onDropCart: (cart: ParkedCart) => void;
  readonly onClearCart: () => void;
  readonly onCloseConfirm: () => void;
  readonly restoreFocusTo: { readonly current: HTMLElement | null };
  readonly onFocusSearch: () => void;
}) {
  return (
    <>
      <SellPanels
        panel={panel}
        session={picked}
        lines={lines}
        cartDiscount={order.discount}
        customerId={order.customerId}
        couponCode={order.couponCode}
        exchangeCredit={order.exchangeCredit}
        prepaid={heldFor(web.orders, order.onlineOrder)}
        selectedTable={selectedTable}
        pricing={pricing}
        checkout={checkout}
        money={money}
        onStartExchange={order.startExchange}
        onSelectTable={onSelectTable}
        onClearTable={onClearTable}
        onOpenPayShare={onOpenPayShare}
        onLineChange={order.changeLine}
        onLineRemove={(key) => {
          onSetQuantity(key, 0);
          onFocusSearch();
        }}
        onWeighed={onWeighed}
        onQuantity={onSetQuantity}
        units={lineUnits}
        onPicks={onPicks}
        stockOf={stockOf}
        onCartDiscount={order.setDiscount}
        online={online}
        tips={tipsOn}
        giftCards={giftCardsOn}
        onAddGiftCard={onAddGiftCard}
        onAddBooking={onAddBooking}
        onNewSale={onNewSale}
        onClose={() => onSetPanel(null)}
        onTillClosed={onTillClosed}
        onOfflineCount={onOfflineCount}
        onlineOrders={
          <OnlineOrdersSheet
            online={online}
            web={web}
            shift={sessionId ? { registerId, sessionId } : null}
            parking={parking}
            inHand={order.onlineOrder}
            onClose={() => onSetPanel(null)}
          />
        }
      />
      <SellConfirm
        confirming={confirming}
        hasExchange={order.exchangeCredit !== null}
        restoreFocusTo={restoreFocusTo}
        onDrop={onDropCart}
        onClear={onClearCart}
        onClose={onCloseConfirm}
      />
      {asksAge && <SaleAgeCheck age={age} onConfirmed={onFocusSearch} />}
      {cockpit.switcherOpen && (
        <TillCommandDialog
          open
          activeSessionId={sessionId}
          onPick={(next) => {
            cockpit.setSwitcherOpen(false);
            onPickTill(next);
          }}
          onClose={() => cockpit.setSwitcherOpen(false)}
        />
      )}
      {cockpit.variantSwap && (
        <VariantPickerDialog
          open
          mode="swap"
          product={cockpit.variantSwap.product}
          variants={cockpit.variantSwap.variants}
          currentVariantId={cockpit.variantSwap.line.variantId}
          currency={pricing.currency}
          stockByVariant={pricing.stockByVariant}
          onPick={(variant) => cockpit.applyVariantSwap(variant)}
          onClose={cockpit.closeVariantSwap}
        />
      )}
      {notice}
    </>
  );
}
