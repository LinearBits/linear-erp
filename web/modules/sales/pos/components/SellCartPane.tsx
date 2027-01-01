import type { ErpRecord } from '@erp/kit/entity';
import { GIFT_CARDS_OFFLINE } from '../lib/giftCardSale';
import type { useTillPricing } from '../lib/useTillPricing';
import { CartPanel } from './CartPanel';
import { SoldByField } from './SoldByField';
import type { SellConfirming } from './SellConfirm';
import type { SellPanel } from './SellPanels';
import type { useLineKeypad } from './useLineKeypad';
import type { useLineUnits } from './useLineUnits';
import { heldFor, type useOnlineOrders } from './useOnlineOrders';
import type { useOrderInHand } from './useOrderInHand';
import type { useSellCockpit } from './useSellCockpit';
import type { useStartPayment } from './useStartPayment';
import type { useTillFeatures } from './useTillFeatures';

/** Bridges `SellPage` state to the high-density `CartPanel`. */
export function SellCartPane({
  session,
  order,
  pricing,
  features,
  web,
  lineUnits,
  problem,
  keypad,
  keypadShown,
  payment,
  cockpit,
  money,
  onSelect,
  onQuantity,
  onRemoveLine,
  onPark,
  onToggleKeypad,
  onSetPanel,
  onConfirm,
  onFocusSearch,
}: {
  readonly session: ErpRecord;
  readonly order: ReturnType<typeof useOrderInHand>;
  readonly pricing: ReturnType<typeof useTillPricing>;
  readonly features: ReturnType<typeof useTillFeatures>;
  readonly web: ReturnType<typeof useOnlineOrders>;
  readonly lineUnits: ReturnType<typeof useLineUnits>;
  readonly problem: string | null;
  readonly keypad: ReturnType<typeof useLineKeypad>;
  readonly keypadShown: boolean;
  readonly payment: ReturnType<typeof useStartPayment>;
  readonly cockpit: ReturnType<typeof useSellCockpit>;
  readonly money: (n: number) => string;
  readonly onSelect: (key: string) => void;
  readonly onQuantity: (key: string, quantity: number) => void;
  readonly onRemoveLine: (key: string) => void;
  readonly onPark: () => void;
  readonly onToggleKeypad: () => void;
  readonly onSetPanel: (panel: SellPanel) => void;
  readonly onConfirm: (confirming: SellConfirming) => void;
  readonly onFocusSearch: () => void;
}) {
  const { online, hospitalityMode, giftCardsOn, bookingsOn, layawayOn } = features;
  return (
    <CartPanel
      lines={order.lines}
      units={pricing.units}
      stockOf={pricing.stockOf}
      totals={pricing.totals}
      estimate={pricing.estimate}
      cartDiscount={order.discount}
      customerId={order.customerId}
      customerName={pricing.customerName}
      customerBalance={pricing.customerBalance}
      exempt={pricing.exempt}
      taxExemptOverride={order.taxExemptOverride}
      orderNote={order.orderNote}
      loyalty={pricing.loyalty}
      storeCreditBalance={pricing.storeCreditBalance}
      appliedPromotions={pricing.appliedPromotions}
      couponCode={order.couponCode}
      promoProblem={pricing.promoProblem}
      exchangeCredit={order.exchangeCredit}
      prepaid={heldFor(web.orders, order.onlineOrder)}
      hospitalityMode={hospitalityMode}
      pricesIncludeTax={pricing.taxRates?.pricesIncludeTax === true}
      problem={problem}
      offlinePrices={pricing.offlinePrices}
      pricing={pricing.prices.loading || pricing.promotionsLoading}
      payWaiting={payment.waiting}
      fastCashEligible={cockpit.fastCashEligible}
      fastCashBusy={cockpit.fastCashBusy}
      accepted={pricing.tenders.data ?? undefined}
      money={money}
      selectedKey={order.selected?.key ?? null}
      typing={keypad.pending}
      keypad={
        keypadShown
          ? { press: keypad.press, enabled: keypad.editable, decimals: keypad.decimals }
          : null
      }
      onSelect={onSelect}
      onCustomer={(id) => {
        order.changeCustomer(id);
        onFocusSearch();
      }}
      onInspectCustomer={() => onSetPanel({ kind: 'customer-360' })}
      onCoupon={(code) => {
        order.setCouponCode(code);
        onFocusSearch();
      }}
      onOrderNote={order.setOrderNote}
      onTaxExempt={() => onSetPanel({ kind: 'tax-exempt' })}
      onClearTaxExempt={() => order.setTaxExemptOverride(null)}
      onClearExchange={() => order.setExchangeCredit(null)}
      onQuantity={onQuantity}
      onRemoveLine={onRemoveLine}
      onDuplicateLine={(key) => {
        order.duplicateLine(key);
        cockpit.playCue('tap');
      }}
      onSwapVariant={(key) => void cockpit.startVariantSwap(key)}
      onMeasure={(key) => onSetPanel({ kind: 'weigh-line', key })}
      onEditLine={(key, edit) => onSetPanel({ kind: 'line', key, edit })}
      onEditModifiers={(key) => onSetPanel({ kind: 'modifiers', key })}
      trackingOf={(line) => ({
        text: lineUnits.textOf(line),
        problem: lineUnits.problemOf(line),
        onChoose: () => onSetPanel({ kind: 'units', key: line.key }),
      })}
      onAddCustomItem={() => onSetPanel({ kind: 'custom-item' })}
      onCartDiscount={() => onSetPanel({ kind: 'cart-discount' })}
      onGiftCard={giftCardsOn ? () => onSetPanel({ kind: 'gift-card' }) : undefined}
      onBooking={bookingsOn && order.customerId ? () => onSetPanel({ kind: 'booking' }) : undefined}
      onSetAside={layawayOn ? () => onSetPanel({ kind: 'layaway' }) : undefined}
      giftCardBlocked={online ? null : GIFT_CARDS_OFFLINE}
      soldBy={
        features.asksSalesperson && (
          <SoldByField
            cashierId={String(session['cashier_id'] ?? '')}
            cashierName={String(session['cashier_name'] ?? '').trim()}
            value={order.salesRepId}
            onChange={order.setSalesRepId}
          />
        )
      }
      onPark={onPark}
      onClear={() => onConfirm({ kind: 'clear' })}
      onFastCash={cockpit.runFastCash}
      onToggleKeypad={onToggleKeypad}
      onPay={payment.open}
    />
  );
}
