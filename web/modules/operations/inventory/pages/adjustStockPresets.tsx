import { DialogTemplateRail, type DialogTemplateItem, type UiTone } from '@linearbits/sdk/ui';

export interface AdjustStockPreset {
  readonly id: string;
  readonly title: string;
  readonly description: string;
  readonly badge: string;
  readonly badgeTone: UiTone;
  readonly category: 'Add Stock' | 'Write-Off' | 'Correction';
  readonly type: string;
  readonly defaultNote: string;
  readonly keywords: readonly string[];
}

export const ADJUST_STOCK_PRESETS: readonly AdjustStockPreset[] = [
  {
    id: 'opening-stock',
    title: 'Opening balance entry',
    description: 'Set initial on-hand quantity and unit cost for a new shelf SKU or variant.',
    badge: 'OPENING',
    badgeTone: 'good',
    category: 'Add Stock',
    type: 'opening',
    defaultNote: 'Initial opening stock balance',
    keywords: ['opening', 'initial', 'balance', 'cost', 'new'],
  },
  {
    id: 'found-surplus',
    title: 'Cycle count surplus found',
    description: 'Add extra units located on the shelf or backroom during a quick spot check.',
    badge: 'ADD',
    badgeTone: 'good',
    category: 'Correction',
    type: 'found',
    defaultNote: 'Surplus units located during shelf check',
    keywords: ['found', 'surplus', 'count', 'add', 'shelf'],
  },
  {
    id: 'damaged-goods',
    title: 'Damaged stock write-off',
    description: 'Remove torn garments, broken jars, or transit-damaged packs from stock.',
    badge: 'DAMAGED',
    badgeTone: 'bad',
    category: 'Write-Off',
    type: 'damaged',
    defaultNote: 'Removed damaged stock from sellable inventory',
    keywords: ['damaged', 'broken', 'torn', 'write-off', 'remove'],
  },
  {
    id: 'expired-spices',
    title: 'Expired / past best-before',
    description: 'Remove expired grocery, spice, or herbal batches from active stock.',
    badge: 'EXPIRED',
    badgeTone: 'bad',
    category: 'Write-Off',
    type: 'expired',
    defaultNote: 'Removed expired batch past best-before date',
    keywords: ['expired', 'batch', 'spices', 'grocery', 'spoilage'],
  },
  {
    id: 'store-display',
    title: 'Store display / sampling',
    description: 'Deduct units pulled for storefront mannequin display or in-store sampling.',
    badge: 'INTERNAL',
    badgeTone: 'warn',
    category: 'Write-Off',
    type: 'internal_use',
    defaultNote: 'Pulled for storefront display / customer sampling',
    keywords: ['sample', 'display', 'internal', 'mannequin'],
  },
  {
    id: 'supplier-return',
    title: 'Return defective lot to supplier',
    description: 'Remove defective or wrong-size stock sent back to the supplier.',
    badge: 'SUPPLIER',
    badgeTone: 'warn',
    category: 'Correction',
    type: 'supplier_return',
    defaultNote: 'Returned defective units to supplier',
    keywords: ['supplier', 'return', 'vendor', 'defective'],
  },
];

export const ADJUST_STOCK_RAIL_ITEMS: readonly DialogTemplateItem[] = ADJUST_STOCK_PRESETS.map(
  (p) => ({
    id: p.id,
    title: p.title,
    description: p.description,
    badge: p.badge,
    badgeTone: p.badgeTone,
    category: p.category,
    keywords: p.keywords,
  }),
);

export function AdjustStockTemplateRail({
  activeId,
  onPick,
}: {
  readonly activeId: string | null;
  readonly onPick: (preset: AdjustStockPreset) => void;
}) {
  return (
    <DialogTemplateRail
      title="Adjustment templates"
      items={ADJUST_STOCK_RAIL_ITEMS}
      activeId={activeId}
      searchPlaceholder="Search opening, damaged, expired…"
      onSelect={(item) => {
        const preset = ADJUST_STOCK_PRESETS.find((x) => x.id === item.id);
        if (preset) onPick(preset);
      }}
    />
  );
}
