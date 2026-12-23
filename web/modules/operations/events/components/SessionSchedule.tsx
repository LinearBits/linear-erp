import { useId, useRef } from 'react';
import { Link } from 'react-router-dom';
import { CalendarDaysIcon } from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, focusRing, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { dayLongLabel } from '@erp/kit/days';
import { pickRecordLabel } from '@erp/kit/entity';
import { formatCount } from '@erp/kit/format';
import { areBackendCodesEnabled } from '@linearbits/sdk';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpBootstrap, useErpCan } from '@erp/hooks/useErpSession';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { ButtonLink } from '@erp/components/ButtonLink';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpStack, ErpSwitch } from '@erp/components/PageKit';
import { Timestamp } from '@erp/components/Timestamp';
import { sessionSchedule, type SessionState } from '../lib/attendance';
import { SESSION_FIELDS } from '../lib/boxOffice';

const STATE_LABEL: Readonly<Record<SessionState, { label: string; className: string }>> = {
  live: { label: 'On now', className: 'bg-goodbg text-good' },
  next: { label: 'Next', className: 'bg-[var(--eh-soft)] text-[var(--eh-ink)]' },
  later: { label: '', className: '' },
  done: { label: 'Done', className: 'text-ink3' },
  cancelled: { label: 'Cancelled', className: 'bg-badbg text-bad' },
};

const isOver = (state: SessionState) => state === 'done' || state === 'cancelled';

/** One event's sessions by day, the live and next ones marked. */
export function SessionSchedule({
  eventId,
  canAddSession,
}: {
  readonly eventId: string;
  readonly canAddSession: boolean;
}) {
  const dayId = useId();
  const hideRef = useRef<HTMLButtonElement>(null);
  const can = useErpCan();
  const eventsOn = areBackendCodesEnabled(['events'], useErpBootstrap().data?.enabledModules);
  const [hideOver, setHideOver] = useScreenPref<boolean>('hideFinishedSessions', false);
  const sessions = useErpResource(
    eventsOn && can('eventsessions:view') ? `entity:EventSession:box-office:${eventId}` : null,
    (signal) =>
      listEntities('EventSession', {
        filter: { event_id: eventId },
        sort: 'starts_at',
        size: 200,
        fields: SESSION_FIELDS,
        signal,
      }),
  );
  const schedule = sessionSchedule(sessions.data?.items ?? [], eventId, new Date());
  const days = hideOver
    ? schedule
        .map((day) => ({ ...day, sessions: day.sessions.filter((s) => !isOver(s.state)) }))
        .filter((day) => day.sessions.length > 0)
    : schedule;
  const sessionsPath = erpModulePath('events', 'sessions');

  if (sessions.error) {
    return (
      <LoadFailed
        title="The sessions could not load"
        error={sessions.error}
        onRetry={sessions.reload}
        bare
      />
    );
  }
  return (
    <ErpStack tight className="p-[var(--erp-panel-pad,0.75rem)]">
      <ErpSwitch
        ref={hideRef}
        label="Hide finished sessions"
        checked={hideOver}
        onChange={setHideOver}
      />
      {sessions.loading && !sessions.data ? (
        <div className="flex flex-col gap-1" aria-busy="true">
          <Skeleton className="h-3 w-24" ariaLabel="Loading sessions" />
          <Skeleton className="h-10 w-full" />
          <Skeleton className="h-10 w-full" />
        </div>
      ) : days.length === 0 && schedule.length > 0 ? (
        <EmptyState
          className="py-6"
          icon={<CalendarDaysIcon />}
          title="No session still to come"
          hint="Every session of this event has finished or been cancelled."
          action={
            <Btn
              variant="ghost"
              onClick={() => {
                setHideOver(false);
                hideRef.current?.focus();
              }}
            >
              Show finished sessions
            </Btn>
          }
        />
      ) : days.length === 0 ? (
        <EmptyState
          className="py-6"
          icon={<CalendarDaysIcon />}
          title="No session in this event"
          hint="Add talks, shows, or time slots in Sessions."
          {...(canAddSession
            ? {
                action: (
                  <ButtonLink to={`${sessionsPath}?new=1`} variant="ghost">
                    Add a session
                  </ButtonLink>
                ),
              }
            : {})}
        />
      ) : (
        days.map((day, index) => (
          <section key={day.day || 'unscheduled'} aria-labelledby={`${dayId}-${index}`}>
            <h3
              id={`${dayId}-${index}`}
              className={cn(chromeText.xs, 'mb-1 font-semibold tracking-wide text-ink3 uppercase')}
            >
              {day.day ? dayLongLabel(day.day) : 'Not scheduled'}
            </h3>
            <ol className="flex flex-col gap-1">
              {day.sessions.map((s) => {
                const badge = STATE_LABEL[s.state];
                const room = s.record['room'];
                return (
                  <li key={String(s.record.id)}>
                    <Link
                      to={`${sessionsPath}?record=${encodeURIComponent(String(s.record.id))}`}
                      className={cn(
                        focusRing,
                        'grid min-h-9 grid-cols-[4.5rem_minmax(0,1fr)_auto] items-center gap-2 rounded-[calc(var(--radius)-2px)] border border-edge px-2 py-1.5 hover:bg-panel2',
                        s.state === 'live' && 'border-[var(--eh-line)] bg-[var(--eh-soft)]',
                        isOver(s.state) && 'opacity-70',
                      )}
                    >
                      <span className={cn(chromeText.xs, 'font-medium text-ink2 tabular-nums')}>
                        {s.start ? <Timestamp value={s.start} show="time" /> : '—'}
                        {s.end && (
                          <>
                            –<Timestamp value={s.end} show="time" />
                          </>
                        )}
                      </span>
                      <span className="min-w-0">
                        <span className={cn(chromeText.sm, 'block truncate text-ink')}>
                          {pickRecordLabel(s.record)}
                        </span>
                        {typeof room === 'string' && room && (
                          <span className={cn(chromeText.xs, 'block truncate text-ink3')}>
                            {room}
                          </span>
                        )}
                      </span>
                      {badge.label && (
                        <span
                          className={cn(
                            chromeText.xs,
                            'rounded px-1.5 font-medium',
                            badge.className,
                          )}
                        >
                          {badge.label}
                        </span>
                      )}
                    </Link>
                  </li>
                );
              })}
            </ol>
          </section>
        ))
      )}
      {(sessions.data?.total ?? 0) > (sessions.data?.items.length ?? 0) && (
        <p className={cn(chromeText.xs, 'text-warn')}>
          Showing the first {formatCount(sessions.data?.items.length ?? 0)} of{' '}
          {formatCount(sessions.data?.total ?? 0)} sessions.
        </p>
      )}
    </ErpStack>
  );
}
