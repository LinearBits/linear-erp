import { useEffect, useMemo, useRef, useState } from 'react';
import { ShoppingCart } from 'lucide-react';
import { Notice } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { formatMoney } from '@erp/kit/format';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpBootstrap, useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { useViewMode } from '@erp/hooks/useScreenPref';
import { ErpPage } from '@erp/components/ErpPage';
import { ErpStack } from '@erp/components/PageKit';
import { isBehindModal } from '@erp/components/pageKeys';
import { ConfirmDialog } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { CartPanel } from '../components/CartPanel';
import { useOnline } from '../components/GiftCardSale';
import { HospitalityBar } from '../components/HospitalityBar';
import type { PayWith } from '../components/OrderPay';
import { ProductSearch } from '../components/ProductSearch';
import { RegisterBar, type RegisterStation } from '../components/RegisterBar';
import { RegisterScreen, type RegisterView } from '../components/RegisterScreen';
import type { ExchangeCreditSelection } from '../components/ReturnSheet';
import { SellPanels, type SellPanel } from '../components/SellPanels';
import { TillPicker } from '../components/TillPicker';
import { useCheckout } from '../components/useCheckout';
import { useKitchenOrder } from '../components/useKitchenOrder';
import { useLineKeypad } from '../components/useLineKeypad';
import { useLineRemoval } from '../components/useLineRemoval';
import { useScanToSale, type ScannedItem } from '../components/useScanToSale';
import { useSellDisplay } from '../components/useSellDisplay';
import { useTillKeys } from '../components/useTillKeys';
import {
  addToCart,
  itemsInCart,
  markFired,
  replaceCartLine,
  setLineQuantity,
  type CartDiscount,
  type CartLine,
} from '../lib/cart';
import { GIFT_CARDS_OFFLINE } from '../lib/giftCardSale';
import { measuredUnit, quantitiesByProduct } from '../lib/measured';
import { oftenSold, recordSold } from '../lib/oftenSold';
import { parkedTitle, type ParkedCart } from '../lib/parked';
import { giftCardsOnSale } from '../lib/posApi';
import { fetchPosHospitalityEnabled } from '../lib/posHospitalityApi';
import { recordPosProductClick } from '../lib/posRegisterApi';
import { cartLineOf } from '../lib/saleLine';
import { useOfflinePending } from '../lib/useOfflinePending';
import { printerManager } from '../lib/hardware/printerManager';
import { useOpenTills } from '../lib/usePos';
import { useSaleParking } from '../lib/useSaleParking';
import { useCartDraft } from '../lib/cartDraft';
import { useTillPricing } from '../lib/useTillPricing';

type Confirm = { readonly kind: 'clear' } | { readonly kind: 'drop'; readonly cart: ParkedCart };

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
  const session = tills.data?.items.find((s) => s.id === tillId) ?? null;
  useEffect(() => {
    void printerManager.reconnectSaved();
  }, []);
  const cartRef = useRef<HTMLDivElement>(null);
  const productsRef = useRef<HTMLDivElement>(null);
  const searchRef = useRef<HTMLInputElement>(null);
  /** The next scan or search starts in the product search (after a sale, a clear, a removed line). */
  const focusSearch = () => {
    window.requestAnimationFrame(() => {
      if (!isBehindModal() && !touchScreen()) searchRef.current?.focus();
    });
  };
  const registerId = session ? String(session['register_id'] ?? '') : '';
  const [lines, setLines] = useState<readonly CartLine[]>([]);
  const [saleGeneration, setSaleGeneration] = useState(0);
  const [cartDiscount, setCartDiscount] = useState<CartDiscount | null>(null);
  const [customerId, setCustomerId] = useState('');
  const [couponCode, setCouponCode] = useState('');
  const [exchangeCredit, setExchangeCredit] = useState<ExchangeCreditSelection | null>(null);
  const [selectedKey, setSelectedKey] = useState<string | null>(null);
  const [view, setView] = useState<RegisterView>('products');
  const [keypadMode, setKeypadMode] = useViewMode(KEYPAD_MODES, 'shown', 'number-pad');
  /** A way to pay asked for while the prices were still loading. */
  const [payNext, setPayNext] = useState<{ readonly method?: PayWith | undefined } | null>(null);
  const [panel, setPanel] = useState<SellPanel | null>(null);
  const [confirming, setConfirming] = useState<Confirm | null>(null);
  const [clearKey, setClearKey] = useState(0);
  const [offlinePendingCount, setOfflinePendingCount] = useOfflinePending(registerId);
  const kitchen = useKitchenOrder({
    session,
    registerId,
    lines,
    onFired: (sent) => setLines((current) => markFired(current, sent)),
  });

  const pricing = useTillPricing({
    registerId,
    customerId,
    lines,
    cartDiscount,
    couponCode,
    companyCurrency,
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
    problem,
  } = pricing;
  const money = (n: number) => formatMoney(n, currency || undefined);
  const paying = panel?.kind === 'pay';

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
    if (!session) setTill(ownTillId);
  }, [ownTillId, session, setTill]);
  const changeTill = () => {
    setTill(null, { push: true });
    setCategory(null);
  };
  const setQuantity = (key: string, quantity: number) =>
    setLines((current) => setLineQuantity(current, key, quantity));
  const removeLine = useLineRemoval({
    lines,
    amountOf: (line) => {
      const at = lines.indexOf(line);
      return totals?.lines[at]?.gross ?? (units[at] ?? 0) * line.quantity;
    },
    onLines: setLines,
    onNeedsManager: (key) => setPanel({ kind: 'line', key, askRemoval: true }),
  });
  // The number pad acts on the line picked last; without one, on the last line rung up.
  const selected = lines.find((l) => l.key === selectedKey) ?? lines.at(-1) ?? null;
  const keypad = useLineKeypad({
    line: selected,
    onQuantity: setQuantity,
    onRemove: (key) => void removeLine(key),
  });
  const select = (key: string) => {
    keypad.reset();
    setSelectedKey(key);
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
    setSaleGeneration((value) => value + 1);
    setLines([]);
    setCartDiscount(null);
    setCustomerId('');
    setCouponCode('');
    setExchangeCredit(null);
    setPayNext(null);
    setSelectedKey(null);
    setView('products');
    keypad.reset();
    kitchen.restore();
    focusSearch();
  };
  // A resumed cart replaces the whole sale in hand: nothing of the last one rides along.
  const resumeCart = (cart: ParkedCart) => {
    setSaleGeneration((value) => value + 1);
    setLines(cart.lines);
    setCartDiscount(cart.discount);
    setCustomerId(cart.customerId);
    setCouponCode(cart.couponCode ?? '');
    setExchangeCredit(null);
    setPayNext(null);
    setSelectedKey(null);
    keypad.reset();
    kitchen.restore(cart);
  };
  const checkout = useCheckout({
    session,
    registerId,
    lines,
    units,
    totals,
    customerId,
    customerName: shopperName,
    cartDiscount,
    appliedPromotions,
    couponCode,
    couponDiscount,
    currency,
    decimals,
    money,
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
    onSavedOffline: () => {
      setOfflinePendingCount((n) => n + 1);
      clearCart();
      setPanel({ kind: 'offline-queue' });
    },
  });
  const { receipt, lastSaleId } = checkout;
  useUnsavedChanges(lines.length > 0 && receipt === null);
  useCartDraft({
    registerId,
    sessionId: session ? String(session.id ?? '') : '',
    draft: {
      lines,
      discount: cartDiscount,
      customerId,
      couponCode,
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
      discount: cartDiscount,
      customerId,
      customerName: shopperName,
      total: totals?.total ?? 0,
      couponCode,
      table: kitchen.table,
      ticketIds: kitchen.ticketIds,
    },
    onRestore: resumeCart,
    onClear: clearCart,
    kitchenBusy: kitchen.firing,
  });

  const { lookupTyped } = useScanToSale({
    saleKey: `${registerId}:${saleGeneration}`,
    enabled: !!session && panel === null && confirming === null && !parking.busy,
    onItem: add,
    onCustomer: setCustomerId,
    onCoupon: setCouponCode,
    onScanned: () => setClearKey((n) => n + 1),
  });

  const priced = !!totals && !prices.loading && !promotionsLoading;
  const takePayment = (method?: PayWith) => {
    checkout.startPayment();
    setPanel({ kind: 'pay', method });
  };
  const openPay = (method?: PayWith) => {
    if (lines.length === 0) return;
    keypad.reset();
    if (priced) takePayment(method);
    else if (!problem) setPayNext({ method });
  };
  // Pay pressed right after the last item waits for its price instead of being lost.
  useEffect(() => {
    if (!payNext) return;
    if (panel !== null || problem || lines.length === 0) setPayNext(null);
    else if (priced) {
      setPayNext(null);
      takePayment(payNext.method);
    }
  });
  useTillKeys(!!session && panel === null && confirming === null && !parking.busy, {
    onPay: () => openPay(),
    onPark: () => void parking.park(),
  });
  // The usual products are read once per sale, so the tiles do not move while one is rung up.
  const usual = useMemo(
    () => (saleGeneration >= 0 ? oftenSold(registerId) : []),
    [registerId, saleGeneration],
  );
  const inCart = useMemo(() => quantitiesByProduct(lines), [lines]);

  const stockOf = (line: Pick<CartLine, 'productId' | 'variantId'>) =>
    line.variantId ? stockByVariant[line.variantId] : stockByProduct[line.productId];
  const overlays = (
    <>
      <SellPanels
        panel={panel}
        session={session}
        lines={lines}
        cartDiscount={cartDiscount}
        customerId={customerId}
        exchangeCredit={exchangeCredit}
        selectedTable={kitchen.table}
        pricing={pricing}
        checkout={checkout}
        money={money}
        onStartExchange={(credit) => {
          setExchangeCredit(credit);
          if (credit.customerId) setCustomerId(credit.customerId);
        }}
        onSelectTable={kitchen.setTable}
        onClearTable={() => kitchen.setTable(null)}
        onOpenPayShare={(shareAmount) => {
          if (!totals || prices.loading || promotionsLoading || lines.length === 0) return;
          checkout.startPayment();
          setPanel({ kind: 'pay', initialAmount: shareAmount.toFixed(decimals) });
        }}
        onLineChange={(oldKey, next) =>
          setLines((current) => replaceCartLine(current, oldKey, next))
        }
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
        onCartDiscount={setCartDiscount}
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
        onTillClosed={() => {
          setTill(null);
          tills.reload();
        }}
        onOfflineCount={setOfflinePendingCount}
      />
      <ConfirmDialog
        open={confirming !== null}
        title={confirming?.kind === 'drop' ? 'Discard this parked cart?' : 'Clear the cart?'}
        body={
          confirming?.kind === 'drop'
            ? `${parkedTitle(confirming.cart)} is removed from the parked carts for good.`
            : 'Every line, the discount, and the customer come off this sale.'
        }
        confirmLabel={confirming?.kind === 'drop' ? 'Discard' : 'Clear cart'}
        restoreFocusTo={searchRef}
        onConfirm={() => {
          if (confirming?.kind === 'drop') void parking.drop(confirming.cart.id);
          else clearCart();
          setConfirming(null);
        }}
        onClose={() => setConfirming(null)}
      />
    </>
  );

  if (!session) {
    return (
      <ErpPage
        icon={ShoppingCart}
        eyebrow="Point of sale"
        title="Sell"
        description="Ring up a sale on an open till."
      >
        <ErpStack>
          {tillId && tills.data && !tills.loading && (
            <Notice
              badge="Closed"
              badgeTone="warning"
              title="That till is no longer open"
              description="Choose another open till, or open one."
            />
          )}
          <TillPicker terminalRegisterId={terminalRegisterId} onPick={pickTill} />
        </ErpStack>
        {overlays}
      </ErpPage>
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
      amount={lines.length > 0 && priced ? money(totals.total) : null}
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
          onCategory={setCategory}
          inputRef={searchRef}
          clearKey={clearKey}
          scannerReady={panel === null && confirming === null}
          stockByProduct={stockByProduct}
          stockByVariant={stockByVariant}
          inCart={inCart}
          oftenSold={usual}
          autoFocus={!touchScreen()}
          onEnterCode={lookupTyped}
        />
      }
      order={
        <CartPanel
          lines={lines}
          units={units}
          stockOf={stockOf}
          totals={totals}
          cartDiscount={cartDiscount}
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
          payWaiting={payNext !== null}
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
          onCustomer={setCustomerId}
          onCoupon={setCouponCode}
          onClearExchange={() => setExchangeCredit(null)}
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
