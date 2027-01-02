import { FlameIcon, StarIcon } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { pickRecordLabel, type ErpRecord } from '@erp/kit/entity';

/** The category that holds what this register sells most; not one the shop keeps. */
export const OFTEN_SOLD = 'often';
/** The category that holds cashier-pinned favorite items persisted on PosTerminalConfig. */
export const PINNED_FAVORITES = 'pinned';

interface RailItem {
  readonly id: string;
  readonly name: string;
  readonly depth: number;
  readonly badge?: number | undefined;
}

/** Categories in name order, each one's children right after it. */
export function railItems(rows: readonly ErpRecord[]): readonly RailItem[] {
  const ids = new Set(rows.map((row) => String(row.id ?? '')));
  const children = new Map<string, ErpRecord[]>();
  for (const row of rows) {
    const parent = typeof row['parent_id'] === 'string' ? row['parent_id'] : '';
    const under = parent !== row.id && ids.has(parent) ? parent : '';
    children.set(under, [...(children.get(under) ?? []), row]);
  }
  const out: RailItem[] = [];
  const seen = new Set<string>();
  const walk = (under: string, depth: number) => {
    for (const row of children.get(under) ?? []) {
      const id = String(row.id ?? '');
      if (!id || seen.has(id)) continue;
      seen.add(id);
      out.push({ id, name: pickRecordLabel(row).trim(), depth });
      walk(id, depth + 1);
    }
  };
  walk('', 0);
  for (const row of rows) {
    const id = String(row.id ?? '');
    if (id && !seen.has(id)) {
      seen.add(id);
      out.push({ id, name: pickRecordLabel(row).trim(), depth: 0 });
    }
  }
  return out;
}

/** Every category one tap away: compact column beside the products, scrolling row on narrow screens. */
export function CategoryRail({
  items,
  value,
  oftenSold,
  pinnedCount = 0,
  onChange,
}: {
  readonly items: readonly RailItem[];
  readonly value: string;
  readonly oftenSold: boolean;
  readonly pinnedCount?: number | undefined;
  readonly onChange: (id: string) => void;
}) {
  const all: readonly RailItem[] = [
    { id: '', name: 'All', depth: 0 },
    ...(pinnedCount > 0 || value === PINNED_FAVORITES
      ? [{ id: PINNED_FAVORITES, name: 'Pinned', depth: 0, badge: pinnedCount }]
      : []),
    ...(oftenSold || value === OFTEN_SOLD
      ? [{ id: OFTEN_SOLD, name: 'Often sold', depth: 0 }]
      : []),
    ...items,
  ];
  return (
    <div role="group" aria-label="Categories" className="pos-rail">
      {all.map((item) => {
        const active = item.id === value;
        return (
          <button
            tabIndex={0}
            key={item.id || 'all'}
            type="button"
            aria-pressed={active}
            onClick={() => onChange(item.id)}
            className={cn(
              chromeText.xs,
              focusRing,
              'pos-rail__item flex touch-manipulation items-center gap-1.5 rounded-[var(--radius)] border px-2 py-1 text-start font-medium transition-[color,background-color,border-color,transform] duration-150 ease-[cubic-bezier(0.23,1,0.32,1)] active:scale-[0.98] motion-reduce:transition-none',
              item.depth > 0 && 'pos-rail__item--child',
              active
                ? 'border-[var(--eh-line)] bg-[var(--eh-soft)] text-[var(--eh-ink)]'
                : 'border-transparent text-ink2 hover:bg-panel2 hover:text-ink',
            )}
          >
            {item.id === PINNED_FAVORITES && (
              <StarIcon aria-hidden="true" className="size-3 shrink-0 fill-current text-warn" />
            )}
            {item.id === OFTEN_SOLD && (
              <FlameIcon aria-hidden="true" className="size-3 shrink-0 text-[var(--eh-ink)]" />
            )}
            <bdi dir="auto" className="min-w-0 flex-1 truncate">
              {item.name}
            </bdi>
            {item.badge !== undefined && item.badge > 0 && (
              <span className="shrink-0 rounded-full bg-panel2 px-1.5 text-xs tabular-nums text-ink3">
                {item.badge}
              </span>
            )}
          </button>
        );
      })}
    </div>
  );
}
