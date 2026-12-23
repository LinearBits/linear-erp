import { AlertTriangleIcon, CheckIcon, SendIcon, type LucideIcon } from 'lucide-react';
import { chromeText, cn, Skeleton } from '@linearbits/sdk/ui';
import { callErpFunction } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { LoadFailed } from '@erp/components/HubParts';
import { Sheet } from '@erp/components/Sheet';
import { Timestamp } from '@erp/components/Timestamp';
import { dayRangeLabel } from '@erp/kit/days';
import {
  runOutcome,
  type Delivery,
  type RunTone,
  type Schedule,
  type ScheduleRun,
} from '../lib/schedules';

const TONE: Readonly<Record<RunTone, { readonly icon: LucideIcon; readonly text: string }>> = {
  good: { icon: CheckIcon, text: 'text-good' },
  bad: { icon: AlertTriangleIcon, text: 'text-bad' },
  neutral: { icon: SendIcon, text: 'text-ink3' },
};

const DELIVERY: Readonly<Record<Delivery['status'], string>> = {
  queued: 'Sending',
  sent: 'Sent',
  failed: 'Not delivered',
  cancelled: 'Stopped',
};

/** How one run went: sent, on its way, or why it did not arrive. */
export function RunOutcome({ run }: { readonly run: ScheduleRun }) {
  const outcome = runOutcome(run);
  const { icon: Icon, text } = TONE[outcome.tone];
  return (
    <span className={cn(chromeText.xs, 'inline-flex flex-wrap items-center gap-x-1.5')}>
      <span className={cn('inline-flex items-center gap-1 font-medium', text)}>
        <Icon aria-hidden="true" className="size-3 shrink-0" />
        {outcome.label}
      </span>
      <Timestamp value={run.created_at} className="text-ink3 tabular-nums" />
      {outcome.reason && <span className="w-full text-ink2">{outcome.reason}</span>}
    </span>
  );
}

/** The latest runs of a schedule, with each address the report went to. */
export function ScheduleRunsSheet({
  schedule,
  onClose,
}: {
  readonly schedule: Schedule;
  readonly onClose: () => void;
}) {
  const history = useErpResource(`fn:listReportScheduleRuns:${schedule.id}`, (signal) =>
    callErpFunction<{ readonly runs: readonly ScheduleRun[] }>(
      'listReportScheduleRuns',
      { id: schedule.id },
      signal,
    ),
  );
  const runs = history.data?.runs;
  return (
    <Sheet open onClose={onClose} title="Past emails" subtitle={schedule.name}>
      {!runs && history.error ? (
        <LoadFailed
          title="Could not load the past emails."
          error={history.error}
          onRetry={history.reload}
        />
      ) : !runs ? (
        <Skeleton className="h-40 w-full" />
      ) : runs.length === 0 ? (
        <p className={cn(chromeText.sm, 'm-0 text-ink3')}>
          Nothing has been sent yet. Each email shows here once it goes out.
        </p>
      ) : (
        <ul className="m-0 list-none divide-y divide-edge/60 p-0">
          {runs.map((run) => (
            <li key={run.id} className="space-y-1 py-2.5">
              <p className={cn(chromeText.sm, 'm-0 font-medium text-ink')}>
                {run.date_to
                  ? dayRangeLabel(run.date_from ?? run.date_to, run.date_to)
                  : 'The figures at that moment'}
                {run.asked && (
                  <span className={cn(chromeText.xs, 'font-normal text-ink3')}>
                    {' '}
                    · sent by hand
                  </span>
                )}
              </p>
              <RunOutcome run={run} />
              {run.deliveries.length > 0 && (
                <ul className={cn(chromeText.xs, 'm-0 list-none space-y-0.5 p-0 text-ink2')}>
                  {run.deliveries.map((d) => (
                    <li key={d.to} className="flex flex-wrap justify-between gap-x-3">
                      <span className="min-w-0 break-all">{d.to}</span>
                      <span className={d.status === 'failed' ? 'text-bad' : 'text-ink3'}>
                        {DELIVERY[d.status]}
                      </span>
                    </li>
                  ))}
                </ul>
              )}
            </li>
          ))}
        </ul>
      )}
    </Sheet>
  );
}
