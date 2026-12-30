import { missingStandardItems, type ChecklistItem } from '../../lib/people';

export interface OnboardingPack {
  readonly id: string;
  readonly label: string;
  readonly steps: readonly string[];
}

export const ROLE_ONBOARDING_PACKS: readonly OnboardingPack[] = [
  {
    id: 'standard',
    label: 'Standard',
    steps: [],
  },
  {
    id: 'cashier',
    label: 'POS cashier',
    steps: [
      'Issue employee badge & set till PIN',
      'Practice opening float, sale, return & safe drop',
      'Review discount & refund approval limits',
      'Test receipt printer & offline queue sync',
    ],
  },
  {
    id: 'warehouse',
    label: 'Warehouse',
    steps: [
      'Grant primary warehouse & stock access',
      'Walk through purchase order receiving & batch expiry',
      'Practice barcode scanning & cycle stock count',
      'Complete warehouse safety & PPE briefing',
    ],
  },
  {
    id: 'manager',
    label: 'Manager',
    steps: [
      'Assign supervisor/manager role & approval limits',
      'Configure manager override PIN',
      'Walk through approval inbox, leave & timesheet reviews',
      'Review end-of-day till & financial reports',
    ],
  },
  {
    id: 'finance',
    label: 'Finance',
    steps: [
      'Grant accounting role & review chart of accounts',
      'Walk through customer invoices, supplier bills & settlements',
      'Review tax zones, fiscal period locks & journal approvals',
    ],
  },
];

export function normalizeTitle(text: string): string {
  return text.trim().replace(/\s+/g, ' ').toLowerCase();
}

export function missingPackItems(
  packId: string,
  existing: readonly ChecklistItem[],
): readonly string[] {
  if (packId === 'standard') return missingStandardItems(existing);
  const pack = ROLE_ONBOARDING_PACKS.find((p) => p.id === packId);
  if (!pack) return [];
  const present = new Set(existing.map((i) => normalizeTitle(i.title)));
  return pack.steps.filter((step) => !present.has(normalizeTitle(step)));
}
