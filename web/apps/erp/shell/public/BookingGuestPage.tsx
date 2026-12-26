import { useEffect, useRef, useState, type FormEvent } from 'react';
import { Link, useParams } from 'react-router-dom';
import { CalendarXIcon, CheckCircle2Icon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  EmptyState,
  Field,
  focusRing,
  Skeleton,
  TextArea,
  TextInput,
} from '@linearbits/sdk/ui';
import { formatMoney } from '@erp/kit/format';
import { ErpFormError } from '@erp/components/ErpFormError';
import {
  bookVisit,
  fetchBookingPage,
  fetchBookingTimes,
  type BookingServiceOffer,
  type BookingVisit,
  type PublicBookingPage,
} from '@erp/platform/bookingApi';
import {
  BookingFrame,
  bookingError,
  TimePicker,
  VisitFacts,
  visitDay,
  visitTime,
} from './bookingParts';
import { useCompanyPageTitle } from './CompanyPage';
import { useGuestRead } from './useGuestRead';

export function BookingGuestPage() {
  const { link = '' } = useParams();
  return <BookingDesk key={link} link={link} />;
}

function BookingDesk({ link }: { readonly link: string }) {
  const { data: page, error: failure } = useGuestRead(['booking-page', link], (signal) =>
    fetchBookingPage(link, signal),
  );
  const error = failure ? bookingError(failure, 'This booking page is not available.') : null;
  const [booked, setBooked] = useState<BookingVisit | null>(null);
  useCompanyPageTitle('Book online', page?.company.name);

  if (error)
    return (
      <BookingFrame title="Book online">
        <EmptyState
          icon={<CalendarXIcon />}
          title={error}
          hint="Ask the business for its current booking link."
        />
      </BookingFrame>
    );
  if (!page)
    return (
      <BookingFrame title="Book online">
        <div role="status" aria-label="Loading the booking page" className="flex flex-col gap-3">
          <Skeleton className="h-12 w-full" />
          <Skeleton className="h-40 w-full" />
        </div>
      </BookingFrame>
    );
  if (booked) return <BookedPanel visit={booked} />;
  return (
    <BookingFrame company={page.company} title="Book online">
      {page.message && <p className="m-0 text-sm whitespace-pre-wrap text-ink2">{page.message}</p>}
      {page.services.length === 0 ? (
        <EmptyState
          icon={<CalendarXIcon />}
          title="Nothing can be booked right now"
          hint="Please contact the business directly."
        />
      ) : (
        <BookingForm link={link} page={page} onBooked={setBooked} />
      )}
    </BookingFrame>
  );
}

function ServiceChoice({
  service,
  currency,
  checked,
  onChoose,
}: {
  readonly service: BookingServiceOffer;
  readonly currency: string | undefined;
  readonly checked: boolean;
  readonly onChoose: () => void;
}) {
  return (
    <label
      className={cn(
        'flex cursor-pointer items-start gap-3 rounded-md border p-3',
        checked ? 'border-accent bg-accent/10' : 'border-edge hover:border-accent/60',
      )}
    >
      <input
        type="radio"
        name="service"
        className="mt-1"
        checked={checked}
        onChange={() => onChoose()}
      />
      <span className="flex min-w-0 flex-1 flex-col">
        <span className="text-sm font-medium text-ink">{service.name}</span>
        {service.description && (
          <span className={cn(chromeText.sm, 'text-ink2')}>{service.description}</span>
        )}
      </span>
      <span className={cn(chromeText.sm, 'flex shrink-0 flex-col items-end text-ink2')}>
        {service.price ? (
          <span className="font-medium text-ink">{formatMoney(service.price, currency)}</span>
        ) : null}
        <span>{`${service.minutes} min`}</span>
      </span>
    </label>
  );
}

function BookingForm({
  link,
  page,
  onBooked,
}: {
  readonly link: string;
  readonly page: PublicBookingPage;
  readonly onBooked: (visit: BookingVisit) => void;
}) {
  const only = page.services.length === 1 ? (page.services[0]?.id ?? '') : '';
  const [service, setService] = useState(only);
  const [start, setStart] = useState('');
  const [name, setName] = useState('');
  const [email, setEmail] = useState('');
  const [phone, setPhone] = useState('');
  const [notes, setNotes] = useState('');
  const [website, setWebsite] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [refusals, setRefusals] = useState(0);
  // One id per booking: a second press, or a retry after a lost answer, is the
  // same booking. A new time is a new one.
  const requestId = useRef({ start: '', id: '' });
  const zone = page.company.time_zone;

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (busy || !service || !start) return;
    if (requestId.current.start !== `${service}:${start}`)
      requestId.current = { start: `${service}:${start}`, id: crypto.randomUUID() };
    setBusy(true);
    setError(null);
    try {
      onBooked(
        await bookVisit(link, {
          service_id: service,
          start,
          name,
          email,
          phone,
          notes,
          website,
          request_id: requestId.current.id,
        }),
      );
    } catch (err) {
      setError(bookingError(err, 'Could not book this time. Please try again.'));
      if (err instanceof Error && 'status' in err && err.status === 409) {
        setStart('');
        setRefusals((n) => n + 1);
      }
    } finally {
      setBusy(false);
    }
  };

  return (
    <form onSubmit={(e) => void submit(e)} className="flex min-w-0 flex-col gap-5">
      <fieldset className="m-0 flex min-w-0 flex-col gap-2 border-0 p-0">
        <legend className="mb-2 p-0 text-base font-semibold text-ink">What would you like?</legend>
        {page.services.map((offer) => (
          <ServiceChoice
            key={offer.id}
            service={offer}
            currency={page.currency}
            checked={offer.id === service}
            onChoose={() => {
              setService(offer.id);
              setStart('');
              setError(null);
            }}
          />
        ))}
      </fieldset>
      {error && <ErpFormError>{error}</ErpFormError>}
      {service && (
        <TimePicker
          load={(from, days, signal) => fetchBookingTimes(link, service, from, days, signal)}
          resetKey={`${service}:${refusals}`}
          firstDay={page.first_day}
          lastDay={page.last_day}
          timeZone={zone}
          value={start}
          onPick={(next) => {
            setStart(next);
            setError(null);
          }}
        />
      )}
      {service && start && (
        <section aria-label="Your details" className="flex flex-col gap-3">
          <h2 className="m-0 text-base font-semibold text-ink">Your details</h2>
          <p role="status" className="m-0 text-sm text-ink2">
            {`${visitDay(start, zone)}, ${visitTime(start, zone)}`}
          </p>
          <Field label="Name" required>
            <TextInput
              required
              maxLength={120}
              autoComplete="name"
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
          </Field>
          <Field label="Email" required hint="Only used for this booking.">
            <TextInput
              required
              type="email"
              maxLength={254}
              autoComplete="email"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
            />
          </Field>
          <Field label="Phone">
            <TextInput
              type="tel"
              maxLength={40}
              autoComplete="tel"
              value={phone}
              onChange={(e) => setPhone(e.target.value)}
            />
          </Field>
          <Field label="Anything we should know?">
            <TextArea
              rows={3}
              maxLength={1000}
              value={notes}
              onChange={(e) => setNotes(e.target.value)}
            />
          </Field>
          <div aria-hidden="true" className="absolute -left-[200vw] size-px overflow-hidden">
            <input
              tabIndex={-1}
              name="website"
              autoComplete="off"
              value={website}
              onChange={(e) => setWebsite(e.target.value)}
            />
          </div>
          <Btn type="submit" variant="primary" loading={busy} className="w-full sm:w-fit">
            Book this time
          </Btn>
        </section>
      )}
    </form>
  );
}

function confirmationText(visit: BookingVisit): string {
  if (visit.emailed && visit.texted) {
    return 'We are sending you a confirmation by email and by text message.';
  }
  if (visit.emailed) return 'We are sending you a confirmation by email.';
  if (visit.texted) return 'We are sending you a confirmation by text message.';
  return 'Write this down or keep the link below: no email is sent.';
}

function BookedPanel({ visit }: { readonly visit: BookingVisit }) {
  const heading = useRef<HTMLDivElement>(null);
  useEffect(() => heading.current?.focus(), []);
  return (
    <BookingFrame company={visit.company} title="You are booked">
      <div
        ref={heading}
        tabIndex={-1}
        role="status"
        className="flex items-start gap-2 outline-none"
      >
        <CheckCircle2Icon aria-hidden="true" className="mt-0.5 size-5 shrink-0 text-good" />
        <p className="m-0 text-sm text-ink">{confirmationText(visit)}</p>
      </div>
      <VisitFacts visit={visit} />
      {visit.token && (
        <Link
          to={`/erp/book/manage#${visit.token}`}
          className={cn(focusRing, 'w-fit text-sm font-medium text-accent hover:underline')}
        >
          Change or cancel this booking
        </Link>
      )}
    </BookingFrame>
  );
}
