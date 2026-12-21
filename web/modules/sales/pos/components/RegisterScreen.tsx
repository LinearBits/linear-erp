import { useEffect, useLayoutEffect, type ReactNode, type Ref } from 'react';
import { PackageSearch, ShoppingCart } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { formatCount } from '@erp/kit/format';
import './register.css';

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
  useEffect(() => {
    const previous = document.title;
    document.title = `${title} · LinearBits`;
    return () => {
      document.title = previous;
    };
  }, [title]);
  useLayoutEffect(() => {
    const root = document.documentElement;
    root.dataset['posRegister'] = 'true';
    return () => {
      delete root.dataset['posRegister'];
    };
  }, []);
  const tab = (active: boolean) =>
    cn(
      chromeText.sm,
      focusRing,
      'flex min-h-12 min-w-0 touch-manipulation items-center justify-center gap-2 rounded-[var(--radius)] border px-3 font-medium',
      active
        ? 'border-[var(--eh-ink)] bg-[var(--eh-soft)] text-ink'
        : 'border-edge bg-panel text-ink2',
    );
  return (
    <div
      className="pos-register"
      data-erp-hue="indigo"
      data-view={view}
      inert={busy}
      aria-busy={busy}
    >
      {bar}
      {above}
      <div className="pos-register__body">
        <div
          ref={productsRef}
          tabIndex={-1}
          role="region"
          aria-label="Products"
          className="pos-register__pane pos-register__products"
        >
          {products}
        </div>
        <div ref={orderRef} tabIndex={-1} className="pos-register__pane pos-register__order">
          {order}
        </div>
      </div>
      <nav aria-label="Show" className="pos-register__switch">
        <button
          tabIndex={0}
          type="button"
          aria-pressed={view === 'products'}
          onClick={() => onView('products')}
          className={tab(view === 'products')}
        >
          <PackageSearch aria-hidden="true" className="size-4 shrink-0" />
          Products
        </button>
        <button
          tabIndex={0}
          type="button"
          aria-pressed={view === 'order'}
          onClick={() => onView('order')}
          className={tab(view === 'order')}
        >
          <ShoppingCart aria-hidden="true" className="size-4 shrink-0" />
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
      </nav>
      {children}
    </div>
  );
}
