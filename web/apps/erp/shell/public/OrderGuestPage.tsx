import { useCallback, useEffect, useRef, useState } from 'react';
import { useParams } from 'react-router-dom';
import { ShoppingBagIcon, StoreIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, EmptyState, focusRing, Skeleton } from '@linearbits/sdk/ui';
import { countOf, formatMoney } from '@erp/kit/format';
import { bookingError } from './bookingParts';
import { CompanyPanel, useCompanyPageTitle } from './CompanyPage';
import { fetchOrderPage, type MenuItem, type OrderPage } from './orderApi';
import {
  addLine,
  keepBasket,
  MAX_LINES,
  newBasket,
  onTheMenu,
  readBasket,
  type Basket,
} from './orderBasket';
import { OrderCheckout } from './OrderCheckout';
import { OrderItemSheet } from './OrderItemSheet';
import { OrderFrame } from './orderParts';

/** `/erp/order/:link`: a restaurant's menu, to order from without an account. */
export function OrderGuestPage() {
  const { link = '' } = useParams();
  return <OrderDesk key={link} link={link} />;
}

function OrderDesk({ link }: { readonly link: string }) {
  const [page, setPage] = useState<OrderPage | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [reads, setReads] = useState(0);
  const reload = useCallback(() => setReads((n) => n + 1), []);
  useCompanyPageTitle('Order online', page?.company.name);

  useEffect(() => {
    const ctrl = new AbortController();
    fetchOrderPage(link, ctrl.signal)
      .then((next) => {
        if (!ctrl.signal.aborted) setPage(next);
      })
      .catch((err: unknown) => {
        // The menu on screen stays when only reading it again failed.
        if (!ctrl.signal.aborted)
          setError(bookingError(err, 'This ordering page is not available.'));
      });
    return () => ctrl.abort();
  }, [link, reads]);

  if (page) return <Menu link={link} page={page} onReload={reload} />;
  if (error)
    return (
      <OrderFrame title="Order online">
        <CompanyPanel>
          <EmptyState
            icon={<StoreIcon />}
            title={error}
            hint="Ask the restaurant for its current ordering link."
          />
        </CompanyPanel>
      </OrderFrame>
    );
  return (
    <OrderFrame title="Order online">
      <CompanyPanel>
        <div role="status" aria-label="Loading the menu" className="flex flex-col gap-3">
          <Skeleton className="h-12 w-full" />
          <Skeleton className="h-40 w-full" />
        </div>
      </CompanyPanel>
    </OrderFrame>
  );
}

/** Why nothing can be ordered right now, or "". */
function closedBecause(page: OrderPage): string {
  if (page.items.length === 0) return 'Nothing can be ordered right now.';
  if (!page.takeaway && !page.delivery) return 'No orders can be placed right now.';
  if (!page.open_now && page.times.length === 0)
    return 'We are closed, and take no orders for the next 24 hours.';
  return '';
}

function startingBasket(link: string, page: OrderPage): Basket {
  const basket = readBasket(link) ?? newBasket('takeaway');
  return { ...basket, lines: onTheMenu(page, basket.lines) };
}

function Menu({
  link,
  page,
  onReload,
}: {
  readonly link: string;
  readonly page: OrderPage;
  readonly onReload: () => void;
}) {
  const [filled, setFilled] = useState<Basket>(() => startingBasket(link, page));
  const [choosing, setChoosing] = useState<MenuItem | null>(null);
  const [gone, setGone] = useState(false);
  const heading = useRef<HTMLHeadingElement>(null);
  const closed = closedBecause(page);
  const orderType =
    filled.orderType === 'delivery'
      ? page.delivery
        ? 'delivery'
        : 'takeaway'
      : page.takeaway
        ? 'takeaway'
        : 'delivery';
  const basket: Basket = { ...filled, orderType };
  const change = (next: Basket) => {
    setFilled(next);
    setGone(false);
    keepBasket(link, next.lines.length > 0 ? next : null);
  };

  // The menu was read again: what it no longer has leaves the basket.
  const read = useRef(page);
  useEffect(() => {
    if (read.current === page) return;
    read.current = page;
    const lines = onTheMenu(page, filled.lines);
    if (lines.length === filled.lines.length) return;
    const next = { ...filled, lines };
    setFilled(next);
    setGone(true);
    keepBasket(link, lines.length > 0 ? next : null);
  }, [page, filled, link]);

  const count = basket.lines.reduce((sum, line) => sum + line.quantity, 0);
  const inBasket = (id: string) =>
    basket.lines.reduce((sum, line) => sum + (line.product_id === id ? line.quantity : 0), 0);
  const show = (el: HTMLElement | null) => {
    el?.scrollIntoView({ block: 'start' });
    el?.focus({ preventScroll: true });
  };

  return (
    <OrderFrame company={page.company} title="Order online">
      {page.message && (
        <p dir="auto" className="m-0 text-sm whitespace-pre-wrap text-ink2">
          {page.message}
        </p>
      )}
      {closed ? (
        <p role="status" className="m-0 text-sm font-medium text-warn">
          {closed}
        </p>
      ) : (
        !page.open_now && (
          <p role="status" className="m-0 text-sm font-medium text-warn">
            We are closed right now. You can order for later.
          </p>
        )
      )}
      {gone && (
        <p role="alert" className="m-0 text-sm font-medium text-warn">
          The menu changed, and something is no longer in your basket. Please look at it again.
        </p>
      )}
      {page.categories.length > 2 && (
        <nav aria-label="Menu" className="flex flex-wrap gap-1.5">
          {page.categories.map((category) => (
            <Btn
              key={category.id}
              size="sm"
              variant="ghost"
              className="pointer-coarse:min-h-11"
              onClick={() => show(document.getElementById(`menu-${category.id}`))}
            >
              {category.name}
            </Btn>
          ))}
        </nav>
      )}
      {page.categories.map((category) => (
        <CompanyPanel key={category.id} label={category.name}>
          <h2
            id={`menu-${category.id}`}
            tabIndex={-1}
            dir="auto"
            className="m-0 text-base font-semibold break-words text-ink outline-none"
          >
            {category.name}
          </h2>
          <ul className="m-0 flex list-none flex-col divide-y divide-edge/60 p-0">
            {page.items
              .filter((item) => item.category_id === category.id)
              .map((item) => (
                <Dish
                  key={item.id}
                  item={item}
                  currency={page.currency}
                  chosen={inBasket(item.id)}
                  disabled={closed !== ''}
                  onChoose={() => setChoosing(item)}
                />
              ))}
          </ul>
        </CompanyPanel>
      ))}
      {!page.prices_include_tax && page.items.length > 0 && (
        <p className={cn(chromeText.sm, 'm-0 text-ink3')}>
          Prices are without tax. Your basket shows the total with tax.
        </p>
      )}
      {!closed && basket.lines.length > 0 && (
        <>
          <OrderCheckout
            link={link}
            page={page}
            basket={basket}
            headingRef={heading}
            onBasket={change}
            onReload={onReload}
          />
          <div className="sticky bottom-2 flex justify-end">
            <Btn
              variant="primary"
              className="min-h-10 shadow-lg pointer-coarse:min-h-11"
              icon={<ShoppingBagIcon aria-hidden="true" className="size-4" />}
              onClick={() => show(heading.current)}
            >
              {`Basket · ${countOf(count, 'item')}`}
            </Btn>
          </div>
        </>
      )}
      {choosing && (
        <OrderItemSheet
          key={choosing.id}
          page={page}
          item={choosing}
          onClose={() => setChoosing(null)}
          onAdd={(line) => {
            const lines = addLine(basket.lines, line);
            if (lines.length <= MAX_LINES) change({ ...basket, lines });
            setChoosing(null);
          }}
        />
      )}
    </OrderFrame>
  );
}

function Dish({
  item,
  currency,
  chosen,
  disabled,
  onChoose,
}: {
  readonly item: MenuItem;
  readonly currency: string | undefined;
  /** How many of it are in the basket. */
  readonly chosen: number;
  readonly disabled: boolean;
  readonly onChoose: () => void;
}) {
  const price = formatMoney(item.price, currency);
  return (
    <li>
      <button
        type="button"
        tabIndex={0}
        disabled={disabled || item.sold_out}
        onClick={onChoose}
        className={cn(
          focusRing,
          'flex min-h-12 w-full items-start gap-3 rounded-md px-1 py-2.5 text-start enabled:hover:bg-panel2 disabled:opacity-60',
        )}
      >
        <span className="min-w-0 flex-1">
          <span dir="auto" className="block text-sm font-medium break-words text-ink">
            {item.name}
          </span>
          {item.description && (
            <span dir="auto" className={cn(chromeText.sm, 'block break-words text-ink2')}>
              {item.description}
            </span>
          )}
        </span>
        {chosen > 0 && <Chip tone="good">{`${chosen} in basket`}</Chip>}
        {item.sold_out ? (
          <Chip tone="muted">Sold out</Chip>
        ) : (
          <span className="shrink-0 text-sm tabular-nums text-ink">
            {item.variants && item.variants.length > 1 ? `from ${price}` : price}
          </span>
        )}
      </button>
    </li>
  );
}
