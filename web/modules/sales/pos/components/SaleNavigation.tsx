import type { RefObject } from 'react';
import { PackageSearch, ShoppingCart } from 'lucide-react';
import { formatQuantity } from '@erp/kit/format';
import './saleNavigation.css';

function jumpTo(target: HTMLElement | null, focus: HTMLElement | null = target) {
  target?.scrollIntoView({ block: 'start', inline: 'nearest' });
  (focus ?? target)?.focus({ preventScroll: true });
}

export function SaleNavigation({
  products,
  search,
  cart,
  count,
  amount,
}: Readonly<{
  products: RefObject<HTMLDivElement | null>;
  search: RefObject<HTMLInputElement | null>;
  cart: RefObject<HTMLDivElement | null>;
  count: number;
  amount: string | null;
}>) {
  return (
    <nav aria-label="Current sale" className="pos-sale-nav">
      <button type="button" onClick={() => jumpTo(products.current, search.current)}>
        <PackageSearch className="size-4 shrink-0" aria-hidden="true" />
        Products
      </button>
      <button type="button" onClick={() => jumpTo(cart.current)}>
        <ShoppingCart className="size-4 shrink-0" aria-hidden="true" />
        Cart
        <span className="pos-sale-nav__count">{formatQuantity(count)}</span>
        {amount && <span className="pos-sale-nav__total">{amount}</span>}
      </button>
    </nav>
  );
}
