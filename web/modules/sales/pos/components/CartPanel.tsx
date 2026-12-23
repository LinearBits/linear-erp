import { useEffect, useRef, useState } from 'react';
import {
  CalendarCheckIcon,
  GiftIcon,
  PauseCircleIcon,
  PercentIcon,
  TagIcon,
  Trash2Icon,
  XIcon,
} from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, TextInput } from '@linearbits/sdk/ui';
import type { CartDiscount, CartLine, CartTotals } from '../lib/cart';
import type { PriceEstimate } from '../lib/useTillPricing';
import type { PadKey } from '../lib/keypad';
import type { AppliedPromotionMatch } from '../lib/posApi';
import { CartCustomerHeader, CartTotalsSummary, OrderAction } from './CartPanelParts';
import { CustomerQuickCreateSheet } from './CustomerQuickCreateSheet';
import { GiftCardCartLine } from './GiftCardSale';
import { OrderLine, type LineEdit } from './OrderLine';
import { OrderPay, type PayWith } from './OrderPay';
import type { TillLoyalty } from './PaymentSheet';

const BOTH = { cash: true, card: true } as const;

/**
 * The order being rung up: customer, lines, discounts, and totals, then the
 * number pad and the ways to pay. The parts below the lines never move, so the
 * pay buttons are always under the same finger.
 */
export function CartPanel({
  lines,
  units,
  stockOf,
  totals,
  estimate = null,
  cartDiscount,
  customerId,
  exempt,
  loyalty,
  storeCreditBalance = 0,
  appliedPromotions = [],
  couponCode = '',
  promoProblem = null,
  exchangeCredit = null,
  hospitalityMode = false,
  pricesIncludeTax,
  problem,
  offlinePrices = false,
  pricing,
  payWaiting = false,
  accepted = BOTH,
  money,
  selectedKey = null,
  typing = null,
  keypad = null,
  onSelect,
  onCustomer,
  onCoupon,
  onClearExchange,
  onQuantity,
  onRemoveLine,
  onMeasure,
  onEditLine,
  onEditModifiers,
  onCartDiscount,
  onGiftCard,
  onBooking,
  giftCardBlocked = null,
  onPark,
  onClear,
  onPay,
}: {
  readonly lines: readonly CartLine[];
  readonly units: readonly number[];
  /** What the till's warehouse holds of a line's item; undefined when stock is not kept for it. */
  readonly stockOf?: ((line: CartLine) => number | undefined) | undefined;
  readonly totals: CartTotals | null;
  /** The figures at the last known prices while `totals` is still being worked out. */
  readonly estimate?: PriceEstimate | null | undefined;
  readonly cartDiscount: CartDiscount | null;
  readonly customerId: string;
  readonly exempt: boolean;
  readonly loyalty: TillLoyalty | null;
  readonly storeCreditBalance?: number | undefined;
  readonly appliedPromotions?: readonly AppliedPromotionMatch[] | undefined;
  readonly couponCode?: string | undefined;
  readonly promoProblem?: string | null | undefined;
  readonly exchangeCredit?:
    | {
        readonly amount: number;
        readonly returnNumber: string;
      }
    | null
    | undefined;
  readonly hospitalityMode?: boolean | undefined;
  readonly pricesIncludeTax: boolean;
  readonly problem: string | null;
  /** The server is out of reach: the prices are the last ones this till saw. */
  readonly offlinePrices?: boolean | undefined;
  readonly pricing: boolean;
  /** A pay button was pressed while the prices were loading: payment opens once they are in. */
  readonly payWaiting?: boolean | undefined;
  /** The quick ways to pay this register takes. */
  readonly accepted?: { readonly cash: boolean; readonly card: boolean } | undefined;
  readonly money: (n: number) => string;
  /** The line the number pad acts on. */
  readonly selectedKey?: string | null | undefined;
  /** A half-typed quantity of the selected line. */
  readonly typing?: string | null | undefined;
  /** The number pad; null when hidden. */
  readonly keypad?:
    | {
        readonly enabled: boolean;
        readonly decimals: boolean;
        readonly press: (key: PadKey) => void;
      }
    | null
    | undefined;
  readonly onSelect?: ((key: string) => void) | undefined;
  readonly onCustomer: (id: string) => void;
  readonly onCoupon?: ((code: string) => void) | undefined;
  readonly onClearExchange?: (() => void) | undefined;
  readonly onQuantity: (key: string, quantity: number) => void;
  /** Takes a line off; without it the quantity goes to zero. */
  readonly onRemoveLine?: ((key: string) => void) | undefined;
  /** Asks for the weight of a line sold by weight. */
  readonly onMeasure?: ((key: string) => void) | undefined;
  readonly onEditLine: (key: string, what?: LineEdit) => void;
  readonly onEditModifiers?: ((key: string) => void) | undefined;
  readonly onCartDiscount: () => void;
  /** Sell or top up a gift card; absent when the shop does not sell them. */
  readonly onGiftCard?: (() => void) | undefined;
  /** Opens the customer's bookings to charge one; undefined without a customer or bookings. */
  readonly onBooking?: (() => void) | undefined;
  /** Why gift cards cannot be sold right now (the till is offline). */
  readonly giftCardBlocked?: string | null | undefined;
  readonly onPark: () => void;
  readonly onClear: () => void;
  readonly onPay: (method?: PayWith) => void;
}) {
  const [creatingCustomer, setCreatingCustomer] = useState(false);
  const [customerOpen, setCustomerOpen] = useState(false);
  const customerInput = useRef<HTMLInputElement>(null);
  const customerTrigger = useRef<HTMLButtonElement>(null);
  const focusAfterToggle = useRef(false);
  const [couponDraft, setCouponDraft] = useState(couponCode);
  const [couponOpen, setCouponOpen] = useState(false);
  useEffect(() => {
    if (!focusAfterToggle.current) return;
    focusAfterToggle.current = false;
    const control = customerOpen ? customerInput.current : customerTrigger.current;
    control?.focus();
  }, [customerOpen]);

  function toggleCustomerPicker() {
    focusAfterToggle.current = true;
    setCustomerOpen((open) => !open);
  }

  // The code on the sale changes outside this box too: a scan, a resumed cart, the next shopper.
  const [couponShown, setCouponShown] = useState(couponCode);
  if (couponShown !== couponCode) {
    setCouponShown(couponCode);
    setCouponDraft(couponCode);
  }
  const empty = lines.length === 0;
  // While a changed order is priced again it shows what it should come to at the last known
  // prices, or failing that its last figures, dimmed: never charged, and never blank.
  const settled = estimate ? null : totals;
  const [last, setLast] = useState<{
    readonly totals: CartTotals;
    readonly lines: ReadonlyMap<string, CartTotals['lines'][number]>;
  } | null>(null);
  if (empty) {
    if (last) setLast(null);
    if (couponOpen) setCouponOpen(false);
  } else if (settled && last?.totals !== settled) {
    const byLine = new Map<string, CartTotals['lines'][number]>();
    lines.forEach((line, i) => {
      const at = settled.lines[i];
      if (at) byLine.set(`${line.key}x${line.quantity}`, at);
    });
    setLast({ totals: settled, lines: byLine });
  }
  const shown = settled ?? estimate?.totals ?? (pricing ? (last?.totals ?? null) : null);
  const updating = !empty && pricing;
  const showCoupon = !!onCoupon && !empty && (couponOpen || !!couponCode || !!promoProblem);
  const selected = lines.find((line) => line.key === selectedKey);

  return (
    <section aria-label="Sale" className="flex min-h-0 flex-1 flex-col">
      <CartCustomerHeader
        customerOpen={customerOpen}
        customerId={customerId}
        customerInput={customerInput}
        customerTrigger={customerTrigger}
        exempt={exempt}
        loyalty={loyalty}
        storeCreditBalance={storeCreditBalance}
        exchangeCredit={exchangeCredit}
        money={money}
        onCustomer={onCustomer}
        onTogglePicker={toggleCustomerPicker}
        onNewCustomer={() => setCreatingCustomer(true)}
        onClearExchange={onClearExchange}
      />
      {empty ? (
        <div className="grid min-h-0 flex-1 place-items-center overflow-y-auto p-3">
          <EmptyState
            className="py-4"
            illustration="empty-table"
            title="The cart is empty"
            hint="Tap a product, scan its barcode, or search for it."
          />
        </div>
      ) : (
        <ul
          aria-label="Cart"
          className="m-0 min-h-24 flex-1 list-none overflow-y-auto overscroll-contain p-0"
        >
          {lines.map((line, i) => {
            const amount =
              settled?.lines[i] ??
              estimate?.totals?.lines[i] ??
              (pricing ? last?.lines.get(`${line.key}x${line.quantity}`) : undefined);
            const remove = () => (onRemoveLine ? onRemoveLine(line.key) : onQuantity(line.key, 0));
            if (line.giftCard) {
              return (
                <GiftCardCartLine
                  key={line.key}
                  line={line}
                  amount={amount?.gross ?? line.giftCard.amount}
                  money={money}
                  onRemove={remove}
                />
              );
            }
            return (
              <OrderLine
                key={line.key}
                line={line}
                unitPrice={units[i] ?? estimate?.units[i]}
                amount={amount}
                inStock={stockOf?.(line)}
                selected={line.key === selectedKey}
                typing={line.key === selectedKey ? typing : null}
                hospitality={hospitalityMode}
                money={money}
                onSelect={() => (onSelect ? onSelect(line.key) : onEditLine(line.key))}
                onQuantity={(quantity) => onQuantity(line.key, quantity)}
                onRemove={remove}
                onMeasure={onMeasure ? () => onMeasure(line.key) : undefined}
                onEdit={(what) => onEditLine(line.key, what)}
                onModifiers={onEditModifiers ? () => onEditModifiers(line.key) : undefined}
              />
            );
          })}
        </ul>
      )}
      <div className="flex shrink-0 flex-col gap-2 border-t border-edge p-3">
        {problem && !empty && (
          <p role="alert" className={cn(chromeText.sm, 'm-0 text-bad')}>
            {problem}
          </p>
        )}
        {offlinePrices && !problem && !empty && (
          <p role="status" className={cn(chromeText.sm, 'm-0 text-warn')}>
            No connection: using the last known prices. The sale syncs when you are back online.
          </p>
        )}
        {onGiftCard && giftCardBlocked && (
          <p className={cn(chromeText.xs, 'm-0 text-ink3')}>{giftCardBlocked}</p>
        )}
        <div role="group" aria-label="Order actions" className="flex gap-1.5">
          <OrderAction
            label="Discount"
            icon={<PercentIcon aria-hidden="true" className="size-4" />}
            title="Discount the whole order"
            active={cartDiscount ? true : undefined}
            disabled={empty}
            onClick={onCartDiscount}
          />
          {onCoupon && (
            <OrderAction
              label="Coupon"
              icon={<TagIcon aria-hidden="true" className="size-4" />}
              active={couponCode ? true : undefined}
              disabled={empty}
              onClick={() => setCouponOpen((open) => !open)}
            />
          )}
          {onGiftCard && (
            <OrderAction
              label="Gift card"
              icon={<GiftIcon aria-hidden="true" className="size-4" />}
              title={giftCardBlocked ?? 'Sell or top up a gift card'}
              disabled={!!giftCardBlocked}
              onClick={onGiftCard}
            />
          )}
          {onBooking && (
            <OrderAction
              label="Booking"
              icon={<CalendarCheckIcon aria-hidden="true" className="size-4" />}
              title="Charge one of this customer's bookings"
              onClick={onBooking}
            />
          )}
          <OrderAction
            label="Park"
            icon={<PauseCircleIcon aria-hidden="true" className="size-4" />}
            title="Park this order and serve the next shopper (F4)"
            shortcut="F4"
            disabled={empty}
            onClick={onPark}
          />
          <OrderAction
            label="Clear"
            icon={<Trash2Icon aria-hidden="true" className="size-4" />}
            disabled={empty}
            onClick={onClear}
          />
        </div>
        {showCoupon && (
          <form
            onSubmit={(e) => {
              e.preventDefault();
              onCoupon(couponDraft.trim());
            }}
            className="flex items-center gap-1.5"
          >
            <TextInput
              value={couponDraft}
              onChange={(e) => setCouponDraft(e.target.value)}
              placeholder="Coupon code"
              aria-label="Coupon code"
              autoComplete="off"
              autoFocus={couponOpen && !couponCode}
              className="min-w-0 flex-1"
            />
            <Btn type="submit">Apply</Btn>
            {couponCode && (
              <Btn
                variant="quiet"
                aria-label="Clear coupon"
                icon={<XIcon className="size-3.5" />}
                onClick={() => {
                  setCouponDraft('');
                  setCouponOpen(false);
                  onCoupon('');
                }}
              />
            )}
          </form>
        )}
        {appliedPromotions.length > 0 && (
          <div className="flex flex-wrap gap-1.5">
            {appliedPromotions.map((p) => (
              <span
                key={`${p.promotion_id}:${p.coupon_code ?? ''}`}
                className={cn(
                  chromeText.xs,
                  'inline-flex items-center gap-1 rounded bg-[var(--eh-soft)] px-2 py-0.5 font-medium text-[var(--eh-ink)]',
                )}
              >
                <TagIcon aria-hidden="true" className="size-3" />
                {p.promotion_name || p.coupon_code || 'Promo'} (−{money(p.discount)})
              </span>
            ))}
          </div>
        )}
        {promoProblem && !empty && (
          <p role="alert" className={cn(chromeText.xs, 'm-0 text-warn')}>
            {promoProblem}
          </p>
        )}
        {!empty && (
          <CartTotalsSummary
            shown={shown}
            settled={settled}
            updating={updating}
            cartDiscount={cartDiscount}
            pricesIncludeTax={pricesIncludeTax}
            money={money}
          />
        )}
        <OrderPay
          total={
            !shown || empty
              ? ''
              : exchangeCredit && exchangeCredit.amount >= shown.total
                ? 'Paid by exchange'
                : money(shown.total - (exchangeCredit?.amount ?? 0))
          }
          accepted={accepted}
          updating={updating}
          disabled={empty || (!totals && !pricing)}
          waiting={payWaiting}
          keypad={keypad ? { ...keypad, line: selected?.name ?? '' } : null}
          onPay={onPay}
        />
      </div>
      {creatingCustomer && (
        <CustomerQuickCreateSheet
          onClose={() => setCreatingCustomer(false)}
          onCreated={onCustomer}
        />
      )}
    </section>
  );
}
