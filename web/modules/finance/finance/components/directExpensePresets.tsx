import { DialogTemplateRail, type DialogTemplateItem, type UiTone } from '@linearbits/sdk/ui';

export type DirectExpenseMode = 'paid' | 'petty';

export interface DirectExpensePreset {
  readonly id: string;
  readonly title: string;
  readonly description: string;
  readonly badge: string;
  readonly badgeTone: UiTone;
  readonly category: 'Shop Ops' | 'Logistics' | 'Overhead';
  readonly mode: DirectExpenseMode;
  readonly expenseCategory: string;
  readonly method: string;
  readonly defaultDescription: string;
  readonly keywords: readonly string[];
}

export const DIRECT_EXPENSE_PRESETS: readonly DirectExpensePreset[] = [
  {
    id: 'courier-delivery',
    title: 'Courier & delivery fee',
    description: 'Local order drop-off or supplier parcel courier paid in cash.',
    badge: 'PETTY',
    badgeTone: 'good',
    category: 'Logistics',
    mode: 'petty',
    expenseCategory: 'transport',
    method: 'cash',
    defaultDescription: 'Local courier delivery fee',
    keywords: ['delivery', 'shipping', 'courier', 'transport', 'till'],
  },
  {
    id: 'packaging-bags',
    title: 'Packaging, bags & labels',
    description: 'Retail carrier bags, spice sachets, garment tags, and thermal rolls.',
    badge: 'SUPPLIES',
    badgeTone: 'accent',
    category: 'Shop Ops',
    mode: 'paid',
    expenseCategory: 'supplies',
    method: 'cash',
    defaultDescription: 'Shop packaging bags and label rolls',
    keywords: ['bags', 'packaging', 'sachets', 'labels', 'thermal', 'supplies'],
  },
  {
    id: 'shop-utilities',
    title: 'Electricity, water & internet',
    description: 'Monthly shop utility bill paid via bank transfer or card.',
    badge: 'UTILITIES',
    badgeTone: 'warn',
    category: 'Overhead',
    mode: 'paid',
    expenseCategory: 'utilities',
    method: 'bank_transfer',
    defaultDescription: 'Monthly shop utilities bill',
    keywords: ['electricity', 'water', 'internet', 'utilities', 'bill'],
  },
  {
    id: 'shop-rent',
    title: 'Monthly store rent',
    description: 'Recurring retail store or warehouse lease payment.',
    badge: 'RENT',
    badgeTone: 'warn',
    category: 'Overhead',
    mode: 'paid',
    expenseCategory: 'rent',
    method: 'bank_transfer',
    defaultDescription: 'Monthly store rent payment',
    keywords: ['rent', 'lease', 'store', 'warehouse'],
  },
  {
    id: 'cleaning-maintenance',
    title: 'Cleaning & minor repairs',
    description: 'Store cleaning supplies, lighting, or fixture maintenance.',
    badge: 'MAINT',
    badgeTone: 'muted',
    category: 'Shop Ops',
    mode: 'petty',
    expenseCategory: 'maintenance',
    method: 'cash',
    defaultDescription: 'Store cleaning and minor fixture maintenance',
    keywords: ['cleaning', 'repair', 'maintenance', 'fixtures'],
  },
  {
    id: 'marketing-promo',
    title: 'Storefront promo & ads',
    description: 'Social ads, flyers, or seasonal window display materials.',
    badge: 'PROMO',
    badgeTone: 'accent',
    category: 'Shop Ops',
    mode: 'paid',
    expenseCategory: 'marketing',
    method: 'card',
    defaultDescription: 'Seasonal store promotion and signage',
    keywords: ['marketing', 'ads', 'flyers', 'promo', 'signage'],
  },
];

export function directExpenseRailItems(
  canRecordPaid: boolean,
  canRecordPetty: boolean,
): readonly DialogTemplateItem[] {
  return DIRECT_EXPENSE_PRESETS.filter(
    (p) => (p.mode === 'paid' && canRecordPaid) || (p.mode === 'petty' && canRecordPetty),
  ).map((p) => ({
    id: p.id,
    title: p.title,
    description: p.description,
    badge: p.badge,
    badgeTone: p.badgeTone,
    category: p.category,
    keywords: p.keywords,
  }));
}

export function DirectExpenseTemplateRail({
  items,
  activeId,
  onPick,
}: {
  readonly items: readonly DialogTemplateItem[];
  readonly activeId: string | null;
  readonly onPick: (preset: DirectExpensePreset) => void;
}) {
  return (
    <DialogTemplateRail
      title="Expense templates"
      items={items}
      activeId={activeId}
      searchPlaceholder="Search delivery, rent, supplies…"
      onSelect={(item) => {
        const preset = DIRECT_EXPENSE_PRESETS.find((x) => x.id === item.id);
        if (preset) onPick(preset);
      }}
    />
  );
}
