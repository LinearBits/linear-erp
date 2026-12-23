import type { ReactNode, RefObject } from 'react';
import { ChevronDownIcon, SparklesIcon, UserIcon, UserPlusIcon, XIcon } from 'lucide-react';
import { Btn, chromeText, cn, Field, focusRing } from '@linearbits/sdk/ui';
import { countOf } from '@erp/kit/format';
import { RefPicker } from '@erp/components/RefPicker';
import { discountBadge, type CartDiscount, type CartTotals } from '../lib/cart';
import { POINTS_NOT_REDEEMABLE, pointsRedeemable } from '../lib/tender';
import type { TillLoyalty } from './PaymentSheet';

export function OrderAction({
  label,
  icon,
  active,
  title,
  shortcut,
  disabled = false,
  onClick,
}: {
  readonly label: string;
  readonly icon: ReactNode;
  /** Whether the order already carries one; undefined for a plain action. */
  readonly active?: boolean | undefined;
  readonly title?: string | undefined;
  readonly shortcut?: string | undefined;
  readonly disabled?: boolean | undefined;
  readonly onClick: () => void;
}) {
  return (
    <button
      tabIndex={disabled ? -1 : 0}
      type="button"
      disabled={disabled}
      title={title}
      aria-keyshortcuts={shortcut}
      onClick={onClick}
      className={cn(
        chromeText.xs,
        focusRing,
        'flex min-h-11 min-w-0 flex-1 touch-manipulation flex-col items-center justify-center gap-1 rounded-[var(--radius)] border px-1 py-1 font-medium transition-colors disabled:opacity-40 motion-reduce:transition-none',
        active
          ? 'border-[var(--eh-ink)] bg-[var(--eh-soft)] text-[var(--eh-ink)]'
          : 'border-edge bg-panel text-ink2 enabled:hover:border-[var(--eh-ink)] enabled:hover:text-ink',
      )}
    >
      {icon}
      <span className="max-w-full truncate">{label}</span>
    </button>
  );
}

export function Figure({ label, value }: { readonly label: string; readonly value: string }) {
  return (
    <div className="flex items-baseline gap-1.5">
      <dt className="text-ink3">{label}</dt>
      <dd className="m-0 tabular-nums text-ink2">{value}</dd>
    </div>
  );
}

export function CartCustomerHeader({
  customerOpen,
  customerId,
  customerInput,
  customerTrigger,
  exempt,
  loyalty,
  storeCreditBalance,
  exchangeCredit,
  money,
  onCustomer,
  onTogglePicker,
  onNewCustomer,
  onClearExchange,
}: {
  readonly customerOpen: boolean;
  readonly customerId: string;
  readonly customerInput: RefObject<HTMLInputElement | null>;
  readonly customerTrigger: RefObject<HTMLButtonElement | null>;
  readonly exempt: boolean;
  readonly loyalty: TillLoyalty | null;
  readonly storeCreditBalance: number;
  readonly exchangeCredit: { readonly amount: number; readonly returnNumber: string } | null;
  readonly money: (n: number) => string;
  readonly onCustomer: (id: string) => void;
  readonly onTogglePicker: () => void;
  readonly onNewCustomer: () => void;
  readonly onClearExchange?: (() => void) | undefined;
}) {
  return (
    <div className="flex shrink-0 flex-col gap-2 border-b border-edge p-3">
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
              icon={<UserPlusIcon className="size-3.5" />}
              title="Create a new customer"
              aria-label="New customer"
              onClick={onNewCustomer}
            >
              New
            </Btn>
            {!customerId && (
              <button
                tabIndex={0}
                type="button"
                onClick={onTogglePicker}
                aria-label="Collapse customer picker"
                className={cn(
                  focusRing,
                  'grid size-7 shrink-0 place-items-center rounded text-ink3 hover:bg-panel2 hover:text-ink pointer-coarse:size-11',
                )}
              >
                <XIcon aria-hidden="true" className="size-3.5" />
              </button>
            )}
          </div>
        </Field>
      ) : (
        <div className="flex items-center justify-between gap-1.5 rounded-[var(--radius)] border border-edge ps-2.5">
          <button
            tabIndex={0}
            type="button"
            ref={customerTrigger}
            onClick={onTogglePicker}
            aria-expanded={false}
            className={cn(
              chromeText.sm,
              focusRing,
              'inline-flex min-h-10 min-w-0 flex-1 items-center gap-2 rounded text-start font-medium text-ink pointer-coarse:min-h-11',
            )}
          >
            <UserIcon aria-hidden="true" className="size-4 shrink-0 text-ink3" />
            <span className="truncate">Walk-in customer</span>
            <ChevronDownIcon aria-hidden="true" className="ms-auto size-3.5 shrink-0 text-ink3" />
          </button>
          <Btn
            size="sm"
            variant="quiet"
            icon={<UserPlusIcon className="size-3.5" />}
            title="Create a new customer"
            aria-label="New customer"
            onClick={onNewCustomer}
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
              <SparklesIcon aria-hidden="true" className="size-3" />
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
            'flex items-center justify-between gap-2 rounded-[var(--radius)] border border-edge bg-well px-2.5 py-1.5 text-ink',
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
              icon={<XIcon className="size-3" />}
              aria-label="Remove exchange credit"
              onClick={onClearExchange}
            />
          )}
        </div>
      )}
    </div>
  );
}

export function CartTotalsSummary({
  shown,
  settled,
  updating,
  cartDiscount,
  pricesIncludeTax,
  money,
}: {
  readonly shown: CartTotals | null;
  readonly settled: CartTotals | null;
  readonly updating: boolean;
  readonly cartDiscount: CartDiscount | null;
  readonly pricesIncludeTax: boolean;
  readonly money: (n: number) => string;
}) {
  return (
    <div
      aria-busy={updating || !settled || undefined}
      className={cn((updating || !settled) && 'opacity-60')}
    >
      <dl className={cn(chromeText.xs, 'm-0 flex flex-wrap gap-x-4 gap-y-0.5')}>
        <Figure label="Subtotal" value={shown ? money(shown.subtotal) : '…'} />
        {shown && shown.lineDiscounts > 0 && (
          <Figure label="Line discounts" value={`−${money(shown.lineDiscounts)}`} />
        )}
        {shown && cartDiscount && shown.cartDiscount > 0 && (
          <Figure
            label={`Discount ${cartDiscount.kind === 'percent' ? discountBadge(cartDiscount, money) : ''}`.trim()}
            value={`−${money(shown.cartDiscount)}`}
          />
        )}
        {shown && (shown.promoDiscount ?? 0) > 0 && (
          <Figure label="Promotions" value={`−${money(shown.promoDiscount ?? 0)}`} />
        )}
        <Figure
          label={pricesIncludeTax ? 'Tax included' : 'Tax'}
          value={shown ? money(shown.tax) : '…'}
        />
      </dl>
      <p className="m-0 flex items-baseline justify-between gap-3">
        <span className={cn(chromeText.title, 'text-ink')}>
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
        <strong className="text-2xl leading-tight font-semibold tabular-nums text-ink">
          {shown ? money(shown.total) : '…'}
        </strong>
      </p>
    </div>
  );
}
