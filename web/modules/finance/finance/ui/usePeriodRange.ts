import { useCallback, useMemo } from 'react';
import { useSearchParams } from 'react-router-dom';
import { isIsoDay, localIsoDay } from '@erp/kit/days';
import {
  comparisonRange,
  isCompareMode,
  presetOf,
  presetRange,
  rangeProblem,
  type CompareMode,
  type DayRange,
  type PeriodPreset,
} from '../lib/periods';
import { patchParams } from '../lib/params';

export interface PeriodRangeState {
  readonly today: string;
  readonly range: DayRange;
  /** The preset the range matches, or null for a custom range. */
  readonly preset: PeriodPreset | null;
  readonly compare: CompareMode;
  /** The comparison range, or null when comparison is off or the range is invalid. */
  readonly previous: DayRange | null;
  readonly problem: string | null;
  readonly setPreset: (preset: PeriodPreset) => void;
  readonly setFrom: (day: string) => void;
  readonly setTo: (day: string) => void;
  readonly setCompare: (mode: CompareMode) => void;
}

/**
 * A report period kept in the URL (`?from=&to=&compare=`), so a report is a
 * link. Without dates it shows `fallback` as of today.
 */
export function usePeriodRange(
  fallback: PeriodPreset,
  defaultCompare: CompareMode = 'previous',
): PeriodRangeState {
  const [params, setParams] = useSearchParams();
  const today = localIsoDay();
  const rawFrom = params.get('from') ?? '';
  const rawTo = params.get('to') ?? '';
  const rawCompare = params.get('compare');
  const range = useMemo<DayRange>(() => {
    if (isIsoDay(rawFrom) || isIsoDay(rawTo)) return { from: rawFrom, to: rawTo };
    return presetRange(fallback, today);
  }, [rawFrom, rawTo, fallback, today]);
  const compare: CompareMode = isCompareMode(rawCompare) ? rawCompare : defaultCompare;
  const problem = rangeProblem(range);

  const update = useCallback(
    (next: Readonly<Record<string, string>>) =>
      setParams((current) => patchParams(current, next), { replace: true }),
    [setParams],
  );

  return {
    today,
    range,
    preset: problem ? null : presetOf(range, today),
    compare,
    previous: problem ? null : comparisonRange(range, compare),
    problem,
    setPreset: (preset) => {
      const next = presetRange(preset, today);
      update({ from: next.from, to: next.to });
    },
    setFrom: (day) => update({ from: day, to: range.to }),
    setTo: (day) => update({ from: range.from, to: day }),
    setCompare: (mode) => update({ compare: mode === defaultCompare ? '' : mode }),
  };
}
