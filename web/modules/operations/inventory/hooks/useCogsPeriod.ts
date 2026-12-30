import { useState } from 'react';
import { dayMediumLabel, dayRangeLabel, isIsoDay, localIsoDay } from '@erp/kit/days';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { COGS_RANGES, cogsWindow, type CogsRange } from '../lib/cogs';

type RangeChoice = CogsRange | 'custom';
const RANGE_CHOICES: readonly RangeChoice[] = [...COGS_RANGES.map((r) => r.value), 'custom'];

/**
 * The cost of goods sold period kept in the URL: a preset range, or custom
 * dates typed into a draft and applied together.
 */
export function useCogsPeriod() {
  const today = localIsoDay();
  const [range, setRangeParam] = useQueryParam<RangeChoice>('range', '30', {
    allowed: RANGE_CHOICES,
  });
  const [customFrom, setFrom] = useQueryParam('from', '');
  const [customTo, setTo] = useQueryParam('to', '');
  const period =
    range === 'custom'
      ? { from: isIsoDay(customFrom) ? customFrom : '', to: isIsoDay(customTo) ? customTo : '' }
      : cogsWindow(range, today);
  const invalidDay =
    range === 'custom' &&
    ((customFrom !== '' && !isIsoDay(customFrom)) || (customTo !== '' && !isIsoDay(customTo)));
  const badPeriod = invalidDay || Boolean(period.from && period.to && period.from > period.to);
  // A custom period is the dates of the URL, a cleared one included; on a preset the draft
  // starts from the preset's window, which choosing Custom then applies.
  const [draft, setDraft] = useState(
    range === 'custom'
      ? { from: customFrom, to: customTo }
      : { from: customFrom || period.from, to: customTo || today },
  );
  // Apply, Back and Forward change the applied custom dates without a remount: the draft
  // follows them.
  const applied = range === 'custom' ? `${customFrom}|${customTo}` : null;
  const [filledFrom, setFilledFrom] = useState(applied);
  if (filledFrom !== applied) {
    setFilledFrom(applied);
    if (applied !== null) setDraft({ from: customFrom, to: customTo });
  }
  const periodLabel =
    period.from && period.to
      ? dayRangeLabel(period.from, period.to)
      : period.from
        ? `Since ${dayMediumLabel(period.from)}`
        : period.to
          ? `Until ${dayMediumLabel(period.to)}`
          : 'All time';

  const setRange = (next: RangeChoice) => {
    setRangeParam(next);
    setFrom(next === 'custom' ? draft.from : null);
    setTo(next === 'custom' ? draft.to : null);
  };

  return { range, setRange, period, badPeriod, invalidDay, periodLabel, draft, setDraft };
}
