// Which calendar days a parsed schedule runs on (crontab(5) day rules).

/** The parts of a parsed field these rules read (a FieldParse from ./cron). */
type DayField = {
  readonly set: ReadonlySet<number>;
  readonly terms: readonly { kind: string; base?: { kind: string } }[];
};
type DayFields = Record<'dom' | 'dow' | 'month', DayField>;

/**
 * crontab(5) ORs day-of-month and day-of-week only when both are restricted,
 * "i.e., don't start with *": a bare or stepped star leaves a day to match
 * both fields, while `1-15` or `mon` restrict.
 */
function startsWithStar(f: DayField): boolean {
  const first = f.terms[0];
  return first?.kind === 'star' || (first?.kind === 'step' && first.base?.kind === 'star');
}

/** Whether a day runs when it matches either day field (the OR rule) rather than both. */
export function daysOred(fields: Pick<DayFields, 'dom' | 'dow'>): boolean {
  return !startsWithStar(fields.dom) && !startsWithStar(fields.dow);
}

export function dayMatches(
  fields: Pick<DayFields, 'dom' | 'dow'>,
  day: number,
  jsDay: number,
): boolean {
  const domHit = fields.dom.set.has(day);
  const dowHit = fields.dow.set.has(jsDay);
  return daysOred(fields) ? domHit || dowHit : domHit && dowHit;
}

const zoneDayFormats = new Map<string, Intl.DateTimeFormat>();

function zoneDayFormat(tz: string): Intl.DateTimeFormat {
  let format = zoneDayFormats.get(tz);
  if (!format) {
    format = new Intl.DateTimeFormat('en-US', {
      timeZone: tz,
      year: 'numeric',
      month: 'numeric',
      day: 'numeric',
      weekday: 'short',
    });
    zoneDayFormats.set(tz, format);
  }
  return format;
}

export function dayQualifies(fields: DayFields, date: Date, tz: string) {
  const parts = zoneDayFormat(tz).formatToParts(date);
  const month = Number(parts.find((p) => p.type === 'month')?.value);
  const day = Number(parts.find((p) => p.type === 'day')?.value);
  const wd = parts.find((p) => p.type === 'weekday')?.value ?? '';
  const jsDay = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'].indexOf(wd);
  return fields.month.set.has(month) && dayMatches(fields, day, jsDay);
}

/**
 * The first `count` runs among `candidates` (cron-parser's, in order) that
 * cron would make. cron-parser ORs the day fields whenever neither is a bare
 * `*`, so a stepped star beside a restricted day field yields days crontab(5)
 * skips; those are dropped. `limit` bounds the candidates read.
 */
export function cronRuns(
  candidates: () => Date | null,
  fields: DayFields | null,
  tz: string,
  count = 12,
  limit = 50_000,
): Date[] {
  const runs: Date[] = [];
  for (let read = 0; runs.length < count && read < limit; read++) {
    const next = candidates();
    if (!next) break;
    if (!fields || dayQualifies(fields, next, tz)) runs.push(next);
  }
  return runs;
}
