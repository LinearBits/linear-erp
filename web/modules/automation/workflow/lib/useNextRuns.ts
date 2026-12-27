import { useEffect, useState } from 'react';
import { formatDate, formatTime } from '@erp/kit/format';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { previewSchedule } from './workflowApi';

/** A schedule is asked about once the typing stops. */
const SETTLE_MS = 400;

export interface NextRuns {
  /** "Mon, Dec 28 at 08:00"; none while they are not known. */
  readonly times: readonly string[];
  /** The zone whose clock they go by. */
  readonly zone: string;
  /** What of the schedule the server cannot run. */
  readonly wrong: 'schedule' | 'zone' | null;
  /** The question itself failed. */
  readonly failed: boolean;
  readonly retry: () => void;
}

/** When a schedule comes round next, by the clock it goes by. */
export function useNextRuns(cron: string, zone: string): NextRuns {
  const wanted = JSON.stringify([cron.trim(), zone.trim()]);
  const [asked, setAsked] = useState(wanted);
  useEffect(() => {
    const timer = window.setTimeout(() => setAsked(wanted), SETTLE_MS);
    return () => window.clearTimeout(timer);
  }, [wanted]);
  const [askedCron = '', askedZone = ''] = JSON.parse(asked) as string[];
  const read = useErpResource(askedCron ? `workflow:next-runs:${asked}` : null, (signal) =>
    previewSchedule(askedCron, askedZone, signal),
  );
  const current = asked === wanted && askedCron !== '';
  const refused = current && read.errorStatus === 422;
  const timeZone = read.data?.timezone || undefined;
  return {
    times:
      current && read.data
        ? read.data.runs.map(
            (at) =>
              `${formatDate(at, { weekday: 'short', year: false, timeZone })} at ${formatTime(at, { hourCycle: 'h23', timeZone })}`,
          )
        : [],
    zone: (timeZone ?? '').replaceAll('_', ' '),
    wrong: refused ? (/time ?zone/i.test(read.error ?? '') ? 'zone' : 'schedule') : null,
    failed: current && !refused && Boolean(read.error) && !read.data,
    retry: read.reload,
  };
}
