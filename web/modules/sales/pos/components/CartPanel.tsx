import { useState, type ComponentProps, type ReactNode } from 'react';
import {
  CalendarCheckIcon,
  GiftIcon,
  PackageCheckIcon,
  PauseCircleIcon,
  PercentIcon,
  PlusCircleIcon,
  ShieldCheckIcon,
  StickyNoteIcon,
  TagIcon,
  Trash2Icon,
  XIcon,
} from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, TextInput } from '@linearbits/sdk/ui';
import type { CartDiscount, CartLine, CartTotals, TaxExemptOverride } from '../lib/cart';
import type { PriceEstimate } from '../lib/useTillPricing';
import type { PadKey } from '../lib/keypad';
import type { AppliedPromotionMatch } from '../lib/posApi';
import { CartCustomerBar } from './CartCustomerBar';
import { CustomerQuickCreateSheet } from './CustomerQuickCreateSheet';
import { GiftCardCartLine } from './GiftCardSale';
import { OrderAction } from './OrderAction';
import { OrderFigures } from './OrderFigures';
import { OrderLine, type LineEdit } from './OrderLine';
import { OrderPay, type PayWith } from './OrderPay';
import type { TillLoyalty } from './PaymentSheet';

const BOTH = { cash: true, card: true } as const;

/**
 * Compact Precision Retail Cockpit cart pane: 1-line customer/loyalty strip,
 * spacious scrollable order lines with inline quick-edit, tight horizontal
 * action bar (+ Custom, Discount, Coupon, Tax-exempt, Note, Park, Clear),
 * totals, and Fast Exact Cash + Pay bar with collapsible keypad.
 */
export function CartPanel({
  lines,
  units,
  stockOf,
  totals,
  estimate = null,
  cartDiscount,
  customerId,
  customerName,
  customerBalance = 0,
  exempt,
  taxExemptOverride = null,
  orderNote = '',
  loyalty,
  storeCreditBalance = 0,
  appliedPromotions = [],
  couponCode = '',
  promoProblem = null,
  exchangeCredit = null,
  prepaid = 0,
  hospitalityMode = false,
  pricesIncludeTax,
  problem,
  offlinePrices = false,
  pricing,
  payWaiting = false,
  fastCashEligible = false,
  fastCashBusy = false,
  accepted = BOTH,
  money,
  selectedKey = null,
  typing = null,
  keypad = null,
  onSelect,
  onCustomer,
  onInspectCustomer,
  onCoupon,
  onOrderNote,
  onTaxExempt,
  onClearTaxExempt,
  onClearExchange,
  onQuantity,
  onRemoveLine,
  onDuplicateLine,
  onSwapVariant,
  onMeasure,
  onEditLine,
  onEditModifiers,
  trackingOf,
  onAddCustomItem,
  onCartDiscount,
  onGiftCard,
  onBooking,
  onSetAside,
  giftCardBlocked = null,
  soldBy,
  onPark,
  onClear,
  onFastCash,
  onToggleKeypad,
  onPay,
}: {
  readonly lines: readonly CartLine[];
  readonly units: readonly number[];
  readonly stockOf?: ((line: CartLine) => number | undefined) | undefined;
  readonly totals: CartTotals | null;
  readonly estimate?: PriceEstimate | null | undefined;
  readonly cartDiscount: CartDiscount | null;
  readonly customerId: string;
  readonly customerName?: string | undefined;
  readonly customerBalance?: number | undefined;
  readonly exempt: boolean;
  readonly taxExemptOverride?: TaxExemptOverride | null | undefined;
  readonly orderNote?: string | undefined;
  readonly loyalty: TillLoyalty | null;
  readonly storeCreditBalance?: number | undefined;
  readonly appliedPromotions?: readonly AppliedPromotionMatch[] | undefined;
  readonly couponCode?: string | undefined;
  readonly promoProblem?: string | null | undefined;
  readonly exchangeCredit?:
    | { readonly amount: number; readonly returnNumber: string }
    | null
    | undefined;
  readonly prepaid?: number | undefined;
  readonly hospitalityMode?: boolean | undefined;
  readonly pricesIncludeTax: boolean;
  readonly problem: string | null;
  readonly offlinePrices?: boolean | undefined;
  readonly pricing: boolean;
  readonly payWaiting?: boolean | undefined;
  readonly fastCashEligible?: boolean | undefined;
  readonly fastCashBusy?: boolean | undefined;
  readonly accepted?: { readonly cash: boolean; readonly card: boolean } | undefined;
  readonly money: (n: number) => string;
  readonly selectedKey?: string | null | undefined;
  readonly typing?: string | null | undefined;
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
  readonly onInspectCustomer?: (() => void) | undefined;
  readonly onCoupon?: ((code: string) => void) | undefined;
  readonly onOrderNote?: ((note: string) => void) | undefined;
  readonly onTaxExempt?: (() => void) | undefined;
  readonly onClearTaxExempt?: (() => void) | undefined;
  readonly onClearExchange?: (() => void) | undefined;
  readonly onQuantity: (key: string, quantity: number) => void;
  readonly onRemoveLine?: ((key: string) => void) | undefined;
  readonly onDuplicateLine?: ((key: string) => void) | undefined;
  readonly onSwapVariant?: ((key: string) => void) | undefined;
  readonly onMeasure?: ((key: string) => void) | undefined;
  readonly onEditLine: (key: string, what?: LineEdit) => void;
  readonly onEditModifiers?: ((key: string) => void) | undefined;
  readonly trackingOf?:
    | ((line: CartLine) => ComponentProps<typeof OrderLine>['tracking'])
    | undefined;
  readonly onAddCustomItem?: (() => void) | undefined;
  readonly onCartDiscount: () => void;
  readonly onGiftCard?: (() => void) | undefined;
  readonly onBooking?: (() => void) | undefined;
  readonly onSetAside?: (() => void) | undefined;
  readonly giftCardBlocked?: string | null | undefined;
  readonly soldBy?: ReactNode;
  readonly onPark: () => void;
  readonly onClear: () => void;
  readonly onFastCash?: (() => void) | undefined;
  readonly onToggleKeypad?: (() => void) | undefined;
  readonly onPay: (method?: PayWith) => void;
}) {
  const [creatingCustomer, setCreatingCustomer] = useState(false);
  const [couponDraft, setCouponDraft] = useState(couponCode);
  const [couponOpen, setCouponOpen] = useState(false);
  const [noteOpen, setNoteOpen] = useState(false);

  const [couponShown, setCouponShown] = useState(couponCode);
  if (couponShown !== couponCode) {
    setCouponShown(couponCode);
    setCouponDraft(couponCode);
  }
  const empty = lines.length === 0;
  const settled = estimate ? null : totals;
  const [last, setLast] = useState<{
    readonly totals: CartTotals;
    readonly lines: ReadonlyMap<string, CartTotals['lines'][number]>;
  } | null>(null);
  if (empty) {
    if (last) setLast(null);
    if (couponOpen) setCouponOpen(false);
    if (noteOpen) setNoteOpen(false);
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
  const showOrderNote = !!onOrderNote && !empty && (noteOpen || Boolean(orderNote.trim()));
  const selected = lines.find((line) => line.key === selectedKey);

  return (
    <section aria-label="Sale" className="flex min-h-0 flex-1 flex-col">
      <CartCustomerBar
        customerId={customerId}
        customerName={customerName}
        customerBalance={customerBalance}
        exempt={exempt}
        taxExemptOverride={taxExemptOverride}
        loyalty={loyalty}
        storeCreditBalance={storeCreditBalance}
        exchangeCredit={exchangeCredit}
        soldBy={soldBy}
        money={money}
        onCustomer={onCustomer}
        onNewCustomer={() => setCreatingCustomer(true)}
        onInspectCustomer={onInspectCustomer}
        onClearTaxExempt={onClearTaxExempt}
        onClearExchange={onClearExchange}
      />
      {empty ? (
        <div className="grid min-h-0 flex-1 place-items-center overflow-y-auto p-3">
          <EmptyState
            className="py-4"
            illustration="empty-table"
            title="The cart is empty"
            hint="Tap a product, scan its barcode, or search for it."
            action={
              onAddCustomItem ? (
                <Btn
                  size="xs"
                  variant="ghost"
                  icon={<PlusCircleIcon className="size-3.5" />}
                  onClick={onAddCustomItem}
                >
                  Add custom item
                </Btn>
              ) : undefined
            }
          />
        </div>
      ) : (
        <ul
          aria-label="Cart"
          className="pos-scroll m-0 min-h-24 flex-1 list-none overflow-y-auto overscroll-contain p-0"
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
                onDuplicate={onDuplicateLine ? () => onDuplicateLine(line.key) : undefined}
                onSwapVariant={
                  line.variantId && onSwapVariant ? () => onSwapVariant(line.key) : undefined
                }
                onMeasure={onMeasure ? () => onMeasure(line.key) : undefined}
                onEdit={(what) => onEditLine(line.key, what)}
                onModifiers={onEditModifiers ? () => onEditModifiers(line.key) : undefined}
                tracking={line.tracks ? trackingOf?.(line) : undefined}
              />
            );
          })}
        </ul>
      )}
      <div className="pos-elev-dock flex shrink-0 flex-col gap-2 border-t border-edge bg-panel/75 px-2.5 py-2.5">
        {problem && !empty && (
          <p role="alert" className={cn(chromeText.xs, 'm-0 text-bad')}>
            {problem}
          </p>
        )}
        {offlinePrices && !problem && !empty && (
          <p role="status" className={cn(chromeText.xs, 'm-0 text-warn')}>
            No connection: using last known prices. Sale syncs once back online.
          </p>
        )}
        {onGiftCard && giftCardBlocked && (
          <p className={cn(chromeText.xs, 'm-0 text-ink3')}>{giftCardBlocked}</p>
        )}
        <div role="group" aria-label="Order actions" className="flex flex-wrap gap-1">
          {onAddCustomItem && (
            <OrderAction
              label="Custom"
              icon={<PlusCircleIcon aria-hidden="true" className="size-3.5" />}
              title="Add an open-price custom item or misc fee"
              onClick={onAddCustomItem}
            />
          )}
          <OrderAction
            label="Discount"
            icon={<PercentIcon aria-hidden="true" className="size-3.5" />}
            title="Discount the whole order (F5)"
            shortcut="F5"
            active={cartDiscount ? true : undefined}
            disabled={empty}
            onClick={onCartDiscount}
          />
          {onCoupon && (
            <OrderAction
              label="Coupon"
              icon={<TagIcon aria-hidden="true" className="size-3.5" />}
              active={couponCode ? true : undefined}
              disabled={empty}
              onClick={() => setCouponOpen((open) => !open)}
            />
          )}
          {onTaxExempt && (
            <OrderAction
              label="Tax exempt"
              icon={<ShieldCheckIcon aria-hidden="true" className="size-3.5" />}
              title="Override order tax exemption (manager PIN required)"
              active={taxExemptOverride ? true : undefined}
              disabled={empty}
              onClick={onTaxExempt}
            />
          )}
          {onOrderNote && (
            <OrderAction
              label="Note"
              icon={<StickyNoteIcon aria-hidden="true" className="size-3.5" />}
              title="Add a note on this sale"
              active={orderNote.trim() ? true : undefined}
              disabled={empty}
              onClick={() => setNoteOpen((open) => !open)}
            />
          )}
          {onGiftCard && (
            <OrderAction
              label="Gift card"
              icon={<GiftIcon aria-hidden="true" className="size-3.5" />}
              title={giftCardBlocked ?? 'Sell or top up a gift card'}
              disabled={!!giftCardBlocked}
              onClick={onGiftCard}
            />
          )}
          {onBooking && (
            <OrderAction
              label="Booking"
              icon={<CalendarCheckIcon aria-hidden="true" className="size-3.5" />}
              title="Charge one of this customer's bookings"
              onClick={onBooking}
            />
          )}
          {onSetAside && (
            <OrderAction
              label="Set aside"
              icon={<PackageCheckIcon aria-hidden="true" className="size-3.5" />}
              title="Hold these goods for a customer who pays for them in parts"
              disabled={empty}
              onClick={onSetAside}
            />
          )}
          <OrderAction
            label="Park"
            icon={<PauseCircleIcon aria-hidden="true" className="size-3.5" />}
            title="Park this order and serve the next shopper (F4)"
            shortcut="F4"
            disabled={empty}
            onClick={onPark}
          />
          <OrderAction
            label="Clear"
            icon={<Trash2Icon aria-hidden="true" className="size-3.5" />}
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
              className="h-8 min-w-0 flex-1 text-xs"
            />
            <Btn size="xs" type="submit">
              Apply
            </Btn>
            {couponCode && (
              <Btn
                size="xs"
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
        {showOrderNote && (
          <div className="flex items-center gap-1.5">
            <TextInput
              value={orderNote}
              onChange={(e) => onOrderNote(e.target.value)}
              placeholder="Order note (printed on receipt)…"
              aria-label="Order note"
              autoComplete="off"
              autoFocus={noteOpen && !orderNote}
              className="h-8 min-w-0 flex-1 text-xs"
            />
            <Btn
              size="xs"
              variant="quiet"
              aria-label="Hide order note"
              icon={<XIcon className="size-3.5" />}
              onClick={() => {
                if (!orderNote.trim()) setNoteOpen(false);
                else onOrderNote('');
              }}
            />
          </div>
        )}
        {appliedPromotions.length > 0 && (
          <div className="flex flex-wrap gap-1">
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
        <div
          aria-busy={(!empty && (updating || !settled)) || undefined}
          className={cn('flex flex-col gap-1.5', !empty && (updating || !settled) && 'opacity-60')}
        >
          <OrderFigures
            totals={empty ? null : shown}
            empty={empty}
            cartDiscount={cartDiscount}
            pricesIncludeTax={pricesIncludeTax}
            money={money}
          />
          <p className="pos-total-card m-0 flex items-baseline justify-between gap-3 rounded-[var(--radius)] px-3 py-2">
            <span className={cn(chromeText.sm, 'font-semibold text-ink')}>
              Total
              <span
                aria-hidden="true"
                className={cn(
                  chromeText.xs,
                  'ms-2 font-normal text-ink3 transition-opacity motion-reduce:transition-none',
                  updating ? 'opacity-100 delay-150' : 'opacity-0',
                )}
              >
                updating…
              </span>
            </span>
            <strong
              className={cn(
                'text-xl leading-tight font-bold tracking-tight tabular-nums',
                empty ? 'text-ink3' : 'pos-money--total',
              )}
            >
              {empty ? money(0) : shown ? money(shown.total) : '…'}
            </strong>
          </p>
        </div>
        <OrderPay
          empty={empty}
          total={
            !shown || empty
              ? ''
              : exchangeCredit && exchangeCredit.amount >= shown.total
                ? 'Paid by exchange'
                : money(Math.max(0, shown.total - prepaid - (exchangeCredit?.amount ?? 0)))
          }
          settled={
            shown && !empty && prepaid > 0 && prepaid >= shown.total ? 'Paid online' : undefined
          }
          accepted={accepted}
          updating={updating}
          disabled={empty || (!totals && !pricing)}
          waiting={payWaiting}
          fastCashEligible={fastCashEligible}
          fastCashBusy={fastCashBusy}
          onFastCash={onFastCash}
          keypad={keypad ? { ...keypad, line: selected?.name ?? '' } : null}
          onToggleKeypad={onToggleKeypad}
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
