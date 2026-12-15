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
    label: 'Sell',
    blurb: 'Win and keep customers — checkout, orders, online store, and loyalty on one record.',
    order: 0,
  },
  {
    key: 'operate',
    label: 'Operate',
    blurb: 'Move product with confidence — inventory, warehousing, and purchasing.',
    order: 1,
  },
  {
    key: 'finance',
    label: 'Finance',
    blurb:
      'Close the books faster — accounting, spend, tax, and the full asset lifecycle in one ledger.',
    order: 2,
  },
  {
    key: 'people',
    label: 'People',
    blurb:
      'Run your workforce — HR and access, payroll, hiring, and scheduling with a full audit trail.',
    order: 3,
  },
  {
    key: 'service',
    label: 'Service',
    blurb:
      'Serve and engage — helpdesk, knowledge, bookings, and events tied to the customer record.',
    order: 4,
  },
  {
    key: 'platform',
    label: 'Platform',
    blurb:
      'Extend the whole system — analytics, workflow automation, and integrations across every module.',
    order: 5,
  },
];

function getCategory(key: string): PublicCategory | undefined {
  return PUBLIC_CATEGORIES.find((c) => c.key === key);
}

export function getCategoryLabel(key: string): string {
  return getCategory(key)?.label ?? key;
}
