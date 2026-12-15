// Pure cron parsing, frequency math, auditing and dialect policy.
// No React, no DOM — every export here is testable in isolation.

import { dayMatches, dayQualifies, daysOred } from './cron-days';

export { cronRuns, dayQualifies, daysOred } from './cron-days';

export type FieldId = 'minute' | 'hour' | 'dom' | 'month' | 'dow';
export type Target = 'unix' | 'gha' | 'vercel' | 'k8s';

type BaseTerm =
  { kind: 'star' } | { kind: 'num'; n: number } | { kind: 'range'; a: number; b: number };

/** `span` is the term's character range in the whole expression, so a click on a
 *  rendered term can select exactly the text it came from. */
export type Term = (BaseTerm | { kind: 'step'; base: BaseTerm; step: number }) & {
  span: [number, number];
};

type FieldError = { field: FieldId; span: [number, number]; message: string };

export type FieldParse = {
  id: FieldId;
  raw: string;
  span: [number, number];
  terms: Term[];
  set: Set<number>;
  error: FieldError | null;
};

export type Parsed =
  | { kind: 'fields'; fields: Record<FieldId, FieldParse>; errors: FieldError[] }
  | { kind: 'macro'; macro: string; expanded: string | null; known: boolean }
  | { kind: 'arity'; got: number; message: string }
  | { kind: 'empty' };

export type FieldMeta = {
  id: FieldId;
  slot: string;
  label: string;
  min: number;
  max: number;
  aliases?: Record<string, number>;
};

export const FIELDS: FieldMeta[] = [
  { id: 'minute', slot: 'MINUTE', label: 'Minute', min: 0, max: 59 },
  { id: 'hour', slot: 'HOUR', label: 'Hour', min: 0, max: 23 },
  { id: 'dom', slot: 'DOM', label: 'Day of month', min: 1, max: 31 },
  {
    id: 'month',
    slot: 'MONTH',
    label: 'Month',
    min: 1,
    max: 12,
    aliases: {
      jan: 1,
      feb: 2,
      mar: 3,
      apr: 4,
      may: 5,
      jun: 6,
      jul: 7,
      aug: 8,
      sep: 9,
      oct: 10,
      nov: 11,
      dec: 12,
    },
  },
  {
    id: 'dow',
    slot: 'DOW',
    label: 'Day of week',
    min: 0,
    max: 7,
    aliases: { sun: 0, mon: 1, tue: 2, wed: 3, thu: 4, fri: 5, sat: 6 },
  },
];

export const FIELD_BY_ID: Record<FieldId, FieldMeta> = Object.fromEntries(
  FIELDS.map((f) => [f.id, f]),
) as Record<FieldId, FieldMeta>;

export const MACROS: Record<string, string | null> = {
  '@yearly': '0 0 1 1 *',
  '@annually': '0 0 1 1 *',
  '@monthly': '0 0 1 * *',
  '@weekly': '0 0 * * 0',
  '@daily': '0 0 * * *',
  '@midnight': '0 0 * * *',
  '@hourly': '0 * * * *',
  '@reboot': null,
};

export type Token = { raw: string; start: number; end: number };

export function tokenize(expr: string): Token[] {
  const out: Token[] = [];
  const re = /\S+/g;
  let m: RegExpExecArray | null;
  while ((m = re.exec(expr))) out.push({ raw: m[0], start: m.index, end: m.index + m[0].length });
  return out;
}

/** Index of the token the caret sits in/next to, or null when the string is empty. */
export function tokenIndexAt(expr: string, caret: number): number | null {
  const toks = tokenize(expr);
  if (!toks.length) return null;
  for (let i = 0; i < toks.length; i++) {
    const t = toks[i]!;
    if (caret >= t.start && caret <= t.end) return i;
  }
  // Caret sits in whitespace: attribute it to the token to the left.
  for (let i = toks.length - 1; i >= 0; i--) if (caret > toks[i]!.end) return i;
  return 0;
}

function resolveAtom(atom: string, meta: FieldMeta): number | null {
  const key = atom.toLowerCase();
  if (meta.aliases && Object.hasOwn(meta.aliases, key)) return meta.aliases[key] ?? null;
  if (!/^\d+$/.test(atom)) return null;
  return Number(atom);
}

/** Day-of-week 7 is a non-standard alias for Sunday. */
function normalizeDow(set: Set<number>): Set<number> {
  if (!set.has(7)) return set;
  const out = new Set(set);
  out.delete(7);
  out.add(0);
  return out;
}

function parseField(raw: string, meta: FieldMeta, offset: number): FieldParse {
  const terms: Term[] = [];
  const set = new Set<number>();
  let error: FieldError | null = null;

  const fail = (message: string, span: [number, number]) => {
    if (!error) error = { field: meta.id, span, message };
  };

  let cursor = 0;
  const chunks = raw.split(',');
  for (const chunk of chunks) {
    const chunkStart = offset + cursor;
    cursor += chunk.length + 1;
    const span: [number, number] = [chunkStart, chunkStart + chunk.length];

    if (chunk === '') {
      fail(`${meta.label}: empty value. Remove the stray comma.`, span);
      continue;
    }

    const [basePart = '', stepPart, ...extra] = chunk.split('/');
    if (extra.length) {
      fail(`${meta.label}: "${chunk}" has more than one step.`, span);
      continue;
    }

    let step: number | null = null;
    if (stepPart !== undefined) {
      if (!/^\d+$/.test(stepPart)) {
        fail(
          `${meta.label}: "${stepPart || '/'}" is not a step. Write a whole number, like */5.`,
          span,
        );
        continue;
      }
      step = Number(stepPart);
      if (step === 0) {
        fail(`${meta.label}: "${chunk}" can't step by zero.`, span);
        continue;
      }
    }

    let lo: number;
    let hi: number;
    let base: BaseTerm;

    if (basePart === '*') {
      lo = meta.min;
      hi = meta.max;
      base = { kind: 'star' };
    } else if (basePart.includes('-')) {
      const [aRaw, bRaw, ...rest] = basePart.split('-');
      if (rest.length || aRaw === undefined || aRaw === '' || bRaw === undefined || bRaw === '') {
        fail(
          `${meta.label}: "${basePart}" is not a complete range. Write a start and an end, like 1-5.`,
          span,
        );
        continue;
      }
      const a = resolveAtom(aRaw, meta);
      const b = resolveAtom(bRaw, meta);
      if (a === null || b === null) {
        const bad = a === null ? aRaw : bRaw;
        fail(
          `${meta.label}: "${bad}" is not a value ${meta.label.toLowerCase()} understands.`,
          span,
        );
        continue;
      }
      if (a < meta.min || a > meta.max) {
        fail(
          `${meta.label}: "${aRaw}" is out of range — ${meta.label.toLowerCase()} accepts ${meta.min}–${meta.max}.`,
          span,
        );
        continue;
      }
      if (b < meta.min || b > meta.max) {
        fail(
          `${meta.label}: "${bRaw}" is out of range — ${meta.label.toLowerCase()} accepts ${meta.min}–${meta.max}.`,
          span,
        );
        continue;
      }
      if (a > b) {
        fail(`${meta.label}: "${basePart}" runs backwards. Write the smaller value first.`, span);
        continue;
      }
      lo = a;
      hi = b;
      base = { kind: 'range', a, b };
    } else {
      const n = resolveAtom(basePart, meta);
      if (n === null) {
        fail(
          `${meta.label}: "${basePart}" is not a value ${meta.label.toLowerCase()} understands.`,
          span,
        );
        continue;
      }
      if (n < meta.min || n > meta.max) {
        fail(
          `${meta.label}: "${basePart}" is out of range — ${meta.label.toLowerCase()} accepts ${meta.min}–${meta.max}.`,
          span,
        );
        continue;
      }
      lo = n;
      // A bare number with a step runs to the end of the field: 5/10 means 5,15,25…
      hi = step === null ? n : meta.max;
      base = { kind: 'num', n };
    }

    if (step !== null) {
      terms.push({ kind: 'step', base, step, span });
      for (let v = lo; v <= hi; v += step) set.add(v);
    } else {
      terms.push({ ...base, span });
      for (let v = lo; v <= hi; v++) set.add(v);
    }
  }

  return {
    id: meta.id,
    raw,
    span: [offset, offset + raw.length],
    terms,
    set: meta.id === 'dow' ? normalizeDow(set) : set,
    error,
  };
}

export function parseCron(expr: string): Parsed {
  const trimmed = expr.trim();
  if (!trimmed) return { kind: 'empty' };

  const toks = tokenize(expr);

  if (toks.length === 1 && toks[0]!.raw.startsWith('@')) {
    const macro = toks[0]!.raw.toLowerCase();
    const known = macro in MACROS;
    return { kind: 'macro', macro, expanded: known ? (MACROS[macro] ?? null) : null, known };
  }

  if (toks.length !== 5) {
    return {
      kind: 'arity',
      got: toks.length,
      message: `This expression has ${toks.length} field${toks.length === 1 ? '' : 's'}. Cron needs 5: minute hour day-of-month month day-of-week.`,
    };
  }

  const fields = {} as Record<FieldId, FieldParse>;
  const errors: FieldError[] = [];
  FIELDS.forEach((meta, i) => {
    const tok = toks[i]!;
    const parsed = parseField(tok.raw, meta, tok.start);
    fields[meta.id] = parsed;
    if (parsed.error) errors.push(parsed.error);
  });

  return { kind: 'fields', fields, errors };
}

export function isStar(f: FieldParse) {
  return f.terms.length === 1 && f.terms[0]!.kind === 'star';
}

// ── Frequency ────────────────────────────────────────────────────────────────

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

function ordinal(n: number) {
  const s = ['th', 'st', 'nd', 'rd'];
  const v = n % 100;
  return n + (s[(v - 20) % 10] || s[v] || s[0]!);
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
 * Arrow-key increment for one field token. Bumps every value in the BASE only,
 * clamped to the field's range — the step divisor is a cadence, not a value:
 * bumping `9-17/2` slides the window to `10-18/2`, it does not quicken to /3.
 */
export function bumpToken(raw: string, meta: FieldMeta, delta: number): string {
  const bump = (part: string) =>
    part.replace(/\d+/g, (n) => String(Math.min(meta.max, Math.max(meta.min, Number(n) + delta))));
  const slash = raw.indexOf('/');
  if (slash === -1) return bump(raw);
  return bump(raw.slice(0, slash)) + raw.slice(slash);
}

const DAY_ABBR = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];
const MONTH_ABBR = [
  'Jan',
  'Feb',
  'Mar',
  'Apr',
  'May',
  'Jun',
  'Jul',
  'Aug',
  'Sep',
  'Oct',
  'Nov',
  'Dec',
];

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

// ── Grid → expression ────────────────────────────────────────────────────────

export type Cell = { dow: number; hour: number };

export type GridWrite = {
  expression: string;
  selected: number;
  covered: number;
  exact: boolean;
};

/** Collapse a value set into the shortest canonical cron field. */
export function serializeSet(set: Set<number>, min: number, max: number): string {
  const v = [...set].sort((a, b) => a - b);
  if (!v.length) return '*';
  if (v.length === max - min + 1) return '*';
  if (v.length === 1) return String(v[0]);

  const gap = v[1]! - v[0]!;
  const uniform = v.every((n, i) => i === 0 || n - v[i - 1]! === gap);

  if (uniform && gap === 1) return `${v[0]}-${v[v.length - 1]}`;

  let stepForm: string | null = null;
  if (uniform && gap >= 2) {
    // */s only when the run reaches the end of the field within one step.
    const spansToEnd = v[v.length - 1]! + gap > max;
    if (spansToEnd) stepForm = v[0] === min ? `*/${gap}` : `${v[0]}-${max}/${gap}`;
    else stepForm = `${v[0]}-${v[v.length - 1]}/${gap}`;
  }

  // Comma list, collapsing contiguous runs.
  const parts: string[] = [];
  let i = 0;
  while (i < v.length) {
    let j = i;
    while (j + 1 < v.length && v[j + 1] === v[j]! + 1) j++;
    if (j - i >= 2) parts.push(`${v[i]}-${v[j]}`);
    else for (let k = i; k <= j; k++) parts.push(String(v[k]));
    i = j + 1;
  }
  const listForm = parts.join(',');

  // Prefer whichever reads shorter; a tie goes to the step form, which states intent.
  if (stepForm && stepForm.length <= listForm.length) return stepForm;
  return listForm;
}

/**
 * Cron is a cross product of hourSet × dowSet, so most 2D cell selections are
 * inexpressible. Return the nearest expressible superset and say by how much.
 * Only hour and day-of-week are written — a drag never touches dom/month.
 */
export function gridToExpression(cells: Cell[], current: string): GridWrite {
  // The caller may hand us a macro or a half-typed string; a positional read of
  // those would emit nonsense like "@daily 9 * * 1". Fall back to defaults
  // unless we genuinely have five fields to preserve.
  const toks = tokenize(MACROS[current.trim().toLowerCase()] ?? current);
  const usable = toks.length === 5;
  const minuteRaw = usable ? toks[0]!.raw : '0';
  const domRaw = usable ? toks[2]!.raw : '*';
  const monthRaw = usable ? toks[3]!.raw : '*';

  if (!cells.length) return { expression: current, selected: 0, covered: 0, exact: true };

  const hours = new Set(cells.map((c) => c.hour));
  const rows = new Set(cells.map((c) => c.dow));
  const dows = new Set([...rows].map((r) => (r + 1) % 7));

  const hourRaw = serializeSet(hours, 0, 23);
  const dowRaw = serializeSet(dows, 0, 6);

  const covered = hours.size * rows.size;
  const expression = [minuteRaw, hourRaw, domRaw, monthRaw, dowRaw].join(' ');

  return { expression, selected: cells.length, covered, exact: covered === cells.length };
}

// ── Timezones & DST ──────────────────────────────────────────────────────────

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
const jumpTo = (t: DstTransition) => (t.localHour + wholeHours(t)) % 24;

/** The local hour that occurs twice on a fall-back day. */
export const repeatedHour = (t: DstTransition) => (t.localHour + 24 - wholeHours(t)) % 24;

const hhmm = (hour: number) => `${String(hour).padStart(2, '0')}:00`;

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

// ── Dialects ─────────────────────────────────────────────────────────────────

export type Lint = {
  level: 'warn' | 'error';
  message: string;
  source?: string;
  fix?: { label: string; expression: string } | undefined;
};

export const TARGETS: { id: Target; label: string }[] = [
  { id: 'unix', label: 'Unix cron' },
  { id: 'gha', label: 'GitHub Actions' },
  { id: 'vercel', label: 'Vercel' },
  { id: 'k8s', label: 'Kubernetes' },
];

const GHA_DOC =
  'https://docs.github.com/actions/reference/workflows-and-actions/events-that-trigger-workflows#schedule';
const VERCEL_DOC = 'https://vercel.com/docs/cron-jobs';
const K8S_DOC = 'https://kubernetes.io/docs/concepts/workloads/controllers/cron-jobs/';
const CRON_DOC = 'https://man7.org/linux/man-pages/man5/crontab.5.html';

function usesAliases(expr: string) {
  return /[a-z]{3}/i.test(expr.replace(/@\w+/g, ''));
}

function minGap(parsed: Parsed): number | null {
  if (parsed.kind !== 'fields') return null;
  const v = [...parsed.fields.minute.set].sort((a, b) => a - b);
  if (v.length < 2) return null;
  let g = 60 - v[v.length - 1]! + v[0]!;
  for (let i = 1; i < v.length; i++) g = Math.min(g, v[i]! - v[i - 1]!);
  return g;
}

export function lintForTarget(target: Target, parsed: Parsed, expr: string, tz: string): Lint[] {
  const out: Lint[] = [];

  if (parsed.kind === 'macro') {
    if (target === 'gha')
      out.push({
        level: 'error',
        message: `${parsed.macro} is non-standard. GitHub Actions rejects macros — use ${parsed.expanded ?? 'an explicit 5-field expression'}.`,
        source: GHA_DOC,
        fix: parsed.expanded
          ? { label: `Expand to ${parsed.expanded}`, expression: parsed.expanded }
          : undefined,
      });
    if (target === 'vercel')
      out.push({
        level: 'error',
        message: `${parsed.macro} is non-standard. Vercel rejects macros — use ${parsed.expanded ?? 'an explicit 5-field expression'}.`,
        source: VERCEL_DOC,
        fix: parsed.expanded
          ? { label: `Expand to ${parsed.expanded}`, expression: parsed.expanded }
          : undefined,
      });
  }

  if (target === 'gha') {
    const g = minGap(parsed);
    if (g !== null && g < 5)
      out.push({
        level: 'warn',
        message: `This fires every ${g} minutes. GitHub Actions' minimum interval is 5 minutes.`,
        source: GHA_DOC,
      });
    if (tz && tz !== 'UTC')
      out.push({
        level: 'warn',
        message: 'GitHub Actions always runs in UTC. It ignores CRON_TZ.',
        source: GHA_DOC,
      });
  }

  if (target === 'vercel') {
    if (usesAliases(expr))
      out.push({
        level: 'error',
        message: 'Vercel rejects day and month aliases. Use numbers — 1-5, not mon-fri.',
        source: VERCEL_DOC,
      });
    if (parsed.kind === 'fields' && !isStar(parsed.fields.dom) && !isStar(parsed.fields.dow))
      out.push({
        level: 'error',
        message:
          'Vercel forbids setting day-of-month and day-of-week together. One of them must be *.',
        source: VERCEL_DOC,
      });
    if (tz && tz !== 'UTC')
      out.push({ level: 'warn', message: 'Vercel cron always runs in UTC.', source: VERCEL_DOC });
  }

  if (target === 'k8s' && tz && tz !== 'UTC')
    out.push({
      level: 'warn',
      message: `Set timeZone: ${tz} on the CronJob — the cluster does not read your shell's TZ.`,
      source: K8S_DOC,
    });

  if (target === 'unix' && usesAliases(expr) && parsed.kind === 'fields')
    out.push({
      level: 'warn',
      message:
        'Day and month aliases parse in vixie cron but not everywhere. Use numbers for portability.',
      source: CRON_DOC,
    });

  return out;
}

export function snippetFor(target: Target, expr: string, command: string, tz: string): string {
  const zone = tz || 'UTC';
  switch (target) {
    case 'gha':
      return ['on:', '  schedule:', `    - cron: "${expr}"`].join('\n');
    case 'vercel':
      return JSON.stringify({ crons: [{ path: '/api/cron', schedule: expr }] }, null, 2);
    case 'k8s':
      return [
        'apiVersion: batch/v1',
        'kind: CronJob',
        'metadata:',
        '  name: cronform-job',
        'spec:',
        `  schedule: "${expr}"`,
        `  timeZone: "${zone}"`,
        '  jobTemplate:',
        '    spec:',
        '      template:',
        '        spec:',
        '          restartPolicy: OnFailure',
        '          containers:',
        '            - name: job',
        '              image: alpine:3',
        `              command: ["/bin/sh", "-c", ${JSON.stringify(command)}]`,
      ].join('\n');
    default:
      return zone && zone !== 'UTC' ? `CRON_TZ=${zone}\n${expr} ${command}` : `${expr} ${command}`;
  }
}

export function crontabLine(expr: string, command: string, tz: string, comment?: string) {
  const lines: string[] = [];
  // The English reading travels with the line — six months from now, the
  // comment is the difference between a crontab you trust and one you re-derive.
  if (comment) lines.push(`# ${comment}`);
  if (tz && tz !== 'UTC') lines.push(`CRON_TZ=${tz}`);
  lines.push(`${expr} ${command}`);
  return lines.join('\n');
}

/**
 * The next runs as an iCalendar file — import the schedule into any calendar.
 * Pure and deterministic (DTSTAMP derives from the first run, never the wall
 * clock), so the output is exactly testable.
 */
export function makeIcs(runs: Date[], summary: string, description: string): string {
  const stamp = (d: Date) =>
    d
      .toISOString()
      .replace(/[-:]/g, '')
      .replace(/\.\d{3}/, '');
  const esc = (s: string) =>
    s.replace(/\\/g, '\\\\').replace(/;/g, '\\;').replace(/,/g, '\\,').replace(/\n/g, '\\n');
  const dtstamp = stamp(runs[0] ?? new Date(0));
  const events = runs.map((r, i) =>
    [
      'BEGIN:VEVENT',
      `UID:cronform-${stamp(r)}-${i}@cronform`,
      `DTSTAMP:${dtstamp}`,
      `DTSTART:${stamp(r)}`,
      'DURATION:PT5M',
      `SUMMARY:${esc(summary)}`,
      `DESCRIPTION:${esc(description)}`,
      'END:VEVENT',
    ].join('\r\n'),
  );
  return [
    'BEGIN:VCALENDAR',
    'VERSION:2.0',
    'PRODID:-//cronform//EN',
    'CALSCALE:GREGORIAN',
    ...events,
    'END:VCALENDAR',
    '',
  ].join('\r\n');
}

// ── Audit ────────────────────────────────────────────────────────────────────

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

const DAY_NAMES = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'];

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
