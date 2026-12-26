import { ShoppingBagIcon } from 'lucide-react';
import { Btn, chromeText, cn, Notice } from '@linearbits/sdk/ui';
import { countOf, formatCount } from '@erp/kit/format';
import type { OnlineOrderRef } from '../lib/parked';
import type { OnlineOrders } from './useOnlineOrders';

/** The register's way to the online orders, with how many wait for an answer. */
export function OnlineOrdersButton({
  web,
  onOpen,
}: {
  readonly web: OnlineOrders;
  readonly onOpen: () => void;
}) {
  if (!web.shown) return null;
  const label = web.waiting > 0 ? `Online orders, ${web.waiting} new` : 'Online orders';
  return (
    <Btn
      variant={web.waiting > 0 ? 'primary' : 'ghost'}
      className="min-h-10 shrink-0 pointer-coarse:min-h-11"
      icon={<ShoppingBagIcon className="size-4" />}
      aria-label={label}
      title={label}
      onClick={onOpen}
    >
      <span className="max-lg:hidden">Online orders</span>
      {web.waiting > 0 && <span>{formatCount(web.waiting)}</span>}
    </Btn>
  );
}

/** Before a till is open: orders wait, and what to do about it. */
export function OnlineOrdersWaiting({
  web,
  onOpen,
}: {
  readonly web: OnlineOrders;
  readonly onOpen: () => void;
}) {
  if (!web.shown || web.waiting === 0) return null;
  return (
    <Notice
      badge="Online"
      badgeTone="warning"
      title={`${countOf(web.waiting, 'online order')} waiting for an answer`}
      description="Open your till to accept them."
      actions={
        <Btn size="sm" onClick={onOpen}>
          See online orders
        </Btn>
      }
    />
  );
}

/** What a sale does with what the guest paid online. */
export function prepaidNote(
  held: number,
  total: number | undefined,
  money: (n: number) => string,
): string {
  const paid = `The guest paid ${money(held)} online.`;
  if (total === undefined) return paid;
  if (total - held > 1e-6)
    return `${paid} This sale comes to ${money(total)}: collect ${money(total - held)} more.`;
  if (held - total > 1e-6)
    return `${paid} This sale comes to ${money(total)}: ${money(held - total)} goes back to their card by itself.`;
  return `${paid} Nothing more to collect.`;
}

/** Which online order the cart pays for, and whether it comes to what the guest was told. */
export function OnlineOrderInHand({
  order,
  total,
  money,
  onRelease,
}: {
  readonly order: OnlineOrderRef;
  /** What the till asks; undefined while it is worked out. */
  readonly total: number | undefined;
  readonly money: (n: number) => string;
  readonly onRelease: () => void;
}) {
  const differs = total !== undefined && Math.abs(total - order.total) > 1e-6;
  const held = order.held ?? 0;
  return (
    <div
      role="status"
      className={cn(
        chromeText.sm,
        'mt-2 flex flex-wrap items-center gap-x-3 gap-y-1 rounded-lg border px-3 py-2',
        differs ? 'border-warn text-warn' : 'border-edge text-ink2',
      )}
    >
      <span className="min-w-0 flex-1">
        {`Online order ${order.number}. `}
        {held > 0
          ? prepaidNote(held, total, money)
          : differs &&
            `The guest was told ${money(order.total)}, and this sale comes to ${money(total)}. Tell them before you take the money.`}
      </span>
      <Btn size="sm" variant="ghost" onClick={onRelease}>
        Not for this order
      </Btn>
    </div>
  );
}
