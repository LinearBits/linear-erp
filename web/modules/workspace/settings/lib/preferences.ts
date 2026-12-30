/**
 * The viewer's display preferences for the ERP, kept with their ERP account
 * (`app_settings.linearbits_erp`, saved with `PATCH /api/v1/auth/me`, which
 * merges top-level keys) so they follow the person to any device.
 */

import { formatDecimal } from '@erp/kit/format';

const PREFERENCES_KEY = 'linearbits_erp';

export type DateStyle = 'short' | 'medium' | 'long' | 'iso';
export type CurrencyDisplay = 'symbol' | 'code' | 'name';

export interface DisplayPreferences {
  /** BCP 47 tag; empty follows the browser. */
  readonly locale: string;
  readonly dateStyle: DateStyle;
  readonly currencyDisplay: CurrencyDisplay;
}

export const DEFAULT_PREFERENCES: DisplayPreferences = {
  locale: '',
  dateStyle: 'medium',
  currencyDisplay: 'symbol',
};

export const LOCALE_OPTIONS: readonly { readonly value: string; readonly label: string }[] = [
  { value: '', label: 'Same as this browser' },
  { value: 'en-US', label: 'English (United States)' },
  { value: 'en-GB', label: 'English (United Kingdom)' },
  { value: 'ar-EG', label: 'العربية (مصر)' },
  { value: 'ar-SA', label: 'العربية (السعودية)' },
  { value: 'fr-FR', label: 'Français (France)' },
  { value: 'de-DE', label: 'Deutsch (Deutschland)' },
  { value: 'es-ES', label: 'Español (España)' },
  { value: 'tr-TR', label: 'Türkçe (Türkiye)' },
  { value: 'hi-IN', label: 'हिन्दी (भारत)' },
];

export const DATE_STYLES: readonly { readonly value: DateStyle; readonly label: string }[] = [
  { value: 'short', label: 'Short' },
  { value: 'medium', label: 'Medium' },
  { value: 'long', label: 'Long' },
  { value: 'iso', label: 'ISO (2026-01-31)' },
];

export const CURRENCY_DISPLAYS: readonly {
  readonly value: CurrencyDisplay;
  readonly label: string;
}[] = [
  { value: 'symbol', label: 'Symbol' },
  { value: 'code', label: 'Code' },
  { value: 'name', label: 'Name' },
];

function oneOf<T extends string>(
  value: unknown,
  allowed: readonly { readonly value: T }[],
  fallback: T,
): T {
  return allowed.some((o) => o.value === value) ? (value as T) : fallback;
}

/** The stored preferences (from the account's `app_settings`); unknown values read as defaults. */
function storedPreferences(appSettings: unknown) {
  let settings = appSettings;
  if (typeof settings === 'string') {
    try {
      settings = JSON.parse(settings) as unknown;
    } catch {
      settings = null;
    }
  }
  const raw =
    settings && typeof settings === 'object'
      ? (settings as Record<string, unknown>)[PREFERENCES_KEY]
      : null;
  return raw && typeof raw === 'object' && !Array.isArray(raw)
    ? (raw as Record<string, unknown>)
    : {};
}

export function readPreferences(appSettings: unknown): DisplayPreferences {
  const prefs = storedPreferences(appSettings);
  return {
    locale: oneOf(prefs['locale'], LOCALE_OPTIONS, DEFAULT_PREFERENCES.locale),
    dateStyle: oneOf(prefs['dateStyle'], DATE_STYLES, DEFAULT_PREFERENCES.dateStyle),
    currencyDisplay: oneOf(
      prefs['currencyDisplay'],
      CURRENCY_DISPLAYS,
      DEFAULT_PREFERENCES.currencyDisplay,
    ),
  };
}

/** The `PATCH /auth/me` body that saves `prefs`. */
export function preferencesPatch(
  prefs: DisplayPreferences,
  appSettings?: unknown,
): {
  app_settings: Record<string, unknown>;
} {
  return {
    app_settings: {
      [PREFERENCES_KEY]: {
        ...storedPreferences(appSettings),
        locale: prefs.locale,
        dateStyle: prefs.dateStyle,
        currencyDisplay: prefs.currencyDisplay,
      },
    },
  };
}

function isoDay(date: Date, timeZone: string | undefined): string {
  const parts = new Intl.DateTimeFormat('en-CA', {
    timeZone,
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
  }).formatToParts(date);
  const get = (type: string) => parts.find((p) => p.type === type)?.value ?? '';
  return `${get('year')}-${get('month')}-${get('day')}`;
}

export interface FormatPreview {
  readonly date: string;
  readonly dateTime: string;
  readonly number: string;
  readonly money: string;
}

/** How a date, a number and an amount read with `prefs` (in the company's zone and currency). */
export function previewFormats(
  prefs: DisplayPreferences,
  at: Date,
  amount: number,
  currency: string | undefined,
  timeZone?: string | undefined,
): FormatPreview {
  const locale = prefs.locale || undefined;
  const zone = timeZone || undefined;
  let date: string;
  let time: string;
  try {
    time = new Intl.DateTimeFormat(locale, { timeStyle: 'short', timeZone: zone }).format(at);
    date =
      prefs.dateStyle === 'iso'
        ? isoDay(at, zone)
        : new Intl.DateTimeFormat(locale, { dateStyle: prefs.dateStyle, timeZone: zone }).format(
            at,
          );
  } catch {
    time = at.toISOString().slice(11, 16);
    date = at.toISOString().slice(0, 10);
  }
  const code = currency && /^[A-Z]{3}$/i.test(currency) ? currency.toUpperCase() : undefined;
  let money: string;
  try {
    money = new Intl.NumberFormat(
      locale,
      code
        ? { style: 'currency', currency: code, currencyDisplay: prefs.currencyDisplay }
        : { minimumFractionDigits: 2, maximumFractionDigits: 2 },
    ).format(amount);
  } catch {
    money = formatDecimal(amount, 2);
  }
  return {
    date,
    dateTime: `${date} ${time}`,
    number: new Intl.NumberFormat(locale, { maximumFractionDigits: 2 }).format(amount),
    money,
  };
}
