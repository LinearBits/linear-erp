import { chromeText, cn } from '@linearbits/sdk/ui';
import { discountBadge, type CartDiscount, type CartTotals } from '../lib/cart';
import { serviceChargeLabel } from '../lib/tableService';

function Figure({ label, value }: { readonly label: string; readonly value: string }) {
  return (
    <div className="flex items-baseline gap-1.5">
      <dt className="text-ink3">{label}</dt>
      <dd className="m-0 tabular-nums text-ink2">{value}</dd>
    </div>
  );
}

/** What the order's total is made of: goods, discounts, service charge and tax. */
export function OrderFigures({
  totals,
  cartDiscount,
  pricesIncludeTax,
  money,
}: {
  /** Null while there is no figure to show yet. */
  readonly totals: CartTotals | null;
  readonly cartDiscount: CartDiscount | null;
  readonly pricesIncludeTax: boolean;
  readonly money: (n: number) => string;
}) {
  return (
    <dl className={cn(chromeText.xs, 'm-0 flex flex-wrap gap-x-4 gap-y-0.5')}>
      <Figure label="Subtotal" value={totals ? money(totals.subtotal) : '…'} />
      {totals && totals.lineDiscounts > 0 && (
        <Figure label="Line discounts" value={`−${money(totals.lineDiscounts)}`} />
      )}
      {totals && cartDiscount && totals.cartDiscount > 0 && (
        <Figure
          label={`Discount ${cartDiscount.kind === 'percent' ? discountBadge(cartDiscount, money) : ''}`.trim()}
          value={`−${money(totals.cartDiscount)}`}
        />
      )}
      {totals && (totals.promoDiscount ?? 0) > 0 && (
        <Figure label="Promotions" value={`−${money(totals.promoDiscount ?? 0)}`} />
      )}
      {totals?.serviceCharge && (
        <Figure
          label={serviceChargeLabel(totals.serviceCharge.pct)}
          value={money(totals.serviceCharge.amount)}
        />
      )}
      <Figure
        label={pricesIncludeTax ? 'Tax included' : 'Tax'}
        value={totals ? money(totals.tax) : '…'}
      />
    </dl>
  );
}
