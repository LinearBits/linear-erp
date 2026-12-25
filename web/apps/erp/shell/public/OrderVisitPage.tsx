import { useEffect, useRef, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { useNavigate, useSearchParams } from 'react-router-dom';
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
import { cameBackAs, usePaidRead, type CameBack } from './OnlinePayment';
import { OrderAlerts, useOrderAlerts } from './OrderAlerts';
import { cancelOrderVisit, fetchOrderPaid, fetchOrderVisit, type OrderVisit } from './orderApi';
import { keepOrderLink, keptOrderLink } from './orderLink';
import { LineDetail, OrderFrame, OrderTotals, orderTime } from './orderParts';
import { OrderPay, unpaidStanding } from './OrderPay';

const LOOK_EVERY_MS = 20_000;

/**
 * `/erp/order/status#<token>`: a guest's own order, to follow it or call it off.
 * A guest who paid comes back to `/erp/order/status?pay=…` without the link,
 * which this tab kept.
 */
export function OrderVisitPage() {
  const inAddress = usePageToken();
  const [params] = useSearchParams();
  const navigate = useNavigate();
  const [arrival] = useState(() => {
    const cameBack = cameBackAs(params.get('pay'));
    return { cameBack, token: cameBack && !inAddress ? keptOrderLink() : '' };
  });
  const token = inAddress || arrival.token;
  const returning = params.has('pay');
  useEffect(() => {
    if (!returning) return;
    keepOrderLink('');
    void navigate(
      { search: '', hash: token ? `#${encodeURIComponent(token)}` : '' },
      { replace: true },
    );
  }, [returning, token, navigate]);
  if (arrival.cameBack && !token)
    return (
      <OrderFrame title="Your order">
        <CompanyPanel>
          <EmptyState
            icon={<ShoppingBagIcon />}
            title="Open your order link again"
            hint="This tab no longer knows which order you were paying. Open the link you were given when you sent the order: it shows whether the order is paid."
          />
        </CompanyPanel>
      </OrderFrame>
    );
  return <Visit key={token} token={token} cameBack={arrival.cameBack} />;
}

/** How the guest hears about the order besides this page. */
function alsoTold({ emailed, texted }: OrderVisit): string {
  if (emailed && texted) return 'We also email and text you when your order changes.';
  if (emailed) return 'We also email you when your order changes.';
  if (texted) return 'We also text you when your order changes.';
  return 'Keep it open, or save its link: no email or text message is sent.';
}

const isOver = ({ status }: OrderVisit) =>
  status === 'completed' || status === 'declined' || status === 'cancelled';

/** Nothing about the order changes any more, its money included. */
const isSettled = (visit: OrderVisit) => isOver(visit) && visit.pay?.state !== 'returning';

/** Where the order stands, and what the guest can expect. */
function standing(visit: OrderVisit): { readonly title: string; readonly detail: string } {
  const zone = visit.company.time_zone;
  const delivery = visit.order_type === 'delivery';
  const at = (iso: string | undefined) => (iso ? orderTime(iso, zone) : '');
  const unpaid = unpaidStanding(visit);
  if (unpaid) return unpaid;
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

function Visit({
  token,
  cameBack,
}: {
  readonly token: string;
  readonly cameBack: CameBack | null;
}) {
  const { queryClient } = useAppRuntime();
  const queryKey = ['erp', 'guest', 'order', token];
  const alerts = useOrderAlerts();
  const paid = usePaidRead(
    cameBack,
    (signal) => fetchOrderVisit(token, signal),
    (signal) => fetchOrderPaid(token, signal),
  );
  const query = useQuery(
    {
      queryKey,
      queryFn: ({ signal }) => paid.read(signal),
      ...LIVE_QUERY,
      // Looked at again by itself, and when the guest comes back to the page.
      staleTime: 0,
      enabled: ({ state }) => !(state.data && isSettled(state.data)),
      refetchInterval: LOOK_EVERY_MS,
      // A guest who asked to be notified is looked for while the page is out of sight too.
      refetchIntervalInBackground: alerts.state === 'on',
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
              : `This page refreshes by itself. ${alsoTold(visit)}`}
          </p>
        )}
        <OrderAlerts alerts={alerts} visit={visit} title={title} detail={detail} over={over} />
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
        {visit.pay ? (
          <OrderPay
            visit={visit}
            token={token}
            cameBack={cameBack}
            onCheck={() => {
              paid.askNext();
              void query.refetch();
            }}
          />
        ) : (
          !over && (
            <p className="m-0 text-sm text-ink2">
              {visit.order_type === 'delivery'
                ? 'You pay on delivery.'
                : 'You pay when you collect.'}
            </p>
          )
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
        body={
          visit.pay?.state === 'paid'
            ? 'The restaurant has not started on it yet. Your payment goes back to your card.'
            : 'The restaurant has not started on it yet.'
        }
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
