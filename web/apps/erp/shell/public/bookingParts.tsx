import { useEffect, useId, useRef, useState, type ReactNode } from 'react';
import { ChevronLeftIcon, ChevronRightIcon } from 'lucide-react';
import { Btn, chromeText, cn, focusRing, Skeleton } from '@linearbits/sdk/ui';
import { addDays, dayLongLabel, dayRangeLabel } from '@erp/kit/days';
import { ErpFormError } from '@erp/components/ErpFormError';
import type { BookingCompany, BookingDay, BookingVisit } from '@erp/platform/bookingApi';
import { PublicSiteFrame } from './PublicSiteFrame';

const DAYS_SHOWN = 7;

export function bookingError(err: unknown, fallback: string): string {
  return err instanceof Error && err.message ? err.message : fallback;
}

export function visitTime(iso: string, timeZone: string): string {
  return new Intl.DateTimeFormat(undefined, { timeStyle: 'short', timeZone }).format(new Date(iso));
}

export function visitDay(iso: string, timeZone: string): string {
  return new Intl.DateTimeFormat(undefined, { dateStyle: 'full', timeZone }).format(new Date(iso));
}

/** The company's page around a visitor's step: its name, and how to reach it. */
export function BookingFrame({
  company,
  title,
  children,
}: {
  readonly company?: BookingCompany | undefined;
  readonly title: string;
  readonly children: ReactNode;
}) {
  return (
    <PublicSiteFrame showHeader={false}>
      <main className="mx-auto w-full max-w-2xl min-w-0 px-3 py-5 sm:px-6 sm:py-10">
        <header className="mb-4">
          {company && (
            <p className="m-0 text-sm font-semibold break-words text-ink2">{company.name}</p>
          )}
          <h1 className="m-0 mt-1 text-xl leading-tight font-semibold tracking-tight text-ink sm:text-2xl">
            {title}
          </h1>
        </header>
        <div className="flex min-w-0 flex-col gap-4 rounded-[var(--radius)] border border-edge bg-panel p-4 wrap-anywhere sm:p-6">
          {children}
        </div>
        {company && (company.address || company.phone || company.email) && (
          <footer className={cn(chromeText.sm, 'mt-4 flex flex-col gap-1 text-ink3')}>
            {company.address && <span>{company.address}</span>}
            {company.phone && (
              <a className={cn(focusRing, 'w-fit hover:underline')} href={`tel:${company.phone}`}>
                {company.phone}
              </a>
            )}
            {company.email && (
              <a
                className={cn(focusRing, 'w-fit hover:underline')}
                href={`mailto:${company.email}`}
              >
                {company.email}
              </a>
            )}
          </footer>
        )}
      </main>
    </PublicSiteFrame>
  );
}

export function VisitFacts({ visit }: { readonly visit: BookingVisit }) {
  const zone = visit.company.time_zone;
  return (
    <dl className="m-0 grid grid-cols-[auto_1fr] gap-x-4 gap-y-1.5 text-sm">
      <dt className="text-ink3">What</dt>
      <dd className="m-0 font-medium text-ink">{visit.service}</dd>
      <dt className="text-ink3">Day</dt>
      <dd className="m-0 font-medium text-ink">{visitDay(visit.start, zone)}</dd>
      <dt className="text-ink3">Time</dt>
      <dd className="m-0 font-medium text-ink tabular-nums">
        {`${visitTime(visit.start, zone)} to ${visitTime(visit.end, zone)}`}
        <span className="font-normal text-ink3">{` (${zone})`}</span>
      </dd>
    </dl>
  );
}

/**
 * A week of free times to pick one from. `load` is read again for each week,
 * and whenever `resetKey` changes (another service, a time that was taken).
 */
export function TimePicker({
  load,
  resetKey,
  firstDay,
  lastDay,
  timeZone,
  value,
  onPick,
}: {
  readonly load: (
    from: string,
    days: number,
    signal: AbortSignal,
  ) => Promise<readonly BookingDay[]>;
  readonly resetKey: string;
  readonly firstDay: string;
  readonly lastDay: string;
  readonly timeZone: string;
  readonly value: string;
  readonly onPick: (start: string) => void;
}) {
  const titleId = useId();
  const [from, setFrom] = useState(firstDay);
  const [days, setDays] = useState<readonly BookingDay[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [attempt, setAttempt] = useState(0);
  const read = useRef(load);
  read.current = load;

  useEffect(() => {
    const ctrl = new AbortController();
    setDays(null);
    setError(null);
    read
      .current(from, DAYS_SHOWN, ctrl.signal)
      .then((next) => {
        if (!ctrl.signal.aborted) setDays(next);
      })
      .catch((err: unknown) => {
        if (!ctrl.signal.aborted) setError(bookingError(err, 'Could not load the free times.'));
      });
    return () => ctrl.abort();
  }, [from, resetKey, attempt]);

  const step = (by: number) => {
    const next = addDays(from, by * DAYS_SHOWN);
    setFrom(next < firstDay ? firstDay : next);
  };
  const lastShown = addDays(from, DAYS_SHOWN - 1);
  const open = days?.filter((day) => day.times.length > 0) ?? [];

  return (
    <section aria-labelledby={titleId} className="flex min-w-0 flex-col gap-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 id={titleId} className="m-0 text-base font-semibold text-ink">
          Choose a time
        </h2>
        <div className="flex items-center gap-1">
          <Btn
            size="sm"
            variant="ghost"
            aria-label="Earlier days"
            disabled={from <= firstDay}
            icon={<ChevronLeftIcon aria-hidden="true" className="size-4 rtl:-scale-x-100" />}
            onClick={() => step(-1)}
          />
          <span role="status" className={cn(chromeText.sm, 'min-w-32 text-center text-ink2')}>
            {dayRangeLabel(from, lastShown > lastDay ? lastDay : lastShown)}
          </span>
          <Btn
            size="sm"
            variant="ghost"
            aria-label="Later days"
            disabled={lastShown >= lastDay}
            icon={<ChevronRightIcon aria-hidden="true" className="size-4 rtl:-scale-x-100" />}
            onClick={() => step(1)}
          />
        </div>
      </div>
      {error ? (
        <div className="flex flex-col items-start gap-2">
          <ErpFormError quiet>{error}</ErpFormError>
          <Btn size="sm" variant="ghost" onClick={() => setAttempt((n) => n + 1)}>
            Try again
          </Btn>
        </div>
      ) : !days ? (
        <div role="status" aria-label="Loading free times" className="flex flex-col gap-2">
          <Skeleton className="h-16 w-full" />
          <Skeleton className="h-16 w-full" />
        </div>
      ) : open.length === 0 ? (
        <p className="m-0 text-sm text-ink3">
          {lastShown >= lastDay
            ? 'No free times are left in these days.'
            : 'No free times in these days. Look further ahead.'}
        </p>
      ) : (
        open.map((day) => (
          <div key={day.date} role="group" aria-label={dayLongLabel(day.date)}>
            <h3 className={cn(chromeText.sm, 'm-0 mb-1.5 font-medium text-ink2')}>
              {dayLongLabel(day.date)}
            </h3>
            <div className="flex flex-wrap gap-1.5">
              {day.times.map((start) => (
                <button
                  key={start}
                  type="button"
                  tabIndex={0}
                  aria-pressed={start === value}
                  onClick={() => onPick(start)}
                  className={cn(
                    chromeText.sm,
                    focusRing,
                    'min-h-9 min-w-16 rounded-md border px-3 font-medium tabular-nums transition-colors motion-reduce:transition-none pointer-coarse:min-h-11',
                    start === value
                      ? 'border-accent bg-accent/15 text-ink'
                      : 'border-edge bg-panel2/50 text-ink hover:border-accent/60',
                  )}
                >
                  {visitTime(start, timeZone)}
                </button>
              ))}
            </div>
          </div>
        ))
      )}
      <p className={cn(chromeText.xs, 'm-0 text-ink3')}>{`Times are in ${timeZone}.`}</p>
    </section>
  );
}
