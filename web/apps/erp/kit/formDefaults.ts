import type { EntityDynamicDefault, EntityFieldOption } from '@linearbits/sdk';
import { addDays, localIsoDay, monthEnd, monthStart, weekStartOf } from './days';

export interface ErpFormDefaultContext {
  readonly currency?: string | undefined;
  readonly timezone?: string | undefined;
  readonly country?: string | undefined;
  readonly today?: string | undefined;
}

function browserTimeZone(): string {
  try {
    return Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC';
  } catch {
    return 'UTC';
  }
}

/** Resolves a dynamic creation default using the active workspace clock and company settings. */
export function resolveDynamicDefault(
  kind: EntityDynamicDefault,
  context: ErpFormDefaultContext = {},
): string {
  const today = context.today ?? localIsoDay();
  const year = today.slice(0, 4);
  switch (kind) {
    case 'today':
      return today;
    case 'weekStart':
      return weekStartOf(today);
    case 'weekEnd':
      return addDays(weekStartOf(today), 6);
    case 'monthStart':
      return monthStart(today);
    case 'monthEnd':
      return monthEnd(today);
    case 'yearStart':
      return `${year}-01-01`;
    case 'yearEnd':
      return `${year}-12-31`;
    case 'currentYear':
      return year;
    case 'companyCurrency':
      return context.currency?.trim().toUpperCase() || 'USD';
    case 'companyTimezone':
      return context.timezone?.trim() || browserTimeZone();
    case 'companyCountry':
      return context.country?.trim() || '';
  }
}

/** What a company's documents may be in until it chooses (financesettings.DocumentCurrencies). */
export const DEFAULT_DOCUMENT_CURRENCIES = ['EGP', 'USD', 'EUR', 'GBP', 'SAR', 'AED'] as const;

export const ISO_CURRENCY_OPTIONS: readonly EntityFieldOption[] = [
  { value: 'USD', label: 'USD — US Dollar ($)' },
  { value: 'EUR', label: 'EUR — Euro (€)' },
  { value: 'GBP', label: 'GBP — British Pound (£)' },
  { value: 'EGP', label: 'EGP — Egyptian Pound (E£)' },
  { value: 'SAR', label: 'SAR — Saudi Riyal (SR)' },
  { value: 'AED', label: 'AED — UAE Dirham (DH)' },
  { value: 'KWD', label: 'KWD — Kuwaiti Dinar (KD)' },
  { value: 'QAR', label: 'QAR — Qatari Rial (QR)' },
  { value: 'BHD', label: 'BHD — Bahraini Dinar (BD)' },
  { value: 'OMR', label: 'OMR — Omani Rial (OMR)' },
  { value: 'JOD', label: 'JOD — Jordanian Dinar (JD)' },
  { value: 'CAD', label: 'CAD — Canadian Dollar (C$)' },
  { value: 'AUD', label: 'AUD — Australian Dollar (A$)' },
  { value: 'CHF', label: 'CHF — Swiss Franc (Fr.)' },
  { value: 'CNY', label: 'CNY — Chinese Yuan (¥)' },
  { value: 'JPY', label: 'JPY — Japanese Yen (¥)' },
  { value: 'INR', label: 'INR — Indian Rupee (₹)' },
  { value: 'TRY', label: 'TRY — Turkish Lira (₺)' },
  { value: 'MAD', label: 'MAD — Moroccan Dirham (MAD)' },
];

export const COMMON_TIMEZONE_OPTIONS: readonly EntityFieldOption[] = [
  { value: 'UTC', label: 'UTC' },
  { value: 'Africa/Cairo', label: 'Africa/Cairo (Egypt)' },
  { value: 'Asia/Riyadh', label: 'Asia/Riyadh (Saudi Arabia)' },
  { value: 'Asia/Dubai', label: 'Asia/Dubai (UAE)' },
  { value: 'Asia/Kuwait', label: 'Asia/Kuwait (Kuwait)' },
  { value: 'Asia/Qatar', label: 'Asia/Qatar (Qatar)' },
  { value: 'Asia/Bahrain', label: 'Asia/Bahrain (Bahrain)' },
  { value: 'Asia/Amman', label: 'Asia/Amman (Jordan)' },
  { value: 'Africa/Casablanca', label: 'Africa/Casablanca (Morocco)' },
  { value: 'Europe/Istanbul', label: 'Europe/Istanbul (Türkiye)' },
  { value: 'Europe/London', label: 'Europe/London (UK)' },
  { value: 'Europe/Berlin', label: 'Europe/Berlin (Central Europe)' },
  { value: 'Europe/Paris', label: 'Europe/Paris (France)' },
  { value: 'America/New_York', label: 'America/New_York (US Eastern)' },
  { value: 'America/Chicago', label: 'America/Chicago (US Central)' },
  { value: 'America/Denver', label: 'America/Denver (US Mountain)' },
  { value: 'America/Los_Angeles', label: 'America/Los_Angeles (US Pacific)' },
  { value: 'America/Toronto', label: 'America/Toronto (Canada)' },
  { value: 'America/Sao_Paulo', label: 'America/Sao_Paulo (Brazil)' },
  { value: 'Asia/Kolkata', label: 'Asia/Kolkata (India)' },
  { value: 'Asia/Singapore', label: 'Asia/Singapore (Singapore)' },
  { value: 'Asia/Shanghai', label: 'Asia/Shanghai (China)' },
  { value: 'Asia/Tokyo', label: 'Asia/Tokyo (Japan)' },
  { value: 'Australia/Sydney', label: 'Australia/Sydney (Australia)' },
];

export const COUNTRY_OPTIONS: readonly EntityFieldOption[] = [
  { value: 'United States', label: 'United States' },
  { value: 'Egypt', label: 'Egypt' },
  { value: 'Saudi Arabia', label: 'Saudi Arabia' },
  { value: 'United Arab Emirates', label: 'United Arab Emirates' },
  { value: 'United Kingdom', label: 'United Kingdom' },
  { value: 'Canada', label: 'Canada' },
  { value: 'Germany', label: 'Germany' },
  { value: 'France', label: 'France' },
  { value: 'Kuwait', label: 'Kuwait' },
  { value: 'Qatar', label: 'Qatar' },
  { value: 'Bahrain', label: 'Bahrain' },
  { value: 'Oman', label: 'Oman' },
  { value: 'Jordan', label: 'Jordan' },
  { value: 'Morocco', label: 'Morocco' },
  { value: 'Türkiye', label: 'Türkiye' },
  { value: 'India', label: 'India' },
  { value: 'Singapore', label: 'Singapore' },
  { value: 'Australia', label: 'Australia' },
  { value: 'Japan', label: 'Japan' },
];

export const COUNTRY_CODE_OPTIONS: readonly EntityFieldOption[] = [
  { value: 'US', label: 'US — United States' },
  { value: 'EG', label: 'EG — Egypt' },
  { value: 'SA', label: 'SA — Saudi Arabia' },
  { value: 'AE', label: 'AE — United Arab Emirates' },
  { value: 'GB', label: 'GB — United Kingdom' },
  { value: 'CA', label: 'CA — Canada' },
  { value: 'DE', label: 'DE — Germany' },
  { value: 'FR', label: 'FR — France' },
  { value: 'KW', label: 'KW — Kuwait' },
  { value: 'QA', label: 'QA — Qatar' },
  { value: 'BH', label: 'BH — Bahrain' },
  { value: 'OM', label: 'OM — Oman' },
  { value: 'JO', label: 'JO — Jordan' },
  { value: 'MA', label: 'MA — Morocco' },
  { value: 'TR', label: 'TR — Türkiye' },
  { value: 'IN', label: 'IN — India' },
  { value: 'SG', label: 'SG — Singapore' },
  { value: 'AU', label: 'AU — Australia' },
  { value: 'JP', label: 'JP — Japan' },
];

export const FISCAL_MONTH_OPTIONS: readonly EntityFieldOption[] = [
  { value: '1', label: 'January (1)' },
  { value: '2', label: 'February (2)' },
  { value: '3', label: 'March (3)' },
  { value: '4', label: 'April (4)' },
  { value: '5', label: 'May (5)' },
  { value: '6', label: 'June (6)' },
  { value: '7', label: 'July (7)' },
  { value: '8', label: 'August (8)' },
  { value: '9', label: 'September (9)' },
  { value: '10', label: 'October (10)' },
  { value: '11', label: 'November (11)' },
  { value: '12', label: 'December (12)' },
];

export const STANDARD_UNIT_OPTIONS: readonly EntityFieldOption[] = [
  { value: 'unit', label: 'Unit (unit)' },
  { value: 'pc', label: 'Piece (pc)' },
  { value: 'ea', label: 'Each (ea)' },
  { value: 'doz', label: 'Dozen (doz)' },
  { value: 'pr', label: 'Pair (pr)' },
  { value: 'set', label: 'Set (set)' },
  { value: 'pk', label: 'Pack (pk)' },
  { value: 'box', label: 'Box (box)' },
  { value: 'case', label: 'Case (case)' },
  { value: 'ctn', label: 'Carton (ctn)' },
  { value: 'plt', label: 'Pallet (plt)' },
  { value: 'bag', label: 'Bag (bag)' },
  { value: 'btl', label: 'Bottle (btl)' },
  { value: 'can', label: 'Can (can)' },
  { value: 'roll', label: 'Roll (roll)' },
  { value: 'kg', label: 'Kilogram (kg)' },
  { value: 'g', label: 'Gram (g)' },
  { value: 't', label: 'Metric Ton (t)' },
  { value: 'lb', label: 'Pound (lb)' },
  { value: 'oz', label: 'Ounce (oz)' },
  { value: 'L', label: 'Liter (L)' },
  { value: 'mL', label: 'Milliliter (mL)' },
  { value: 'gal', label: 'Gallon (gal)' },
  { value: 'm', label: 'Meter (m)' },
  { value: 'cm', label: 'Centimeter (cm)' },
  { value: 'ft', label: 'Foot (ft)' },
  { value: 'm²', label: 'Square Meter (m²)' },
  { value: 'hr', label: 'Hour (hr)' },
  { value: 'min', label: 'Minute (min)' },
  { value: 'day', label: 'Day (day)' },
];

export const SUPPORT_CHANNEL_OPTIONS: readonly EntityFieldOption[] = [
  { value: 'email', label: 'Email' },
  { value: 'phone', label: 'Phone' },
  { value: 'walk_in', label: 'Walk-in' },
  { value: 'chat', label: 'Live chat' },
  { value: 'web', label: 'Web portal' },
  { value: 'whatsapp', label: 'WhatsApp' },
];

export const RELATIONSHIP_OPTIONS: readonly EntityFieldOption[] = [
  { value: 'Spouse', label: 'Spouse' },
  { value: 'Parent', label: 'Parent' },
  { value: 'Sibling', label: 'Sibling' },
  { value: 'Partner', label: 'Partner' },
  { value: 'Child', label: 'Child' },
  { value: 'Friend', label: 'Friend' },
  { value: 'Other', label: 'Other' },
];

export const EXCHANGE_RATE_SOURCE_OPTIONS: readonly EntityFieldOption[] = [
  { value: 'manual', label: 'Manual entry' },
  { value: 'central_bank', label: 'Central bank' },
  { value: 'ecb', label: 'European Central Bank (ECB)' },
  { value: 'market', label: 'Market feed' },
];

export const TASK_CATEGORY_OPTIONS: readonly EntityFieldOption[] = [
  { value: 'general', label: 'General' },
  { value: 'operations', label: 'Operations' },
  { value: 'hr', label: 'HR & Onboarding' },
  { value: 'inventory', label: 'Inventory' },
  { value: 'finance', label: 'Finance' },
  { value: 'purchasing', label: 'Purchasing' },
  { value: 'sales', label: 'Sales' },
  { value: 'support', label: 'Support' },
  { value: 'marketing', label: 'Marketing' },
  { value: 'it', label: 'IT' },
  { value: 'product', label: 'Product' },
  { value: 'meeting', label: 'Meeting' },
  { value: 'review', label: 'Review' },
  { value: 'documentation', label: 'Documentation' },
  { value: 'bug', label: 'Bug' },
  { value: 'feature', label: 'Feature' },
];
