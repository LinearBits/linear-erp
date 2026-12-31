import { useRef, useState } from 'react';
import { ShoppingBagIcon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  EmptyState,
  Field,
  Skeleton,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { formatCount, formatDateTime, formatMoney, formatTime } from '@erp/kit/format';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { BrowserAlertsToggle } from '@erp/components/BrowserAlertsToggle';
import { LoadFailed, StatusChip } from '@erp/components/CommerceBlocks';
import { Sheet } from '@erp/components/Sheet';
import { useErpCompany } from '@erp/hooks/useErpSession';
import { businessDay } from '../lib/endOfDay';
import { errorText } from '../lib/errors';
import { kitchenTicketPrint, printKitchenTicket } from '../lib/hardware/kitchenTicket';
import {
  acceptOnlineOrder,
  cartOfOrder,
  declineOnlineOrder,
  markOnlineOrderReady,
  MAX_MINUTES,
  MAX_REASON,
  onlineOrderOver,
  onlineOrderPayment,
  onlineOrderStatus,
  refundOnlineOrder,
  type OnlineOrder,
  type TillShift,
} from '../lib/onlineOrders';
import type { OnlineOrderRef } from '../lib/parked';
import { orderTypeLabel, readTableService } from '../lib/tableService';
import type { useSaleParking } from '../lib/useSaleParking';
import { BackgroundPushToggle } from './BackgroundPushToggle';
import { OnlineOrderMessages } from './OnlineOrderMessages';
import type { OnlineOrders } from './useOnlineOrders';

/** A time, with its day when that is not today in the company's time zone. */
function when(iso: string, timeZone?: string): string {
  return businessDay(new Date(iso), timeZone) === businessDay(new Date(), timeZone)
    ? formatTime(iso, { timeZone })
    : formatDateTime(iso, { timeZone });
}

function timing(order: OnlineOrder, timeZone?: string): string {
  if (order.ready_at) return `Promised for ${when(order.ready_at, timeZone)}`;
  return order.wanted_at
    ? `Wanted at ${when(order.wanted_at, timeZone)}`
    : 'As soon as possible';
}

interface Actions {
  readonly onAccept: (minutes: number) => void;
  readonly onDecline: (reason: string) => void;
  readonly onReady: () => void;
  readonly onTakePayment: () => void;
  readonly onRefund: () => void;
}

/** Accept with a time, or call the order off with the reason the guest reads. */
function OrderActions({
  order,
  prepMinutes,
  busy,
  onAccept,
  onDecline,
  onReady,
  onTakePayment,
  onRefund,
}: Actions & {
  readonly order: OnlineOrder;
  readonly prepMinutes: number;
  readonly busy: boolean;
}) {
  const later = order.wanted_at !== undefined;
  const [minutes, setMinutes] = useState(later ? '' : String(prepMinutes || 20));
  const [reason, setReason] = useState<string | null>(null);
  const [reasonError, setReasonError] = useState<string | null>(null);
  const isNew = order.status === 'new';
  const asked = minutes.trim() === '' ? 0 : Number(minutes);
  const good = Number.isInteger(asked) && asked <= MAX_MINUTES && asked >= (later ? 0 : 1);
  const checking = order.pay_state === 'checking';
  const held = order.held ?? 0;
  const owes = (order.refund_due ?? 0) > 0;
  if (onlineOrderOver(order))
    return owes ? (
      <Btn variant="primary" className="w-fit" loading={busy} disabled={busy} onClick={onRefund}>
        Refund now
      </Btn>
    ) : null;
  if (reason !== null) {
    return (
      <form
        className="flex flex-wrap items-end gap-2"
        onSubmit={(e) => {
          e.preventDefault();
          if (busy) return;
          const trimmed = reason.trim();
          if (!trimmed) {
            setReasonError('Enter a reason to show the guest.');
            return;
          }
          setReasonError(null);
          onDecline(trimmed);
        }}
      >
        <Field
          label="Reason, shown to the guest"
          className="min-w-56 flex-1"
          error={reasonError ?? undefined}
          hint={
            held > 0
              ? `The ${formatMoney(held, order.currency)} the guest paid online goes back to their card.`
              : checking
                ? 'The payment that arrived is not refunded by itself: give it back in your payment account.'
                : undefined
          }
        >
          <TextInput
            value={reason}
            autoFocus
            maxLength={MAX_REASON}
            autoComplete="off"
            onChange={(e) => {
              setReasonError(null);
              setReason(e.target.value);
            }}
          />
        </Field>
        <Btn
          onClick={() => {
            setReasonError(null);
            setReason(null);
          }}
        >
          Back
        </Btn>
        <Btn variant="danger" type="submit" loading={busy} disabled={busy || !reason.trim()}>
          {isNew ? 'Decline the order' : 'Cancel the order'}
        </Btn>
      </form>
    );
  }
  return (
    <div className="flex flex-wrap items-end gap-2">
      {isNew ? (
        <form
          className="flex items-end gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            if (good) onAccept(asked);
          }}
        >
          <Field
            label={later ? 'Ready in minutes, if not as asked' : 'Ready in minutes'}
            error={
              good || (minutes.trim() === '' && !later)
                ? undefined
                : `A whole number up to ${MAX_MINUTES}.`
            }
          >
            <TextInput
              value={minutes}
              inputMode="numeric"
              autoComplete="off"
              className="w-28"
              onChange={(e) => setMinutes(e.target.value)}
            />
          </Field>
          <Btn variant="primary" type="submit" loading={busy} disabled={busy || !good || checking}>
            Accept
          </Btn>
        </form>
      ) : (
        <>
          <Btn variant="primary" loading={busy} disabled={busy} onClick={onTakePayment}>
            {held > 0 ? 'Complete the sale' : 'Take payment'}
          </Btn>
          {order.status === 'accepted' && (
            <Btn disabled={busy} onClick={onReady}>
              Mark as ready
            </Btn>
          )}
        </>
      )}
      <Btn variant="ghost" disabled={busy} onClick={() => setReason('')}>
        {isNew ? 'Decline' : 'Cancel order'}
      </Btn>
      {owes && (
        <Btn disabled={busy} onClick={onRefund}>
          Refund now
        </Btn>
      )}
    </div>
  );
}

function OrderCard({
  order,
  timeZone,
  children,
}: {
  readonly order: OnlineOrder;
  readonly timeZone?: string | undefined;
  readonly children: React.ReactNode;
}) {
  const payment = onlineOrderPayment(order);
  const money = (n: number) => formatMoney(n, order.currency);
  return (
    <li className="flex flex-col gap-2 rounded-lg border border-edge bg-panel p-3">
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
        <h3 className={cn(chromeText.sm, 'm-0 font-semibold text-ink')}>{order.number}</h3>
        <StatusChip option={onlineOrderStatus(order)} />
        {payment && <StatusChip option={payment} />}
        <span className={cn(chromeText.sm, 'text-ink')}>{orderTypeLabel(order.order_type)}</span>
        <span className={cn(chromeText.sm, 'font-medium text-ink')}>{timing(order, timeZone)}</span>
        <span
          className={cn(chromeText.xs, 'text-ink3')}
        >{`Sent at ${when(order.created_at, timeZone)}`}</span>
      </div>
      <p className={cn(chromeText.sm, 'm-0 break-words text-ink')}>
        <bdi>{order.guest_name}</bdi>
        {' · '}
        <a href={`tel:${order.phone.replace(/\s/g, '')}`} dir="ltr">
          {order.phone}
        </a>
        {order.address && (
          <>
            {' · '}
            <bdi>{order.address}</bdi>
          </>
        )}
      </p>
      {order.note && (
        <p dir="auto" className={cn(chromeText.sm, 'm-0 break-words font-medium text-ink')}>
          {order.note}
        </p>
      )}
      <ul aria-label={`Items of ${order.number}`} className="m-0 flex list-none flex-col gap-1 p-0">
        {order.lines.map((line, i) => {
          const detail = [...(line.modifiers ?? []).map((m) => m.name), line.note]
            .filter(Boolean)
            .join(', ');
          return (
            // The lines never change, and two can hold the same product.
            // eslint-disable-next-line react/no-array-index-key
            <li key={i} className={cn(chromeText.sm, 'flex gap-3 text-ink')}>
              <span className="min-w-0 flex-1 break-words">
                {`${formatCount(line.quantity)} × `}
                <bdi>{line.name}</bdi>
                {detail && (
                  <span dir="auto" className="block text-ink3">
                    {detail}
                  </span>
                )}
              </span>
              <span className="erp-num">{formatMoney(line.gross, order.currency)}</span>
            </li>
          );
        })}
      </ul>
      <p className={cn(chromeText.sm, 'm-0 flex justify-between font-semibold text-ink')}>
        <span>Total</span>
        <span className="erp-num">{formatMoney(order.total, order.currency)}</span>
      </p>
      {order.pay_state === 'checking' && (
        <p role="status" className={cn(chromeText.sm, 'm-0 text-warn')}>
          A payment arrived for this order and is not in your books, so the order cannot be
          accepted. Look at it under Settings, Online payments, give the money back in your payment
          account, and decline the order.
        </p>
      )}
      {(order.held ?? 0) > 0 && (
        <p className={cn(chromeText.sm, 'm-0 text-ink2')}>
          {`The guest paid ${money(order.held ?? 0)} online. Nothing is collected at the till unless the sale comes to more.`}
        </p>
      )}
      {(order.refund_due ?? 0) > 0 && (
        <p role="status" className={cn(chromeText.sm, 'm-0 text-bad')}>
          {`${money(order.refund_due ?? 0)} has to go back to the guest’s card. `}
          {order.refund_problem
            ? `${order.refund_problem} It is tried again by itself; press Refund now to try at once.`
            : 'It goes back by itself in a minute.'}
        </p>
      )}
      {children}
    </li>
  );
}

/**
 * The guests' orders at the till: accept one with the time it will be ready,
 * which sends it to the kitchen, decline it, mark it ready, or put it in the
 * till's cart to take its money. Without a shift they are only shown.
 */
export function OnlineOrdersSheet({
  online,
  web,
  shift,
  parking,
  inHand,
  onClose,
}: {
  readonly online: boolean;
  readonly web: OnlineOrders;
  /** The till and shift that deals with them; none for somebody without a till of their own. */
  readonly shift: TillShift | null;
  readonly parking: ReturnType<typeof useSaleParking>;
  /** The online order in the till's cart already. */
  readonly inHand: OnlineOrderRef | null;
  readonly onClose: () => void;
}) {
  const toast = useToast();
  const timeZone = useErpCompany()?.timezone;
  const [busy, setBusy] = useState('');
  const working = useRef(false);
  const latest = useRef(parking);
  latest.current = parking;

  /** Puts the order in the till's cart, or goes back to the cart that has it. */
  const takePayment = async (order: OnlineOrder, registerId: string) => {
    if (inHand?.id !== order.id) {
      const kept = parking.carts.find((c) => c.onlineOrder?.id === order.id);
      if (kept) await parking.resume(kept.id);
      else {
        const cart = await cartOfOrder(order, registerId);
        if (!latest.current.bring(cart)) return;
      }
    }
    onClose();
  };

  const print = async (registerId: string, ticket: object, items: readonly object[]) => {
    try {
      await printKitchenTicket(
        kitchenTicketPrint(ticket, items),
        await readTableService(registerId),
      );
    } catch (err) {
      toast.push(
        `The kitchen display has the order, but it did not print: ${errorText(err, 'the printer did not answer')}. Print it again from Kitchen display.`,
        'warn',
      );
    }
  };

  /** One order at a time; whatever comes of it, the list then shows where each one stands. */
  const act = async (order: OnlineOrder, what: () => Promise<unknown>, done: string) => {
    if (working.current) return;
    working.current = true;
    setBusy(order.id);
    try {
      await what();
      if (done) toast.push(done, 'success');
    } catch (err) {
      toast.push(errorText(err, 'The server did not answer. Check the order again.'), 'error');
    } finally {
      working.current = false;
      setBusy('');
      web.reload();
      invalidateErpResources('pos:kds:', 'pos:hospitality-floor');
    }
  };

  const actionsOf = (order: OnlineOrder, at: TillShift): Actions => ({
    onAccept: (minutes) =>
      void act(
        order,
        async () => {
          const accepted = await acceptOnlineOrder(at, order, minutes);
          void print(at.registerId, accepted.ticket, accepted.items ?? []);
        },
        `${order.number} is accepted and sent to the kitchen`,
      ),
    onDecline: (reason) =>
      void act(
        order,
        () => declineOnlineOrder(at, order, reason),
        `${order.number} is ${order.status === 'new' ? 'declined' : 'cancelled'}`,
      ),
    onReady: () =>
      void act(order, () => markOnlineOrderReady(at, order), `${order.number} is ready`),
    onTakePayment: () => void act(order, () => takePayment(order, at.registerId), ''),
    onRefund: () =>
      void act(
        order,
        async () => {
          const after = await refundOnlineOrder(at, order);
          if ((after.refund_due ?? 0) > 0)
            throw new Error(
              after.refund_problem || 'The refund was not made. Try again in a minute.',
            );
        },
        `The payment for ${order.number} is on its way back to the guest`,
      ),
  });

  return (
    <Sheet
      open
      onClose={onClose}
      title="Online orders"
      subtitle="Sent by guests from your ordering page"
    >
      <BrowserAlertsToggle
        alerts={web.alerts}
        className="mb-2"
        offLabel="Notify me about new orders"
        onText="This browser notifies you about new orders while the till stays open in a tab."
      />
      <BackgroundPushToggle registerId={shift?.registerId ?? ''} className="mb-3" />
      {!online ? (
        <p role="status" className={cn(chromeText.sm, 'm-0 text-warn')}>
          Online orders need a connection. They are kept, and show here once the till is back
          online.
        </p>
      ) : web.error && web.orders.length === 0 ? (
        <LoadFailed quiet what="the online orders" error={web.error} onRetry={web.reload} />
      ) : !web.loaded ? (
        <Skeleton className="h-28 w-full" ariaLabel="Looking for online orders" />
      ) : web.orders.length === 0 ? (
        <EmptyState
          className="py-6"
          icon={<ShoppingBagIcon />}
          title="No online order is waiting"
          hint="New orders show here by themselves."
        />
      ) : (
        <div className="flex flex-col gap-3">
          {web.error && (
            <p role="status" className={cn(chromeText.sm, 'm-0 text-warn')}>
              This list may be out of date: the server did not answer. It is tried again by itself.
            </p>
          )}
          {!shift && (
            <p role="status" className={cn(chromeText.sm, 'm-0 text-ink2')}>
              Open your own till to accept these orders or take their money.
            </p>
          )}
          <ul aria-label="Online orders" className="m-0 flex list-none flex-col gap-3 p-0">
            {web.orders.map((order) => (
              <OrderCard key={order.id} order={order} timeZone={timeZone}>
                {shift && (
                  <OrderActions
                    // Accepted, it asks something else.
                    key={`${order.status}:${order.pay_state ?? ''}`}
                    order={order}
                    prepMinutes={web.prepMinutes}
                    busy={busy === order.id}
                    {...actionsOf(order, shift)}
                  />
                )}
                <OnlineOrderMessages registerId={shift?.registerId ?? ''} orderId={order.id} />
              </OrderCard>
            ))}
          </ul>
        </div>
      )}
    </Sheet>
  );
}
