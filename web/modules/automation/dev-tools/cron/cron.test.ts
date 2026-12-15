import assert from 'node:assert/strict';
import { test } from 'vitest';
import {
  auditSchedule,
  bumpToken,
  computeFrequency,
  cronRuns,
  crontabLine,
  dayQualifies,
  describeField,
  describeRate,
  FIELD_BY_ID,
  findDstTransitions,
  gridToExpression,
  lintForTarget,
  makeIcs,
  parseCron,
  rampStep,
  repeatedHour,
  serializeSet,
  skippedHour,
  snippetFor,
  tokenIndexAt,
  type Check,
  type FieldId,
  type Parsed,
  type Term,
} from './cron';

function parsedAs<K extends Parsed['kind']>(expr: string, kind: K): Extract<Parsed, { kind: K }> {
  const p = parseCron(expr);
  assert.equal(p.kind, kind, `expected ${expr} to parse as ${kind}`);
  return p as Extract<Parsed, { kind: K }>;
}

const fieldsOf = (expr: string) => parsedAs(expr, 'fields');

function at<T>(list: readonly T[], index = 0): T {
  const item = list[index];
  assert.ok(item !== undefined, `expected an item at ${index}`);
  return item;
}

function checkOf(checks: readonly Check[], id: string): Check {
  const found = checks.find((c) => c.id === id);
  assert.ok(found, `expected a "${id}" check`);
  return found;
}

test('arity guard rejects anything that is not 5 fields', () => {
  // A stray space used to silently become a 6-field seconds cron under a green "Valid" badge.
  const six = parsedAs('0 0 * * * *', 'arity');
  assert.equal(six.got, 6);
  assert.match(six.message, /has 6 fields\. Cron needs 5/);

  const four = parsedAs(' * * * *', 'arity');
  assert.equal(four.got, 4);

  assert.equal(parseCron('').kind, 'empty');
  assert.equal(parseCron('   ').kind, 'empty');
});

test('macros are first-class values', () => {
  const daily = parsedAs('@daily', 'macro');
  assert.equal(daily.expanded, '0 0 * * *');
  assert.equal(daily.known, true);

  const reboot = parsedAs('@reboot', 'macro');
  assert.equal(reboot.expanded, null, '@reboot is not a time');

  assert.equal(parsedAs('@nope', 'macro').known, false);
});

test('out-of-range values are attributable to a field and a character span', () => {
  const p = fieldsOf('70 * * * *');
  assert.equal(p.errors.length, 1);
  const err = at(p.errors);
  assert.equal(err.field, 'minute');
  assert.deepEqual(err.span, [0, 2], 'the squiggle must cover exactly the 70');
  assert.equal(err.message, 'Minute: "70" is out of range — minute accepts 0–59.');

  assert.equal(at(fieldsOf('* 25 * * *').errors).field, 'hour');
  assert.equal(at(fieldsOf('* * * * 9').errors).field, 'dow');
});

test('term grammar', () => {
  assert.equal(fieldsOf('1,15 * * * *').fields.minute.terms.length, 2, 'comma list');
  assert.deepEqual([...fieldsOf('1,15 * * * *').fields.minute.set], [1, 15]);

  // 9-17/2 is the most common real-world idiom; a four-way mode switch cannot express it.
  const stepped = fieldsOf('0 9-17/2 * * *').fields.hour;
  assert.equal(stepped.terms.length, 1);
  const term = at(stepped.terms);
  assert.ok(term.kind === 'step', '9-17/2 is a stepped term');
  assert.equal(term.base.kind, 'range');
  assert.deepEqual([...stepped.set], [9, 11, 13, 15, 17]);

  assert.deepEqual([...fieldsOf('*/15 * * * *').fields.minute.set], [0, 15, 30, 45]);
  assert.equal(at(fieldsOf('*/0 * * * *').errors).message, 'Minute: "*/0" can\'t step by zero.');
  assert.match(at(fieldsOf('1- * * * *').errors).message, /not a complete range/);
  assert.match(at(fieldsOf('5-1 * * * *').errors).message, /runs backwards/);
});

test('only real month and weekday names count as aliases', () => {
  // Object.prototype keys are not names: `constructor` once parsed as a valid, empty month.
  for (const expr of ['0 0 * constructor *', '0 0 * * __proto__', '0 0 * jan-constructor *']) {
    assert.match(at(fieldsOf(expr).errors).message, /is not a value/, expr);
  }
});

test('aliases and the day-of-week 7 quirk', () => {
  assert.deepEqual([...fieldsOf('0 0 * * mon-fri').fields.dow.set], [1, 2, 3, 4, 5]);
  assert.deepEqual([...fieldsOf('0 0 * jan *').fields.month.set], [1]);
  // 7 is a non-standard alias for Sunday and must not survive as a distinct value.
  assert.deepEqual([...fieldsOf('0 0 * * 7').fields.dow.set], [0]);
});

test('caret maps to the token under it', () => {
  const e = '*/15 9-17 * * 1-5';
  assert.equal(tokenIndexAt(e, 0), 0);
  assert.equal(tokenIndexAt(e, 3), 0);
  assert.equal(tokenIndexAt(e, 6), 1);
  assert.equal(tokenIndexAt(e, 10), 2);
  assert.equal(tokenIndexAt(e, 16), 4);
  assert.equal(tokenIndexAt('', 0), null);
});

test('frequency is exact, not sampled', () => {
  const weekdays = computeFrequency(parseCron('*/15 9-17 * * 1-5'));
  assert.equal(weekdays.perWeek, 180, '5 days x 9 hours x 4 per hour');
  assert.equal(weekdays.perActiveDay, 36);
  assert.equal(weekdays.cadence, 'every 15 minutes');
  assert.equal(weekdays.never, false);

  const daily = computeFrequency(parseCron('0 9 * * *'));
  assert.equal(Math.round(daily.perYear), 365);
  assert.equal(daily.counts.flat().filter((n) => n > 0).length, 7);

  const everyMinute = computeFrequency(parseCron('* * * * *'));
  assert.equal(everyMinute.perWeek, 10080);
  assert.equal(everyMinute.cadence, 'every minute');

  assert.equal(computeFrequency(parseCron('0 9-17 * * 1-5')).cadence, 'every hour');
});

test('an impossible date never fires, and says why', () => {
  const f = computeFrequency(parseCron('0 0 30 2 *'));
  assert.equal(f.never, true);
  assert.equal(f.perYear, 0);
  assert.match(f.neverReason ?? '', /February never has a 30th/);
  assert.equal(
    f.counts.flat().every((n) => n === 0),
    true,
    'zero lit cells',
  );
});

test('a restricted day-of-week still fires when the day-of-month is impossible', () => {
  // "Feb 31st OR any Monday" fires every Monday in February, as cron-parser agrees.
  const f = computeFrequency(parseCron('0 0 31 2 1'));
  assert.equal(f.never, false);
  assert.equal(f.perYear, 4);
  assert.equal(f.mode, 'or-trap');
  assert.ok(
    f.domCounts?.flat().every((n) => n === 0),
    'no cell is lit for a date that never exists',
  );
});

test('day-of-month and day-of-week are ORed, not ANDed', () => {
  const f = computeFrequency(parseCron('0 0 1 * 1'));
  assert.equal(f.mode, 'or-trap');
  assert.ok(f.domCounts, 'the dom-driven cells must be tracked separately to be drawn');
  // Fires on the 1st OR every Monday — far more than 12 times a year.
  assert.ok(f.perYear > 60, `expected OR semantics, got ${f.perYear}/yr`);

  const checks = auditSchedule({
    parsed: parseCron('0 0 1 * 1'),
    freq: f,
    tz: 'UTC',
    systemTz: 'UTC',
    now: null,
  });
  const trap = checkOf(checks, 'or-trap');
  assert.equal(trap.level, 'warn');
  assert.ok((trap.show?.grid?.length ?? 0) > 0, 'the claim must point at its evidence');
  // perYear is a leap-cycle average and may be fractional; the copy must not be.
  assert.doesNotMatch(trap.body, /\d+\.\d+ times/, 'no fractional fire counts in prose');
});

test('a stepped star leaves the day fields ANDed, as crontab(5) reads it', () => {
  // */2 starts with *, so cron runs on odd days that are Mondays, not odd days OR Mondays.
  const parsed = parsedAs('0 0 */2 * 1', 'fields');
  const f = computeFrequency(parsed);
  assert.notEqual(f.mode, 'or-trap');
  assert.ok(f.perYear < 60, `expected AND semantics, got ${f.perYear}/yr`);
  const monday3rd = new Date(Date.UTC(2026, 7, 3, 12)); // Mon 3 Aug 2026
  const tuesday1st = new Date(Date.UTC(2026, 8, 1, 12)); // Tue 1 Sep 2026
  const monday10th = new Date(Date.UTC(2026, 7, 10, 12)); // Mon 10 Aug 2026
  assert.equal(dayQualifies(parsed.fields, monday3rd, 'UTC'), true);
  assert.equal(dayQualifies(parsed.fields, tuesday1st, 'UTC'), false);
  assert.equal(dayQualifies(parsed.fields, monday10th, 'UTC'), false);
  const trap = checkOf(
    auditSchedule({ parsed, freq: f, tz: 'UTC', systemTz: 'UTC', now: null }),
    'or-trap',
  );
  assert.equal(trap.level, 'pass');

  // The same holds with the step on the weekday, and a stepped star with an
  // impossible date never fires.
  assert.equal(computeFrequency(parseCron('0 0 1 * */2')).mode === 'or-trap', false);
  assert.equal(computeFrequency(parseCron('0 0 31 2 */2')).never, true);
  // A range is restricted, so 1-31/2 still ORs with the weekday.
  assert.equal(computeFrequency(parseCron('0 0 1-31/2 * 1')).mode, 'or-trap');
});

test('next runs keep only the days cron runs on', () => {
  const parsed = parsedAs('0 0 */2 * 1', 'fields');
  // cron-parser's candidates: odd days OR Mondays.
  const candidates = [
    new Date(Date.UTC(2026, 7, 1)), // Sat 1st
    new Date(Date.UTC(2026, 7, 3)), // Mon 3rd
    new Date(Date.UTC(2026, 7, 5)), // Wed 5th
    new Date(Date.UTC(2026, 7, 10)), // Mon 10th
    new Date(Date.UTC(2026, 7, 17)), // Mon 17th
  ];
  let i = 0;
  const runs = cronRuns(() => candidates[i++] ?? null, parsed.fields, 'UTC');
  assert.deepEqual(
    runs.map((d) => d.toISOString().slice(0, 10)),
    ['2026-08-03', '2026-08-17'],
  );
});

test('step wraparound is caught', () => {
  const f = computeFrequency(parseCron('*/7 * * * *'));
  const checks = auditSchedule({
    parsed: parseCron('*/7 * * * *'),
    freq: f,
    tz: 'UTC',
    systemTz: 'UTC',
    now: null,
  });
  const wrap = checkOf(checks, 'wrap');
  assert.equal(wrap.level, 'warn');
  // 56 + 7 = 63, so the gap across the hour boundary is 4 minutes, not 7.
  assert.match(wrap.body, /gap across every hour boundary is 4 minutes, not 7/);

  const clean = computeFrequency(parseCron('*/15 * * * *'));
  const ok = auditSchedule({
    parsed: parseCron('*/15 * * * *'),
    freq: clean,
    tz: 'UTC',
    systemTz: 'UTC',
    now: null,
  });
  assert.equal(checkOf(ok, 'wrap').level, 'pass', '60 divides 15 evenly');
});

test('a clean schedule reports every check passing', () => {
  const expr = '0 2 * * *';
  const f = computeFrequency(parseCron(expr));
  const checks = auditSchedule({
    parsed: parseCron(expr),
    freq: f,
    tz: 'UTC',
    systemTz: 'UTC',
    now: null,
  });
  assert.equal(
    checks.every((c) => c.level === 'pass'),
    true,
    JSON.stringify(checks.filter((c) => c.level !== 'pass')),
  );
});

test('serializeSet emits the shortest canonical field', () => {
  assert.equal(serializeSet(new Set([9, 10, 11]), 0, 23), '9-11', 'contiguous run');
  assert.equal(
    serializeSet(new Set([0, 15, 30, 45]), 0, 59),
    '*/15',
    'uniform gap reaching the end',
  );
  assert.equal(serializeSet(new Set([9, 15]), 0, 23), '9,15', 'a list beats 9-15/6');
  assert.equal(
    serializeSet(new Set(Array.from({ length: 24 }, (_, i) => i)), 0, 23),
    '*',
    'full set',
  );
  assert.equal(serializeSet(new Set([5]), 0, 59), '5', 'single value');
  assert.equal(serializeSet(new Set([1, 2, 3, 9]), 0, 23), '1-3,9', 'collapses runs inside a list');
});

test('gridToExpression reduces a rectangle canonically', () => {
  const cells: { dow: number; hour: number }[] = [];
  for (let dow = 0; dow < 5; dow++)
    for (let hour = 9; hour <= 17; hour++) cells.push({ dow, hour });
  const write = gridToExpression(cells, '*/15 * * * *');
  assert.equal(write.expression, '*/15 9-17 * * 1-5', 'Mon-Fri 9-17, minute field preserved');
  assert.equal(write.exact, true);
  assert.equal(write.selected, 45);
});

test('gridToExpression never lies about an inexpressible selection', () => {
  // Cron is a cross product of hourSet x dowSet, so Mon 09 + Tue 15 cannot be expressed.
  const write = gridToExpression(
    [
      { dow: 0, hour: 9 },
      { dow: 1, hour: 15 },
    ],
    '0 * * * *',
  );
  assert.equal(write.exact, false);
  assert.equal(write.selected, 2);
  assert.equal(write.covered, 4, 'the nearest expressible superset fires 4 times');
  assert.equal(write.expression, '0 9,15 * * 1-2');
});

test('a drag never touches day-of-month or month', () => {
  const write = gridToExpression([{ dow: 0, hour: 9 }], '30 3 1,15 6 *');
  const [minute, hour, dom, month, dow] = write.expression.split(' ');
  assert.equal(minute, '30', "minute is the user's, not the grid's");
  assert.equal(dom, '1,15');
  assert.equal(month, '6');
  assert.equal(hour, '9');
  assert.equal(dow, '1');
});

test('the heat ramp is discrete', () => {
  assert.deepEqual([0, 1, 4, 12, 30, 60].map(rampStep), [0, 1, 2, 3, 4, 5]);
  assert.equal(rampStep(2), 2);
  assert.equal(rampStep(31), 5);
});

test('dialect lint is policy, and every rule cites a source', () => {
  const gha = lintForTarget('gha', parseCron('@daily'), '@daily', 'UTC');
  const first = at(gha);
  assert.equal(first.level, 'error');
  assert.match(first.message, /GitHub Actions rejects macros/);
  assert.equal(first.fix?.expression, '0 0 * * *');
  assert.ok(first.source?.startsWith('https://'));

  const fast = lintForTarget('gha', parseCron('*/1 * * * *'), '*/1 * * * *', 'UTC');
  assert.ok(fast.some((l) => /minimum interval is 5 minutes/.test(l.message)));

  const vercelAlias = lintForTarget(
    'vercel',
    parseCron('0 0 * * mon-fri'),
    '0 0 * * mon-fri',
    'UTC',
  );
  assert.ok(vercelAlias.some((l) => l.level === 'error' && /aliases/.test(l.message)));

  const vercelBoth = lintForTarget('vercel', parseCron('0 0 1 * 1'), '0 0 1 * 1', 'UTC');
  assert.ok(
    vercelBoth.some((l) => /forbids setting day-of-month and day-of-week together/.test(l.message)),
  );

  assert.equal(
    lintForTarget('unix', parseCron('0 2 * * *'), '0 2 * * *', 'UTC').length,
    0,
    'a clean unix schedule lints clean',
  );
});

test('snippets are valid for their target', () => {
  assert.equal(
    snippetFor('gha', '0 2 * * *', 'x', 'UTC'),
    'on:\n  schedule:\n    - cron: "0 2 * * *"',
  );
  assert.deepEqual(JSON.parse(snippetFor('vercel', '0 2 * * *', 'x', 'UTC')), {
    crons: [{ path: '/api/cron', schedule: '0 2 * * *' }],
  });

  const k8s = snippetFor('k8s', '0 2 * * *', '/bin/backup.sh', 'Europe/Berlin');
  assert.match(k8s, /apiVersion: batch\/v1/);
  assert.match(k8s, /kind: CronJob/);
  assert.match(k8s, /schedule: "0 2 \* \* \*"/);
  assert.match(k8s, /timeZone: "Europe\/Berlin"/);
});

test('a non-UTC zone is carried into the copied crontab line', () => {
  assert.equal(
    crontabLine('0 2 * * *', '/bin/x', 'America/New_York'),
    'CRON_TZ=America/New_York\n0 2 * * * /bin/x',
  );
  assert.equal(
    crontabLine('0 2 * * *', '/bin/x', 'UTC'),
    '0 2 * * * /bin/x',
    'no CRON_TZ noise when already UTC',
  );
});

test('the crontab line carries its English reading as a comment', () => {
  assert.equal(
    crontabLine('0 2 * * *', '/bin/x', 'America/New_York', 'At 02:00'),
    '# At 02:00\nCRON_TZ=America/New_York\n0 2 * * * /bin/x',
  );
  // No comment for an invalid/unreadable schedule — never annotate with a guess.
  assert.equal(crontabLine('0 2 * * *', '/bin/x', 'UTC'), '0 2 * * * /bin/x');
});

test('makeIcs is a valid, deterministic calendar', () => {
  const runs = [new Date('2026-07-17T09:00:00Z'), new Date('2026-07-17T09:15:00Z')];
  const ics = makeIcs(runs, 'Cron: */15 9-17 * * 1-5', 'Every 15 minutes; semi, comma');

  assert.match(ics, /^BEGIN:VCALENDAR\r\nVERSION:2\.0\r\n/);
  assert.match(ics, /END:VCALENDAR\r\n$/);
  assert.equal((ics.match(/BEGIN:VEVENT/g) ?? []).length, 2);
  assert.match(ics, /DTSTART:20260717T090000Z/);
  assert.match(ics, /DTSTART:20260717T091500Z/);
  // DTSTAMP derives from the first run, not the wall clock — same input, same file.
  assert.equal(ics, makeIcs(runs, 'Cron: */15 9-17 * * 1-5', 'Every 15 minutes; semi, comma'));
  // Commas and semicolons are structural in iCalendar and must be escaped.
  assert.match(ics, /DESCRIPTION:Every 15 minutes\\; semi\\, comma/);
});

test('an unverified zone reports unchecked rather than guessing', () => {
  const expr = '0 2 * * *';
  const f = computeFrequency(parseCron(expr));
  const checks = auditSchedule({
    parsed: parseCron(expr),
    freq: f,
    tz: 'Antarctica/Troll',
    systemTz: 'UTC',
    now: new Date('2026-01-01T00:00:00Z'),
  });
  const dst = checkOf(checks, 'dst-skip');
  assert.equal(dst.level, 'unchecked');
  assert.match(dst.body, /isn't in our verified set/);
});

// ── Regressions for defects found by the adversarial review ─────────────────

const NY = 'America/New_York';
const NOW = new Date('2026-01-01T00:00:00Z');

const auditOf = (expr: string, tz = 'UTC', now: Date | null = null) => {
  const parsed = parseCron(expr);
  const effectiveParsed =
    parsed.kind === 'macro' && parsed.expanded ? parseCron(parsed.expanded) : parsed;
  const freq = computeFrequency(effectiveParsed);
  return auditSchedule({ parsed, effectiveParsed, freq, tz, systemTz: 'UTC', now });
};
const levelOf = (expr: string, id: string, tz: string, now: Date) =>
  auditOf(expr, tz, now).find((c) => c.id === id)?.level;

test('DST transitions name the hour that actually changes', () => {
  const [spring, fall] = (['spring', 'fall'] as const).map((k) => {
    const found = findDstTransitions(NY, NOW).find((t) => t.kind === k);
    assert.ok(found, `expected a ${k} transition`);
    return found;
  });
  assert.ok(spring && fall);
  // Mar 8 2026 NY: 01:00 EST -> 03:00 EDT, so 02:00 is the hour that vanishes.
  assert.equal(skippedHour(spring), 2);
  // Nov 1 2026 NY: 01:00 EDT then 01:00 EST, so 01:00 is the hour that repeats.
  assert.equal(repeatedHour(fall), 1);
});

test('spring forward flags the skipped run, not its neighbour', () => {
  assert.equal(levelOf('0 2 * * *', 'dst-skip', NY, NOW), 'warn', '02:00 does not exist on Mar 8');
  assert.equal(levelOf('0 1 * * *', 'dst-skip', NY, NOW), 'pass', '01:00 exists and fires');
  assert.equal(levelOf('0 0 * * *', 'dst-skip', NY, NOW), 'pass');
});

test('fall back flags the repeated run, not its neighbour', () => {
  assert.equal(levelOf('0 1 * * *', 'dst-repeat', NY, NOW), 'warn', '01:00 happens twice on Nov 1');
  assert.equal(levelOf('0 0 * * *', 'dst-repeat', NY, NOW), 'pass', 'midnight happens once');
  assert.equal(levelOf('0 2 * * *', 'dst-repeat', NY, NOW), 'pass');
});

test('a leap-day schedule is rare, not impossible', () => {
  const f = computeFrequency(parseCron('0 0 29 2 *'));
  assert.equal(f.never, false, 'Feb 29 exists — it just is not every year');
  assert.equal(f.perYear, 0.25);
  assert.equal(describeRate(f), '1 run every 4 years');
  // Contrast: Feb 30 genuinely never exists.
  assert.equal(computeFrequency(parseCron('0 0 30 2 *')).never, true);
});

test('date-restricted schedules report a rate that means something', () => {
  // The shipped "Monthly 1st" preset used to claim "7 runs a week".
  const monthly = computeFrequency(parseCron('0 4 1 * *'));
  assert.equal(monthly.mode, 'conditional');
  assert.equal(monthly.perYear, 12);
  assert.equal(describeRate(monthly), '12 runs a year');

  const yearly = computeFrequency(parseCron('0 0 1 1 *'));
  assert.equal(describeRate(yearly), '1 run a year');

  assert.equal(describeRate(computeFrequency(parseCron('0 2 * 6 *'))), '30 runs a year');
  // An every-week schedule still gets a weekly rate.
  assert.equal(describeRate(computeFrequency(parseCron('*/15 9-17 * * 1-5'))), '180 runs a week');
});

test('the frequency check never states a peak-day rate as an average', () => {
  const body = checkOf(auditOf('0 0 1 1 *'), 'frequency').body;
  assert.match(body, /on each day it runs/);
  assert.match(body, /1 run a year/);
});

test('macros derive the same schedule as their expansion', () => {
  const macro = computeFrequency(parseCron('0 0 * * *'));
  assert.equal(macro.counts.flat().filter((n) => n > 0).length, 7);
  assert.equal(describeRate(macro), '7 runs a week');
  // The page expands before deriving; the audit accepts the expansion too.
  const checks = auditOf('@daily');
  assert.ok(
    checks.some((c) => c.id === 'or-trap'),
    '@daily must still get the field checks',
  );
  assert.equal(checkOf(checks, 'syntax').level, 'warn', 'a macro is non-standard');
});

test('the grid never writes an expression it cannot parse', () => {
  // Positional reads of a macro used to emit "@daily 9 * * 1".
  const fromMacro = gridToExpression([{ dow: 0, hour: 9 }], '@daily');
  assert.equal(fromMacro.expression, '0 9 * * 1');
  assert.equal(parseCron(fromMacro.expression).kind, 'fields');

  const fromJunk = gridToExpression([{ dow: 0, hour: 9 }], 'not a cron');
  assert.equal(parseCron(fromJunk.expression).kind, 'fields');
  assert.equal(fieldsOf(fromJunk.expression).errors.length, 0);
});

test('parseField never throws, whatever it is handed', () => {
  const inputs = [
    '*/',
    '1-',
    '5/10',
    '0-0',
    'jan-dec',
    '*/60',
    '60/1',
    '1,,2',
    ',1',
    '1,',
    '-',
    '//',
    'a-b',
    '1-2-3',
    '**',
    '1/2/3',
  ];
  for (const raw of inputs) {
    const expr = `${raw} * * * *`;
    assert.doesNotThrow(() => parseCron(expr), `parseCron(${JSON.stringify(expr)}) threw`);
    assert.doesNotThrow(
      () => computeFrequency(parseCron(expr)),
      `computeFrequency(${JSON.stringify(expr)}) threw`,
    );
  }
});

test('5/10 counts up to the end of the field', () => {
  assert.deepEqual([...fieldsOf('5/10 * * * *').fields.minute.set], [5, 15, 25, 35, 45, 55]);
});

test('bumpToken slides values, never the step divisor', () => {
  const hour = FIELD_BY_ID.hour;
  // The step is a cadence, not a value: /2 must survive a bump untouched.
  assert.equal(bumpToken('9-17/2', hour, 1), '10-18/2');
  assert.equal(bumpToken('*/5', FIELD_BY_ID.minute, 1), '*/5', 'a star base has nothing to bump');
  assert.equal(bumpToken('9', hour, 1), '10');
  assert.equal(bumpToken('23', hour, 1), '23', 'clamped at the field maximum');
  assert.equal(
    bumpToken('0,30', FIELD_BY_ID.minute, -1),
    '0,29',
    'each value clamps independently',
  );
});

test('describeField gives each field a short, honest phrase', () => {
  const phrase = (expr: string, id: FieldId) => describeField(fieldsOf(expr).fields[id]);

  // Steps read intent from the term, everything else from the resolved set.
  assert.equal(phrase('*/15 * * * *', 'minute'), 'every 15 min');
  assert.equal(phrase('30 * * * *', 'minute'), 'at :30');
  assert.equal(phrase('0,30 * * * *', 'minute'), ':00 & :30');
  assert.equal(phrase('* * * * *', 'minute'), 'every minute');

  // An hour range runs through the end of its last hour — same as cronstrue.
  assert.equal(phrase('0 9-17 * * *', 'hour'), '09:00–17:59');
  assert.equal(phrase('0 9-17/2 * * *', 'hour'), 'every 2h, 09–17');
  assert.equal(phrase('0 9 * * *', 'hour'), 'at 09:00');

  assert.equal(phrase('0 0 * * *', 'dom'), 'any day');
  assert.equal(phrase('0 0 1,15 * *', 'dom'), '1st & 15th');
  assert.equal(phrase('0 0 1-15 * *', 'dom'), 'days 1–15');

  assert.equal(phrase('0 0 * 6-8 *', 'month'), 'Jun–Aug');
  assert.equal(phrase('0 0 * 1,4,7,10 *', 'month'), 'Jan, Apr, Jul, Oct');

  // Aliases and the non-standard 7 resolve before describing.
  assert.equal(phrase('0 0 * * mon-fri', 'dow'), 'Mon–Fri');
  assert.equal(phrase('0 0 * * 1-5', 'dow'), 'Mon–Fri');
  assert.equal(phrase('0 0 * * 7', 'dow'), 'Sunday');
  assert.equal(phrase('0 0 * * 0,6', 'dow'), 'weekends');

  // A field that failed to parse never invents a phrase.
  assert.equal(describeField(fieldsOf('70 * * * *').fields.minute), '—');
});

test('each term carries the span it was parsed from', () => {
  // The canvas renders a term by slicing the expression with its span, and a
  // click on it selects exactly that text — so the spans must be exact.
  const expr = '0,30 9-17/2 * * mon-fri';
  const f = fieldsOf(expr).fields;
  const textOf = (t: Term) => expr.slice(t.span[0], t.span[1]);

  assert.deepEqual(f.minute.terms.map(textOf), ['0', '30']);
  assert.deepEqual(f.hour.terms.map(textOf), ['9-17/2']);
  assert.deepEqual(f.dom.terms.map(textOf), ['*']);
  assert.deepEqual(f.dow.terms.map(textOf), ['mon-fri'], 'aliases render as typed');

  // Spans are absolute into the whole expression, not field-relative.
  assert.equal(at(f.hour.terms).span[0], expr.indexOf('9-17/2'));
  assert.equal(at(f.dow.terms).span[0], expr.indexOf('mon-fri'));
});
