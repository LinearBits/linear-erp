// Timezone offset math and daylight-saving transition detection.

export function tzOffsetMinutes(date: Date, timeZone: string): number {
  const dtf = new Intl.DateTimeFormat('en-US', {
    timeZone,
    hour12: false,
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
  });
  const parts = dtf.formatToParts(date);
  const get = (t: string) => Number(parts.find((p) => p.type === t)?.value);
  const asUTC = Date.UTC(
    get('year'),
    get('month') - 1,
    get('day'),
    get('hour') % 24,
    get('minute'),
    get('second'),
  );
  return Math.round((asUTC - date.getTime()) / 60000);
}

export type DstTransition = {
  date: Date;
  kind: 'spring' | 'fall';
  deltaMinutes: number;
  /** The transition hour read on the OLD offset: the hour spring-forward skips. */
  localHour: number;
};

const wholeHours = (t: DstTransition) => Math.max(1, Math.round(t.deltaMinutes / 60));

/** The local hour that does not exist on a spring-forward day. */
export const skippedHour = (t: DstTransition) => t.localHour;

/** The hour the clock jumps to. */
export const jumpTo = (t: DstTransition) => (t.localHour + wholeHours(t)) % 24;

/** The local hour that occurs twice on a fall-back day. */
export const repeatedHour = (t: DstTransition) => (t.localHour + 24 - wholeHours(t)) % 24;

export const hhmm = (hour: number) => `${String(hour).padStart(2, '0')}:00`;

/** Scan a year of daily offsets and locate DST transitions for a zone. */
export function findDstTransitions(timeZone: string, from: Date): DstTransition[] {
  const out: DstTransition[] = [];
  try {
    let prev = tzOffsetMinutes(from, timeZone);
    for (let d = 1; d <= 366; d++) {
      const day = new Date(from.getTime() + d * 86400000);
      const off = tzOffsetMinutes(day, timeZone);
      if (off === prev) continue;
      // Binary-search the hour the change lands on.
      let lo = day.getTime() - 86400000;
      let hi = day.getTime();
      while (hi - lo > 60000) {
        const mid = Math.floor((lo + hi) / 2);
        if (tzOffsetMinutes(new Date(mid), timeZone) === prev) lo = mid;
        else hi = mid;
      }
      // `lo` is the last instant on the old offset. Transitions land on a wall
      // clock hour boundary, so lo always reads HH:59 of the hour BEFORE the
      // change — the transition hour on the old offset is therefore lo's + 1.
      // (Spring 2026 US: lo = 01:59 EST, so the hour that vanishes is 02:00.)
      const loHour = Number(
        new Intl.DateTimeFormat('en-US', { timeZone, hour: '2-digit', hourCycle: 'h23' }).format(
          new Date(lo),
        ),
      );
      out.push({
        date: new Date(hi),
        kind: off > prev ? 'spring' : 'fall',
        deltaMinutes: Math.abs(off - prev),
        localHour: (loHour + 1) % 24,
      });
      prev = off;
    }
  } catch {
    return [];
  }
  return out;
}
