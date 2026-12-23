import type { ErpRecord } from '@erp/kit/entity';
import { str } from '@erp/kit/supplyStock';

/** One warehouse's row of the levels form, as typed; blank follows the product's own level. */
export type LevelDraft = Readonly<Record<'reorder' | 'max' | 'bin', string>>;

const EMPTY: LevelDraft = { reorder: '', max: '', bin: '' };

const figure = (value: unknown) =>
  value === null || value === undefined || value === '' ? '' : String(Number(value));

/** The saved levels of one variant (`''` for the product itself), by warehouse. */
export function levelDrafts(
  rows: readonly ErpRecord[],
  variantId: string,
): ReadonlyMap<string, LevelDraft> {
  return new Map(
    rows
      .filter((row) => str(row['product_variant_id']) === variantId)
      .map((row) => [
        str(row['warehouse_id']),
        {
          reorder: figure(row['reorder_level']),
          max: figure(row['max_stock_level']),
          bin: str(row['bin_location']),
        },
      ]),
  );
}

export const levelOf = (drafts: ReadonlyMap<string, LevelDraft>, warehouseId: string) =>
  drafts.get(warehouseId) ?? EMPTY;

const same = (a: LevelDraft, b: LevelDraft) =>
  a.reorder.trim() === b.reorder.trim() &&
  a.max.trim() === b.max.trim() &&
  a.bin.trim() === b.bin.trim();

interface LevelValue {
  readonly warehouse_id: string;
  readonly reorder_level?: number;
  readonly max_stock_level?: number;
  readonly bin_location?: string;
}

/** What `saveWarehouseLevels` is sent: the warehouses changed, or what is wrong with one. */
export function changedLevels(
  warehouses: readonly { readonly id: string; readonly name: string }[],
  saved: ReadonlyMap<string, LevelDraft>,
  typed: ReadonlyMap<string, LevelDraft>,
): { readonly levels: readonly LevelValue[] } | { readonly error: string } {
  const levels: LevelValue[] = [];
  for (const { id, name } of warehouses) {
    const draft = levelOf(typed, id);
    if (same(draft, levelOf(saved, id))) continue;
    const reorder = draft.reorder.trim() ? Number(draft.reorder) : undefined;
    const max = draft.max.trim() ? Number(draft.max) : undefined;
    for (const [value, label] of [
      [reorder, 'reorder level'],
      [max, 'maximum'],
    ] as const) {
      if (value !== undefined && (!Number.isFinite(value) || value < 0))
        return { error: `${name}: the ${label} must be zero or more.` };
    }
    if (max !== undefined && max < (reorder ?? 0))
      return { error: `${name}: the maximum must be at least the reorder level.` };
    levels.push({
      warehouse_id: id,
      ...(reorder === undefined ? {} : { reorder_level: reorder }),
      ...(max === undefined ? {} : { max_stock_level: max }),
      ...(draft.bin.trim() ? { bin_location: draft.bin.trim() } : {}),
    });
  }
  return { levels };
}
