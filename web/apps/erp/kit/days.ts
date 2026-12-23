import { isoDayOf, localIsoDay } from '@linearbits/sdk/ui';

/** Moved to `@linearbits/sdk/ui`; kept so ERP screens keep their import path. */
export {
  isIsoDay,
  isoDayOf,
  fieldDayOf,
  addDays,
  monthStart,
  monthEnd,
  weekStartOf,
  daysBetween,
  setCompanyTimeZone,
  companyTimeZone,
  localIsoDay,
  localDayStart,
  localHourOf,
  localDayOf,
  dayAxisLabel,
  dayLongLabel,
  dayMediumLabel,
  dayShortLabel,
  dayOfMonthLabel,
  dayWeekdayLabel,
  dayRangeLabel,
} from '@linearbits/sdk/ui';

/**
 * The company's day a server timestamp falls on. `isoDayOf` reads the day the
 * server wrote, which is another one around midnight; it is right for a day
 * somebody chose, this is right for a moment something happened.
 */
export function dayOfInstant(value: unknown): string | null {
  if (typeof value !== 'string' || !value.includes('T')) return isoDayOf(value);
  const at = Date.parse(value);
  return Number.isNaN(at) ? null : localIsoDay(new Date(at));
}
