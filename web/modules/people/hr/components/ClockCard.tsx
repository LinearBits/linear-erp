import { useEffect, useRef, useState } from 'react';
import { ClockIcon, LogInIcon, LogOutIcon } from 'lucide-react';
import { Btn, chromeText, cn, Skeleton, useToast } from '@linearbits/sdk/ui';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { ButtonLink } from '@erp/components/ButtonLink';
import { erpModulePath } from '@erp/erpPaths';
import { ErpSection } from '@erp/components/PageKit';
import { LoadFailed } from '@erp/components/HubParts';
import { useErpCan } from '@erp/hooks/useErpSession';
import { hoursText, workedHours } from '../lib/attendance';
import { errorText } from '../lib/errors';
import { TimeOfDay } from './TimeOfDay';
import { loadMyClock } from './me/loaders';

/** The server says this when the member has no employee record in the company. */
function isUnlinked(message: string | null): boolean {
  return Boolean(message && /not linked to an employee/i.test(message));
}

/**
 * The signed-in member's own time clock (`getMyAttendance` / `clockAttendance`):
 * the server stamps each shift on the company's day.
 */
export function ClockCard() {
  const toast = useToast();
  const can = useErpCan();
  const punchingRef = useRef(false);
  const [busy, setBusy] = useState(false);
  const [now, setNow] = useState(() => Date.now());
  const clock = useErpResource('hr:my-clock', loadMyClock);
  const state = clock.data;
  useEffect(() => {
    if (!state?.clockedIn) return;
    const timer = window.setInterval(() => setNow(Date.now()), 30_000);
    return () => window.clearInterval(timer);
  }, [state?.clockedIn]);

  const punch = async (action: 'in' | 'out') => {
    if (punchingRef.current) return;
    punchingRef.current = true;
    setBusy(true);
    try {
      await callErpFunction('clockAttendance', { action });
      invalidateErpResources('hr:my-clock');
      invalidateErpResources('entity:Attendance:');
      toast.push(action === 'in' ? 'Clocked in' : 'Clocked out', 'success');
    } catch (err) {
      toast.push(errorText(err, 'The clock did not record that.'), 'error');
      clock.reload();
    } finally {
      punchingRef.current = false;
      setBusy(false);
    }
  };

  const unlinked = isUnlinked(clock.error);
  const running =
    state?.clockedIn && state.clockIn
      ? workedHours({ clockIn: state.clockIn, clockOut: new Date(now).toISOString() })
      : 0;

  return (
    <ErpSection title="My time clock" padded>
      {clock.error && !state && !unlinked ? (
        <LoadFailed
          title="Could not load your time clock."
          error={clock.error}
          onRetry={clock.reload}
          bare
        />
      ) : (
        <div className="flex flex-wrap items-center gap-[var(--erp-section-gap,0.75rem)]">
          <span
            aria-hidden="true"
            className={cn('erp-chip size-10 shrink-0', state?.clockedIn && 'erp-chip--solid')}
          >
            <ClockIcon className="size-5" />
          </span>
          <div className="min-w-0 flex-1 outline-none" aria-live="polite">
            {unlinked ? (
              <>
                <p className={cn(chromeText.sm, 'font-medium text-ink')}>No employee record</p>
                <p className={cn(chromeText.xs, 'text-ink3')}>
                  Your LinearBits account is not linked to an employee here. HR links it from the
                  employee record.
                </p>
              </>
            ) : !state ? (
              <Skeleton className="h-9 w-48" />
            ) : state.clockedIn ? (
              <>
                <p className={cn(chromeText.sm, 'font-semibold text-ink')}>
                  Clocked in since <TimeOfDay value={state.clockIn} />
                </p>
                <p className={cn(chromeText.xs, 'text-ink3 tabular-nums')}>
                  {`${hoursText(running)} so far${state.status === 'late' ? ' · marked late' : ''}`}
                </p>
              </>
            ) : state.clockIn ? (
              <>
                <p className={cn(chromeText.sm, 'font-semibold text-ink')}>Clocked out</p>
                <p className={cn(chromeText.xs, 'text-ink3 tabular-nums')}>
                  <TimeOfDay value={state.clockIn} /> – <TimeOfDay value={state.clockOut} />
                  {` · ${hoursText(workedHours({ clockIn: state.clockIn, clockOut: state.clockOut }))}`}
                </p>
                {state.notOnTimesheet && (
                  <p className={cn(chromeText.xs, 'text-ink2')}>
                    Not on your timesheet: it was already sent. Ask your manager to reopen it.
                  </p>
                )}
              </>
            ) : (
              <>
                <p className={cn(chromeText.sm, 'font-semibold text-ink')}>Not clocked in</p>
                <p className={cn(chromeText.xs, 'text-ink3')}>
                  Clock in when you start; the server records the time.
                </p>
              </>
            )}
          </div>
          {unlinked && can('employees:view') && (
            <ButtonLink to={erpModulePath('hr', 'employees')} size="sm" variant="ghost">
              Open employees
            </ButtonLink>
          )}
          {state && !unlinked && (
            <Btn
              variant={state.clockedIn ? 'ghost' : 'primary'}
              icon={
                state.clockedIn ? (
                  <LogOutIcon className="size-3.5" />
                ) : (
                  <LogInIcon className="size-3.5" />
                )
              }
              loading={busy}
              onClick={() => void punch(state.clockedIn ? 'out' : 'in')}
            >
              {state.clockedIn ? 'Clock out' : 'Clock in'}
            </Btn>
          )}
        </div>
      )}
    </ErpSection>
  );
}
