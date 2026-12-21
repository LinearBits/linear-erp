import { useEffect, useMemo, useRef, useState } from 'react';
import { useToast } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { formatMoney } from '@erp/kit/format';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpBootstrap, useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { useViewMode } from '@erp/hooks/useScreenPref';
import { isBehindModal, isTypingTarget } from '@erp/components/pageKeys';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { CartPanel } from '../components/CartPanel';
import { useOnline } from '../components/GiftCardSale';
import { HospitalityBar } from '../components/HospitalityBar';
import type { PayWith } from '../components/OrderPay';
import { ProductSearch } from '../components/ProductSearch';
import { RegisterBar, type RegisterStation } from '../components/RegisterBar';
import { RegisterScreen, type RegisterView } from '../components/RegisterScreen';
import { SellConfirm, type SellConfirming } from '../components/SellConfirm';
import { SellPanels, type SellPanel } from '../components/SellPanels';
import { TillStart } from '../components/TillPicker';
import { useCheckout } from '../components/useCheckout';
import { useKitchenOrder } from '../components/useKitchenOrder';
import { useLineKeypad } from '../components/useLineKeypad';
import { useLineRemoval } from '../components/useLineRemoval';
import { useOrderInHand } from '../components/useOrderInHand';
import { usePanelNotice } from '../components/usePanelNotice';
import { usePayWhenPriced } from '../components/usePayWhenPriced';
import { useScanToSale, type ScannedItem } from '../components/useScanToSale';
import { useSellDisplay } from '../components/useSellDisplay';
import { useTillKeys } from '../components/useTillKeys';
import { addToCart, itemsInCart, markFired, setLineQuantity } from '../lib/cart';
import { GIFT_CARDS_OFFLINE } from '../lib/giftCardSale';
import { measuredUnit, quantitiesByProduct } from '../lib/measured';
import { oftenSold, recordSold } from '../lib/oftenSold';
import type { ParkedCart } from '../lib/parked';
import { giftCardsOnSale } from '../lib/posApi';
import { fetchPosHospitalityEnabled } from '../lib/posHospitalityApi';
import { recordPosProductClick } from '../lib/posRegisterApi';
import { cartLineOf } from '../lib/saleLine';
import { useTillHold } from '../lib/tillHold';
import { useOfflinePending } from '../lib/useOfflinePending';
import { printerManager } from '../lib/hardware/printerManager';
import { useOpenTills } from '../lib/usePos';
import { useSaleParking } from '../lib/useSaleParking';
import { useCartDraft } from '../lib/cartDraft';
import { useTillPricing } from '../lib/useTillPricing';

/** Focusing the search on a touch screen would raise its on-screen keyboard over the till. */
const touchScreen = () => window.matchMedia?.('(pointer: coarse)').matches === true;

const KEYPAD_MODES = ['shown', 'hidden'] as const;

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
  const [tillId, setTill] = useQueryParam('till', '');
  const [category, setCategory] = useQueryParam('cat', '');
  const tills = useOpenTills();
  const hospitality = useErpResource('pos:hospitality-enabled', fetchPosHospitalityEnabled);
  const hospitalityMode = hospitality.data === true;
  const sellsGiftCards = useErpResource('pos:gift-cards-on-sale', giftCardsOnSale);
  const bootstrap = useErpBootstrap();
  // Gift cards need the Gift cards app on and the till's switch (Settings → POS).
  const giftCardsOn =
    sellsGiftCards.data !== false &&
    (!bootstrap.data || bootstrap.data.enabledModules.has('giftcards'));
  const tipsOn = bootstrap.data?.enabledModules.has('tips') === true;
  const online = useOnline();
  // Charging a booking needs the Bookings app on and a connection to read them.
  const bookingsOn = online && bootstrap.data?.enabledModules.has('bookings') === true;
  const holdOf = useTillHold();
  const picked = tills.data?.items.find((s) => s.id === tillId) ?? null;
  // Nobody rings a sale into a colleague's drawer: their till only closes, or shows its report.
  const colleague = picked && holdOf(picked) !== 'run' ? picked : null;
  const session = colleague ? null : picked;
  useEffect(() => {
    void printerManager.reconnectSaved();
  }, []);
  const cartRef = useRef<HTMLDivElement>(null);
  const productsRef = useRef<HTMLDivElement>(null);
  const searchRef = useRef<HTMLInputElement>(null);
  /** The next scan or search starts in the product search, not in the box used last. */
  const focusSearch = () => {
    window.requestAnimationFrame(() => {
      if (isBehindModal()) return;
      const active = document.activeElement;
      if (!touchScreen()) searchRef.current?.focus();
      else if (active instanceof HTMLElement && isTypingTarget(active)) active.blur();
    });
  };
  const registerId = session ? String(session['register_id'] ?? '') : '';
  const order = useOrderInHand();
  const { lines, setLines, customerId, couponCode, exchangeCredit, selected } = order;
  const [view, setView] = useState<RegisterView>('products');
  const [keypadMode, setKeypadMode] = useViewMode(KEYPAD_MODES, 'shown', 'number-pad');
  const [panel, setPanel] = useState<SellPanel | null>(null);
  const [confirming, setConfirming] = useState<SellConfirming | null>(null);
  const [clearKey, setClearKey] = useState(0);
  const [offlinePendingCount, setOfflinePendingCount] = useOfflinePending(registerId);
  const kitchen = useKitchenOrder({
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
    taxRates,
    currency,
    decimals,
    exempt,
    loyalty,
    appliedPromotions,
    couponDiscount,
    promoProblem,
    promotionsLoading,
    reloadPromotions,
    totals,
    units,
    estimate,
    problem,
  } = pricing;
  const money = (n: number) => formatMoney(n, currency || undefined);
  const paying = panel?.kind === 'pay';
  const covered = panel !== null || confirming !== null;
  const { notice, say } = usePanelNotice(panel ?? confirming);

  const pickTill = (next: ErpRecord) => {
    if (typeof next.id !== 'string') return;
    setTill(next.id, { push: true });
    setCategory(null);
  };
  // A cashier unlocking a paired terminal goes straight back to their open till.
  const resumedTill = useRef(false);
  const ownTillId = terminalRegisterId
    ? tills.data?.items.find((s) => s['register_id'] === terminalRegisterId)?.id
    : undefined;
  useEffect(() => {
    if (resumedTill.current || typeof ownTillId !== 'string') return;
    resumedTill.current = true;
    if (!picked) setTill(ownTillId);
  }, [ownTillId, picked, setTill]);
  const changeTill = () => {
    setTill(null, { push: true });
    setCategory(null);
  };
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
    if (item.quantity === undefined && measuredUnit(line.unit)) {
      setPanel({ kind: 'weigh', item });
      return;
    }
    // A scale barcode carries its weight; everything else adds one.
    setLines((current) => addToCart(current, line, line.quantity));
    select(line.key);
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
  const stockOf = (line: Pick<CartLine, 'productId' | 'variantId'>) =>
    line.variantId ? stockByVariant[line.variantId] : stockByProduct[line.productId];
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
    shortOfStock: lines.some((l) => (stockOf(l) ?? Infinity) < (inCart[l.productId] ?? 0)),
    kitchen: hospitalityMode ? kitchen.settlement : undefined,
    onCompleted: (saleId) => {
      recordSold(
        registerId,
        lines.filter((l) => !l.giftCard).map((l) => l.productId),
      );
      if (hospitalityMode) kitchen.settle(saleId);
    },
    onRefused: () => {
      prices.reload();
      rates.reload();
      reloadPromotions();
    },
    onSavedOffline: () => setOfflinePendingCount((n) => n + 1),
  });
  const { receipt, lastSaleId } = checkout;
  useUnsavedChanges(lines.length > 0 && receipt === null);
  useCartDraft({
    registerId,
    sessionId: session ? String(session.id ?? '') : '',
    draft: {
      lines,
      discount: order.discount,
      customerId,
      couponCode,
      exchangeCredit,
      table: kitchen.table,
      ticketIds: kitchen.ticketIds,
    },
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
    giftCards: giftCardsOn && sellsGiftCards.data === true,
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
    sessionId: session ? String(session.id ?? '') : '',
    sale: {
      lines,
      discount: order.discount,
      customerId,
      customerName: shopperName,
      total: (totals ?? estimate?.totals)?.total ?? 0,
      couponCode,
      exchangeCredit,
      table: kitchen.table,
      ticketIds: kitchen.ticketIds,
    },
    onRestore: resumeCart,
    onClear: clearCart,
    kitchenBusy: kitchen.firing,
  });

  const { lookupTyped } = useScanToSale({
    saleKey: `${registerId}:${order.generation}`,
    enabled: !!session && !covered && !parking.busy,
    covered: !!session && covered,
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
  const takePayment = (method?: PayWith) => {
    checkout.startPayment();
    setPanel({ kind: 'pay', method });
  };
  const payNext = usePayWhenPriced({
    sale: order.generation,
    priced,
    blocked: panel !== null || !!problem || lines.length === 0,
    onPay: takePayment,
  });
  const openPay = (method?: PayWith) => {
    if (lines.length === 0) return;
    if (selected && keypad.pending !== null) {
      toast.push(
        `How many ${selected.name}? Type a number, or delete once more to take it off.`,
        'warn',
      );
      return;
    }
    keypad.reset();
    if (priced) takePayment(method);
    else if (!problem) payNext.wait(method);
  };
  useTillKeys(!!session && !covered && !parking.busy, {
    onPay: () => openPay(),
    onPark: () => void parking.park(),
  });
  // The usual products are read once per sale, so the tiles do not move while one is rung up.
  const usual = useMemo(
    () => (order.generation >= 0 ? oftenSold(registerId) : []),
    [registerId, order.generation],
  );
  const overlays = (
    <>
      <SellPanels
        panel={panel}
        session={picked}
        lines={lines}
        cartDiscount={order.discount}
        customerId={customerId}
        exchangeCredit={exchangeCredit}
        selectedTable={kitchen.table}
        pricing={pricing}
        checkout={checkout}
        money={money}
        onStartExchange={order.startExchange}
        onSelectTable={kitchen.setTable}
        onClearTable={() => kitchen.setTable(null)}
        onOpenPayShare={(shareAmount) => {
          if (!totals || prices.loading || promotionsLoading || lines.length === 0) return;
          checkout.startPayment();
          setPanel({ kind: 'pay', initialAmount: shareAmount.toFixed(decimals) });
        }}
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
          setTill(null);
          tills.reload();
          setPanel({ kind: 'z-report', session: closed });
        }}
        onOfflineCount={setOfflinePendingCount}
      />
      <SellConfirm
        confirming={confirming}
        hasExchange={exchangeCredit !== null}
        restoreFocusTo={searchRef}
        onDrop={(cart) => void parking.drop(cart.id)}
        onClear={clearCart}
        onClose={() => setConfirming(null)}
      />
      {notice}
    </>
  );

  if (!session) {
    return (
      <TillStart
        gone={tillId !== '' && !colleague && !!tills.data && !tills.loading}
        colleague={
          colleague && {
            session: colleague,
            onReport: () => setPanel({ kind: 'x-report' }),
            onCloseTill: holdOf(colleague) === 'close' ? () => setPanel({ kind: 'close' }) : null,
            onLeave: terminalRegisterId ? null : changeTill,
          }
        }
        terminalRegisterId={terminalRegisterId}
        paired={station !== undefined}
        onPick={pickTill}
      >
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
          onExit={changeTill}
          orderTitle={kitchen.table?.label || shopperName || 'This order'}
          orderCount={count}
          carts={parking.carts}
          money={money}
          onNewOrder={lines.length > 0 ? () => void parking.park() : null}
          onResume={(id) => void parking.resume(id)}
          onDrop={(cart) => setConfirming({ kind: 'drop', cart })}
          online={online}
          offlinePending={offlinePendingCount}
          onOfflineQueue={() => setPanel({ kind: 'offline-queue' })}
          onReturn={can('pos:access') ? () => setPanel({ kind: 'return' }) : null}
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
          <div className="border-b border-edge p-2">
            <HospitalityBar
              kitchen={kitchen}
              hasLines={lines.length > 0}
              onPickTable={() => setPanel({ kind: 'table-floor' })}
              onSplitCheck={() => setPanel({ kind: 'split-check' })}
            />
          </div>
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
          promoProblem={promoProblem}
          exchangeCredit={exchangeCredit}
          hospitalityMode={hospitalityMode}
          pricesIncludeTax={taxRates?.pricesIncludeTax === true}
          problem={problem}
          offlinePrices={pricing.offlinePrices}
          pricing={prices.loading || promotionsLoading}
          payWaiting={payNext.waiting}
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
          onCartDiscount={() => setPanel({ kind: 'cart-discount' })}
          onGiftCard={giftCardsOn ? () => setPanel({ kind: 'gift-card' }) : undefined}
          onBooking={bookingsOn && customerId ? () => setPanel({ kind: 'booking' }) : undefined}
          giftCardBlocked={online ? null : GIFT_CARDS_OFFLINE}
          onPark={() => void parking.park()}
          onClear={() => setConfirming({ kind: 'clear' })}
          onPay={openPay}
        />
      }
    >
      {overlays}
    </RegisterScreen>
  );
}
