import type { ErpRecord } from '@erp/kit/entity';
import type { CartDiscount, CartLine } from '../lib/cart';
import { splitCheckItems } from '../lib/splitCheck';
import type { useTillPricing } from '../lib/useTillPricing';
import { CartDiscountSheet, LineSheet } from './DiscountSheet';
import { BookingChargeSheet } from './BookingChargeSheet';
import { GiftCardSaleSheet } from './GiftCardSale';
import { ManagerApproval } from './ManagerApproval';
import { ModifierSheet } from './ModifierSheet';
import { PaymentSheet } from './PaymentSheet';
import type { ExchangeCreditSelection } from './ReturnSheet';
import { SplitCheckSheet } from './SplitCheckSheet';
import { TableFloorPanel, type SelectedTable } from './TableFloorPanel';
import { isTillPanel, PanelGuard, TillPanels, type TillPanel } from './TillPanels';
import type { useCheckout } from './useCheckout';

/** What covers the till: payment, a line or cart discount, hospitality sheets, or a drawer panel. */
export type SellPanel =
  | { readonly kind: 'pay'; readonly initialAmount?: string | undefined }
  | { readonly kind: 'line'; readonly key: string }
  | { readonly kind: 'modifiers'; readonly key: string }
  | { readonly kind: 'cart-discount' }
  | { readonly kind: 'gift-card' }
  | { readonly kind: 'booking' }
  | { readonly kind: 'table-floor' }
  | { readonly kind: 'split-check' }
  | TillPanel;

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
  exchangeCredit = null,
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
  onCartDiscount,
  online = true,
  giftCards = true,
  tips,
  onAddGiftCard,
  onAddBooking,
  onNewSale,
  onClose,
  onTillClosed,
  onOfflineCount,
}: {
  readonly panel: SellPanel | null;
  readonly session: ErpRecord | null;
  readonly lines: readonly CartLine[];
  readonly cartDiscount: CartDiscount | null;
  readonly customerId: string;
  readonly exchangeCredit?: ExchangeCreditSelection | null | undefined;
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
  readonly onNewSale: () => void;
  readonly onClose: () => void;
  readonly onTillClosed: () => void;
  readonly onOfflineCount: (count: number) => void;
}) {
  const {
    totals,
    units,
    currency,
    decimals,
    exempt,
    loyalty,
    storeCreditBalance,
    tenders,
    taxRates,
  } = pricing;
  const pricesIncludeTax = taxRates?.pricesIncludeTax === true;
  const { approval } = checkout;
  const editing = panel?.kind === 'line' ? lines.find((l) => l.key === panel.key) : undefined;
  const modEditing =
    panel?.kind === 'modifiers' ? lines.find((l) => l.key === panel.key) : undefined;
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
          currency={currency}
          decimals={decimals}
          hasCustomer={!!customerId}
          loyalty={loyalty}
          storeCreditBalance={storeCreditBalance}
          exchangeCredit={exchangeCredit}
          accepted={{ ...(tenders.data ?? { cash: true, card: true }), giftCard: giftCards }}
          tips={tips}
          initialAmount={panel.initialAmount}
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
                reason={cartDiscount?.reason}
                money={money}
                onApproved={approval.retry}
              />
            ) : null
          }
          onPay={(entries, summary, notes, tip) =>
            void checkout.complete(entries, summary, notes, tip)
          }
          onClose={close}
          onNewSale={onNewSale}
          unsettled={checkout.unsettled}
          onRetry={checkout.retryUnsettled}
        />
      )}
      {editing && (
        <LineSheet
          line={editing}
          unitPrice={units[lines.indexOf(editing)]}
          session={session}
          currency={currency}
          decimals={decimals}
          pricesIncludeTax={pricesIncludeTax}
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
      {modEditing && (
        <ModifierSheet
          line={modEditing}
          unitPrice={units[lines.indexOf(modEditing)]}
          currency={currency}
          decimals={decimals}
          onSave={(next) => onLineChange(modEditing.key, next)}
          onClose={close}
        />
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
      {panel && isTillPanel(panel) && session && (
        <TillPanels
          panel={panel}
          session={session}
          currency={currency}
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
