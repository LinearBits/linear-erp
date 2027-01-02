import type { DialogTemplateItem, UiTone } from '@linearbits/sdk/ui';

export interface InviteRolePreset {
  readonly id: string;
  readonly title: string;
  readonly description: string;
  readonly badge: string;
  readonly badgeTone: UiTone;
  readonly category: 'Leadership' | 'Frontline' | 'Operations';
  /** Built-in role key matching `useRoleChoices` (`type:<role_type>`). */
  readonly roleKey: string;
  readonly position: string;
  readonly department: string;
  /** Optional POS terminal role (`''` means no till access). */
  readonly posRole?: string | undefined;
  readonly keywords: readonly string[];
}

export const POS_CAPABLE_ROLE_TYPES = new Set([
  'cashier',
  'supervisor',
  'manager',
  'company_admin',
  'tenant_admin',
]);

/** Role starter templates shown in the Invite/Add Person dialog side-column. */
export const INVITE_ROLE_PRESETS: readonly InviteRolePreset[] = [
  {
    id: 'company-admin',
    title: 'Company Admin',
    description: 'Full access to users, roles, catalog, inventory, POS, and company settings.',
    badge: 'ADMIN',
    badgeTone: 'warn',
    category: 'Leadership',
    roleKey: 'type:company_admin',
    position: 'Company Administrator',
    department: 'Management',
    posRole: 'manager',
    keywords: ['admin', 'owner', 'settings', 'roles', 'permissions'],
  },
  {
    id: 'store-manager',
    title: 'Store Manager',
    description: 'Runs daily shop operations, till approvals, inventory, and staff shifts.',
    badge: 'MANAGER',
    badgeTone: 'accent',
    category: 'Leadership',
    roleKey: 'type:manager',
    position: 'Store Manager',
    department: 'Store Operations',
    posRole: 'manager',
    keywords: ['manager', 'branch', 'shop', 'approve', 'operations'],
  },
  {
    id: 'pos-cashier',
    title: 'POS Cashier',
    description: 'Rings up sales at the till, handles customer checkout, and views own shifts.',
    badge: 'POS',
    badgeTone: 'good',
    category: 'Frontline',
    roleKey: 'type:cashier',
    position: 'POS Cashier',
    department: 'Sales & POS',
    posRole: 'cashier',
    keywords: ['cashier', 'till', 'register', 'pos', 'pin', 'checkout'],
  },
  {
    id: 'shift-supervisor',
    title: 'Shift Supervisor',
    description: 'Oversees open tills, returns, voids, and cashier shift handovers.',
    badge: 'TILL LEAD',
    badgeTone: 'accent',
    category: 'Frontline',
    roleKey: 'type:supervisor',
    position: 'Shift Supervisor',
    department: 'Sales & POS',
    posRole: 'supervisor',
    keywords: ['supervisor', 'lead', 'returns', 'void', 'shift'],
  },
  {
    id: 'sales-rep',
    title: 'Sales Representative',
    description: 'Manages customers, quotations, sales orders, and product catalog lookups.',
    badge: 'SALES',
    badgeTone: 'good',
    category: 'Frontline',
    roleKey: 'type:sales_rep',
    position: 'Sales Representative',
    department: 'Sales',
    posRole: '',
    keywords: ['sales', 'orders', 'customers', 'quotes'],
  },
  {
    id: 'inventory-manager',
    title: 'Inventory Manager',
    description: 'Controls stock levels, receiving, transfers, counts, and supplier orders.',
    badge: 'STOCK',
    badgeTone: 'accent',
    category: 'Operations',
    roleKey: 'type:inventory_manager',
    position: 'Inventory Manager',
    department: 'Inventory',
    posRole: '',
    keywords: ['inventory', 'warehouse', 'stock', 'receiving', 'purchasing'],
  },
  {
    id: 'accountant',
    title: 'Accountant',
    description: 'Books journals, invoices, tax filings, bank reconciliation, and reports.',
    badge: 'FINANCE',
    badgeTone: 'warn',
    category: 'Operations',
    roleKey: 'type:accountant',
    position: 'Accountant',
    department: 'Finance',
    posRole: '',
    keywords: ['accountant', 'finance', 'ledger', 'invoices', 'tax'],
  },
  {
    id: 'standard-employee',
    title: 'Standard Employee',
    description: 'HR self-service access for clock-in, shifts, leave requests, and payslips.',
    badge: 'STAFF',
    badgeTone: 'muted',
    category: 'Operations',
    roleKey: 'type:employee',
    position: 'Team Member',
    department: 'Operations',
    posRole: '',
    keywords: ['employee', 'staff', 'hr', 'self-service', 'payslips', 'leave'],
  },
];

export function toInviteTemplateRailItems(
  presets: readonly InviteRolePreset[],
): readonly DialogTemplateItem[] {
  return presets.map((p) => ({
    id: p.id,
    title: p.title,
    description: p.description,
    badge: p.badge,
    badgeTone: p.badgeTone,
    category: p.category,
    meta: `${p.position} · ${p.department}`,
    keywords: p.keywords,
  }));
}

const UPPER = 'ABCDEFGHJKLMNPQRSTUVWXYZ';
const LOWER = 'abcdefghijkmnopqrstuvwxyz';
const DIGITS = '23456789';
const SYMBOLS = '!@#$%&*';
const ALL_CHARS = UPPER + LOWER + DIGITS + SYMBOLS;

function randomIndex(max: number): number {
  const arr = new Uint32Array(1);
  if (typeof globalThis.crypto?.getRandomValues === 'function') {
    globalThis.crypto.getRandomValues(arr);
    return (arr[0] ?? 0) % max;
  }
  return Math.floor(Math.random() * max);
}

/** Generates a 14-character password meeting all uppercase/lowercase/digit/symbol checks. */
export function generateStrongPassword(): string {
  const chars = [
    UPPER[randomIndex(UPPER.length)] ?? 'A',
    LOWER[randomIndex(LOWER.length)] ?? 'a',
    DIGITS[randomIndex(DIGITS.length)] ?? '7',
    SYMBOLS[randomIndex(SYMBOLS.length)] ?? '!',
  ];
  while (chars.length < 14) {
    chars.push(ALL_CHARS[randomIndex(ALL_CHARS.length)] ?? 'x');
  }
  for (let i = chars.length - 1; i > 0; i--) {
    const j = randomIndex(i + 1);
    const tmp = chars[i]!;
    chars[i] = chars[j]!;
    chars[j] = tmp;
  }
  return chars.join('');
}
