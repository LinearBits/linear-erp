import { useEffect, useMemo, useRef, useState } from 'react';
import { useToast } from '@linearbits/sdk/ui';
import { formatMoney } from '@erp/kit/format';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { useViewMode } from '@erp/hooks/useScreenPref';
import { isTypingTarget } from '@erp/components/pageKeys';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { SaleAgeCheck } from '../components/AgeCheckSheet';
import { CartPanel } from '../components/CartPanel';
import { OnlineOrdersButton, OnlineOrdersWaiting } from '../components/OnlineOrderNotes';
import { OnlineOrdersSheet } from '../components/OnlineOrdersSheet';
import { OrderHead } from '../components/OrderHead';
import { ProductSearch } from '../components/ProductSearch';
import { RegisterBar, type RegisterStation } from '../components/RegisterBar';
import { RegisterScreen, type RegisterView } from '../components/RegisterScreen';
import { SellConfirm, type SellConfirming } from '../components/SellConfirm';
import { SellPanels, type SellPanel } from '../components/SellPanels';
import { SoldByField } from '../components/SoldByField';
import { TillStart } from '../components/TillPicker';
import { AGE_ASKED, useAgeCheck } from '../components/useAgeCheck';
import { useCheckout } from '../components/useCheckout';
import { useKitchenOrder } from '../components/useKitchenOrder';
import { useLineKeypad } from '../components/useLineKeypad';
import { useLineRemoval } from '../components/useLineRemoval';
import { useLineUnits } from '../components/useLineUnits';
import { heldFor, useOnlineOrders } from '../components/useOnlineOrders';
import { useOrderInHand } from '../components/useOrderInHand';
import { usePanelNotice } from '../components/usePanelNotice';
import { useScanToSale, type ScannedItem } from '../components/useScanToSale';
import { touchScreen, useSearchFocus } from '../components/useSearchFocus';
import { useSellDisplay } from '../components/useSellDisplay';
import { useStartPayment } from '../components/useStartPayment';
import { useTillFeatures } from '../components/useTillFeatures';
import { useTillInHand } from '../components/useTillInHand';
import { useTillKeys } from '../components/useTillKeys';
import { withMinAge } from '../lib/ageCheck';
import { addToCart, itemsInCart, markFired, setLineQuantity } from '../lib/cart';
import { GIFT_CARDS_OFFLINE } from '../lib/giftCardSale';
import { TRACKED_OFFLINE, withTracks } from '../lib/lineTracking';
import { measuredUnit, quantitiesByProduct, sellsPastStock } from '../lib/measured';
import { recordSold, useOftenSold } from '../lib/oftenSold';
import type { ParkedCart } from '../lib/parked';
import { recordPosProductClick } from '../lib/posRegisterApi';
import { cartLineOf } from '../lib/saleLine';
import { useOfflinePending } from '../lib/useOfflinePending';
import { printerManager } from '../lib/hardware/printerManager';
import { useSaleParking } from '../lib/useSaleParking';
import { useCartDraft } from '../lib/cartDraft';
import { useTillPricing } from '../lib/useTillPricing';
import { KEYPAD_MODES } from '../lib/keypad';

/**
 * The till. Without one it asks which to ring up on; with one it is the register, over the whole
 * window: tap a photo, scan, or search; weigh what is sold by weight; discount a line or the
 * order; keep several orders open; take any mix of cash, card, gift cards, and points; print the
 * receipt; take a return; pay cash in or out and close the drawer.
 */
export default function SellPage({
  terminalRegisterId,
  station,
}: {
  readonly terminalRegisterId?: string | undefined;
  /** The cashier on a paired terminal, who locks the till instead of leaving it. */
  readonly station?: RegisterStation | undefined;
}) {
  const can = useErpCan();
  const toast = useToast();
  const companyCurrency = useErpCurrency();
  const [category, setCategory] = useQueryParam('cat', '');
  const till = useTillInHand({ terminalRegisterId, onChanged: () => setCategory(null) });
  const { picked, colleague, session } = till;
  const features = useTillFeatures(session ? String(session['register_id'] ?? '') : '');
  const { online, hospitalityMode, giftCardsOn, giftCardsKnown, tipsOn, bookingsOn, layawayOn } =
    features;
  useEffect(() => {
    void printerManager.reconnectSaved();
  }, []);
  const cartRef = useRef<HTMLDivElement>(null);
  const productsRef = useRef<HTMLDivElement>(null);
  const searchRef = useRef<HTMLInputElement>(null);
  const focusSearch = useSearchFocus(searchRef);
  const registerId = session ? String(session['register_id'] ?? '') : '';
  const order = useOrderInHand();
  const { lines, setLines, customerId, couponCode, exchangeCredit, selected } = order;
  const [view, setView] = useState<RegisterView>('products');
  const [keypadMode, setKeypadMode] = useViewMode(KEYPAD_MODES, 'shown', 'number-pad');
  const [panel, setPanel] = useState<SellPanel | null>(null);
  const [confirming, setConfirming] = useState<SellConfirming | null>(null);
  const [clearKey, setClearKey] = useState(0);
  const [offlinePendingCount, setOfflinePendingCount] = useOfflinePending(registerId);
  const web = useOnlineOrders(registerId || (terminalRegisterId ?? ''), hospitalityMode && online);
  const openOnlineOrders = () => setPanel({ kind: 'online-orders' });
  const kitchen = useKitchenOrder({
    enabled: hospitalityMode,
    session,
    registerId,
    lines,
    onFired: (sent) => setLines((current) => markFired(current, sent)),
  });

  const [shownProducts, setShownProducts] = useState<readonly string[]>([]);
  const pricing = useTillPricing({
    registerId,
    customerId,
    lines,
    cartDiscount: order.discount,
    couponCode,
    onlineOrder: order.onlineOrder !== null,
    serviceCharge: kitchen.serviceCharge,
    companyCurrency,
    shownProducts,
  });
  const {
    rates,
    prices,
    customerName: shopperName,
    storeCreditBalance,
    stockByProduct,
    stockByVariant,
    stockOf,
    taxRates,
    currency,
    decimals,
    exempt,
    loyalty,
    appliedPromotions,
    couponDiscount,
    promotionsLoading,
    reloadPromotions,
    totals,
    units,
    estimate,
  } = pricing;
  const lineUnits = useLineUnits({ lines, warehouseId: pricing.warehouseId, online });
  const problem = pricing.problem ?? lineUnits.blocked;
  const money = (n: number) => formatMoney(n, currency || undefined);
  const paying = panel?.kind === 'pay';
  const age = useAgeCheck({ sale: order.generation, lines });
  const asksAge = age.asking && panel === null && confirming === null;
  const covered = panel !== null || confirming !== null || asksAge;
  const { notice, say } = usePanelNotice(panel ?? confirming ?? (asksAge ? AGE_ASKED : null));

  const setQuantity = (key: string, quantity: number) =>
    setLines((current) => setLineQuantity(current, key, quantity));
  const removeLine = useLineRemoval({
    order: order.generation,
    covered,
    onCovered: say,
    lines,
    amountOf: (line, at) =>
      totals?.lines[at]?.gross ?? (units[at] ?? estimate?.units[at] ?? 0) * line.quantity,
    onLines: setLines,
    onNeedsManager: (key) => setPanel({ kind: 'line', key, askRemoval: true }),
  });
  const keypad = useLineKeypad({
    line: selected,
    onQuantity: setQuantity,
    onRemove: (key) => {
      order.setSelectedKey(key);
      void removeLine(key);
    },
  });
  const select = (key: string) => {
    keypad.reset();
    order.setSelectedKey(key);
  };
  const add = (item: ScannedItem) => {
    const line = cartLineOf(item);
    if (line.tracks && !online) return void toast.push(TRACKED_OFFLINE, 'warn');
    const serial = line.picks?.serials?.[0];
    if (serial && lines.some((l) => l.picks?.serials?.includes(serial))) {
      toast.push(`Serial number ${serial} is already on this order.`, 'warn');
      return;
    }
    if (item.quantity === undefined && measuredUnit(line.unit)) {
      setPanel({ kind: 'weigh', item });
      return;
    }
    // A scale barcode carries its weight; everything else adds one.
    setLines((current) => addToCart(current, line, line.quantity));
    select(line.key);
    if (line.tracks === 'serial' && !serial) setPanel({ kind: 'units', key: line.key });
    void recordPosProductClick(line.productId);
  };
  const clearCart = () => {
    order.replace(null);
    setView('products');
    keypad.reset();
    kitchen.restore();
    focusSearch();
  };
  const resumeCart = (cart: ParkedCart) => {
    order.replace(cart);
    keypad.reset();
    kitchen.restore(cart);
  };
  const inCart = useMemo(() => quantitiesByProduct(lines), [lines]);
  const checkout = useCheckout({
    session,
    registerId,
    lines,
    units,
    // Nothing is booked on figures the server is still working out.
    totals: estimate ? null : totals,
    customerId,
    customerName: shopperName,
    cartDiscount: order.discount,
    appliedPromotions,
    couponCode,
    couponDiscount,
    currency,
    decimals,
    money,
    shortOfStock: sellsPastStock(lines, stockOf),
    unitsOf: lineUnits.payloadOf,
    verifiedAge: age.verifiedAge,
    orderType: kitchen.orderType,
    salesRepId: order.salesRepId,
    onlineOrder: order.onlineOrder,
    kitchen: hospitalityMode ? kitchen.settlement : undefined,
    onCompleted: (saleId) => {
      recordSold(
        registerId,
        lines.filter((l) => !l.giftCard).map((l) => l.productId),
      );
      if (hospitalityMode) kitchen.settle(saleId);
      if (order.onlineOrder) web.reload();
    },
    onRefused: () => {
      prices.reload();
      rates.reload();
      kitchen.reloadService();
      reloadPromotions();
      lineUnits.reload();
    },
    onTrackingNeeded: (productIds, tracks) => {
      setLines((current) => withTracks(current, productIds, tracks));
      setPanel(null);
    },
    onAgeNeeded: (productIds, minAge) => {
      setLines((current) => withMinAge(current, productIds, minAge));
      setPanel(null);
    },
    onSavedOffline: () => setOfflinePendingCount((n) => n + 1),
  });
  const { receipt, lastSaleId } = checkout;
  useUnsavedChanges(lines.length > 0 && receipt === null, { keptOnLeave: true });
  const sessionId = session ? String(session.id ?? '') : '';
  const inHand = {
    lines,
    discount: order.discount,
    customerId,
    couponCode,
    exchangeCredit,
    table: kitchen.table,
    ticketIds: kitchen.ticketIds,
    orderType: kitchen.orderType,
    salesRepId: order.salesRepId,
    onlineOrder: order.onlineOrder,
  };
  useCartDraft({
    registerId,
    sessionId,
    draft: inHand,
    // A failed payment that may have booked is not kept: a reload would offer the
    // cart again under a new idempotency key and could book it twice.
    keep: receipt === null && !checkout.busy && !checkout.unsettled,
    onRestore: resumeCart,
  });
  const newSale = (next: SellPanel | null = null) => {
    clearCart();
    checkout.reset();
    setPanel(next);
  };

  const openDisplay = useSellDisplay({
    session,
    registerId,
    giftCards: giftCardsKnown,
    taxIncluded: taxRates?.pricesIncludeTax === true,
    currency,
    customerName: shopperName,
    receipt,
    lines,
    paying,
    units,
    totals,
  });

  const parking = useSaleParking({
    registerId,
    sessionId,
    sale: {
      ...inHand,
      customerName: shopperName,
      total: (totals ?? estimate?.totals)?.total ?? 0,
    },
    onRestore: resumeCart,
    onClear: clearCart,
    kitchenBusy: kitchen.firing,
  });

  const { lookupTyped } = useScanToSale({
    saleKey: `${registerId}:${order.generation}`,
    enabled: !!session && !covered && !parking.busy,
    // The sheet that asks for a serial number takes the scan itself.
    covered: !!session && covered && panel?.kind !== 'units',
    makeWay: () => {
      if (!paying || !receipt) return false;
      newSale();
      return true;
    },
    onMissed: say,
    onItem: add,
    onCustomer: order.changeCustomer,
    onCoupon: order.setCouponCode,
    onScanned: () => setClearKey((n) => n + 1),
  });

  const priced = !!totals && !prices.loading && !promotionsLoading;
  const shownTotal = estimate ? estimate.totals?.total : totals?.total;
  const payment = useStartPayment({
    sale: order.generation,
    lines,
    selected,
    keypad,
    priced,
    problem,
    covered: panel !== null || asksAge,
    age,
    units: lineUnits,
    checkout,
    onPanel: setPanel,
  });
  useTillKeys(!!session && !covered && !parking.busy, {
    onPay: () => payment.open(),
    onPark: () => void parking.park(),
  });
  const usual = useOftenSold(registerId, order.generation);
  const overlays = (
    <>
      <SellPanels
        panel={panel}
        session={picked}
        lines={lines}
        cartDiscount={order.discount}
        customerId={customerId}
        couponCode={couponCode}
        exchangeCredit={exchangeCredit}
        prepaid={heldFor(web.orders, order.onlineOrder)}
        selectedTable={kitchen.table}
        pricing={pricing}
        checkout={checkout}
        money={money}
        onStartExchange={order.startExchange}
        onSelectTable={kitchen.setTable}
        onClearTable={() => kitchen.setTable(null)}
        onOpenPayShare={(share) => payment.openShare(share.toFixed(decimals))}
        onLineChange={order.changeLine}
        onLineRemove={(key) => {
          setQuantity(key, 0);
          focusSearch();
        }}
        onWeighed={(item, quantity) => {
          add({ ...item, quantity });
          focusSearch();
        }}
        onQuantity={setQuantity}
        units={lineUnits}
        onPicks={(key, picks) =>
          setLines((current) => current.map((l) => (l.key === key ? { ...l, picks } : l)))
        }
        stockOf={stockOf}
        onCartDiscount={order.setDiscount}
        online={online}
        tips={tipsOn}
        giftCards={giftCardsOn}
        onAddGiftCard={(line) => setLines((current) => addToCart(current, line, 1))}
        onAddBooking={(line) =>
          setLines((current) =>
            current.some((l) => l.key === line.key) ? current : addToCart(current, line, 1),
          )
        }
        onNewSale={newSale}
        onClose={() => setPanel(null)}
        onTillClosed={(closed) => {
          till.closed();
          setPanel({ kind: 'z-report', session: closed });
        }}
        onOfflineCount={setOfflinePendingCount}
        onlineOrders={
          <OnlineOrdersSheet
            online={online}
            web={web}
            shift={sessionId ? { registerId, sessionId } : null}
            parking={parking}
            inHand={order.onlineOrder}
            onClose={() => setPanel(null)}
          />
        }
      />
      <SellConfirm
        confirming={confirming}
        hasExchange={exchangeCredit !== null}
        restoreFocusTo={searchRef}
        onDrop={(cart) => void parking.drop(cart.id)}
        onClear={clearCart}
        onClose={() => setConfirming(null)}
      />
      {asksAge && <SaleAgeCheck age={age} onConfirmed={focusSearch} />}
      {notice}
    </>
  );

  if (!session) {
    return (
      <TillStart
        gone={till.gone}
        colleague={
          colleague && {
            session: colleague,
            onReport: () => setPanel({ kind: 'x-report' }),
            onCloseTill: till.closesColleague ? () => setPanel({ kind: 'close' }) : null,
            onLeave: terminalRegisterId ? null : till.leave,
          }
        }
        terminalRegisterId={terminalRegisterId}
        paired={station !== undefined}
        onPick={till.pick}
      >
        <OnlineOrdersWaiting web={web} onOpen={openOnlineOrders} />
        {overlays}
      </TillStart>
    );
  }

  const register = String(session['register_name'] ?? '').trim() || 'Till';
  const count = itemsInCart(lines);
  return (
    <RegisterScreen
      title={`Sell · ${register}`}
      busy={parking.busy}
      view={view}
      onView={(next) => {
        setView(next);
        window.requestAnimationFrame(() => {
          if (next === 'order') cartRef.current?.focus();
          else if (touchScreen()) productsRef.current?.focus();
          else searchRef.current?.focus();
        });
      }}
      productsRef={productsRef}
      orderRef={cartRef}
      count={count}
      amount={lines.length > 0 && shownTotal !== undefined ? money(shownTotal) : null}
      amountUpdating={!priced}
      bar={
        <RegisterBar
          register={register}
          detail={String(session['cashier_name'] ?? '').trim()}
          station={station}
          onExit={till.leave}
          orderTitle={
            kitchen.table?.label || order.onlineOrder?.number || shopperName || 'This order'
          }
          orderCount={count}
          carts={parking.carts}
          money={money}
          onNewOrder={lines.length > 0 ? () => void parking.park() : null}
          onResume={(id) => void parking.resume(id)}
          onDrop={(cart) => setConfirming({ kind: 'drop', cart })}
          online={online}
          offlinePending={offlinePendingCount}
          onOfflineQueue={() => setPanel({ kind: 'offline-queue' })}
          onlineOrders={<OnlineOrdersButton web={web} onOpen={openOnlineOrders} />}
          onReturn={can('pos:access') ? () => setPanel({ kind: 'return' }) : null}
          onOrders={can('pos:access') ? () => setPanel({ kind: 'orders' }) : null}
          onCash={
            can('cash_movements:create')
              ? (direction) => setPanel({ kind: 'cash', direction })
              : null
          }
          onLastReceipt={lastSaleId ? () => setPanel({ kind: 'last-receipt' }) : null}
          onShiftReport={() => setPanel({ kind: 'x-report' })}
          onCloseTill={can('cashier_sessions:edit') ? () => setPanel({ kind: 'close' }) : null}
          onCustomerDisplay={openDisplay}
          keypadShown={keypadMode === 'shown'}
          onToggleKeypad={() => setKeypadMode(keypadMode === 'shown' ? 'hidden' : 'shown')}
        />
      }
      above={
        hospitalityMode && (
          <OrderHead
            kitchen={kitchen}
            order={order}
            total={priced ? shownTotal : undefined}
            money={money}
            onPanel={setPanel}
          />
        )
      }
      products={
        <ProductSearch
          onPick={add}
          category={category}
          onCategory={(id) => {
            setCategory(id);
            // The category box (a shop with many) would keep the next scan to itself.
            if (isTypingTarget(document.activeElement)) focusSearch();
          }}
          inputRef={searchRef}
          clearKey={clearKey}
          scannerReady={!covered}
          stockByProduct={stockByProduct}
          stockByVariant={stockByVariant}
          inCart={inCart}
          oftenSold={usual}
          autoFocus={!touchScreen()}
          onEnterCode={lookupTyped}
          onShown={setShownProducts}
        />
      }
      order={
        <CartPanel
          lines={lines}
          units={units}
          stockOf={stockOf}
          totals={totals}
          estimate={estimate}
          cartDiscount={order.discount}
          customerId={customerId}
          exempt={exempt}
          loyalty={loyalty}
          storeCreditBalance={storeCreditBalance}
          appliedPromotions={appliedPromotions}
          couponCode={couponCode}
          promoProblem={pricing.promoProblem}
          exchangeCredit={exchangeCredit}
          prepaid={heldFor(web.orders, order.onlineOrder)}
          hospitalityMode={hospitalityMode}
          pricesIncludeTax={taxRates?.pricesIncludeTax === true}
          problem={problem}
          offlinePrices={pricing.offlinePrices}
          pricing={prices.loading || promotionsLoading}
          payWaiting={payment.waiting}
          accepted={pricing.tenders.data ?? undefined}
          money={money}
          selectedKey={selected?.key ?? null}
          typing={keypad.pending}
          keypad={
            keypadMode === 'shown'
              ? { press: keypad.press, enabled: keypad.editable, decimals: keypad.decimals }
              : null
          }
          onSelect={select}
          onCustomer={(id) => {
            order.changeCustomer(id);
            focusSearch();
          }}
          onCoupon={(code) => {
            order.setCouponCode(code);
            focusSearch();
          }}
          onClearExchange={() => order.setExchangeCredit(null)}
          onQuantity={setQuantity}
          onRemoveLine={(key) => void removeLine(key)}
          onMeasure={(key) => setPanel({ kind: 'weigh-line', key })}
          onEditLine={(key, edit) => setPanel({ kind: 'line', key, edit })}
          onEditModifiers={(key) => setPanel({ kind: 'modifiers', key })}
          trackingOf={(line) => ({
            text: lineUnits.textOf(line),
            problem: lineUnits.problemOf(line),
            onChoose: () => setPanel({ kind: 'units', key: line.key }),
          })}
          onCartDiscount={() => setPanel({ kind: 'cart-discount' })}
          onGiftCard={giftCardsOn ? () => setPanel({ kind: 'gift-card' }) : undefined}
          onBooking={bookingsOn && customerId ? () => setPanel({ kind: 'booking' }) : undefined}
          onSetAside={layawayOn ? () => setPanel({ kind: 'layaway' }) : undefined}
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
          onPark={() => void parking.park()}
          onClear={() => setConfirming({ kind: 'clear' })}
          onPay={payment.open}
        />
      }
    >
      {overlays}
    </RegisterScreen>
  );
}
