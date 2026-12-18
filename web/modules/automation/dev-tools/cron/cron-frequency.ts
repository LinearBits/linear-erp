// Cron frequency math and short human descriptions.

import { dayMatches, daysOred } from './cron-days';
import {
  DAY_ABBR,
  DAY_NAMES,
  MONTH_ABBR,
  isStar,
  ordinal,
  type FieldParse,
  type Parsed,
} from './cron-parse';

export type GridMode = 'exact' | 'conditional' | 'or-trap';

export type Frequency = {
  counts: number[][]; // [7][24] — canonical week, index 0 = Monday
  domCounts: number[][] | null; // cells contributed by day-of-month under the OR trap
  mode: GridMode;
  perWeek: number;
  /** May be fractional: a leap-day schedule fires 0.25 times a year. */
  perYear: number;
  /** Fires on a day the schedule actually runs — NOT an average across the year. */
  perActiveDay: number;
  cadence: string;
  never: boolean;
  neverReason: string | null;
};

const DAYS_IN_MONTH = [31, 29, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31];

const emptyGrid = () => Array.from({ length: 7 }, () => new Array<number>(24).fill(0));

/** True when no (month, day-of-month) pair in the sets is a date that exists. */
function impossibleDate(monthSet: Set<number>, domSet: Set<number>): string | null {
  for (const m of monthSet) for (const d of domSet) if (d <= DAYS_IN_MONTH[m - 1]!) return null;
  const months = [...monthSet].sort((a, b) => a - b);
  const doms = [...domSet].sort((a, b) => a - b);
  const monthName = new Intl.DateTimeFormat('en-US', { month: 'long', timeZone: 'UTC' });
  const name = (m: number) => monthName.format(new Date(Date.UTC(2021, m - 1, 1)));
  if (months.length === 1)
    return `${name(months[0]!)} never has a ${ordinal(doms[0]!)}. This schedule never fires.`;
  return `No month in this schedule has a ${ordinal(doms[0]!)}. This schedule never fires.`;
}

function describeCadence(parsed: Parsed) {
  if (parsed.kind !== 'fields') return '';
  const { minute, hour } = parsed.fields;
  const gaps = (set: Set<number>) => {
    const v = [...set].sort((a, b) => a - b);
    if (v.length < 2) return null;
    const d = v[1]! - v[0]!;
    return v.every((n, i) => i === 0 || n - v[i - 1]! === d) ? d : null;
  };
  const mGap = gaps(minute.set);
  if (minute.set.size === 60) return 'every minute';
  if (mGap && minute.set.size > 1) return `every ${mGap} minutes`;
  if (minute.set.size === 1 && hour.set.size === 24) return 'every hour';
  const hGap = gaps(hour.set);
  if (minute.set.size === 1 && hGap && hour.set.size > 1)
    return hGap === 1 ? 'every hour' : `every ${hGap} hours`;
  if (minute.set.size === 1 && hour.set.size === 1) return 'once a day';
  return `${minute.set.size * hour.set.size}× a day`;
}

export function computeFrequency(parsed: Parsed): Frequency {
  const blank: Frequency = {
    counts: emptyGrid(),
    domCounts: null,
    mode: 'exact',
    perWeek: 0,
    perYear: 0,
    perActiveDay: 0,
    cadence: '',
    never: false,
    neverReason: null,
  };
  if (parsed.kind !== 'fields' || parsed.errors.length) return blank;

  const { minute, hour, dom, month, dow } = parsed.fields;
  const minuteCount = minute.set.size;
  const domStar = isStar(dom);
  const dowStar = isStar(dow);
  const monthStar = isStar(month);
  const ored = daysOred(parsed.fields);

  const bad = impossibleDate(month.set, dom.set); // a restricted weekday still fires (OR rule)
  if (bad && !ored) return { ...blank, never: true, neverReason: bad, cadence: '' };

  const counts = emptyGrid();
  let domCounts: number[][] | null = null;
  let mode: GridMode = 'exact';

  if (ored) {
    // Vixie cron ORs day-of-month and day-of-week when neither starts with *.
    mode = 'or-trap';
    domCounts = emptyGrid();
    for (let r = 0; r < 7; r++) {
      for (const h of hour.set) {
        if (dow.set.has((r + 1) % 7)) counts[r]![h] = minuteCount;
        if (!bad) domCounts[r]![h] = minuteCount; // a matching date can land on any weekday
      }
    }
  } else {
    if (!domStar || !monthStar) mode = 'conditional';
    for (let r = 0; r < 7; r++) {
      const jsDay = (r + 1) % 7;
      if (!dowStar && !dow.set.has(jsDay)) continue;
      for (const h of hour.set) counts[r]![h] = minuteCount;
    }
  }

  // Closed form over a full leap cycle (1461 days), so Feb 29 is representable
  // and the average is exact rather than sampled from one arbitrary year.
  let qualifyingDays = 0;
  for (let year = 2024; year <= 2027; year++) {
    for (let m = 1; m <= 12; m++) {
      if (!month.set.has(m)) continue;
      const days = new Date(Date.UTC(year, m, 0)).getUTCDate();
      for (let d = 1; d <= days; d++) {
        const jsDay = new Date(Date.UTC(year, m - 1, d)).getUTCDay();
        if (dayMatches(parsed.fields, d, jsDay)) qualifyingDays++;
      }
    }
  }

  const perActiveDay = hour.set.size * minuteCount;
  const perYear = (qualifyingDays / 4) * perActiveDay;
  const perWeek = counts.flat().reduce((a, b) => a + b, 0);

  return {
    counts,
    domCounts,
    mode,
    // A weekly figure is only meaningful when every week is identical. Once a
    // date restriction is in play, the grid is one matching day projected across
    // the week, and summing it would claim 7 runs for a monthly job.
    perWeek: mode === 'exact' ? perWeek : (perYear / 365) * 7,
    perYear,
    perActiveDay,
    cadence: describeCadence(parsed),
    // impossibleDate is the sole authority on "never": a leap-day schedule has
    // perYear 0.25, which is rare, not impossible.
    never: false,
    neverReason: null,
  };
}

/**
 * One short human phrase per field — the per-field counterpart to cronstrue's
 * whole-sentence reading. Derived from the resolved SET (so `7` says "Sunday"
 * and `mon-fri` says "Mon–Fri"), except steps, which read intent from the term.
 * Kept short by design: these render inside small canvas nodes.
 */
export function describeField(f: FieldParse): string {
  if (f.error || !f.terms.length) return '—';
  const single = f.terms.length === 1 ? f.terms[0] : null;
  const v = [...f.set].sort((a, b) => a - b);
  const p2 = (n: number) => String(n).padStart(2, '0');
  const contiguous = v.length > 1 && v.every((n, i) => i === 0 || n - v[i - 1]! === 1);

  switch (f.id) {
    case 'minute': {
      if (single?.kind === 'star') return 'every minute';
      if (single?.kind === 'step' && single.base.kind === 'star')
        return single.step === 1 ? 'every minute' : `every ${single.step} min`;
      if (single?.kind === 'num') return `at :${p2(single.n)}`;
      if (single?.kind === 'range') return `:${p2(single.a)}–:${p2(single.b)}`;
      if (v.length === 2) return `:${p2(v[0]!)} & :${p2(v[1]!)}`;
      if (v.length <= 4) return v.map((n) => `:${p2(n)}`).join(', ');
      return `${v.length}× per hour`;
    }
    case 'hour': {
      if (single?.kind === 'star') return 'every hour';
      if (single?.kind === 'step' && single.base.kind === 'star')
        return single.step === 1 ? 'every hour' : `every ${single.step} hours`;
      if (single?.kind === 'step' && single.base.kind === 'range')
        return `every ${single.step}h, ${p2(single.base.a)}–${p2(single.base.b)}`;
      if (single?.kind === 'num') return `at ${p2(single.n)}:00`;
      // An hour range runs through the end of its last hour.
      if (single?.kind === 'range') return `${p2(single.a)}:00–${p2(single.b)}:59`;
      if (v.length <= 3) return v.map((n) => `${p2(n)}:00`).join(', ');
      return `${v.length} hours a day`;
    }
    case 'dom': {
      if (single?.kind === 'star') return 'any day';
      if (single?.kind === 'step' && single.base.kind === 'star')
        return `every ${single.step} days`;
      if (single?.kind === 'range') return `days ${single.a}–${single.b}`;
      if (v.length === 1) return `the ${ordinal(v[0]!)}`;
      if (v.length === 2) return `${ordinal(v[0]!)} & ${ordinal(v[1]!)}`;
      if (v.length <= 4) return v.map(ordinal).join(', ');
      return `${v.length} days`;
    }
    case 'month': {
      if (single?.kind === 'star') return 'every month';
      if (single?.kind === 'step' && single.base.kind === 'star')
        return `every ${single.step} months`;
      if (single?.kind === 'range')
        return `${MONTH_ABBR[single.a - 1]}–${MONTH_ABBR[single.b - 1]}`;
      if (v.length <= 4) return v.map((m) => MONTH_ABBR[m - 1]).join(', ');
      return `${v.length} months`;
    }
    case 'dow': {
      if (single?.kind === 'star') return 'every day';
      if (v.join(',') === '0,6') return 'weekends';
      if (contiguous && v.length > 2) return `${DAY_ABBR[v[0]!]}–${DAY_ABBR[v[v.length - 1]!]}`;
      if (v.length === 1) return DAY_NAMES[v[0]!]!;
      if (v.length === 2) return `${DAY_ABBR[v[0]!]} & ${DAY_ABBR[v[1]!]}`;
      if (v.length === 3) return v.map((d) => DAY_ABBR[d]).join(', ');
      return `${v.length} days a week`;
    }
  }
}

/** Say the rate in the period that actually means something for this schedule. */
export function describeRate(freq: Frequency): string {
  if (freq.never) return freq.neverReason ?? 'Never fires.';
  const runs = (n: number) => `${n.toLocaleString()} ${n === 1 ? 'run' : 'runs'}`;
  if (freq.mode === 'exact') return `${runs(freq.perWeek)} a week`;
  if (freq.perYear >= 1) return `${runs(Math.round(freq.perYear))} a year`;
  return `1 run every ${Math.round(1 / freq.perYear)} years`;
}

export const rampStep = (n: number) =>
  n === 0 ? 0 : n === 1 ? 1 : n <= 4 ? 2 : n <= 12 ? 3 : n <= 30 ? 4 : 5;

export function relativeTime(from: Date, to: Date): string {
  const ms = to.getTime() - from.getTime();
  const mins = Math.round(ms / 60000);
  if (mins < 1) return 'in under a minute';
  if (mins < 60) return `in ${mins} min`;
  const hours = Math.floor(mins / 60);
  const rem = mins % 60;
  if (hours < 24) return rem ? `in ${hours}h ${rem}m` : `in ${hours}h`;
  const days = Math.floor(hours / 24);
  if (days < 7) return `in ${days}d ${hours % 24}h`;
  return `in ${days} days`;
}
