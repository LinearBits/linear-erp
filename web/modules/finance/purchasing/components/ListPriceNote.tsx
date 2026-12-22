import { Btn, chromeText, cn } from '@linearbits/sdk/ui';
import { formatMoney, formatQuantity } from '@erp/kit/format';
import type { SupplierPrice } from '../lib/supplierPrices';

/** Under a line's price: that it is the supplier's own, or what theirs is with a way to use it. */
export function ListPriceNote({
  listed,
  typed,
  onUse,
}: {
  readonly listed: SupplierPrice | null;
  /** The price typed over the listed one; null while the line follows the list. */
  readonly typed: string | null;
  readonly onUse: () => void;
}) {
  if (!listed) return null;
  const from = listed.min_quantity > 0 ? ` for ${formatQuantity(listed.min_quantity)} or more` : '';
  if (typed === null || Number(typed) === listed.unit_price)
    return <p className={cn(chromeText.xs, 'm-0 mt-1 text-ink3')}>{`Supplier’s price${from}`}</p>;
  return (
    <p className={cn(chromeText.xs, 'm-0 mt-1 flex flex-wrap items-center gap-1 text-warn')}>
      {`Supplier’s price is ${formatMoney(listed.unit_price, listed.currency)}${from}`}
      <Btn type="button" size="xs" variant="quiet" onClick={onUse}>
        Use it
      </Btn>
    </p>
  );
}
