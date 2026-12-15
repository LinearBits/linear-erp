import { tidyFormatted, toArabicDigits, toWesternDigits } from './pricing';

const DAY_MS = 86_400_000;
const ISO_DAY = /^(\d{4})-(\d{2})-(\d{2})$/;

export interface DateTokenOptions {
  /** Arabic month names and Eastern Arabic digits instead of Latin ones. */
  arabic?: boolean | undefined;
  /** The day tags are printed on; defaults to now. */
  today?: Date | undefined;
}

/** A local calendar day as yyyy-mm-dd, the shape date inputs store. */
export function isoDay(date: Date): string {
  const pad = (value: number) => String(value).padStart(2, '0');
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`;
}

function utcDay(year: number, month: number, day: number): Date | null {
  if (month < 1 || month > 12 || day < 1 || day > 31) return null;
  const date = new Date(0);
  date.setUTCFullYear(year, month - 1, day);
  return date.getUTCFullYear() === year &&
    date.getUTCMonth() === month - 1 &&
    date.getUTCDate() === day
    ? date
    : null;
}

/** UTC midnight of a real yyyy-mm-dd day, or null for anything else. */
export function parseIsoDay(value: string | undefined): Date | null {
  const match = ISO_DAY.exec(value?.trim() ?? '');
  if (!match) return null;
  return utcDay(Number(match[1]), Number(match[2]), Number(match[3]));
}

export function isIsoDay(value: string | undefined): boolean {
  return parseIsoDay(value) !== null;
}

/**
 * True when a YYYY-MM-DD offer date is before `today`. Free-text dates such
 * as "31 Aug" or "يوم الخميس" have no year to compare, so they never count.
 */
export function isPastIsoDay(value: string | undefined, today: string): boolean {
  const day = value?.trim() ?? '';
  return ISO_DAY.test(day) && ISO_DAY.test(today) && day < today;
}

/** An ISO day moved by whole days; anything else comes back unchanged. */
export function addDays(value: string | undefined, days: number): string | undefined {
  const day = parseIsoDay(value);
  if (!day || days === 0 || !Number.isInteger(days)) return value;
  const moved = new Date(day.getTime() + days * DAY_MS);
  const year = moved.getUTCFullYear();
  return Number.isNaN(year) || year < 1 || year > 9999 ? value : moved.toISOString().slice(0, 10);
}

function toIso(year: number, month: number, day: number): string | null {
  const date = utcDay(year, month, day);
  return date ? date.toISOString().slice(0, 10) : null;
}

/**
 * Regions that write the month before the day. Intl cannot answer this:
 * ICU gives English locales without regional data, such as en-EG, the US
 * order, while Egypt writes the day first.
 */
const MONTH_FIRST_REGIONS = new Set([
  'US',
  'AS',
  'GU',
  'MP',
  'PR',
  'UM',
  'VI',
  'FM',
  'MH',
  'PW',
  'PH',
]);

const monthFirstLocales = new Map<string, boolean>();

/** Whether people in the locale's region write 09/10/2026 for 10 September. */
export function writesMonthFirst(locale: string | undefined): boolean {
  if (!locale) return false;
  let cached = monthFirstLocales.get(locale);
  if (cached === undefined) {
    try {
      const { region } = new Intl.Locale(locale).maximize();
      cached = region !== undefined && MONTH_FIRST_REGIONS.has(region);
    } catch {
      cached = false;
    }
    monthFirstLocales.set(locale, cached);
  }
  return cached;
}

/**
 * Reads the dates spreadsheets and people type — yyyy-mm-dd, dd/mm/yyyy,
 * dd-mm-yyyy and dd.mm.yyyy, in Latin or Arabic digits — as an ISO day.
 * Numbers that fit either way follow the locale (mm/dd/yyyy in the US);
 * a date that can only be read one way is read that way.
 */
export function parseDateText(raw: string | undefined, locale?: string): string | null {
  const text = toWesternDigits(raw ?? '').trim();
  const yearFirst = /^(\d{4})([-/.])(\d{1,2})\2(\d{1,2})$/.exec(text);
  if (yearFirst) {
    return toIso(Number(yearFirst[1]), Number(yearFirst[3]), Number(yearFirst[4]));
  }
  const dayFirst = /^(\d{1,2})([-/.])(\d{1,2})\2(\d{4})$/.exec(text);
  if (!dayFirst) return null;
  const first = Number(dayFirst[1]);
  const second = Number(dayFirst[3]);
  const year = Number(dayFirst[4]);
  return writesMonthFirst(locale)
    ? (toIso(year, first, second) ?? toIso(year, second, first))
    : (toIso(year, second, first) ?? toIso(year, first, second));
}

/** Whole days from today (local calendar) to an ISO day; null when not ISO. */
export function daysUntil(value: string | undefined, today: Date = new Date()): number | null {
  const day = parseIsoDay(value);
  if (!day) return null;
  const start = utcDay(today.getFullYear(), today.getMonth() + 1, today.getDate());
  if (!start) return null;
  return Math.round((day.getTime() - start.getTime()) / DAY_MS);
}

/**
 * Arabic text gets Arabic month names and digits, Latin text gets Latin ones,
 * both in the project locale's region; a Latin locale keeps its own language.
 */
const localeTags = new Map<string, string>();

function localeTag(locale: string, arabic: boolean, calendar?: string): string {
  const key = `${locale}|${arabic}|${calendar ?? ''}`;
  let tag = localeTags.get(key);
  if (tag === undefined) {
    const { language, region } = new Intl.Locale(locale);
    const script = arabic ? 'ar' : language === 'ar' ? 'en' : language;
    const base = region ? `${script}-${region}` : script;
    const ca = calendar ? `-ca-${calendar}` : '';
    tag = `${base}-u${ca}-nu-${arabic ? 'arab' : 'latn'}`;
    localeTags.set(key, tag);
  }
  return tag;
}

const defaultCalendars = new Map<string, string>();

function defaultCalendar(locale: string): string {
  let calendar = defaultCalendars.get(locale);
  if (calendar === undefined) {
    calendar = new Intl.DateTimeFormat(locale).resolvedOptions().calendar;
    defaultCalendars.set(locale, calendar);
  }
  return calendar;
}

const formatters = new Map<string, Intl.DateTimeFormat>();

function formatter(tag: string, options: Intl.DateTimeFormatOptions): Intl.DateTimeFormat {
  const key = `${tag}|${JSON.stringify(options)}`;
  let cached = formatters.get(key);
  if (!cached) {
    cached = new Intl.DateTimeFormat(tag, options);
    formatters.set(key, cached);
  }
  return cached;
}

/** Dates wrap like any text, so their thin spaces become plain ones. */
function tidy(text: string): string {
  return tidyFormatted(text, ' ');
}

function isoFallback(date: Date, arabic: boolean): string {
  const iso = date.toISOString().slice(0, 10);
  return arabic ? toArabicDigits(iso) : iso;
}

/** Today on the project locale's own calendar, for the {date} token. */
export function formatToday(
  locale: string,
  { arabic = false, today = new Date() }: DateTokenOptions = {},
): string {
  try {
    return tidy(
      formatter(localeTag(locale, arabic), {
        calendar: defaultCalendar(locale),
        day: 'numeric',
        month: 'short',
        year: 'numeric',
      }).format(today),
    );
  } catch {
    const iso = isoDay(today);
    return arabic ? toArabicDigits(iso) : iso;
  }
}

function dayOptions(withYear: boolean): Intl.DateTimeFormatOptions {
  return withYear
    ? { timeZone: 'UTC', day: 'numeric', month: 'short', year: 'numeric' }
    : { timeZone: 'UTC', day: 'numeric', month: 'short' };
}

/**
 * An offer date on the Gregorian calendar, with the year only when it is not
 * this year. Free text that is not an ISO day prints exactly as typed.
 */
export function formatOfferDate(
  value: string | undefined,
  locale: string,
  { arabic = false, today = new Date() }: DateTokenOptions = {},
): string {
  const raw = value?.trim() ?? '';
  const day = parseIsoDay(raw);
  if (!day) return raw;
  try {
    const withYear = day.getUTCFullYear() !== today.getFullYear();
    return tidy(formatter(localeTag(locale, arabic, 'gregory'), dayOptions(withYear)).format(day));
  } catch {
    return isoFallback(day, arabic);
  }
}

const PERIOD_WORDS: Record<string, { from: string; until: string }> = {
  ar: { from: 'من', until: 'حتى' },
  de: { from: 'Ab', until: 'Bis' },
  fr: { from: 'Dès le', until: "Jusqu'au" },
  en: { from: 'From', until: 'Until' },
};

function periodWords(locale: string, arabic: boolean): { from: string; until: string } {
  if (arabic) return PERIOD_WORDS.ar!;
  try {
    const { language } = new Intl.Locale(locale);
    return (language !== 'ar' && PERIOD_WORDS[language]) || PERIOD_WORDS.en!;
  } catch {
    return PERIOD_WORDS.en!;
  }
}

function formatDayRange(
  start: Date,
  end: Date,
  locale: string,
  arabic: boolean,
  today: Date,
): string | null {
  const year = today.getFullYear();
  const withYear = start.getUTCFullYear() !== year || end.getUTCFullYear() !== year;
  try {
    const range = formatter(localeTag(locale, arabic, 'gregory'), dayOptions(withYear));
    return typeof range.formatRange === 'function' ? tidy(range.formatRange(start, end)) : null;
  } catch {
    return null;
  }
}

/**
 * The offer window as one phrase: "12–18 Sep", "12 Sep – 3 Oct", or
 * "From 12 Sep" / "Until 18 Sep" when only one end is known.
 */
export function formatOfferPeriod(
  from: string | undefined,
  until: string | undefined,
  locale: string,
  options: DateTokenOptions = {},
): string {
  const { arabic = false, today = new Date() } = options;
  const start = from?.trim() ?? '';
  const end = until?.trim() ?? '';
  if (start === '' && end === '') return '';
  const one = (value: string) => formatOfferDate(value, locale, options);
  if (start === '' || end === '') {
    const words = periodWords(locale, arabic);
    return start === '' ? `${words.until} ${one(end)}` : `${words.from} ${one(start)}`;
  }
  const startDay = parseIsoDay(start);
  const endDay = parseIsoDay(end);
  if (startDay && endDay && startDay.getTime() <= endDay.getTime()) {
    const range = formatDayRange(startDay, endDay, locale, arabic, today);
    if (range !== null) return range;
  }
  const first = one(start);
  const last = one(end);
  return first === last ? first : `${first} – ${last}`;
}

const HIJRI_CALENDARS = ['islamic-umalqura', 'islamic'] as const;

/**
 * An ISO day on the Umm al-Qura calendar (or the tabular Islamic calendar
 * where a browser lacks it). Free text prints as typed; nothing prints when
 * no Islamic calendar is available.
 */
export function formatHijriDate(
  value: string | undefined,
  locale: string,
  { arabic = false }: DateTokenOptions = {},
): string {
  const raw = value?.trim() ?? '';
  const day = parseIsoDay(raw);
  if (!day) return raw;
  for (const calendar of HIJRI_CALENDARS) {
    try {
      const hijri = formatter(localeTag(locale, arabic, calendar), {
        timeZone: 'UTC',
        day: 'numeric',
        month: 'long',
        year: 'numeric',
      });
      if (!hijri.resolvedOptions().calendar.startsWith('islamic')) continue;
      return tidy(hijri.format(day));
    } catch {
      continue;
    }
  }
  return '';
}
