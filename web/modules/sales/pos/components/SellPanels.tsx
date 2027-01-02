import type { ReactNode } from 'react';
import { chromeText, cn } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import type { LinePicks } from '@erp/kit/trackingPicks';
import { askNote } from '../lib/approval';
import type { CartDiscount, CartLine, TaxExemptOverride } from '../lib/cart';
import { roundMoney } from '../lib/checkout';
import { measuredUnit } from '../lib/measured';
import type { ParkedCart } from '../lib/parked';
import { cartLineOf } from '../lib/saleLine';
import { splitCheckItems } from '../lib/splitCheck';
import { layawayProblem } from '../lib/tillOrders';
import type { useTillPricing } from '../lib/useTillPricing';
import { CartDiscountSheet, LineSheet } from './DiscountSheet';
import { BookingChargeSheet } from './BookingChargeSheet';
import { CustomItemDialog } from './CustomItemDialog';
import { Customer360Dialog } from './Customer360Dialog';
import { GiftCardSaleSheet } from './GiftCardSale';
import { LayawaySheet } from './LayawaySheet';
import { ManagerApproval } from './ManagerApproval';
import { ModifierSheet } from './ModifierSheet';
import type { LineEdit } from './OrderLine';
import type { PayWith } from './OrderPay';
import { PaymentSheet } from './PaymentSheet';
import { PosCommandPalette, type PosPaletteAction } from './PosCommandPalette';
import { PosShortcutsDialog } from './PosShortcutsDialog';
import { PriceCheckDialog } from './PriceCheckDialog';
import { ReceiptSheet } from './ReceiptSheet';
import { RecentShiftSalesDrawer } from './RecentShiftSalesDrawer';
import type { ExchangeCreditSelection } from './ReturnSheet';
import { SplitCheckSheet } from './SplitCheckSheet';
import { TableFloorPanel, type SelectedTable } from './TableFloorPanel';
import { TaxExemptDialog } from './TaxExemptDialog';
import { ShiftReportSheet } from './ShiftReportSheet';
import { isTillPanel, PanelGuard, TillPanels, type TillPanel } from './TillPanels';
import { UnitsSheet } from './UnitsSheet';
import type { useCheckout } from './useCheckout';
import type { useLineUnits } from './useLineUnits';
import type { ScannedItem } from './useScanToSale';
import { WeightSheet } from './WeightSheet';

/** What covers the till: payment, a line or cart discount, hospitality sheets, or a drawer panel. */
export type SellPanel =
  | {
      readonly kind: 'pay';
      readonly initialAmount?: string | undefined;
      /** The way to pay it opens on. */
      readonly method?: PayWith | undefined;
    }
  | {
      readonly kind: 'line';
      readonly key: string;
      readonly edit?: LineEdit | undefined;
      /** Opened because taking the line off wants a manager. */
      readonly askRemoval?: boolean | undefined;
    }
  /** A shift just closed here. Its till is gone from the open ones, so it brings its own row. */
  | { readonly kind: 'z-report'; readonly session: ErpRecord }
  /** A product sold by weight, waiting for how much of it. */
  | { readonly kind: 'weigh'; readonly item: ScannedItem }
  | { readonly kind: 'weigh-line'; readonly key: string }
  | { readonly kind: 'modifiers'; readonly key: string }
  /** The serial numbers or batches a line takes. */
  | { readonly kind: 'units'; readonly key: string }
  | { readonly kind: 'cart-discount' }
  | { readonly kind: 'gift-card' }
  | { readonly kind: 'booking' }
  /** Sets the goods of the order in hand aside for its customer. */
  | { readonly kind: 'layaway' }
  | { readonly kind: 'table-floor' }
  | { readonly kind: 'split-check' }
  /** The orders guests sent from the ordering page. */
  | { readonly kind: 'online-orders' }
  | { readonly kind: 'command-palette' }
  | { readonly kind: 'shortcuts' }
  | { readonly kind: 'price-check' }
  | { readonly kind: 'custom-item' }
  | { readonly kind: 'customer-360' }
  | { readonly kind: 'tax-exempt' }
  | { readonly kind: 'shift-sales' }
  | { readonly kind: 'receipt'; readonly saleId: string }
  | TillPanel;

/** The price on the product (or its variant), shown while weighing; checkout prices the line itself. */
function catalogPrice({ product, variant }: ScannedItem): number | undefined {
  for (const raw of [variant?.['price'], product['price']]) {
    if (raw == null || raw === '') continue;
    const price = Number(raw);
    if (Number.isFinite(price)) return price;
  }
  return undefined;
}

/**
 * The sheets over the Sell screen. Closing payment, from the sheet or from
 * the failure shown when a panel crashes, drops a pending manager approval.
 */
export function SellPanels({
  panel,
  session,
  lines,
  cartDiscount,
  customerId,
  couponCode = '',
  exchangeCredit = null,
  prepaid = 0,
  selectedTable = null,
  pricing,
  checkout,
  money,
  onStartExchange,
  onSelectTable,
  onClearTable,
  onOpenPayShare,
  onLineChange,
  onLineRemove,
  onWeighed,
  onQuantity,
  units,
  onPicks,
  stockOf,
  onCartDiscount,
  online = true,
  giftCards = true,
  tips,
  onAddGiftCard,
  onAddBooking,
  onAddCustomLine,
  onAddItem,
  onReorderItems,
  onSelectCustomer,
  taxExemptOverride = null,
  onTaxExemptOverride,
  onClearTaxExempt,
  paletteActions = [],
  parkedCarts = [],
  onResumeCart,
  onOpenReturn,
  onNewSale,
  onClose,
  onTillClosed,
  onOfflineCount,
  onlineOrders,
}: {
  readonly panel: SellPanel | null;
  readonly session: ErpRecord | null;
  readonly lines: readonly CartLine[];
  readonly cartDiscount: CartDiscount | null;
  readonly customerId: string;
  readonly couponCode?: string | undefined;
  readonly exchangeCredit?: ExchangeCreditSelection | null | undefined;
  /** What the guest of the online order in the cart paid on the ordering page. */
  readonly prepaid?: number | undefined;
  readonly selectedTable?: SelectedTable | null | undefined;
  readonly pricing: ReturnType<typeof useTillPricing>;
  readonly checkout: ReturnType<typeof useCheckout>;
  readonly money: (n: number) => string;
  readonly onStartExchange?: ((credit: ExchangeCreditSelection) => void) | undefined;
  readonly onSelectTable?: ((table: SelectedTable) => void) | undefined;
  readonly onClearTable?: (() => void) | undefined;
  readonly onOpenPayShare?: ((amount: number) => void) | undefined;
  readonly onLineChange: (oldKey: string, line: CartLine) => void;
  readonly onLineRemove: (key: string) => void;
  /** Adds a product sold by weight, now that its weight is known. */
  readonly onWeighed?: ((item: ScannedItem, quantity: number) => void) | undefined;
  readonly onQuantity?: ((key: string, quantity: number) => void) | undefined;
  /** The serial numbers and batches the lines take. */
  readonly units?: ReturnType<typeof useLineUnits> | undefined;
  readonly onPicks?: ((key: string, picks: LinePicks) => void) | undefined;
  readonly stockOf?:
    | ((line: Pick<CartLine, 'productId' | 'variantId'>) => number | undefined)
    | undefined;
  readonly onCartDiscount: (discount: CartDiscount | null) => void;
  /** Whether the till has a connection: gift cards are sold online only. */
  readonly online?: boolean | undefined;
  /** Whether the till sells and takes gift cards. */
  readonly giftCards?: boolean | undefined;
  /** Whether the till takes tips. */
  readonly tips?: boolean | undefined;
  readonly onAddGiftCard?: ((line: CartLine) => void) | undefined;
  /** Adds a line charging one of the customer's bookings (`BookingChargeSheet`). */
  readonly onAddBooking?: ((line: CartLine) => void) | undefined;
  readonly onAddCustomLine?: ((line: CartLine) => void) | undefined;
  readonly onAddItem?: ((item: ScannedItem) => void) | undefined;
  readonly onReorderItems?: ((items: readonly ScannedItem[]) => void) | undefined;
  readonly onSelectCustomer?: ((id: string) => void) | undefined;
  readonly taxExemptOverride?: TaxExemptOverride | null | undefined;
  readonly onTaxExemptOverride?: ((override: TaxExemptOverride) => void) | undefined;
  readonly onClearTaxExempt?: (() => void) | undefined;
  readonly paletteActions?: readonly PosPaletteAction[] | undefined;
  readonly parkedCarts?: readonly ParkedCart[] | undefined;
  readonly onResumeCart?: ((cartId: string) => void) | undefined;
  readonly onOpenReturn?: ((saleId: string) => void) | undefined;
  /** Clears the till for the next shopper; `next` opens over it. */
  readonly onNewSale: (next?: SellPanel) => void;
  readonly onClose: () => void;
  /** The till is counted and closed: its row as closed, for the report of the shift. */
  readonly onTillClosed: (closed: ErpRecord) => void;
  readonly onOfflineCount: (count: number) => void;
  /** What the online orders panel shows. */
  readonly onlineOrders?: ReactNode;
}) {
  const {
    totals,
    units: unitPrices,
    currency,
    decimals,
    exempt,
    loyalty,
    storeCreditBalance,
    account,
    tenders,
    taxRates,
  } = pricing;
  const pricesIncludeTax = taxRates?.pricesIncludeTax === true;
  const { approval } = checkout;
  const editing = panel?.kind === 'line' ? lines.find((l) => l.key === panel.key) : undefined;
  const modEditing =
    panel?.kind === 'modifiers' ? lines.find((l) => l.key === panel.key) : undefined;
  const unitsLine = panel?.kind === 'units' ? lines.find((l) => l.key === panel.key) : undefined;
  const weighing = panel?.kind === 'weigh' ? cartLineOf(panel.item) : undefined;
  const weighingUnit = measuredUnit(weighing?.unit);
  const reweighed =
    panel?.kind === 'weigh-line' ? lines.find((l) => l.key === panel.key) : undefined;
  const reweighedUnit = measuredUnit(reweighed?.unit);
  const close = () => {
    // A payment that may have booked keeps the sheet open until a retry settles it.
    if (panel?.kind === 'pay' && checkout.unsettled && !checkout.receipt) return;
    if (panel?.kind === 'pay') checkout.dropApproval();
    onClose();
  };
  return (
    <PanelGuard panel={panel?.kind} onClose={close}>
      {panel?.kind === 'pay' && totals && (
        <PaymentSheet
          total={totals.total}
          tippableTotal={Math.max(
            0,
            roundMoney(
              totals.total -
                lines.reduce(
                  (sum, line, i) =>
                    sum +
                    (line.giftCard
                      ? (totals.lines[i]?.gross ?? line.giftCard.amount * line.quantity)
                      : 0),
                  0,
                ),
              decimals,
            ),
          )}
          currency={currency}
          decimals={decimals}
          hasCustomer={!!customerId}
          loyalty={loyalty}
          storeCreditBalance={storeCreditBalance}
          exchangeCredit={exchangeCredit}
          prepaid={prepaid}
          account={account}
          online={online}
          accepted={{ ...(tenders.data ?? { cash: true, card: true }), giftCard: giftCards }}
          tips={tips}
          initialAmount={panel.initialAmount}
          initialMethod={panel.method}
          receipt={checkout.receipt}
          issuedCards={checkout.issuedCards}
          error={checkout.payError}
          busy={checkout.busy}
          approval={
            approval && session ? (
              <ManagerApproval
                key={`${approval.need.action}:${approval.need.amount ?? ''}`}
                need={approval.need}
                session={session}
                reason={askNote(
                  approval.need,
                  [cartDiscount?.reason, ...lines.map((l) => (l.discount ? l.note : ''))].find(
                    (r) => r?.trim(),
                  ),
                  totals.subtotal,
                  money,
                )}
                money={money}
                onApproved={approval.retry}
              />
            ) : checkout.approved ? (
              <p role="status" className={cn(chromeText.sm, 'm-0 font-medium text-good')}>
                {`Discount approved${checkout.approved.amount === null ? '' : ` · ${money(checkout.approved.amount)}`}`}
              </p>
            ) : null
          }
          awaitingApproval={approval !== null}
          onMethod={tenders.data?.saleRule ? checkout.payBy : undefined}
          onPay={(entries, summary, notes, tip) =>
            void checkout.complete(entries, summary, notes, tip)
          }
          onClose={close}
          onNewSale={() => onNewSale()}
          onPayOutExchange={(saleId) => onNewSale({ kind: 'return', saleId })}
          unsettled={checkout.unsettled}
          onRetry={checkout.retryUnsettled}
        />
      )}
      {panel?.kind === 'online-orders' && onlineOrders}
      {editing && (
        <LineSheet
          line={editing}
          unitPrice={unitPrices[lines.indexOf(editing)]}
          session={session}
          currency={currency}
          decimals={decimals}
          pricesIncludeTax={pricesIncludeTax}
          edit={panel?.kind === 'line' ? panel.edit : undefined}
          askRemoval={panel?.kind === 'line' && panel.askRemoval}
          onApply={(next) => {
            onLineChange(editing.key, next);
            close();
          }}
          onRemove={() => {
            onLineRemove(editing.key);
            close();
          }}
          onClose={close}
        />
      )}
      {panel?.kind === 'weigh' && weighing && weighingUnit && onWeighed && (
        <WeightSheet
          name={weighing.name}
          unit={weighingUnit}
          unitPrice={catalogPrice(panel.item)}
          inStock={stockOf?.(weighing)}
          currency={currency}
          decimals={decimals}
          money={money}
          onApply={(quantity) => {
            close();
            onWeighed(panel.item, quantity);
          }}
          onClose={close}
        />
      )}
      {reweighed && reweighedUnit && onQuantity && (
        <WeightSheet
          name={reweighed.name}
          unit={reweighedUnit}
          unitPrice={unitPrices[lines.indexOf(reweighed)]}
          quantity={reweighed.quantity}
          inStock={stockOf?.(reweighed)}
          currency={currency}
          decimals={decimals}
          money={money}
          onApply={(quantity) => {
            close();
            onQuantity(reweighed.key, quantity);
          }}
          onClose={close}
        />
      )}
      {modEditing && (
        <ModifierSheet
          line={modEditing}
          unitPrice={unitPrices[lines.indexOf(modEditing)]}
          currency={currency}
          decimals={decimals}
          onSave={(next) => onLineChange(modEditing.key, next)}
          onClose={close}
        />
      )}
      {unitsLine && units && onPicks && (
        <UnitsSheet line={unitsLine} units={units} onPicks={onPicks} onClose={close} />
      )}
      {panel?.kind === 'table-floor' && onSelectTable && onClearTable && (
        <TableFloorPanel
          selected={selectedTable}
          onSelect={onSelectTable}
          onClear={onClearTable}
          onClose={close}
        />
      )}
      {panel?.kind === 'split-check' && (
        <SplitCheckSheet
          items={splitCheckItems(lines, totals, taxRates, exempt === true)}
          currency={currency}
          pricesIncludeTax={pricesIncludeTax}
          onPayShare={onOpenPayShare}
          onClose={close}
        />
      )}
      {panel?.kind === 'cart-discount' && (
        <CartDiscountSheet
          discount={cartDiscount}
          left={totals ? (totals.discountable ?? totals.subtotal - totals.lineDiscounts) : 0}
          currency={currency}
          decimals={decimals}
          onApply={(next) => {
            onCartDiscount(next);
            close();
          }}
          onClose={close}
        />
      )}
      {panel?.kind === 'gift-card' && onAddGiftCard && (
        <GiftCardSaleSheet
          currency={currency}
          decimals={decimals}
          money={money}
          topUps={lines.flatMap((l) => (l.giftCard?.number ? [l.giftCard.number] : []))}
          online={online}
          onAdd={(line) => {
            onAddGiftCard(line);
            close();
          }}
          onClose={close}
        />
      )}
      {panel?.kind === 'booking' && onAddBooking && customerId && (
        <BookingChargeSheet
          customerId={customerId}
          inCart={new Set(lines.flatMap((l) => (l.appointmentId ? [l.appointmentId] : [])))}
          onAdd={(line) => {
            onAddBooking(line);
            close();
          }}
          onClose={close}
        />
      )}
      {panel?.kind === 'layaway' && session && (
        <LayawaySheet
          session={session}
          lines={lines}
          customerId={customerId}
          customerName={pricing.customerName}
          accepted={tenders.data}
          promotions={pricing.appliedPromotions.length > 0}
          problem={layawayProblem({ lines, customerId, cartDiscount, couponCode, exchangeCredit })}
          onClose={close}
          onDone={({ id, depositId }) =>
            onNewSale({ kind: 'orders', start: { document: 'order', id }, startPaid: depositId })
          }
        />
      )}
      {panel?.kind === 'z-report' && (
        <ShiftReportSheet session={panel.session} mode="z" currency={currency} onClose={close} />
      )}
      {panel?.kind === 'command-palette' && onResumeCart && onAddItem && (
        <PosCommandPalette
          open
          actions={paletteActions}
          carts={parkedCarts}
          currency={currency}
          onResumeCart={onResumeCart}
          onAddProduct={(product) => onAddItem({ product, variant: null })}
          onClose={close}
        />
      )}
      {panel?.kind === 'shortcuts' && <PosShortcutsDialog open onClose={close} />}
      {panel?.kind === 'price-check' && onAddItem && (
        <PriceCheckDialog
          open
          currency={currency}
          currentWarehouseId={pricing.warehouseId}
          onAddToCart={onAddItem}
          onClose={close}
        />
      )}
      {panel?.kind === 'custom-item' && onAddCustomLine && (
        <CustomItemDialog
          open
          currency={currency}
          defaultTaxRate={taxRates?.defaultRate ?? null}
          onAdd={onAddCustomLine}
          onClose={close}
        />
      )}
      {panel?.kind === 'customer-360' && onSelectCustomer && onReorderItems && (
        <Customer360Dialog
          open
          customerId={customerId}
          loyalty={loyalty}
          storeCreditBalance={storeCreditBalance}
          account={account}
          money={money}
          onSelectCustomer={onSelectCustomer}
          onReorderItems={onReorderItems}
          onClose={close}
        />
      )}
      {panel?.kind === 'tax-exempt' && session && onTaxExemptOverride && onClearTaxExempt && (
        <TaxExemptDialog
          open
          session={session}
          currentOverride={taxExemptOverride}
          currentTaxAmount={totals?.tax ?? 0}
          money={money}
          onApply={onTaxExemptOverride}
          onClear={onClearTaxExempt}
          onClose={close}
        />
      )}
      {panel?.kind === 'shift-sales' && session && (
        <RecentShiftSalesDrawer
          session={session}
          currency={currency}
          onStartReturn={onOpenReturn}
          onClose={close}
        />
      )}
      {panel?.kind === 'receipt' && (
        <ReceiptSheet saleId={panel.saleId} currency={currency} onClose={close} />
      )}
      {panel && isTillPanel(panel) && session && (
        <TillPanels
          panel={panel}
          session={session}
          currency={currency}
          accepted={tenders.data}
          online={online}
          lastSaleId={checkout.lastSaleId}
          onStartExchange={onStartExchange}
          onClose={close}
          onTillClosed={onTillClosed}
          onOfflineCount={onOfflineCount}
        />
      )}
    </PanelGuard>
  );
}
