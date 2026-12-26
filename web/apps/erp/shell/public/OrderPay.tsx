import { useEffect, useRef, useState } from 'react';
import { Btn, chromeText, cn } from '@linearbits/sdk/ui';
import { ErpApiError } from '@erp-platform/api/http';
import { formatMoney } from '@erp/kit/format';
import { ErpFormError } from '@erp/components/ErpFormError';
import { bookingError } from './bookingParts';
import { paymentPage, type CameBack } from './OnlinePayment';
import { payOrderVisit, type OrderVisit } from './orderApi';
import { keepOrderLink } from './orderLink';
import { orderTime } from './orderParts';

const NOT_OPENED = 'The payment page could not be opened. Please try again.';

/** Opens the payment provider's page for the order behind a guest's link. */
export async function leaveToPay(token: string): Promise<void> {
  const page = paymentPage((await payOrderVisit(token)).url);
  if (!page) throw new Error(NOT_OPENED);
  keepOrderLink(token);
  window.location.assign(page);
}

/** What the guest reads about a payment that has not arrived, or is going back. */
export function payNote(visit: OrderVisit, cameBack: CameBack | null): string | null {
  const pay = visit.pay;
  if (!pay) return null;
  const money = (n: number) => formatMoney(n, visit.currency);
  if ((pay.returning ?? 0) > 0)
    return `${money(pay.returning ?? 0)} is going back to your card. It can take a few days to arrive.`;
  if ((pay.returned ?? 0) > 0)
    return `${money(pay.returned ?? 0)} went back to your card. It can take a few days to show.`;
  if (pay.state === 'paid') return `Paid online: ${money(pay.amount)}.`;
  if (pay.state !== 'awaiting') return null;
  if (pay.last === 'failed')
    return 'Your last payment did not go through. No money was taken. You can try again.';
  if (pay.last === 'expired')
    return 'The payment page you opened has closed. No money was taken. You can start again.';
  if (cameBack === 'done')
    return 'We have not heard that you paid yet. If you did, wait a minute and press Check again before you pay a second time.';
  if (cameBack === 'back') return 'You came back without paying. You can pay when you are ready.';
  return null;
}

/**
 * Paying an order on the provider's page. What it says comes from the server
 * only: the address a guest comes back by proves nothing.
 */
export function OrderPay({
  visit,
  token,
  cameBack,
  onCheck,
}: {
  readonly visit: OrderVisit;
  readonly token: string;
  readonly cameBack: CameBack | null;
  /** Reads the order again, asking the provider first. */
  readonly onCheck: () => void;
}) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const check = useRef(onCheck);
  check.current = onCheck;
  useEffect(() => {
    // The browser's Back button can bring this very page back, still waiting.
    const shown = (event: PageTransitionEvent) => {
      if (!event.persisted) return;
      setBusy(false);
      check.current();
    };
    window.addEventListener('pageshow', shown);
    return () => window.removeEventListener('pageshow', shown);
  }, []);

  const pay = visit.pay;
  if (!pay) return null;
  const start = async () => {
    if (busy) return;
    setBusy(true);
    setError(null);
    try {
      await leaveToPay(token);
    } catch (err) {
      setError(bookingError(err, NOT_OPENED));
      setBusy(false);
      if (err instanceof ErpApiError && err.status === 409) onCheck();
    }
  };
  const note = payNote(visit, cameBack);
  const awaiting = pay.state === 'awaiting';
  const seller = visit.company.name;
  if (!note && !error && !awaiting && pay.state !== 'processing') return null;
  return (
    <div className="flex flex-col gap-2">
      {error && <ErpFormError>{error}</ErpFormError>}
      {note && (
        <p role="status" className="m-0 text-sm font-medium wrap-anywhere text-ink">
          {note}
        </p>
      )}
      {awaiting && pay.can_pay && (
        <>
          <div className="flex flex-wrap gap-2">
            <Btn variant="primary" loading={busy} onClick={() => void start()}>
              {`Pay ${formatMoney(pay.amount, visit.currency)} now`}
            </Btn>
            {cameBack === 'done' && !pay.last && (
              <Btn variant="ghost" disabled={busy} onClick={onCheck}>
                Check again
              </Btn>
            )}
          </div>
          <p className={cn(chromeText.sm, 'm-0 text-ink3')}>
            {`You pay on the secure page of the payment service ${seller} uses. ${seller} does not see your card details.`}
          </p>
        </>
      )}
      {awaiting && !pay.can_pay && (
        <p className="m-0 text-sm text-ink2">
          Paying online is not possible right now. Please call the restaurant.
        </p>
      )}
      {pay.state === 'processing' && (
        <Btn variant="ghost" className="w-fit" onClick={onCheck}>
          Check again
        </Btn>
      )}
    </div>
  );
}

/** Where an order that waits for its payment stands, in place of "we received it". */
export function unpaidStanding(
  visit: OrderVisit,
): { readonly title: string; readonly detail: string } | null {
  const pay = visit.pay;
  if (!pay || visit.status !== 'new') return null;
  switch (pay.state) {
    case 'awaiting':
      return {
        title: 'Pay to send your order to the kitchen',
        detail: pay.until
          ? `We start on it once it is paid. Pay by ${orderTime(pay.until, visit.company.time_zone)}, or the order is called off.`
          : 'We start on it once it is paid.',
      };
    case 'processing':
      return {
        title: 'Your payment is on its way',
        detail: 'We start on your order once it arrives. You do not need to pay again.',
      };
    case 'checking':
      return {
        title: 'We are checking your payment',
        detail:
          'Your payment arrived and we are checking it against your order. You do not need to pay again. Call us if you have a question.',
      };
    default:
      return null;
  }
}
