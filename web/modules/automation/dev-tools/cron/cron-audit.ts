// Schedule auditing: syntax, OR-trap, impossible dates, wraparound, load, timezone & DST.

import { dayQualifies, daysOred } from './cron-days';
import { CRON_DOC } from './cron-dialects';
import { findDstTransitions, hhmm, jumpTo, repeatedHour, skippedHour } from './cron-dst';
import { describeRate, type Frequency } from './cron-frequency';
import {
  DAY_NAMES,
  FIELD_BY_ID,
  ordinal,
  type FieldId,
  type FieldParse,
  type Parsed,
} from './cron-parse';

type GridRef = { dow: number; hour: number };

export type Check = {
  id: string;
  level: 'pass' | 'warn' | 'error' | 'unchecked';
  title: string;
  body: string;
  show?: { grid?: GridRef[]; ledger?: number[] };
  source?: string;
};

const VERIFIED_DST_ZONES = new Set([
  'UTC',
  'America/New_York',
  'America/Chicago',
  'America/Denver',
  'America/Los_Angeles',
  'Europe/London',
  'Europe/Berlin',
  'Europe/Paris',
  'Europe/Madrid',
  'Europe/Amsterdam',
  'Australia/Sydney',
  'Asia/Tokyo',
  'Asia/Kolkata',
  'Asia/Singapore',
  'Asia/Dubai',
  'America/Sao_Paulo',
]);

function joinList(parts: string[]) {
  if (parts.length <= 1) return parts[0] ?? '';
  if (parts.length === 2) return `${parts[0]} and ${parts[1]}`;
  return `${parts.slice(0, -1).join(', ')} and ${parts[parts.length - 1]}`;
}

function describeDow(fields: Record<FieldId, FieldParse>) {
  const v = [...fields.dow.set].sort((a, b) => a - b);
  const contiguous = v.length > 2 && v.every((n, i) => i === 0 || n - v[i - 1]! === 1);
  if (contiguous) return `${DAY_NAMES[v[0]!]}–${DAY_NAMES[v[v.length - 1]!]}`;
  return joinList(v.map((d) => DAY_NAMES[d]!));
}

function describeDom(fields: Record<FieldId, FieldParse>) {
  const v = [...fields.dom.set].sort((a, b) => a - b);
  if (v.length === 1) return `the ${ordinal(v[0]!)}`;
  if (v.length > 4) return `${v.length} days of the month`;
  return `the ${joinList(v.map(ordinal))}`;
}

/** How often day-of-month and day-of-week actually coincide — what users think they asked for. */
function andPerYear(fields: Record<FieldId, FieldParse>) {
  let days = 0;
  for (let m = 1; m <= 12; m++) {
    if (!fields.month.set.has(m)) continue;
    const n = new Date(Date.UTC(2025, m, 0)).getUTCDate();
    for (let d = 1; d <= n; d++) {
      const jsDay = new Date(Date.UTC(2025, m - 1, d)).getUTCDay();
      if (fields.dom.set.has(d) && fields.dow.set.has(jsDay)) days++;
    }
  }
  return days * fields.hour.set.size * fields.minute.set.size;
}

function orTrapCells(freq: Frequency): GridRef[] {
  const out: GridRef[] = [];
  if (!freq.domCounts) return out;
  for (let r = 0; r < 7; r++)
    for (let h = 0; h < 24; h++)
      if (freq.domCounts[r]![h]! > 0 && freq.counts[r]![h] === 0) out.push({ dow: r, hour: h });
  return out;
}

function wraparound(fields: Record<FieldId, FieldParse>): string | null {
  for (const id of ['minute', 'hour'] as const) {
    const meta = FIELD_BY_ID[id];
    const size = meta.max - meta.min + 1;
    for (const t of fields[id].terms) {
      if (t.kind !== 'step' || t.base.kind !== 'star') continue;
      if (size % t.step === 0) continue;
      const v = [...fields[id].set].sort((a, b) => a - b);
      const gap = size - v[v.length - 1]! + v[0]!;
      return `*/${t.step} wraps at ${size}. The gap across every ${id === 'minute' ? 'hour' : 'day'} boundary is ${gap} ${id === 'minute' ? 'minutes' : 'hours'}, not ${t.step}.`;
    }
  }
  return null;
}

export function auditSchedule(args: {
  /** The raw parse — carries macro/arity state for the syntax check. */
  parsed: Parsed;
  /** The same expression with macros expanded, so @daily gets the field checks too. */
  effectiveParsed?: Parsed;
  freq: Frequency;
  tz: string;
  systemTz: string;
  now: Date | null;
}): Check[] {
  const { parsed, freq, tz, systemTz, now } = args;
  const effectiveParsed = args.effectiveParsed ?? parsed;
  const checks: Check[] = [];
  const zone = tz || systemTz;

  // 1 — syntax
  if (parsed.kind === 'fields' && !parsed.errors.length)
    checks.push({
      id: 'syntax',
      level: 'pass',
      title: 'Syntax',
      body: 'Five fields, every value in range.',
    });
  else if (parsed.kind === 'macro')
    checks.push({
      id: 'syntax',
      level: parsed.known ? 'warn' : 'error',
      title: 'Syntax',
      body: parsed.known
        ? `${parsed.macro} is a macro, not a standard 5-field expression. Many platforms reject it.`
        : `${parsed.macro} is not a macro cron knows.`,
      source: CRON_DOC,
    });
  else
    checks.push({
      id: 'syntax',
      level: 'error',
      title: 'Syntax',
      body:
        parsed.kind === 'arity'
          ? parsed.message
          : parsed.kind === 'fields'
            ? (parsed.errors[0]?.message ?? 'Nothing to check yet.')
            : 'Nothing to check yet.',
    });

  const fields =
    effectiveParsed.kind === 'fields' && !effectiveParsed.errors.length
      ? effectiveParsed.fields
      : null;

  // 2 — dom/dow OR trap
  if (fields) {
    const trap = daysOred(fields);
    if (trap) {
      const both = andPerYear(fields);
      checks.push({
        id: 'or-trap',
        title: 'Day-of-month and day-of-week',
        level: 'warn',
        body: `Cron ORs these fields. This fires on ${describeDom(fields)} or on any ${describeDow(fields)} — about ${Math.round(freq.perYear)} times a year. If you meant "only when they coincide", that is ${both} times a year, and cron cannot express it.`,
        source: CRON_DOC,
        show: { grid: orTrapCells(freq) },
      });
    } else {
      checks.push({
        id: 'or-trap',
        level: 'pass',
        title: 'Day-of-month and day-of-week',
        body: 'One of them starts with * (like * or */2), so a day must match both: there is no OR trap.',
      });
    }
  }

  // 3 — impossible date
  if (fields) {
    if (freq.never && freq.neverReason)
      checks.push({ id: 'date', level: 'error', title: 'Impossible date', body: freq.neverReason });
    else
      checks.push({
        id: 'date',
        level: 'pass',
        title: 'Impossible date',
        body: 'Every date this schedule names exists.',
      });
  }

  // 4 — step wraparound
  if (fields) {
    const wrap = wraparound(fields);
    if (wrap)
      checks.push({
        id: 'wrap',
        level: 'warn',
        title: 'Step wraparound',
        body: wrap,
        source: CRON_DOC,
      });
    else
      checks.push({
        id: 'wrap',
        level: 'pass',
        title: 'Step wraparound',
        body: 'No step leaves an uneven gap at a boundary.',
      });
  }

  // 5 — frequency. perActiveDay is the peak-day load, which is the question that
  // matters; it is never presented as the schedule's average rate.
  if (fields && !freq.never) {
    const each = freq.mode === 'exact' ? 'a day' : 'on each day it runs';
    if (freq.perActiveDay > 288)
      checks.push({
        id: 'frequency',
        level: 'warn',
        title: 'Frequency',
        body: `${freq.perActiveDay.toLocaleString()} fires ${each}. If this hits an API, that's sustained load — did you mean hourly?`,
      });
    else
      checks.push({
        id: 'frequency',
        level: 'pass',
        title: 'Frequency',
        body: `${freq.perActiveDay.toLocaleString()} fires ${each} is a sane rate — ${describeRate(freq).toLowerCase()}.`,
      });
  }

  // 6 — @reboot
  if (parsed.kind === 'macro' && parsed.macro === '@reboot')
    checks.push({
      id: 'reboot',
      level: 'warn',
      title: '@reboot',
      body: '@reboot is not a time. It fires when the cron daemon starts — which could be never, or twice.',
      source: CRON_DOC,
    });

  // 7 — timezone truth
  checks.push({
    id: 'tz',
    level: zone && zone !== 'UTC' ? 'warn' : 'pass',
    title: 'Timezone',
    body:
      zone && zone !== 'UTC'
        ? `cron does not read this picker. Your server probably runs UTC. We add CRON_TZ=${zone} to the copied line.`
        : 'This schedule is read in UTC, which is what most servers run.',
    source: CRON_DOC,
  });

  // 8 & 9 — DST
  if (fields && now) {
    if (!VERIFIED_DST_ZONES.has(zone)) {
      checks.push({
        id: 'dst-skip',
        level: 'unchecked',
        title: 'Daylight saving',
        body: `We didn't check this schedule for DST edges — ${zone} isn't in our verified set.`,
      });
    } else {
      const transitions = findDstTransitions(zone, now);
      const spring = transitions.find((t) => t.kind === 'spring');
      const fall = transitions.find((t) => t.kind === 'fall');
      const dateFmt = new Intl.DateTimeFormat('en-US', {
        month: 'short',
        day: 'numeric',
        timeZone: zone,
      });

      if (
        spring &&
        fields.hour.set.has(skippedHour(spring)) &&
        dayQualifies(fields, spring.date, zone)
      )
        checks.push({
          id: 'dst-skip',
          level: 'warn',
          title: 'Spring forward',
          body: `${hhmm(skippedHour(spring))} does not exist on ${dateFmt.format(spring.date)} in ${zone} — clocks jump ${hhmm(skippedHour(spring))} to ${hhmm(jumpTo(spring))}. That run is skipped.`,
        });
      else
        checks.push({
          id: 'dst-skip',
          level: 'pass',
          title: 'Spring forward',
          body: 'No run lands in a skipped hour this year.',
        });

      if (fall && fields.hour.set.has(repeatedHour(fall)) && dayQualifies(fields, fall.date, zone))
        checks.push({
          id: 'dst-repeat',
          level: 'warn',
          title: 'Fall back',
          body: `${hhmm(repeatedHour(fall))} happens twice on ${dateFmt.format(fall.date)} in ${zone}. Vixie cron fires once; Quartz fires twice.`,
        });
      else
        checks.push({
          id: 'dst-repeat',
          level: 'pass',
          title: 'Fall back',
          body: 'No run lands in a repeated hour this year.',
        });
    }
  }

  return checks;
}
