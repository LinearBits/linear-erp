/** Product categories that group the Linear ERP app suite and feature catalog. */
export type PublicCategoryKey = 'sell' | 'operate' | 'finance' | 'people' | 'service' | 'platform';

export interface PublicCategory {
  key: PublicCategoryKey;
  label: string;
  blurb: string;
  order: number;
}

export const PUBLIC_CATEGORIES: PublicCategory[] = [
  {
    key: 'sell',
    label: 'Sales',
    blurb: 'Take payments, manage orders, and reward returning customers.',
    order: 0,
  },
  {
    key: 'operate',
    label: 'Operations',
    blurb: 'Track stock, transfer goods between warehouses, and place purchase orders.',
    order: 1,
  },
  {
    key: 'finance',
    label: 'Finance',
    blurb: 'Record transactions, manage taxes and fixed assets, and close the books.',
    order: 2,
  },
  {
    key: 'people',
    label: 'People',
    blurb: 'Manage employee records, payroll, recruitment, and shift schedules.',
    order: 3,
  },
  {
    key: 'service',
    label: 'Customer service',
    blurb: 'Resolve support requests, share articles, and manage bookings and events.',
    order: 4,
  },
  {
    key: 'platform',
    label: 'Platform',
    blurb: 'Build reports, automate approvals, and connect other systems.',
    order: 5,
  },
];

function getCategory(key: string): PublicCategory | undefined {
  return PUBLIC_CATEGORIES.find((c) => c.key === key);
}

const CATEGORY_ICON_TINT: Record<PublicCategoryKey, string> = {
  sell: 'lb-tint-icon--amber',
  operate: 'lb-tint-icon--sky',
  finance: 'lb-tint-icon--emerald',
  people: 'lb-tint-icon--violet',
  service: 'lb-tint-icon--coral',
  platform: 'lb-tint-icon--emerald',
};

export function getCategoryIconTint(key: PublicCategoryKey): string {
  return CATEGORY_ICON_TINT[key];
}

export function getCategoryLabel(key: string): string {
  return getCategory(key)?.label ?? key;
}
