import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { pickRecordLabel, type ErpRecord } from '@erp/kit/entity';

/** The category that holds what this register sells most; not one the shop keeps. */
export const OFTEN_SOLD = 'often';

interface RailItem {
  readonly id: string;
  readonly name: string;
  readonly depth: number;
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
  // Two categories naming each other as parent hang under neither root: they still get a button.
  for (const row of rows) {
    const id = String(row.id ?? '');
    if (id && !seen.has(id)) {
      seen.add(id);
      out.push({ id, name: pickRecordLabel(row).trim(), depth: 0 });
    }
  }
  return out;
}

/** Every category one tap away: a column beside the products, a scrolling row on a narrow screen. */
export function CategoryRail({
  items,
  value,
  oftenSold,
  onChange,
}: {
  readonly items: readonly RailItem[];
  readonly value: string;
  /** Whether this register has sold enough to offer its usual products. */
  readonly oftenSold: boolean;
  readonly onChange: (id: string) => void;
}) {
  const all: readonly RailItem[] = [
    { id: '', name: 'All', depth: 0 },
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
              chromeText.sm,
              focusRing,
              'pos-rail__item touch-manipulation rounded-[var(--radius)] border px-2.5 py-1.5 text-start font-medium transition-[color,background-color,border-color,transform] duration-150 ease-[cubic-bezier(0.23,1,0.32,1)] active:scale-[0.98] motion-reduce:transition-none',
              item.depth > 0 && 'pos-rail__item--child',
              active
                ? 'border-[var(--eh-line)] bg-[var(--eh-soft)] text-[var(--eh-ink)]'
                : 'border-transparent text-ink2 hover:bg-panel2 hover:text-ink',
            )}
          >
            <bdi dir="auto">{item.name}</bdi>
          </button>
        );
      })}
    </div>
  );
}
