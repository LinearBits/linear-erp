import { useEffect, useState } from 'react';
import { useLocation } from 'react-router-dom';
import { MailCheckIcon, MailXIcon } from 'lucide-react';
import { Btn, EmptyState, Skeleton } from '@linearbits/sdk/ui';
import { ErpFormError } from '@erp/components/ErpFormError';
import { fetchStopEmailsLink, stopEmails, type StopEmailsLink } from '@erp/platform/stopEmailsApi';
import { BookingFrame, bookingError } from './bookingParts';
import { useErpPageTitle } from './PublicSiteFrame';

const TITLE = 'Stop these emails';
/** What a test mail carries in place of a customer's secret. */
const EXAMPLE = 'example';

/** `/erp/stop-emails#<secret>`: the way out of a company's marketing mail, without signing in. */
export function StopEmailsPage() {
  const token = decodeURIComponent(useLocation().hash.slice(1));
  useErpPageTitle(TITLE);
  return (
    <BookingFrame title={TITLE}>
      {token === EXAMPLE ? (
        <EmptyState
          icon={<MailCheckIcon />}
          title="This was a test email"
          hint="Your customers stop your emails here, by the link in theirs."
        />
      ) : (
        <Stop key={token} token={token} />
      )}
    </BookingFrame>
  );
}

function Stop({ token }: { readonly token: string }) {
  const [link, setLink] = useState<StopEmailsLink | null>(null);
  const [missing, setMissing] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    const ctrl = new AbortController();
    fetchStopEmailsLink(token, ctrl.signal)
      .then((next) => {
        if (!ctrl.signal.aborted) setLink(next);
      })
      .catch((err: unknown) => {
        if (!ctrl.signal.aborted) setMissing(bookingError(err, 'This link is not valid any more.'));
      });
    return () => ctrl.abort();
  }, [token]);

  if (missing)
    return (
      <EmptyState
        icon={<MailXIcon />}
        title={missing}
        hint="Use the link in your newest email, or answer that email and ask them to stop."
      />
    );
  if (!link) return <Skeleton ariaLabel="Loading" className="h-24 w-full" />;
  if (link.stopped)
    return (
      <div role="status">
        <EmptyState
          icon={<MailCheckIcon />}
          title={`${link.company} will not send you offers any more`}
          hint="You may still get emails about something you bought or booked."
        />
      </div>
    );
  const stop = async () => {
    setBusy(true);
    setError(null);
    try {
      setLink(await stopEmails(token));
    } catch (err) {
      setError(bookingError(err, 'That did not work. Please try again.'));
    } finally {
      setBusy(false);
    }
  };
  return (
    <>
      {error && <ErpFormError>{error}</ErpFormError>}
      <p className="m-0 text-sm text-ink2">
        {link.company} sends you offers because you agreed to get them. You can stop that here.
        Emails about something you bought or booked still reach you.
      </p>
      <div>
        <Btn variant="primary" loading={busy} onClick={() => void stop()}>
          Stop the offers
        </Btn>
      </div>
    </>
  );
}
