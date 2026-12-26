import { useEffect, useRef, useState } from 'react';
import { Btn, chromeText, cn } from '@linearbits/sdk/ui';
import { ErpApiError } from '@erp-platform/api/http';
import { ErpFormError } from '@erp/components/ErpFormError';
import type { OnlinePayment, SharedDocument } from '@erp/platform/sharedDocumentApi';
import { CompanyPanel } from './CompanyPage';
import { said } from './DocumentView';

/** How a reader came back from the payment provider's page (`?pay=`). */
export type CameBack = 'done' | 'back';

export const cameBackAs = (value: string | null): CameBack | null =>
  value === 'done' || value === 'back' ? value : null;

/** The provider's page, when it is an address a payer may be sent to. */
export function paymentPage(url: string): string | null {
  try {
    const page = new URL(url);
    return page.protocol === 'https:' ? page.href : null;
  } catch {
    return null;
  }
}

type Read<T> = (signal: AbortSignal) => Promise<T>;

/**
 * Reads a document, asking the payment provider first when its reader has just
 * come back from paying or presses "Check again".
 */
export function usePaidRead<T>(cameBack: CameBack | null, plain: Read<T>, asked: Read<T>) {
  const ask = useRef(cameBack !== null);
  return {
    read: async (signal: AbortSignal) => {
      if (!ask.current) return plain(signal);
      const out = await asked(signal);
      ask.current = false;
      return out;
    },
    askNext: () => {
      ask.current = true;
    },
  };
}

const NOT_OPENED = 'The payment page could not be opened. Please try again.';

function standing(online: OnlinePayment, seller: string, cameBack: CameBack | null): string | null {
  const on = online.at
    ? ` on ${new Intl.DateTimeFormat(undefined, { dateStyle: 'long' }).format(new Date(online.at))}`
    : '';
  switch (online.state) {
    case 'paid':
      return `Payment received${on}. Thank you.`;
    case 'received':
      return `Payment received${on}. ${seller} is checking it against this invoice. You do not need to pay again.`;
    case 'processing':
      return 'Your payment is on its way. Some ways to pay take a few days to arrive. You do not need to pay again.';
    case 'ready':
      if (online.last === 'failed')
        return 'Your last payment did not go through. No money was taken. You can try again.';
      if (online.last === 'expired')
        return 'The payment page you opened has closed. No money was taken. You can start again.';
      if (cameBack === 'done')
        return 'We have not heard that you paid yet. If you did, wait a minute and press Check again before you pay a second time.';
      if (cameBack === 'back')
        return 'You came back without paying. You can pay when you are ready.';
      return null;
  }
}

/**
 * Paying an invoice online, on a page of the company. What it says comes from
 * the server only: the address a reader comes back by proves nothing.
 */
export function PayOnline({
  doc,
  cameBack,
  start,
  onCheck,
}: {
  readonly doc: SharedDocument;
  readonly cameBack: CameBack | null;
  /** Asks for the provider's page; the server names the amount. */
  readonly start: () => Promise<{ readonly url: string }>;
  /** Reads the document again, asking the provider first. */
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

  const online = doc.online;
  if (!online && !error) return null;
  const pay = async () => {
    if (busy) return;
    setBusy(true);
    setError(null);
    try {
      const page = paymentPage((await start()).url);
      if (!page) throw new Error(NOT_OPENED);
      window.location.assign(page);
    } catch (err) {
      setError(said(err, NOT_OPENED));
      setBusy(false);
      if (err instanceof ErpApiError && err.status === 409) onCheck();
    }
  };
  const seller = doc.seller.name;
  const note = online ? standing(online, seller, cameBack) : null;
  const ready = online?.state === 'ready';
  const partly = ready && online.partly === true;
  return (
    <CompanyPanel label={ready ? 'Pay online' : 'Your payment'}>
      <h2 className="m-0 text-base font-semibold text-ink">
        {ready ? 'Pay online' : 'Your payment'}
      </h2>
      {error && <ErpFormError>{error}</ErpFormError>}
      {note && (
        <p role="status" className="m-0 text-sm font-medium wrap-anywhere text-ink">
          {note}
        </p>
      )}
      {ready && (
        <>
          {partly && (
            <p className="m-0 text-sm text-ink2">
              {`Part of this invoice is paid. ${online.amount ?? ''} is still due.`}
            </p>
          )}
          <div className="flex flex-wrap gap-2">
            <Btn variant="primary" loading={busy} onClick={() => void pay()}>
              {`Pay ${online.amount ?? ''} now`}
            </Btn>
            {cameBack === 'done' && !online.last && (
              <Btn variant="ghost" disabled={busy} onClick={onCheck}>
                Check again
              </Btn>
            )}
          </div>
          <p className={cn(chromeText.sm, 'm-0 text-ink3')}>
            {`You pay on the secure page of the payment service ${seller} uses. ${seller} does not see your card or bank details.`}
          </p>
        </>
      )}
      {online?.state === 'processing' && (
        <Btn variant="ghost" className="w-fit" onClick={onCheck}>
          Check again
        </Btn>
      )}
    </CompanyPanel>
  );
}
