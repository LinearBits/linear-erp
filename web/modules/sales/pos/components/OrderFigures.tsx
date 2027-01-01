import { chromeText, cn } from '@linearbits/sdk/ui';
import { discountBadge, type CartDiscount, type CartTotals } from '../lib/cart';
import { serviceChargeLabel } from '../lib/tableService';

function Figure({
  label,
  value,
  muted = false,
}: {
  readonly label: string;
  readonly value: string;
  readonly muted?: boolean;
}) {
  return (
    <div className="flex items-baseline justify-between gap-3">
      <dt className="text-ink3">{label}</dt>
      <dd className={cn('m-0 tabular-nums', muted ? 'text-ink3' : 'text-ink2')}>{value}</dd>
    </div>
  );
}

/** What the order's total is made of: goods, discounts, service charge and tax. */
export function OrderFigures({
  totals,
  empty = false,
  cartDiscount,
  pricesIncludeTax,
  money,
}: {
  /** Null while there is no figure to show yet. */
  readonly totals: CartTotals | null;
  /** Keeps subtotal and tax rows in place before the first item so the dock never jumps. */
  readonly empty?: boolean;
  readonly cartDiscount: CartDiscount | null;
  readonly pricesIncludeTax: boolean;
  readonly money: (n: number) => string;
}) {
  return (
    <dl className={cn(chromeText.xs, 'm-0 flex flex-col gap-1')}>
      <Figure
        label="Subtotal"
        value={empty ? '—' : totals ? money(totals.subtotal) : '…'}
        muted={empty}
      />
      {!empty && totals && totals.lineDiscounts > 0 && (
        <Figure label="Line discounts" value={`−${money(totals.lineDiscounts)}`} />
      )}
      {!empty && totals && cartDiscount && totals.cartDiscount > 0 && (
        <Figure
          label={`Discount ${cartDiscount.kind === 'percent' ? discountBadge(cartDiscount, money) : ''}`.trim()}
          value={`−${money(totals.cartDiscount)}`}
        />
      )}
      {!empty && totals && (totals.promoDiscount ?? 0) > 0 && (
        <Figure label="Promotions" value={`−${money(totals.promoDiscount ?? 0)}`} />
      )}
      {!empty && totals?.serviceCharge && (
        <Figure
          label={serviceChargeLabel(totals.serviceCharge.pct)}
          value={money(totals.serviceCharge.amount)}
        />
      )}
      <Figure
        label={pricesIncludeTax ? 'Tax included' : 'Tax'}
        value={empty ? '—' : totals ? money(totals.tax) : '…'}
        muted={empty}
      />
    </dl>
  );
}
