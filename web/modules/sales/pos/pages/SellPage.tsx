import { useEffect, useRef, useState } from 'react';
import { PackageSearch, ShoppingCart } from 'lucide-react';
import { Notice } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { formatMoney } from '@erp/kit/format';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpBootstrap, useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { ErpPage } from '@erp/components/ErpPage';
import { ErpColumns, ErpSection, ErpStack } from '@erp/components/PageKit';
import { isBehindModal } from '@erp/components/pageKeys';
import { ConfirmDialog } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { CartPanel } from '../components/CartPanel';
import { useOnline } from '../components/GiftCardSale';
import { HospitalityBar } from '../components/HospitalityBar';
import { SaleNavigation } from '../components/SaleNavigation';
import { ProductSearch } from '../components/ProductSearch';
import type { ExchangeCreditSelection } from '../components/ReturnSheet';
import { SellActions } from '../components/SellMenus';
import { SellPanels, type SellPanel } from '../components/SellPanels';
import { TillPicker } from '../components/TillPicker';
import { useCheckout } from '../components/useCheckout';
import { useFitToScroller } from '../components/useFitToScroller';
import { useKitchenOrder } from '../components/useKitchenOrder';
import { useScanToSale, type ScannedItem } from '../components/useScanToSale';
import { useSellDisplay } from '../components/useSellDisplay';
import { useTillKeys } from '../components/useTillKeys';
import { tillLabel } from '../components/TillSheets';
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

/**
 * The till: scan, tap a quick key, or search; discount a line or the cart;
 * park and resume carts; sell or top up gift cards; take any mix of cash,
 * card, gift cards, and points; print the receipt; take a return; pay cash
 * in or out and close the drawer.
 */
export default function SellPage({
  terminalRegisterId,
}: {
  readonly terminalRegisterId?: string | undefined;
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
      if (!isBehindModal()) searchRef.current?.focus();
    });
  };
  useFitToScroller(cartRef, session !== null);
  const registerId = session ? String(session['register_id'] ?? '') : '';
  const [lines, setLines] = useState<readonly CartLine[]>([]);
  const [saleGeneration, setSaleGeneration] = useState(0);
  const [cartDiscount, setCartDiscount] = useState<CartDiscount | null>(null);
  const [customerId, setCustomerId] = useState('');
  const [couponCode, setCouponCode] = useState('');
  const [exchangeCredit, setExchangeCredit] = useState<ExchangeCreditSelection | null>(null);
  const [terminalMode, setTerminalMode] = useState(false);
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
    if (resumedTill.current || session || typeof ownTillId !== 'string') return;
    resumedTill.current = true;
    setTill(ownTillId);
  }, [ownTillId, session, setTill]);
  const changeTill = () => {
    setTill(null, { push: true });
    setCategory(null);
  };
  const add = (item: ScannedItem) => {
    const line = cartLineOf(item);
    // A scale barcode carries its weight; everything else adds one.
    setLines((current) => addToCart(current, line, line.quantity));
    void recordPosProductClick(line.productId);
  };
  const setQuantity = (key: string, quantity: number) =>
    setLines((current) => setLineQuantity(current, key, quantity));
  const clearCart = () => {
    setSaleGeneration((value) => value + 1);
    setLines([]);
    setCartDiscount(null);
    setCustomerId('');
    setCouponCode('');
    setExchangeCredit(null);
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
  const newSale = () => {
    clearCart();
    checkout.reset();
    setPanel(null);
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

  const openPay = () => {
    if (!totals || prices.loading || promotionsLoading || lines.length === 0) return;
    checkout.startPayment();
    setPanel({ kind: 'pay' });
  };
  useTillKeys(!!session && panel === null && confirming === null && !parking.busy, {
    onPay: openPay,
    onPark: () => void parking.park(),
  });

  return (
    <div
      className={terminalMode ? 'fixed inset-0 z-40 overflow-y-auto bg-canvas p-3' : 'contents'}
      inert={parking.busy}
      aria-busy={parking.busy}
    >
      <ErpPage
        icon={ShoppingCart}
        eyebrow="Point of sale"
        title="Sell"
        description={
          session
            ? `Ringing up on ${tillLabel(session)}. Prices, tax, and stock are checked again when the sale completes.`
            : 'Ring up a sale on an open till.'
        }
        actions={
          session && (
            <SellActions
              carts={parking.carts}
              money={money}
              onResume={(id) => void parking.resume(id)}
              onDrop={(cart) => setConfirming({ kind: 'drop', cart })}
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
              onChangeTill={changeTill}
              terminalMode={terminalMode}
              onToggleTerminalMode={() => setTerminalMode((v) => !v)}
            />
          )
        }
      >
        <ErpStack>
          {tillId && tills.data && !tills.loading && !session && (
            <Notice
              badge="Closed"
              badgeTone="warning"
              title="That till is no longer open"
              description="Choose another open till, or open one."
            />
          )}
          {!session ? (
            <TillPicker terminalRegisterId={terminalRegisterId} onPick={pickTill} />
          ) : (
            <>
              {hospitalityMode && (
                <HospitalityBar
                  kitchen={kitchen}
                  hasLines={lines.length > 0}
                  onPickTable={() => setPanel({ kind: 'table-floor' })}
                  onSplitCheck={() => setPanel({ kind: 'split-check' })}
                />
              )}
              <SaleNavigation
                products={productsRef}
                search={searchRef}
                cart={cartRef}
                count={itemsInCart(lines)}
                amount={
                  lines.length > 0 && totals && !prices.loading && !promotionsLoading
                    ? money(totals.total)
                    : null
                }
              />
              <ErpColumns template="minmax(0,1fr) minmax(20rem,26rem)">
                <div ref={productsRef} tabIndex={-1} className="pos-sale-panel">
                  <ErpSection
                    id="products"
                    title="Products"
                    icon={PackageSearch}
                    collapsible={false}
                    landmark
                    padded
                    resetKeys={[category]}
                  >
                    <ProductSearch
                      onPick={add}
                      category={category}
                      onCategory={setCategory}
                      inputRef={searchRef}
                      clearKey={clearKey}
                      scannerReady={panel === null && confirming === null}
                      stockByProduct={stockByProduct}
                      stockByVariant={stockByVariant}
                      onEnterCode={lookupTyped}
                    />
                  </ErpSection>
                </div>
                <div
                  ref={cartRef}
                  tabIndex={-1}
                  className="pos-sale-panel flex min-w-0 flex-col lg:sticky lg:top-0 lg:max-h-[var(--pos-fit-height,none)]"
                >
                  <CartPanel
                    lines={lines}
                    units={units}
                    stockOf={(line) =>
                      line.variantId
                        ? stockByVariant[line.variantId]
                        : stockByProduct[line.productId]
                    }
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
                    pricing={prices.loading || promotionsLoading}
                    money={money}
                    onCustomer={setCustomerId}
                    onCoupon={setCouponCode}
                    onClearExchange={() => setExchangeCredit(null)}
                    onQuantity={setQuantity}
                    onEditLine={(key) => setPanel({ kind: 'line', key })}
                    onEditModifiers={(key) => setPanel({ kind: 'modifiers', key })}
                    onCartDiscount={() => setPanel({ kind: 'cart-discount' })}
                    onGiftCard={giftCardsOn ? () => setPanel({ kind: 'gift-card' }) : undefined}
                    onBooking={
                      bookingsOn && customerId ? () => setPanel({ kind: 'booking' }) : undefined
                    }
                    giftCardBlocked={online ? null : GIFT_CARDS_OFFLINE}
                    onPark={() => void parking.park()}
                    onClear={() => setConfirming({ kind: 'clear' })}
                    onPay={openPay}
                  />
                </div>
              </ErpColumns>
            </>
          )}
        </ErpStack>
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
          onTillClosed={tills.reload}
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
      </ErpPage>
    </div>
  );
}
