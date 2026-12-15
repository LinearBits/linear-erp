import { useMemo, useState } from 'react';
import cronstrue from 'cronstrue';
import { CronExpressionParser } from 'cron-parser';
import {
  auditSchedule,
  computeFrequency,
  cronRuns,
  dayQualifies,
  describeRate,
  findDstTransitions,
  lintForTarget,
  parseCron,
  type FieldId,
  type GridMode,
  type Target,
} from './cron';

type LastGood = {
  key: string;
  meaning: string;
  counts: number[][];
  domCounts: number[][] | null;
  mode: GridMode;
  freqText: string;
};

/**
 * Everything the page reads from the expression: its parse, meaning, firing
 * frequency, lints, next runs, DST gaps and audit. The expression string is
 * the only source of truth; while it does not parse, the last valid schedule
 * stays on screen.
 */
export function useSchedule({
  expression,
  target,
  tz,
  zone,
  systemTz,
  now,
}: {
  readonly expression: string;
  readonly target: Target;
  /** The chosen zone; empty for the browser's own. */
  readonly tz: string;
  /** The zone the schedule runs in. */
  readonly zone: string;
  readonly systemTz: string;
  readonly now: Date | null;
}) {
  const parsed = useMemo(() => parseCron(expression), [expression]);

  /** What the schedule actually means: macros expanded to their 5 fields. */
  const effective = useMemo(() => {
    if (parsed.kind === 'macro' && parsed.expanded) return parsed.expanded;
    return expression;
  }, [parsed, expression]);

  // Everything derived reads the EXPANDED form, so @daily lights the same grid
  // as "0 0 * * *" rather than rendering an empty one under a green chip.
  const effectiveParsed = useMemo(() => parseCron(effective), [effective]);
  const freq = useMemo(() => computeFrequency(effectiveParsed), [effectiveParsed]);

  const meaning = useMemo(() => {
    if (parsed.kind === 'empty') return null;
    if (parsed.kind === 'arity') return null;
    if (parsed.kind === 'macro' && !parsed.expanded) {
      return parsed.macro === '@reboot' ? 'When the machine boots.' : null;
    }
    try {
      return cronstrue.toString(effective, { use24HourTimeFormat: true, verbose: false });
    } catch {
      return null;
    }
  }, [parsed, effective]);

  const structuralError = useMemo(() => {
    if (parsed.kind === 'empty') return 'Type a cron expression, or pick a preset below.';
    if (parsed.kind === 'arity') return parsed.message;
    if (parsed.kind === 'macro')
      return parsed.known ? null : `${parsed.macro} is not a macro cron knows.`;
    if (parsed.errors[0]) return parsed.errors[0].message;
    try {
      CronExpressionParser.parse(effective, { currentDate: now ?? new Date(), tz: zone });
      return null;
    } catch (error) {
      // cronstrue and cron-parser both throw bare strings for some inputs.
      return error instanceof Error ? error.message : String(error).replace(/^Error:\s*/, '');
    }
  }, [parsed, effective, now, zone]);

  const valid = !structuralError;
  const stale = !valid || !meaning;

  const freqText = freq.never
    ? (freq.neverReason ?? 'Never fires.')
    : [describeRate(freq), freq.cadence].filter(Boolean).join(' · ');

  /**
   * Last-good schedule: never blank the answer mid-edit. Derived state adjusted
   * during render (React's documented pattern) so there is no one-frame lag.
   * Keyed on the expression — two expressions can share an English sentence
   * ("@daily" and "0 0 * * *") but not a grid.
   */
  const [lastGood, setLastGood] = useState<LastGood>({
    key: '',
    meaning: '',
    counts: freq.counts,
    domCounts: freq.domCounts,
    mode: freq.mode,
    freqText: '',
  });
  if (!stale && lastGood.key !== effective) {
    setLastGood({
      key: effective,
      meaning: meaning as string,
      counts: freq.counts,
      domCounts: freq.domCounts,
      mode: freq.mode,
      freqText,
    });
  }

  // Freeze the whole schedule, not just the cells — otherwise the badge claims
  // to show the last valid schedule while its OR-trap evidence has vanished.
  const shown = stale
    ? lastGood
    : { meaning, counts: freq.counts, domCounts: freq.domCounts, mode: freq.mode, freqText };

  const lints = useMemo(
    () => lintForTarget(target, parsed, expression, zone),
    [target, parsed, expression, zone],
  );

  const runs = useMemo(() => {
    if (!now || !valid) return [];
    let interval;
    try {
      interval = CronExpressionParser.parse(effective, { currentDate: now, tz: zone });
    } catch {
      return [];
    }
    const fields = effectiveParsed.kind === 'fields' ? effectiveParsed.fields : null;
    // cron-parser throws past the end of its time span: the runs found so far stand.
    const next = () => {
      try {
        return interval.next().toDate();
      } catch {
        return null;
      }
    };
    return cronRuns(next, fields, zone);
  }, [now, valid, effective, effectiveParsed, zone]);

  // Same rule as the audit's spring-forward check: the hour must be scheduled
  // AND the transition day must be one the schedule runs on.
  const dstSkipped = useMemo(() => {
    if (!now || !valid || effectiveParsed.kind !== 'fields') return null;
    const { fields } = effectiveParsed;
    const transitions = findDstTransitions(zone, now);
    const spring = transitions.find((t) => t.kind === 'spring');
    if (!spring || !fields.hour.set.has(spring.localHour)) return null;
    return dayQualifies(fields, spring.date, zone) ? spring : null;
  }, [now, valid, effectiveParsed, zone]);

  const checks = useMemo(
    () => auditSchedule({ parsed, effectiveParsed, freq, tz, systemTz, now }),
    [parsed, effectiveParsed, freq, tz, systemTz, now],
  );

  const errorFields = useMemo(() => {
    const s = new Set<FieldId>();
    if (parsed.kind === 'fields') for (const e of parsed.errors) s.add(e.field);
    return s;
  }, [parsed]);

  return {
    parsed,
    effective,
    freq,
    meaning,
    valid,
    stale,
    shown,
    lints,
    runs,
    dstSkipped,
    checks,
    errorFields,
  };
}

export type Schedule = ReturnType<typeof useSchedule>;
