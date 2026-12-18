// Core cron tokenization, field parsing, token bumping and grid serialization.

export type FieldId = 'minute' | 'hour' | 'dom' | 'month' | 'dow';
export type Target = 'unix' | 'gha' | 'vercel' | 'k8s';

type BaseTerm =
  | { kind: 'star' }
  | { kind: 'num'; n: number }
  | { kind: 'range'; a: number; b: number };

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

export const DAY_NAMES = [
  'Sunday',
  'Monday',
  'Tuesday',
  'Wednesday',
  'Thursday',
  'Friday',
  'Saturday',
];

export const DAY_ABBR = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];
export const MONTH_ABBR = [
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

export function ordinal(n: number) {
  const s = ['th', 'st', 'nd', 'rd'];
  const v = n % 100;
  return n + (s[(v - 20) % 10] || s[v] || s[0]!);
}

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
