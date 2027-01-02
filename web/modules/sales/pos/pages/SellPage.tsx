import { lazy, Suspense, useEffect, useMemo, useRef, useState } from 'react';
import { useToast } from '@linearbits/sdk/ui';
import { formatMoney } from '@erp/kit/format';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { useViewMode } from '@erp/hooks/useScreenPref';
import { isTypingTarget } from '@erp/components/pageKeys';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { OnlineOrdersWaiting } from '../components/OnlineOrderNotes';
import { OrderHead } from '../components/OrderHead';
import { ProductSearch } from '../components/ProductSearch';
import type { RegisterStation } from '../components/RegisterBar';
import { RegisterScreen, type RegisterView } from '../components/RegisterScreen';
import { SellCartPane } from '../components/SellCartPane';
import { type SellConfirming } from '../components/SellConfirm';
import { SellHeaderBar } from '../components/SellHeaderBar';
import { type SellPanel } from '../components/SellPanels';
import { TillStart } from '../components/TillPicker';
import { AGE_ASKED, useAgeCheck } from '../components/useAgeCheck';
import { useCheckout } from '../components/useCheckout';
import { useKitchenOrder } from '../components/useKitchenOrder';
import { useLineKeypad } from '../components/useLineKeypad';
import { useLineRemoval } from '../components/useLineRemoval';
import { useLineUnits } from '../components/useLineUnits';
import { useOnlineOrders } from '../components/useOnlineOrders';
import { useOrderInHand } from '../components/useOrderInHand';
import { usePanelNotice } from '../components/usePanelNotice';
import { useScanToSale, type ScannedItem } from '../components/useScanToSale';
import { touchScreen, useSearchFocus } from '../components/useSearchFocus';
import { useSellCockpit } from '../components/useSellCockpit';
import { useSellDisplay } from '../components/useSellDisplay';
import { useSellPaletteActions } from '../components/useSellPaletteActions';
import { useStartPayment } from '../components/useStartPayment';
import { useTillFeatures } from '../components/useTillFeatures';
import { useTillInHand } from '../components/useTillInHand';
import { useTillKeys } from '../components/useTillKeys';
import { withMinAge } from '../lib/ageCheck';
import { addToCart, itemsInCart, markFired, setLineQuantity } from '../lib/cart';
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

const SellOverlays = lazy(() =>
  import('../components/SellOverlays').then((module) => ({ default: module.SellOverlays })),
);

/**
 * The Precision Retail Cockpit till: auto-launches when one open till is ready
 * or floats the Till Command Dialog; pairs a compact catalog with a high-density
 * cart, Fast Exact Cash, Shift Pulse cash guardrail, and instant F-key workflow.
 */
export default function SellPage({
  terminalRegisterId,
  station,
}: {
  readonly terminalRegisterId?: string | undefined;
  readonly station?: RegisterStation | undefined;
}) {
  const can = useErpCan();
  const toast = useToast();
  const companyCurrency = useErpCurrency();
  const [category, setCategory] = useQueryParam('cat', '');
  const till = useTillInHand({ terminalRegisterId, onChanged: () => setCategory(null) });
  const { picked, colleague, session } = till;
  const registerId = session ? String(session['register_id'] ?? '') : '';
  const sessionId = session ? String(session.id ?? '') : '';
  const features = useTillFeatures(registerId);
  const { online, hospitalityMode, giftCardsOn, giftCardsKnown, tipsOn } = features;
  useEffect(() => {
    void printerManager.reconnectSaved();
  }, []);

  const cartRef = useRef<HTMLDivElement>(null);
  const productsRef = useRef<HTMLDivElement>(null);
  const searchRef = useRef<HTMLInputElement>(null);
  const focusSearch = useSearchFocus(searchRef);
  const order = useOrderInHand();
  const { lines, setLines, customerId, couponCode, exchangeCredit, selected } = order;
  const [view, setView] = useState<RegisterView>('products');
  const [keypadMode, setKeypadMode] = useViewMode(
    KEYPAD_MODES,
    touchScreen() ? 'shown' : 'hidden',
    'number-pad',
  );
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
    taxExemptOverride: order.taxExemptOverride !== null,
    serviceCharge: kitchen.serviceCharge,
    companyCurrency,
    shownProducts,
  });
  const { rates, prices, customerName: shopperName, stockOf, taxRates, currency, decimals, promotionsLoading, reloadPromotions, totals, units, estimate } = pricing;
  const lineUnits = useLineUnits({ lines, warehouseId: pricing.warehouseId, online });
  const problem = pricing.problem ?? lineUnits.blocked;
  const money = (n: number) => formatMoney(n, currency || undefined);
  const age = useAgeCheck({ sale: order.generation, lines });
  const asksAge = age.asking && panel === null && confirming === null;

  const setQuantity = (key: string, quantity: number) =>
    setLines((current) => setLineQuantity(current, key, quantity));
  const clearCart = () => {
    order.replace(null);
    setView('products');
    kitchen.restore();
    focusSearch();
  };
  const resumeCart = (cart: ParkedCart) => {
    order.replace(cart);
    kitchen.restore(cart);
  };
  const inCart = useMemo(() => quantitiesByProduct(lines), [lines]);
  const checkout = useCheckout({
    session,
    registerId,
    lines,
    units,
    totals: estimate ? null : totals,
    customerId,
    customerName: shopperName,
    cartDiscount: order.discount,
    appliedPromotions: pricing.appliedPromotions,
    couponCode,
    couponDiscount: pricing.couponDiscount,
    currency,
    decimals,
    money,
    shortOfStock: sellsPastStock(lines, stockOf),
    unitsOf: lineUnits.payloadOf,
    verifiedAge: age.verifiedAge,
    orderType: kitchen.orderType,
    salesRepId: order.salesRepId,
    onlineOrder: order.onlineOrder,
    orderNote: order.orderNote,
    taxExemptOverride: order.taxExemptOverride,
    kitchen: hospitalityMode ? kitchen.settlement : undefined,
    onCompleted: (saleId) => {
      recordSold(
        registerId,
        lines.filter((l) => !l.giftCard && !l.isCustom).map((l) => l.productId),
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
  const inHand = {
    lines, discount: order.discount, customerId, couponCode, note: order.orderNote,
    exchangeCredit, table: kitchen.table, ticketIds: kitchen.ticketIds,
    orderType: kitchen.orderType, salesRepId: order.salesRepId, onlineOrder: order.onlineOrder,
  };
  useCartDraft({
    registerId,
    sessionId,
    draft: inHand,
    keep: receipt === null && !checkout.busy && !checkout.unsettled,
    onRestore: resumeCart,
  });
  const priced = !!totals && !prices.loading && !promotionsLoading;
  const shownTotal = estimate ? estimate.totals?.total : totals?.total;
  const newSale = (next: SellPanel | null = null) => {
    clearCart();
    checkout.reset();
    setPanel(next);
  };
  const cockpit = useSellCockpit({
    registerId,
    lines,
    totals: estimate ? null : totals,
    priced,
    problem,
    decimals,
    money,
    hasOnlineOrder: order.onlineOrder !== null,
    hasExchangeCredit: exchangeCredit !== null,
    cashAccepted: pricing.tenders.data?.cash !== false,
    age,
    lineUnits,
    checkout,
    onSetPanel: setPanel,
    onNewSale: newSale,
    onChangeLine: order.changeLine,
  });

  const covered =
    panel !== null ||
    confirming !== null ||
    asksAge ||
    cockpit.switcherOpen ||
    cockpit.variantSwap !== null;
  const { notice, say } = usePanelNotice(panel ?? confirming ?? (asksAge ? AGE_ASKED : null));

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
    setLines((current) => addToCart(current, line, line.quantity));
    select(line.key);
    cockpit.playCue('scan-ok');
    if (line.tracks === 'serial' && !serial) setPanel({ kind: 'units', key: line.key });
    void recordPosProductClick(line.productId);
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
    paying: panel?.kind === 'pay',
    units,
    totals,
  });

  const parking = useSaleParking({
    registerId,
    sessionId,
    sale: { ...inHand, customerName: shopperName, total: (totals ?? estimate?.totals)?.total ?? 0 },
    onRestore: (cart) => {
      resumeCart(cart);
      keypad.reset();
    },
    onClear: () => {
      clearCart();
      keypad.reset();
    },
    kitchenBusy: kitchen.firing,
  });

  const { lookupTyped } = useScanToSale({
    saleKey: `${registerId}:${order.generation}`,
    enabled: !!session && !covered && !parking.busy,
    covered: !!session && covered && panel?.kind !== 'units',
    makeWay: () => {
      if (panel?.kind !== 'pay' || !receipt) return false;
      newSale();
      return true;
    },
    onMissed: (msg) => {
      cockpit.playCue('scan-miss');
      say(msg);
    },
    onItem: add,
    onCustomer: order.changeCustomer,
    onCoupon: order.setCouponCode,
    onSale: (saleId) => setPanel({ kind: 'receipt', saleId }),
    onScanned: () => setClearKey((n) => n + 1),
  });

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
    onCommandPalette: () => setPanel({ kind: 'command-palette' }),
    onShortcuts: () => setPanel({ kind: 'shortcuts' }),
    onCustomer360: () => setPanel({ kind: 'customer-360' }),
    onPriceCheck: () => setPanel({ kind: 'price-check' }),
    onDiscount: () => {
      if (lines.length > 0) setPanel({ kind: 'cart-discount' });
    },
    onReturn: can('pos:access') ? () => setPanel({ kind: 'return' }) : undefined,
    onCashOut: can('cash_movements:create')
      ? () => setPanel({ kind: 'cash', direction: 'out' })
      : undefined,
    onLastReceipt: lastSaleId ? () => setPanel({ kind: 'last-receipt' }) : undefined,
    onOpenDrawer: cockpit.openDrawer,
    onShiftReport: () => setPanel({ kind: 'x-report' }),
  });
  const paletteActions = useSellPaletteActions({
    hasLines: lines.length > 0,
    hasLastReceipt: Boolean(lastSaleId),
    canAccessPos: can('pos:access'),
    canMoveCash: can('cash_movements:create'),
    canCloseTill: can('cashier_sessions:edit'),
    canSwitchTill: !terminalRegisterId,
    soundEnabled: cockpit.prefs.soundEnabled,
    cartSide: cockpit.prefs.cartSide,
    onSetPanel: setPanel,
    onPark: () => void parking.park(),
    onOpenDrawer: cockpit.openDrawer,
    onOpenDisplay: openDisplay,
    onToggleSound: () => cockpit.setSoundEnabled(!cockpit.prefs.soundEnabled),
    onToggleCartSide: () =>
      cockpit.setCartSide(cockpit.prefs.cartSide === 'left' ? 'right' : 'left'),
    onSwitchTill: () => cockpit.setSwitcherOpen(true),
  });
  const usual = useOftenSold(registerId, order.generation);
  const overlays = covered ? (
    <Suspense fallback={<span role="status">Opening till controls…</span>}>
      <SellOverlays
        panel={panel}
        picked={picked}
        sessionId={sessionId}
        registerId={registerId}
        lines={lines}
        order={order}
        online={online}
        tipsOn={tipsOn}
        giftCardsOn={giftCardsOn}
        selectedTable={kitchen.table}
        pricing={pricing}
        checkout={checkout}
        cockpit={cockpit}
        lineUnits={lineUnits}
        stockOf={stockOf}
        web={web}
        parking={parking}
        confirming={confirming}
        asksAge={asksAge}
        age={age}
        notice={notice}
        money={money}
        onPickTill={till.pick}
        onOpenPayShare={(share) => payment.openShare(share.toFixed(decimals))}
        onSetQuantity={setQuantity}
        onWeighed={(item, quantity) => {
          add({ ...item, quantity });
          focusSearch();
        }}
        onPicks={(key, picks) =>
          setLines((current) => current.map((l) => (l.key === key ? { ...l, picks } : l)))
        }
        onAddGiftCard={(line) => setLines((current) => addToCart(current, line, 1))}
        onAddBooking={(line) =>
          setLines((current) =>
            current.some((l) => l.key === line.key) ? current : addToCart(current, line, 1),
          )
        }
        onAddCustomLine={(line) => {
          setLines((current) => addToCart(current, line, line.quantity));
          select(line.key);
          cockpit.playCue('tap');
        }}
        onAddItem={add}
        onReorderItems={(items) => {
          for (const item of items) add(item);
        }}
        paletteActions={paletteActions}
        onNewSale={newSale}
        onSetPanel={setPanel}
        onTillClosed={(closed) => {
          till.closed();
          setPanel({ kind: 'z-report', session: closed });
        }}
        onOfflineCount={setOfflinePendingCount}
        onSelectTable={kitchen.setTable}
        onClearTable={() => kitchen.setTable(null)}
        onDropCart={(cart) => void parking.drop(cart.id)}
        onClearCart={() => {
          clearCart();
          keypad.reset();
        }}
        onCloseConfirm={() => setConfirming(null)}
        restoreFocusTo={searchRef}
        onFocusSearch={focusSearch}
      />
    </Suspense>
  ) : null;

  if (!session) {
    if (panel?.kind === 'z-report') return overlays;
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
      cartSide={cockpit.prefs.cartSide}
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
        <SellHeaderBar
          session={session}
          register={register}
          station={station}
          terminalRegisterId={terminalRegisterId}
          currency={currency}
          count={count}
          shopperName={shopperName}
          tableLabel={kitchen.table?.label}
          order={order}
          parking={parking}
          web={web}
          cockpit={cockpit}
          online={online}
          offlinePendingCount={offlinePendingCount}
          lastSaleId={lastSaleId}
          keypadShown={keypadMode === 'shown'}
          can={can}
          money={money}
          onExit={till.leave}
          onToggleKeypad={() => setKeypadMode(keypadMode === 'shown' ? 'hidden' : 'shown')}
          onOpenDisplay={openDisplay}
          onSetPanel={setPanel}
          onConfirm={setConfirming}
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
            if (isTypingTarget(document.activeElement)) focusSearch();
          }}
          inputRef={searchRef}
          clearKey={clearKey}
          scannerReady={!covered}
          warehouseId={pricing.warehouseId}
          stockByProduct={pricing.stockByProduct}
          stockByVariant={pricing.stockByVariant}
          stockCheckedIds={pricing.stockCheckedIds}
          inCart={inCart}
          oftenSold={usual}
          favoriteProducts={cockpit.prefs.favoriteProducts}
          onToggleFavorite={cockpit.toggleFavorite}
          density={cockpit.prefs.catalogDensity}
          onDensityChange={cockpit.setCatalogDensity}
          autoFocus={!touchScreen()}
          onEnterCode={lookupTyped}
          onShown={setShownProducts}
        />
      }
      order={
        <SellCartPane
          session={session}
          order={order}
          pricing={pricing}
          features={features}
          web={web}
          lineUnits={lineUnits}
          problem={problem}
          keypad={keypad}
          keypadShown={keypadMode === 'shown'}
          payment={payment}
          cockpit={cockpit}
          money={money}
          onSelect={select}
          onQuantity={setQuantity}
          onRemoveLine={(key) => void removeLine(key)}
          onPark={() => void parking.park()}
          onToggleKeypad={() => setKeypadMode(keypadMode === 'shown' ? 'hidden' : 'shown')}
          onSetPanel={setPanel}
          onConfirm={setConfirming}
          onFocusSearch={focusSearch}
        />
      }
    >
      {overlays}
    </RegisterScreen>
  );
}
