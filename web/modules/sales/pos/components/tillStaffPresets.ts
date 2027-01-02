import type { DialogTemplateItem, UiTone } from '@linearbits/sdk/ui';

export interface TillStaffPreset {
  readonly id: string;
  readonly title: string;
  readonly description: string;
  readonly badge: string;
  readonly badgeTone: UiTone;
  readonly category: 'Till Role';
  readonly posRole: string;
  readonly badgePrefix: string;
  readonly keywords: readonly string[];
}

export const TILL_STAFF_PRESETS: readonly TillStaffPreset[] = [
  {
    id: 'front-cashier',
    title: 'Front counter cashier',
    description: 'Standard register checkout, cash/card tenders, and barcode scanning.',
    badge: 'CASHIER',
    badgeTone: 'good',
    category: 'Till Role',
    posRole: 'cashier',
    badgePrefix: 'CSH-',
    keywords: ['cashier', 'checkout', 'till', 'register', 'counter'],
  },
  {
    id: 'shift-supervisor',
    title: 'Shift supervisor',
    description: 'Approves price overrides, returns, voids, and drawer drops on shift.',
    badge: 'SUPERVISOR',
    badgeTone: 'accent',
    category: 'Till Role',
    posRole: 'supervisor',
    badgePrefix: 'SUP-',
    keywords: ['supervisor', 'override', 'void', 'return', 'shift'],
  },
  {
    id: 'store-manager',
    title: 'Store manager',
    description: 'Full register control, force-close tills, blind count review, and refunds.',
    badge: 'MANAGER',
    badgeTone: 'warn',
    category: 'Till Role',
    posRole: 'manager',
    badgePrefix: 'MGR-',
    keywords: ['manager', 'close', 'blind', 'refund', 'approval'],
  },
  {
    id: 'pos-admin',
    title: 'Till administrator',
    description: 'Pairs devices, configures receipt printers, and manages till security.',
    badge: 'ADMIN',
    badgeTone: 'bad',
    category: 'Till Role',
    posRole: 'pos_admin',
    badgePrefix: 'ADM-',
    keywords: ['admin', 'device', 'pair', 'printer', 'config'],
  },
];

export function tillStaffRailItems(allowedRoles: readonly string[]): readonly DialogTemplateItem[] {
  const allowed = new Set(allowedRoles);
  return TILL_STAFF_PRESETS.filter((p) => allowed.has(p.posRole)).map((p) => ({
    id: p.id,
    title: p.title,
    description: p.description,
    badge: p.badge,
    badgeTone: p.badgeTone,
    category: p.category,
    keywords: p.keywords,
  }));
}
