import type { ReactNode, Ref } from 'react';
import { PackageSearchIcon, ShoppingCartIcon } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { formatCount } from '@erp/kit/format';
import { useWholeWindow } from './WholeWindow';

export type RegisterView = 'products' | 'order';

/**
 * The whole-window frame of an open till: its bar, the products, and the order
 * beside them. On a phone one of the two shows, with a switch at the bottom.
 */
export function RegisterScreen({
  title,
  busy,
  view,
  onView,
  cartSide = 'left',
  bar,
  above,
  products,
  order,
  productsRef,
  orderRef,
  count,
  amount,
  amountUpdating = false,
  children,
}: {
  /** The browser tab's title. */
  readonly title: string;
  /** A cart is being parked or fetched: nothing may be changed until it is done. */
  readonly busy: boolean;
  readonly view: RegisterView;
  readonly onView: (view: RegisterView) => void;
  readonly cartSide?: 'left' | 'right' | undefined;
  readonly bar: ReactNode;
  /** A strip across the top of the screen (a table and its kitchen tickets). */
  readonly above?: ReactNode;
  readonly products: ReactNode;
  readonly order: ReactNode;
  readonly productsRef: Ref<HTMLDivElement>;
  readonly orderRef: Ref<HTMLDivElement>;
  readonly count: number;
  readonly amount: string | null;
  /** `amount` is an estimate until the server has priced the order. */
  readonly amountUpdating?: boolean;
  readonly children?: ReactNode;
}) {
  useWholeWindow(title);
  const tab = (active: boolean) =>
    cn(
      chromeText.sm,
      focusRing,
      'flex min-h-12 min-w-0 touch-manipulation items-center justify-center gap-2 rounded-[var(--radius)] border px-3 font-medium transition-[color,background-color,border-color,transform] duration-150 ease-[cubic-bezier(0.23,1,0.32,1)] active:scale-[0.98] motion-reduce:transition-none',
      active
        ? 'border-[var(--eh-line)] bg-[var(--eh-soft)] text-ink'
        : 'border-edge bg-panel text-ink2',
    );
  return (
    <div
      className="pos-register"
      data-erp-hue="emerald"
      data-view={view}
      data-cart-side={cartSide}
      inert={busy}
      aria-busy={busy}
    >
      {bar}
      {above}
      <div className="pos-register__body">
        <div ref={orderRef} tabIndex={-1} className="pos-register__pane pos-register__order">
          {order}
        </div>
        <div
          ref={productsRef}
          tabIndex={-1}
          role="region"
          aria-label="Products"
          className="pos-register__pane pos-register__products"
        >
          {products}
        </div>
      </div>
      <nav aria-label="Show" className="pos-register__switch">
        <button
          tabIndex={0}
          type="button"
          aria-pressed={view === 'order'}
          onClick={() => onView('order')}
          className={tab(view === 'order')}
        >
          <ShoppingCartIcon aria-hidden="true" className="size-4 shrink-0" />
          Order {formatCount(count)}
          {amount && (
            <strong
              className={cn(
                'ms-auto font-semibold tabular-nums transition-opacity',
                amountUpdating && 'opacity-60',
              )}
            >
              {amount}
            </strong>
          )}
        </button>
        <button
          tabIndex={0}
          type="button"
          aria-pressed={view === 'products'}
          onClick={() => onView('products')}
          className={tab(view === 'products')}
        >
          <PackageSearchIcon aria-hidden="true" className="size-4 shrink-0" />
          Products
        </button>
      </nav>
      {children}
    </div>
  );
}
