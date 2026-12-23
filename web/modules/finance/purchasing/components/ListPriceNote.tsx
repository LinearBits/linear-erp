import { Btn, chromeText, cn } from '@linearbits/sdk/ui';
import { formatQuantity } from '@erp/kit/format';
import type { ItemUnit } from '@erp/kit/itemUnits';
import { listedPriceOf, listedPriceText, type SupplierPrice } from '../lib/supplierPrices';

/** Under a line's price: that it is the supplier's own, or what theirs is with a way to use it. */
export function ListPriceNote({
  listed,
  unit = null,
  typed,
  onUse,
}: {
  readonly listed: SupplierPrice | null;
  /** The pack the line is ordered in. */
  readonly unit?: ItemUnit | null | undefined;
  /** The price typed over the listed one; null while the line follows the list. */
  readonly typed: string | null;
  readonly onUse: () => void;
}) {
  if (!listed) return null;
  const theirs = listed.units_per_pack ?? 1;
  if (typed === null || Number(typed) === listedPriceOf(listed, unit)) {
    const from =
      theirs !== (unit?.units ?? 1)
        ? `, from ${listedPriceText(listed)}`
        : listed.min_quantity > 0
          ? ` for ${formatQuantity(listed.min_quantity)} or more`
          : '';
    return <p className={cn(chromeText.xs, 'm-0 mt-1 text-ink3')}>{`Supplier’s price${from}`}</p>;
  }
  return (
    <p className={cn(chromeText.xs, 'm-0 mt-1 flex flex-wrap items-center gap-1 text-warn')}>
      {`Supplier’s price is ${listedPriceText(listed)}`}
      <Btn type="button" size="xs" variant="quiet" onClick={onUse}>
        Use it
      </Btn>
    </p>
  );
}
