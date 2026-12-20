import { useEffect, useRef, useState } from 'react';
import {
  CalendarCheck,
  ChefHat,
  ChevronDown,
  Gift,
  Minus,
  PauseCircle,
  Percent,
  Plus,
  ShoppingCart,
  Sparkles,
  Tag,
  Trash2,
  User,
  UserPlus,
  X,
} from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, Field, focusRing, TextInput } from '@linearbits/sdk/ui';
import { countOf, formatQuantity } from '@erp/kit/format';
import { ErpSection } from '@erp/components/PageKit';
import { RefPicker } from '@erp/components/RefPicker';
import {
  discountBadge,
  itemsInCart,
  type CartDiscount,
  type CartLine,
  type CartTotals,
} from '../lib/cart';
import type { AppliedPromotionMatch } from '../lib/posApi';
import { POINTS_NOT_REDEEMABLE, pointsRedeemable } from '../lib/tender';
import { CustomerQuickCreateSheet } from './CustomerQuickCreateSheet';
import { GiftCardCartLine } from './GiftCardSale';
import type { TillLoyalty } from './PaymentSheet';

function TotalRow({
  label,
  value,
  strong = false,
}: {
  readonly label: string;
  readonly value: string;
  readonly strong?: boolean;
}) {
  return (
    <>
      <dt className={strong ? 'font-semibold text-ink' : 'text-ink3'}>{label}</dt>
      <dd className={cn('erp-num m-0 text-ink', strong && 'font-semibold')}>{value}</dd>
    </>
  );
}

/** The sale being rung up: customer, lines, discounts, totals, and the way to payment. */
export function CartPanel({
  lines,
  units,
  stockOf,
  totals,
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
  pricing,
  money,
  onCustomer,
  onCoupon,
  onClearExchange,
  onQuantity,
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
  readonly pricing: boolean;
  readonly money: (n: number) => string;
  readonly onCustomer: (id: string) => void;
  readonly onCoupon?: ((code: string) => void) | undefined;
  readonly onClearExchange?: (() => void) | undefined;
  readonly onQuantity: (key: string, quantity: number) => void;
  readonly onEditLine: (key: string) => void;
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
  readonly onPay: () => void;
}) {
  const [creatingCustomer, setCreatingCustomer] = useState(false);
  const [customerOpen, setCustomerOpen] = useState(false);
  const customerInput = useRef<HTMLInputElement>(null);
  const customerTrigger = useRef<HTMLButtonElement>(null);
  const focusAfterToggle = useRef(false);
  const [couponDraft, setCouponDraft] = useState(couponCode);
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
  const count = itemsInCart(lines);
  return (
    <ErpSection
      id="sale"
      title="Sale"
      icon={ShoppingCart}
      count={count > 0 ? count : undefined}
      collapsible={false}
      landmark
      padded
      className="min-h-0 lg:flex lg:flex-col"
      bodyClassName="lg:flex lg:min-h-0 lg:flex-1 lg:flex-col"
      actions={
        (lines.length > 0 || onGiftCard || onBooking) && (
          <div className="inline-flex items-center gap-0.5 rounded-lg border border-edge/70 bg-panel2/50 p-0.5">
            {onBooking && (
              <Btn
                size="xs"
                variant="quiet"
                icon={<CalendarCheck className="size-3" />}
                title="Charge one of this customer's bookings"
                onClick={onBooking}
              >
                Booking
              </Btn>
            )}
            {onGiftCard && (
              <Btn
                size="xs"
                variant="quiet"
                icon={<Gift className="size-3" />}
                disabled={!!giftCardBlocked}
                title={giftCardBlocked ?? 'Sell or top up a gift card'}
                onClick={onGiftCard}
              >
                Gift card
              </Btn>
            )}
            {lines.length > 0 && (
              <>
                <Btn
                  size="xs"
                  variant="quiet"
                  icon={<PauseCircle className="size-3" />}
                  aria-keyshortcuts="F4"
                  title="Park this cart (F4)"
                  onClick={onPark}
                >
                  Park
                </Btn>
                <Btn
                  size="xs"
                  variant="quiet"
                  icon={<Trash2 className="size-3" />}
                  onClick={onClear}
                >
                  Clear
                </Btn>
              </>
            )}
          </div>
        )
      }
    >
      <div className="flex flex-col gap-2 lg:min-h-0 lg:flex-1">
        {onGiftCard && giftCardBlocked && (
          <p className={cn(chromeText.xs, 'text-ink3')}>{giftCardBlocked}</p>
        )}
        {customerOpen || Boolean(customerId) ? (
          <Field label="Customer">
            <div className="flex items-center gap-1.5">
              <div className="min-w-0 flex-1">
                <RefPicker
                  entity="Customer"
                  name="customer_id"
                  value={customerId}
                  onChange={onCustomer}
                  inputRef={customerInput}
                  placeholder="Walk-in customer"
                />
              </div>
              <Btn
                size="sm"
                variant="quiet"
                icon={<UserPlus className="size-3.5" />}
                title="Create a new customer"
                aria-label="New customer"
                onClick={() => setCreatingCustomer(true)}
              >
                New
              </Btn>
              {!customerId && (
                <button
                  type="button"
                  onClick={toggleCustomerPicker}
                  aria-label="Collapse customer picker"
                  className={cn(
                    focusRing,
                    'grid size-7 shrink-0 place-items-center rounded text-ink3 hover:bg-panel2 hover:text-ink pointer-coarse:size-11',
                  )}
                >
                  <X aria-hidden="true" className="size-3.5" />
                </button>
              )}
            </div>
          </Field>
        ) : (
          <div className="flex items-center justify-between gap-1.5 rounded-lg border border-edge/70 bg-panel2/40 px-2.5 py-1">
            <button
              type="button"
              ref={customerTrigger}
              onClick={toggleCustomerPicker}
              aria-expanded={false}
              className={cn(
                chromeText.xs,
                focusRing,
                'inline-flex min-w-0 flex-1 items-center gap-1.5 rounded text-start font-medium text-ink2 hover:text-ink pointer-coarse:min-h-11',
              )}
            >
              <User aria-hidden="true" className="size-3.5 shrink-0 text-ink3" />
              <span className="truncate">Walk-in customer</span>
              <ChevronDown aria-hidden="true" className="ms-auto size-3 shrink-0 text-ink3" />
            </button>
            <Btn
              size="xs"
              variant="quiet"
              icon={<UserPlus className="size-3" />}
              title="Create a new customer"
              aria-label="New customer"
              onClick={() => setCreatingCustomer(true)}
            >
              New
            </Btn>
          </div>
        )}
        {(exempt || loyalty || storeCreditBalance > 0) && (
          <p className={cn(chromeText.xs, 'flex flex-wrap items-center gap-x-3 gap-y-1 text-ink3')}>
            {exempt && <span>Tax exempt: no tax is charged.</span>}
            {loyalty && (
              <span className="inline-flex items-center gap-1 text-[var(--eh-ink)]">
                <Sparkles aria-hidden="true" className="size-3" />
                {countOf(loyalty.points, 'point')}
                {loyalty.tier ? ` · ${loyalty.tier}` : ''}
                {loyalty.points > 0
                  ? pointsRedeemable(loyalty.rate)
                    ? ` · worth ${money(loyalty.points * loyalty.rate)}`
                    : ` · ${POINTS_NOT_REDEEMABLE}`
                  : ''}
              </span>
            )}
            {storeCreditBalance > 0 && (
              <span className="rounded bg-[var(--eh-soft)] px-1.5 py-0.5 font-medium text-[var(--eh-ink)] tabular-nums">
                Credit {money(storeCreditBalance)}
              </span>
            )}
          </p>
        )}
        {exchangeCredit && (
          <div
            className={cn(
              chromeText.xs,
              'flex items-center justify-between gap-2 rounded-lg border border-edge bg-well px-2.5 py-1.5 text-ink',
            )}
          >
            <span>
              Exchange credit from <strong>{exchangeCredit.returnNumber}</strong>:{' '}
              <strong className="erp-num">{money(exchangeCredit.amount)}</strong>
            </span>
            {onClearExchange && (
              <Btn
                size="xs"
                variant="quiet"
                icon={<X className="size-3" />}
                aria-label="Remove exchange credit"
                onClick={onClearExchange}
              />
            )}
          </div>
        )}
        {lines.length === 0 ? (
          <EmptyState
            className="py-4"
            illustration="empty-table"
            title="The cart is empty"
            hint="Scan an item, tap a quick key, or search for a product."
          />
        ) : (
          <ul
            aria-label="Cart"
            className="flex flex-col divide-y divide-edge lg:min-h-0 lg:flex-1 lg:overflow-y-auto lg:overscroll-contain"
          >
            {lines.map((line, i) => {
              const t = totals?.lines[i];
              if (line.giftCard) {
                return (
                  <GiftCardCartLine
                    key={line.key}
                    line={line}
                    amount={t?.gross ?? line.giftCard.amount}
                    money={money}
                    onRemove={() => onQuantity(line.key, 0)}
                  />
                );
              }
              const badge = discountBadge(line.discount, money);
              const inStock = stockOf?.(line);
              return (
                <li key={line.key} className="flex items-center gap-2 py-1.5">
                  <button
                    type="button"
                    onClick={() => onEditLine(line.key)}
                    title="Change the quantity, discount, or note"
                    className={cn(focusRing, 'min-w-0 flex-1 rounded text-start')}
                  >
                    <span className={cn(chromeText.sm, 'block truncate text-ink hover:underline')}>
                      {line.name}
                    </span>
                    <span
                      className={cn(
                        chromeText.xs,
                        'flex flex-wrap items-center gap-x-1.5 text-ink3 tabular-nums',
                      )}
                    >
                      {units[i] !== undefined ? `${money(units[i])} each` : 'Pricing…'}
                      {badge && (
                        <span className="rounded bg-[var(--eh-soft)] px-1 font-medium text-[var(--eh-ink)]">
                          {badge}
                        </span>
                      )}
                      {inStock !== undefined && line.quantity > inStock && (
                        <span className="font-medium text-warn">
                          {inStock > 0
                            ? `Only ${formatQuantity(inStock)} in stock`
                            : 'Out of stock'}
                        </span>
                      )}
                      {line.course && (
                        <span className="rounded bg-well px-1 uppercase text-ink2">
                          {line.course}
                          {line.seatNumber ? ` · S${line.seatNumber}` : ''}
                        </span>
                      )}
                      {line.modifiers && line.modifiers.length > 0 && (
                        <span className="truncate text-[var(--eh-ink)]">
                          + {line.modifiers.map((m) => m.name).join(', ')}
                        </span>
                      )}
                      {(line.kitchenNotes || line.note) && (
                        <span className="truncate italic">{line.kitchenNotes || line.note}</span>
                      )}
                    </span>
                  </button>
                  {hospitalityMode && onEditModifiers && (
                    <Btn
                      size="xs"
                      variant="quiet"
                      aria-label={`Modifiers for ${line.name}`}
                      title="Course, seat & kitchen modifiers"
                      icon={<ChefHat className="size-3" />}
                      onClick={() => onEditModifiers(line.key)}
                    />
                  )}
                  <span className="flex items-center gap-1">
                    <Btn
                      size="xs"
                      variant="quiet"
                      aria-label={`One less ${line.name}`}
                      icon={<Minus className="size-3" />}
                      onClick={() => onQuantity(line.key, line.quantity - 1)}
                    />
                    <span className={cn(chromeText.sm, 'w-7 text-center tabular-nums text-ink')}>
                      {formatQuantity(line.quantity)}
                    </span>
                    <Btn
                      size="xs"
                      variant="quiet"
                      aria-label={`One more ${line.name}`}
                      icon={<Plus className="size-3" />}
                      onClick={() => onQuantity(line.key, line.quantity + 1)}
                    />
                  </span>
                  <span className={cn(chromeText.sm, 'erp-num w-20 text-ink')}>
                    {t ? (
                      t.lineDiscount > 0 ? (
                        <>
                          <s className="block text-ink3">{money(t.gross)}</s>
                          {money(t.gross - t.lineDiscount)}
                        </>
                      ) : (
                        money(t.gross)
                      )
                    ) : (
                      '—'
                    )}
                  </span>
                </li>
              );
            })}
          </ul>
        )}
        {problem && lines.length > 0 && (
          <p role="alert" className={cn(chromeText.sm, 'text-bad')}>
            {problem}
          </p>
        )}
        {lines.length > 0 && (
          <>
            <div className="flex flex-wrap items-center justify-between gap-2">
              <button
                type="button"
                onClick={onCartDiscount}
                className={cn(
                  chromeText.xs,
                  focusRing,
                  'inline-flex min-h-8 items-center gap-1.5 rounded px-1 py-0.5 font-medium text-[var(--eh-ink)] hover:underline',
                )}
              >
                <Percent aria-hidden="true" className="size-3" />
                {cartDiscount
                  ? `Cart discount ${discountBadge(cartDiscount, money)} · ${cartDiscount.reason}`
                  : 'Add a cart discount'}
              </button>
              {onCoupon && (
                <form
                  onSubmit={(e) => {
                    e.preventDefault();
                    onCoupon(couponDraft.trim());
                  }}
                  className="flex items-center gap-1"
                >
                  <Tag aria-hidden="true" className="size-3 text-ink3" />
                  <TextInput
                    value={couponDraft}
                    onChange={(e) => setCouponDraft(e.target.value)}
                    placeholder="Coupon code"
                    aria-label="Coupon code"
                    className="h-7 w-28 text-xs"
                  />
                  <Btn size="xs" variant="quiet" type="submit">
                    Apply
                  </Btn>
                  {couponCode && (
                    <Btn
                      size="xs"
                      variant="quiet"
                      aria-label="Clear coupon"
                      icon={<X className="size-3" />}
                      onClick={() => {
                        setCouponDraft('');
                        onCoupon('');
                      }}
                    />
                  )}
                </form>
              )}
            </div>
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
                    <Tag aria-hidden="true" className="size-3" />
                    {p.promotion_name || p.coupon_code || 'Promo'} (−{money(p.discount)})
                  </span>
                ))}
              </div>
            )}
            {promoProblem && (
              <p role="alert" className={cn(chromeText.xs, 'text-warn')}>
                {promoProblem}
              </p>
            )}
            <dl
              className={cn(
                chromeText.sm,
                'grid grid-cols-[1fr_auto] gap-x-4 gap-y-1 border-t border-edge pt-3',
              )}
            >
              <TotalRow label="Subtotal" value={totals ? money(totals.subtotal) : '—'} />
              {totals && totals.lineDiscounts + totals.cartDiscount > 0 && (
                <TotalRow
                  label="Discounts"
                  value={`−${money(totals.lineDiscounts + totals.cartDiscount)}`}
                />
              )}
              {totals && (totals.promoDiscount ?? 0) > 0 && (
                <TotalRow label="Promotions" value={`−${money(totals.promoDiscount ?? 0)}`} />
              )}
              <TotalRow
                label={pricesIncludeTax ? 'Tax included' : 'Tax'}
                value={totals ? money(totals.tax) : '—'}
              />
              <TotalRow label="Total" value={totals ? money(totals.total) : '—'} strong />
            </dl>
          </>
        )}
        <Btn
          variant="primary"
          disabled={!totals || pricing || lines.length === 0}
          aria-busy={pricing}
          className="min-h-10 justify-center"
          aria-keyshortcuts="F9"
          title="Take payment (F9)"
          onClick={onPay}
        >
          {totals ? `Take payment · ${money(totals.total)}` : 'Take payment'}
        </Btn>
      </div>
      {creatingCustomer && (
        <CustomerQuickCreateSheet
          onClose={() => setCreatingCustomer(false)}
          onCreated={onCustomer}
        />
      )}
    </ErpSection>
  );
}
