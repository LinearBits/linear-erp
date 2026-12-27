import type { ErpFormPreset, ErpStarterTemplate } from '@erp/kit/entity';

const STANDARD =
  'The standard rate, added to any other rate in the zone. Check it with your tax authority first.';

/**
 * Only rates the server can charge: it adds up every active rate of the default
 * zone, so a rate of 0% or a lower rate for some goods would not lower the tax.
 */
export const TAX_RATE_PRESETS: readonly ErpFormPreset[] = [
  {
    id: 'eg',
    label: 'Egypt: VAT, 14%',
    category: 'Middle East and Africa',
    description: STANDARD,
    values: { name: 'VAT 14%', rate: 14, is_compound: false, is_active: true },
  },
  {
    id: 'sa',
    label: 'Saudi Arabia: VAT, 15%',
    category: 'Middle East and Africa',
    description: STANDARD,
    values: { name: 'VAT 15%', rate: 15, is_compound: false, is_active: true },
  },
  {
    id: 'ae',
    label: 'United Arab Emirates: VAT, 5%',
    category: 'Middle East and Africa',
    description: STANDARD,
    values: { name: 'VAT 5%', rate: 5, is_compound: false, is_active: true },
  },
  {
    id: 'bh',
    label: 'Bahrain: VAT, 10%',
    category: 'Middle East and Africa',
    description: STANDARD,
    values: { name: 'VAT 10%', rate: 10, is_compound: false, is_active: true },
  },
  {
    id: 'om',
    label: 'Oman: VAT, 5%',
    category: 'Middle East and Africa',
    description: STANDARD,
    values: { name: 'VAT 5%', rate: 5, is_compound: false, is_active: true },
  },
  {
    id: 'jo',
    label: 'Jordan: GST, 16%',
    category: 'Middle East and Africa',
    description: STANDARD,
    values: { name: 'GST 16%', rate: 16, is_compound: false, is_active: true },
  },
  {
    id: 'ma',
    label: 'Morocco: VAT, 20%',
    category: 'Middle East and Africa',
    description: STANDARD,
    values: { name: 'VAT 20%', rate: 20, is_compound: false, is_active: true },
  },
  {
    id: 'tr',
    label: 'Türkiye: VAT, 20%',
    category: 'Middle East and Africa',
    description: STANDARD,
    values: { name: 'VAT 20%', rate: 20, is_compound: false, is_active: true },
  },
  {
    id: 'za',
    label: 'South Africa: VAT, 15%',
    category: 'Middle East and Africa',
    description: STANDARD,
    values: { name: 'VAT 15%', rate: 15, is_compound: false, is_active: true },
  },
  {
    id: 'ke',
    label: 'Kenya: VAT, 16%',
    category: 'Middle East and Africa',
    description: STANDARD,
    values: { name: 'VAT 16%', rate: 16, is_compound: false, is_active: true },
  },
  {
    id: 'gb',
    label: 'United Kingdom: VAT, 20%',
    category: 'Europe',
    description: STANDARD,
    values: { name: 'VAT 20%', rate: 20, is_compound: false, is_active: true },
  },
  {
    id: 'de',
    label: 'Germany: VAT, 19%',
    category: 'Europe',
    description: STANDARD,
    values: { name: 'VAT 19%', rate: 19, is_compound: false, is_active: true },
  },
  {
    id: 'fr',
    label: 'France: VAT, 20%',
    category: 'Europe',
    description: STANDARD,
    values: { name: 'VAT 20%', rate: 20, is_compound: false, is_active: true },
  },
  {
    id: 'es',
    label: 'Spain: VAT, 21%',
    category: 'Europe',
    description: STANDARD,
    values: { name: 'VAT 21%', rate: 21, is_compound: false, is_active: true },
  },
  {
    id: 'it',
    label: 'Italy: VAT, 22%',
    category: 'Europe',
    description: STANDARD,
    values: { name: 'VAT 22%', rate: 22, is_compound: false, is_active: true },
  },
  {
    id: 'nl',
    label: 'Netherlands: VAT, 21%',
    category: 'Europe',
    description: STANDARD,
    values: { name: 'VAT 21%', rate: 21, is_compound: false, is_active: true },
  },
  {
    id: 'ie',
    label: 'Ireland: VAT, 23%',
    category: 'Europe',
    description: STANDARD,
    values: { name: 'VAT 23%', rate: 23, is_compound: false, is_active: true },
  },
  {
    id: 'in',
    label: 'India: GST, 18%',
    category: 'Asia, Pacific and Americas',
    description:
      'The most common rate. Goods can have a lower or higher one, so check before you use it.',
    values: { name: 'GST 18%', rate: 18, is_compound: false, is_active: true },
  },
  {
    id: 'sg',
    label: 'Singapore: GST, 9%',
    category: 'Asia, Pacific and Americas',
    description: STANDARD,
    values: { name: 'GST 9%', rate: 9, is_compound: false, is_active: true },
  },
  {
    id: 'au',
    label: 'Australia: GST, 10%',
    category: 'Asia, Pacific and Americas',
    description: STANDARD,
    values: { name: 'GST 10%', rate: 10, is_compound: false, is_active: true },
  },
  {
    id: 'jp',
    label: 'Japan: consumption tax, 10%',
    category: 'Asia, Pacific and Americas',
    description: STANDARD,
    values: { name: 'consumption tax 10%', rate: 10, is_compound: false, is_active: true },
  },
  {
    id: 'ca',
    label: 'Canada: GST, 5%',
    category: 'Asia, Pacific and Americas',
    description: 'The federal rate. Provinces add their own, so check yours before you use it.',
    values: { name: 'GST 5%', rate: 5, is_compound: false, is_active: true },
  },
  {
    id: 'us',
    label: 'United States: state sales tax',
    category: 'Asia, Pacific and Americas',
    description: 'Each state and city sets its own. Enter yours.',
    values: { name: 'Sales tax', is_compound: false, is_active: true },
  },
  {
    id: 'on-top',
    label: 'Second tax on top of the first',
    category: 'More than one tax',
    description:
      'Charged on the price with the zone’s other taxes in it, and added to them. Enter the rate.',
    values: { name: 'Second tax', is_compound: true, is_active: true, priority: 10 },
  },
];

/**
 * New zones have no rates and are not the default one: sales use only the default
 * zone, so a new default zone would leave them untaxed until it has a rate.
 */
export const TAX_ZONE_STARTERS: readonly ErpStarterTemplate[] = [
  {
    id: 'eg',
    label: 'Egypt',
    description:
      'A zone without rates. Standard VAT is 14%. Check it, add the rate, then make this your default zone.',
    payload: {
      name: 'Egypt',
      country_code: 'EG',
      is_default: false,
      description: 'Standard VAT is 14%.',
    },
  },
  {
    id: 'sa',
    label: 'Saudi Arabia',
    description:
      'A zone without rates. Standard VAT is 15%. Check it, add the rate, then make this your default zone.',
    payload: {
      name: 'Saudi Arabia',
      country_code: 'SA',
      is_default: false,
      description: 'Standard VAT is 15%.',
    },
  },
  {
    id: 'ae',
    label: 'United Arab Emirates',
    description:
      'A zone without rates. Standard VAT is 5%. Check it, add the rate, then make this your default zone.',
    payload: {
      name: 'United Arab Emirates',
      country_code: 'AE',
      is_default: false,
      description: 'Standard VAT is 5%.',
    },
  },
  {
    id: 'bh',
    label: 'Bahrain',
    description:
      'A zone without rates. Standard VAT is 10%. Check it, add the rate, then make this your default zone.',
    payload: {
      name: 'Bahrain',
      country_code: 'BH',
      is_default: false,
      description: 'Standard VAT is 10%.',
    },
  },
  {
    id: 'om',
    label: 'Oman',
    description:
      'A zone without rates. Standard VAT is 5%. Check it, add the rate, then make this your default zone.',
    payload: {
      name: 'Oman',
      country_code: 'OM',
      is_default: false,
      description: 'Standard VAT is 5%.',
    },
  },
  {
    id: 'jo',
    label: 'Jordan',
    description:
      'A zone without rates. Standard sales tax is 16%. Check it, add the rate, then make this your default zone.',
    payload: {
      name: 'Jordan',
      country_code: 'JO',
      is_default: false,
      description: 'Standard sales tax is 16%.',
    },
  },
  {
    id: 'gb',
    label: 'United Kingdom',
    description:
      'A zone without rates. Standard VAT is 20%. Check it, add the rate, then make this your default zone.',
    payload: {
      name: 'United Kingdom',
      country_code: 'GB',
      is_default: false,
      description: 'Standard VAT is 20%.',
    },
  },
  {
    id: 'de',
    label: 'Germany',
    description:
      'A zone without rates. Standard VAT is 19%. Check it, add the rate, then make this your default zone.',
    payload: {
      name: 'Germany',
      country_code: 'DE',
      is_default: false,
      description: 'Standard VAT is 19%.',
    },
  },
  {
    id: 'fr',
    label: 'France',
    description:
      'A zone without rates. Standard VAT is 20%. Check it, add the rate, then make this your default zone.',
    payload: {
      name: 'France',
      country_code: 'FR',
      is_default: false,
      description: 'Standard VAT is 20%.',
    },
  },
  {
    id: 'sg',
    label: 'Singapore',
    description:
      'A zone without rates. Standard GST is 9%. Check it, add the rate, then make this your default zone.',
    payload: {
      name: 'Singapore',
      country_code: 'SG',
      is_default: false,
      description: 'Standard GST is 9%.',
    },
  },
  {
    id: 'au',
    label: 'Australia',
    description:
      'A zone without rates. Standard GST is 10%. Check it, add the rate, then make this your default zone.',
    payload: {
      name: 'Australia',
      country_code: 'AU',
      is_default: false,
      description: 'Standard GST is 10%.',
    },
  },
  {
    id: 'ca',
    label: 'Canada',
    description:
      'A zone without rates. Federal GST is 5%, and provinces add their own. Check them, add the rate, then make this your default zone.',
    payload: {
      name: 'Canada',
      country_code: 'CA',
      is_default: false,
      description: 'Federal GST is 5%, and provinces add their own.',
    },
  },
];
