import { useEffect, useState } from 'react';
import { useLocation } from 'react-router-dom';
import { CalendarXIcon } from 'lucide-react';
import { Btn, Chip, EmptyState, Skeleton } from '@linearbits/sdk/ui';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ConfirmDialog } from '@erp/components/Sheet';
import {
  cancelBookingVisit,
  fetchBookingVisit,
  fetchMoveTimes,
  moveBookingVisit,
  type BookingVisit,
} from '@erp/platform/bookingApi';
import {
  BookingFrame,
  bookingError,
  TimePicker,
  VisitFacts,
  visitDay,
  visitTime,
} from './bookingParts';
import { useErpPageTitle } from './PublicSiteFrame';

const STATUS = {
  booked: { label: 'Booked', tone: 'good' },
  cancelled: { label: 'Cancelled', tone: 'bad' },
  done: { label: 'Past', tone: 'muted' },
} as const;

/** `/erp/book/manage#<token>`: a customer's own booking, to move or cancel it. */
export function BookingVisitPage() {
  const token = decodeURIComponent(useLocation().hash.slice(1));
  return <Visit key={token} token={token} />;
}

function Visit({ token }: { readonly token: string }) {
  const [visit, setVisit] = useState<BookingVisit | null>(null);
  const [missing, setMissing] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState('');
  const [moving, setMoving] = useState(false);
  const [start, setStart] = useState('');
  const [cancelling, setCancelling] = useState(false);
  const [busy, setBusy] = useState(false);
  const [refusals, setRefusals] = useState(0);
  useErpPageTitle('Your booking');

  useEffect(() => {
    const ctrl = new AbortController();
    fetchBookingVisit(token, ctrl.signal)
      .then((next) => {
        if (!ctrl.signal.aborted) setVisit(next);
      })
      .catch((err: unknown) => {
        if (!ctrl.signal.aborted) setMissing(bookingError(err, 'This booking link is not valid.'));
      });
    return () => ctrl.abort();
  }, [token]);

  if (missing)
    return (
      <BookingFrame title="Your booking">
        <EmptyState
          icon={<CalendarXIcon />}
          title={missing}
          hint="Open the link in your newest email about this booking."
        />
      </BookingFrame>
    );
  if (!visit)
    return (
      <BookingFrame title="Your booking">
        <Skeleton className="h-24 w-full" />
      </BookingFrame>
    );

  const change = async (run: () => Promise<BookingVisit>, done: string) => {
    if (busy) return;
    setBusy(true);
    setError(null);
    setNotice('');
    try {
      setVisit(await run());
      setNotice(done);
      setMoving(false);
    } catch (err) {
      setError(bookingError(err, 'That did not work. Please try again.'));
      setRefusals((n) => n + 1);
    } finally {
      setStart('');
      setCancelling(false);
      setBusy(false);
    }
  };
  const zone = visit.company.time_zone;
  const status = STATUS[visit.status];

  return (
    <BookingFrame company={visit.company} title="Your booking">
      {error && <ErpFormError>{error}</ErpFormError>}
      <div role="status" className="flex flex-wrap items-center gap-2 text-sm text-ink">
        <Chip tone={status.tone}>{status.label}</Chip>
        {notice}
      </div>
      <VisitFacts visit={visit} />
      {visit.why && <p className="m-0 text-sm text-ink2">{visit.why}</p>}
      {!moving && (visit.can_move || visit.can_cancel) && (
        <div className="flex flex-wrap gap-2">
          {visit.can_move && (
            <Btn variant="primary" disabled={busy} onClick={() => setMoving(true)}>
              Change the time
            </Btn>
          )}
          {visit.can_cancel && (
            <Btn variant="ghost" disabled={busy} onClick={() => setCancelling(true)}>
              Cancel the booking
            </Btn>
          )}
        </div>
      )}
      {moving && visit.first_day && visit.last_day && (
        <>
          <TimePicker
            load={(from, days, signal) => fetchMoveTimes(token, from, days, signal)}
            resetKey={String(refusals)}
            firstDay={visit.first_day}
            lastDay={visit.last_day}
            timeZone={zone}
            value={start}
            onPick={setStart}
          />
          <div className="flex flex-wrap items-center gap-2">
            <Btn
              variant="primary"
              loading={busy}
              disabled={!start}
              onClick={() =>
                void change(() => moveBookingVisit(token, start), 'The time was changed.')
              }
            >
              {start
                ? `Move to ${visitDay(start, zone)}, ${visitTime(start, zone)}`
                : 'Choose a time'}
            </Btn>
            <Btn
              variant="quiet"
              disabled={busy}
              onClick={() => {
                setMoving(false);
                setStart('');
              }}
            >
              Keep it as it is
            </Btn>
          </div>
        </>
      )}
      <ConfirmDialog
        open={cancelling}
        title="Cancel this booking?"
        body={`${visit.service}, ${visitDay(visit.start, zone)}, ${visitTime(visit.start, zone)}.`}
        confirmLabel="Cancel the booking"
        cancelLabel="Keep it"
        tone="danger"
        busy={busy}
        onConfirm={() => void change(() => cancelBookingVisit(token), 'The booking was cancelled.')}
        onClose={() => setCancelling(false)}
      />
    </BookingFrame>
  );
}
