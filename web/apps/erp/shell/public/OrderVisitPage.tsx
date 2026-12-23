import { useRef, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { ShoppingBagIcon } from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, Skeleton } from '@linearbits/sdk/ui';
import { useAppRuntime } from '@/lib/runtime/RuntimeContext';
import { ErpApiError } from '@erp-platform/api/http';
import { LIVE_QUERY } from '@erp-platform/api/liveQuery';
import { formatMoney } from '@erp/kit/format';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ConfirmDialog } from '@erp/components/Sheet';
import { bookingError } from './bookingParts';
import { CompanyPanel, useCompanyPageTitle, usePageToken } from './CompanyPage';
import { cancelOrderVisit, fetchOrderVisit, type OrderVisit } from './orderApi';
import { LineDetail, OrderFrame, OrderTotals, orderTime } from './orderParts';

const LOOK_EVERY_MS = 20_000;

/** `/erp/order/status#<token>`: a guest's own order, to follow it or call it off. */
export function OrderVisitPage() {
  const token = usePageToken();
  return <Visit key={token} token={token} />;
}

const isOver = ({ status }: OrderVisit) =>
  status === 'completed' || status === 'declined' || status === 'cancelled';

/** Where the order stands, and what the guest can expect. */
function standing(visit: OrderVisit): { readonly title: string; readonly detail: string } {
  const zone = visit.company.time_zone;
  const delivery = visit.order_type === 'delivery';
  const at = (iso: string | undefined) => (iso ? orderTime(iso, zone) : '');
  switch (visit.status) {
    case 'new':
      return {
        title: 'We received your order',
        detail: visit.wanted_at
          ? `You asked for ${at(visit.wanted_at)}. We confirm it here in a moment.`
          : 'We confirm it here in a moment, with the time it is ready.',
      };
    case 'accepted':
      return {
        title: 'Your order is being prepared',
        detail: visit.ready_at ? `It is ready at ${at(visit.ready_at)}.` : '',
      };
    case 'ready':
      return {
        title: delivery ? 'Your order is on its way' : 'Your order is ready',
        detail: delivery ? '' : 'You can collect it now.',
      };
    case 'completed':
      return { title: 'Your order was handed over', detail: 'Enjoy your meal.' };
    case 'declined':
      return {
        title: 'We cannot take your order',
        detail: visit.reason ?? '',
      };
    case 'cancelled':
      // One the shop never finished is closed for the guest, with the reason.
      return {
        title: visit.reason ? 'This order was closed' : 'You cancelled this order',
        detail: visit.reason ?? '',
      };
  }
}

function Visit({ token }: { readonly token: string }) {
  const { queryClient } = useAppRuntime();
  const queryKey = ['erp', 'guest', 'order', token];
  const query = useQuery(
    {
      queryKey,
      queryFn: ({ signal }) => fetchOrderVisit(token, signal),
      ...LIVE_QUERY,
      // Looked at again by itself, and when the guest comes back to the page.
      staleTime: 0,
      enabled: ({ state }) => !(state.data && isOver(state.data)),
      refetchInterval: LOOK_EVERY_MS,
      refetchOnWindowFocus: 'always',
    },
    queryClient,
  );
  // What the last answer said holds until the next one, not until it is asked for.
  const failed = useRef<unknown>(null);
  if (query.error) failed.current = query.error;
  else if (query.data) failed.current = null;
  const failure = failed.current;
  // A lost connection leaves what was read last on screen; a link that no longer works does not.
  const dead = failure instanceof ErpApiError && failure.status === 404;
  const visit = dead ? null : (query.data ?? null);
  const missing = failure ? bookingError(failure, 'This order link is not valid.') : null;
  const stale = failure !== null;
  const [error, setError] = useState<string | null>(null);
  const [cancelling, setCancelling] = useState(false);
  const [busy, setBusy] = useState(false);
  const over = visit !== null && isOver(visit);
  useCompanyPageTitle('Your order', visit?.company.name);

  if (!visit)
    return (
      <OrderFrame title="Your order">
        <CompanyPanel>
          {missing ? (
            <EmptyState
              icon={<ShoppingBagIcon />}
              title={missing}
              hint="Open the link you were given when you sent the order, or call the restaurant."
            />
          ) : (
            <Skeleton className="h-24 w-full" ariaLabel="Loading your order" />
          )}
        </CompanyPanel>
      </OrderFrame>
    );

  const cancel = async () => {
    setBusy(true);
    setError(null);
    try {
      const next = await cancelOrderVisit(token);
      void queryClient.cancelQueries({ queryKey, exact: true });
      queryClient.setQueryData(queryKey, next);
    } catch (err) {
      setError(bookingError(err, 'Could not cancel the order. Please call the restaurant.'));
    } finally {
      setBusy(false);
      setCancelling(false);
    }
  };
  const { title, detail } = standing(visit);
  const money = (n: number) => formatMoney(n, visit.currency);

  return (
    <OrderFrame company={visit.company} title={`Your order ${visit.number}`}>
      <CompanyPanel>
        {error && <ErpFormError>{error}</ErpFormError>}
        <div role="status" className="flex flex-col gap-1">
          <p className="m-0 text-base font-semibold text-ink">{title}</p>
          {detail && (
            <p dir="auto" className="m-0 text-sm text-ink2">
              {detail}
            </p>
          )}
        </div>
        {!over && (
          <p className={cn(chromeText.sm, 'm-0 text-ink3')}>
            {stale
              ? 'No connection right now. This page tries again by itself.'
              : 'This page refreshes by itself. Keep it open, or save its link: no email is sent.'}
          </p>
        )}
        <ul className="m-0 flex list-none flex-col divide-y divide-edge/60 border-t border-edge p-0">
          {visit.lines.map((line, index) => (
            <li key={index} className="flex items-start gap-3 py-2 text-sm text-ink">
              {!line.delivery_fee && <span className="tabular-nums">{`${line.quantity} ×`}</span>}
              <span className="min-w-0 flex-1">
                <span dir="auto" className="block break-words">
                  {line.name}
                </span>
                <LineDetail choices={(line.modifiers ?? []).map((m) => m.name)} note={line.note} />
              </span>
              <span className="tabular-nums">{money(line.gross)}</span>
            </li>
          ))}
        </ul>
        <OrderTotals order={visit} />
        {!over && (
          <p className="m-0 text-sm text-ink2">
            {visit.order_type === 'delivery' ? 'You pay on delivery.' : 'You pay when you collect.'}
          </p>
        )}
        {visit.status === 'new' && (
          <Btn variant="ghost" className="w-fit" onClick={() => setCancelling(true)}>
            Cancel the order
          </Btn>
        )}
      </CompanyPanel>
      <ConfirmDialog
        open={cancelling}
        title="Cancel this order?"
        body="The restaurant has not started on it yet."
        confirmLabel="Cancel the order"
        cancelLabel="Keep it"
        tone="danger"
        busy={busy}
        onConfirm={() => void cancel()}
        onClose={() => setCancelling(false)}
      />
    </OrderFrame>
  );
}
