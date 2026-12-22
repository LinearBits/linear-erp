/**
 * The countries whose currency, time zone and sales tax the server knows
 * (`internal/platform/countrydefaults`; a Go test keeps the two lists equal).
 */
export interface BusinessCountry {
  readonly name: string;
  readonly currency: string;
  readonly timeZone: string;
  /** The standard sales tax in percent. */
  readonly taxRate: number;
}

export const BUSINESS_COUNTRIES: readonly BusinessCountry[] = [
  { name: 'Australia', currency: 'AUD', timeZone: 'Australia/Sydney', taxRate: 10 },
  { name: 'Austria', currency: 'EUR', timeZone: 'Europe/Vienna', taxRate: 20 },
  { name: 'Bahrain', currency: 'BHD', timeZone: 'Asia/Bahrain', taxRate: 10 },
  { name: 'Belgium', currency: 'EUR', timeZone: 'Europe/Brussels', taxRate: 21 },
  { name: 'Brazil', currency: 'BRL', timeZone: 'America/Sao_Paulo', taxRate: 0 },
  { name: 'Canada', currency: 'CAD', timeZone: 'America/Toronto', taxRate: 5 },
  { name: 'China', currency: 'CNY', timeZone: 'Asia/Shanghai', taxRate: 13 },
  { name: 'Denmark', currency: 'DKK', timeZone: 'Europe/Copenhagen', taxRate: 25 },
  { name: 'Egypt', currency: 'EGP', timeZone: 'Africa/Cairo', taxRate: 14 },
  { name: 'France', currency: 'EUR', timeZone: 'Europe/Paris', taxRate: 20 },
  { name: 'Germany', currency: 'EUR', timeZone: 'Europe/Berlin', taxRate: 19 },
  { name: 'Greece', currency: 'EUR', timeZone: 'Europe/Athens', taxRate: 24 },
  { name: 'India', currency: 'INR', timeZone: 'Asia/Kolkata', taxRate: 18 },
  { name: 'Indonesia', currency: 'IDR', timeZone: 'Asia/Jakarta', taxRate: 11 },
  { name: 'Ireland', currency: 'EUR', timeZone: 'Europe/Dublin', taxRate: 23 },
  { name: 'Italy', currency: 'EUR', timeZone: 'Europe/Rome', taxRate: 22 },
  { name: 'Japan', currency: 'JPY', timeZone: 'Asia/Tokyo', taxRate: 10 },
  { name: 'Jordan', currency: 'JOD', timeZone: 'Asia/Amman', taxRate: 16 },
  { name: 'Kenya', currency: 'KES', timeZone: 'Africa/Nairobi', taxRate: 16 },
  { name: 'Kuwait', currency: 'KWD', timeZone: 'Asia/Kuwait', taxRate: 0 },
  { name: 'Lebanon', currency: 'LBP', timeZone: 'Asia/Beirut', taxRate: 11 },
  { name: 'Malaysia', currency: 'MYR', timeZone: 'Asia/Kuala_Lumpur', taxRate: 8 },
  { name: 'Mexico', currency: 'MXN', timeZone: 'America/Mexico_City', taxRate: 16 },
  { name: 'Morocco', currency: 'MAD', timeZone: 'Africa/Casablanca', taxRate: 20 },
  { name: 'Netherlands', currency: 'EUR', timeZone: 'Europe/Amsterdam', taxRate: 21 },
  { name: 'New Zealand', currency: 'NZD', timeZone: 'Pacific/Auckland', taxRate: 15 },
  { name: 'Nigeria', currency: 'NGN', timeZone: 'Africa/Lagos', taxRate: 7.5 },
  { name: 'Norway', currency: 'NOK', timeZone: 'Europe/Oslo', taxRate: 25 },
  { name: 'Oman', currency: 'OMR', timeZone: 'Asia/Muscat', taxRate: 5 },
  { name: 'Pakistan', currency: 'PKR', timeZone: 'Asia/Karachi', taxRate: 18 },
  { name: 'Philippines', currency: 'PHP', timeZone: 'Asia/Manila', taxRate: 12 },
  { name: 'Poland', currency: 'PLN', timeZone: 'Europe/Warsaw', taxRate: 23 },
  { name: 'Portugal', currency: 'EUR', timeZone: 'Europe/Lisbon', taxRate: 23 },
  { name: 'Qatar', currency: 'QAR', timeZone: 'Asia/Qatar', taxRate: 0 },
  { name: 'Saudi Arabia', currency: 'SAR', timeZone: 'Asia/Riyadh', taxRate: 15 },
  { name: 'Singapore', currency: 'SGD', timeZone: 'Asia/Singapore', taxRate: 9 },
  { name: 'South Africa', currency: 'ZAR', timeZone: 'Africa/Johannesburg', taxRate: 15 },
  { name: 'Spain', currency: 'EUR', timeZone: 'Europe/Madrid', taxRate: 21 },
  { name: 'Sweden', currency: 'SEK', timeZone: 'Europe/Stockholm', taxRate: 25 },
  { name: 'Switzerland', currency: 'CHF', timeZone: 'Europe/Zurich', taxRate: 8.1 },
  { name: 'Tunisia', currency: 'TND', timeZone: 'Africa/Tunis', taxRate: 19 },
  { name: 'Turkey', currency: 'TRY', timeZone: 'Europe/Istanbul', taxRate: 20 },
  { name: 'United Arab Emirates', currency: 'AED', timeZone: 'Asia/Dubai', taxRate: 5 },
  { name: 'United Kingdom', currency: 'GBP', timeZone: 'Europe/London', taxRate: 20 },
  { name: 'United States', currency: 'USD', timeZone: 'America/New_York', taxRate: 0 },
];

export const browserTimeZone = (): string => {
  try {
    return Intl.DateTimeFormat().resolvedOptions().timeZone || '';
  } catch {
    return '';
  }
};

/** The country this device's clock is set to, when it is one of ours. */
export const countryHere = (zone = browserTimeZone()): string =>
  BUSINESS_COUNTRIES.find((c) => c.timeZone === zone)?.name ?? '';
