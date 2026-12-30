import { formatQuantity } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';

/** A product with a list of parts that a warehouse can make ahead (`listMakeableItems`). */
export interface MakeableItem {
  readonly product_id: string;
  readonly variant_id: string;
  readonly name: string;
  readonly unit_of_measure: string;
  readonly on_hand: number;
  readonly can_make: number;
  readonly limited_by: string;
  readonly problem: string;
}

export interface MakePart {
  readonly product_id: string;
  readonly variant_id: string;
  readonly name: string;
  readonly per_unit: number;
  readonly on_hand: number;
  readonly tracks_serials: boolean;
  readonly tracks_batches: boolean;
  /** Missing when the role hides what products cost. */
  readonly unit_cost?: number | undefined;
}

export interface MakePlan {
  readonly name: string;
  readonly unit_of_measure: string;
  readonly tracks_serials: boolean;
  readonly tracks_batches: boolean;
  readonly can_make: number;
  readonly parts: readonly MakePart[];
}

export interface MadeItemsPart {
  readonly product_id: string;
  readonly variant_id: string;
  readonly name: string;
  readonly quantity: number;
  readonly unit_cost?: number | undefined;
  readonly serial_numbers: readonly string[];
  readonly batches: readonly { readonly batch_number: string; readonly quantity: number }[];
}

export interface MadeItems {
  readonly id: string;
  readonly number: string;
  readonly product_id: string;
  readonly variant_id: string;
  readonly name: string;
  readonly warehouse_id: string;
  readonly warehouse_name: string;
  readonly quantity: number;
  readonly status: 'made' | 'undone';
  readonly unit_cost?: number | undefined;
  readonly total_cost?: number | undefined;
  readonly serial_numbers: readonly string[];
  readonly batch_number: string;
  readonly expiry_date: string;
  readonly notes: string;
  readonly made_at: string;
  readonly undone_at: string | null;
  readonly undo_reason: string;
  readonly parts: readonly MadeItemsPart[];
}

export const MADE_PAGE = 25;

export function listMakeableItems(warehouseId: string, search: string, signal: AbortSignal) {
  return callErpFunction<{ readonly items: readonly MakeableItem[]; readonly more: boolean }>(
    'listMakeableItems',
    { warehouse_id: warehouseId, search },
    signal,
  );
}

/** What one unit takes; the form multiplies it by the quantity as it is typed. */
export function readMakePlan(item: MakeableItem, warehouseId: string, signal: AbortSignal) {
  return callErpFunction<MakePlan>(
    'previewMakeItems',
    {
      product_id: item.product_id,
      variant_id: item.variant_id,
      warehouse_id: warehouseId,
      quantity: 1,
    },
    signal,
  );
}

export function listMadeItems(warehouseId: string, page: number, signal: AbortSignal) {
  return callErpFunction<{ readonly items: readonly MadeItems[]; readonly total: number }>(
    'listMadeItems',
    { warehouse_id: warehouseId, limit: MADE_PAGE, offset: page * MADE_PAGE },
    signal,
  );
}

export const partKey = (part: { readonly product_id: string; readonly variant_id: string }) =>
  `${part.product_id}|${part.variant_id}`;

const round4 = (value: number) => Math.round((value + Number.EPSILON) * 1e4) / 1e4;

export interface PartNeed {
  readonly part: MakePart;
  readonly needed: number;
  readonly short: number;
}

export function partNeeds(plan: MakePlan, quantity: number): PartNeed[] {
  return plan.parts.map((part) => {
    const needed = round4(part.per_unit * quantity);
    return { part, needed, short: Math.max(round4(needed - Math.max(part.on_hand, 0)), 0) };
  });
}

/** What the quantity costs in parts, or null when a cost is hidden. */
export function makeCost(needs: readonly PartNeed[]): number | null {
  let total = 0;
  for (const { part, needed } of needs) {
    if (part.unit_cost === undefined) return null;
    total += needed * part.unit_cost;
  }
  return round4(total);
}

export interface MakeDraft {
  readonly quantity: string;
  readonly serials: readonly string[];
  readonly batch: string;
  /** The chosen serial numbers of each serial-tracked part, by `partKey`. */
  readonly partSerials: Readonly<Record<string, readonly string[]>>;
}

export interface MakeProblem {
  readonly message: string;
  readonly field?: 'quantity' | 'serials' | 'batch';
}

/** Why the draft cannot be made yet, or null. The server checks it again. */
export function makeProblem(plan: MakePlan, draft: MakeDraft): MakeProblem | null {
  const quantity = Number(draft.quantity);
  if (!draft.quantity.trim() || !Number.isFinite(quantity) || quantity <= 0)
    return { message: 'Enter how many to make.', field: 'quantity' };
  if (round4(quantity) !== quantity)
    return { message: 'Use at most four decimal places.', field: 'quantity' };
  const needs = partNeeds(plan, quantity);
  const missing = needs.find((need) => need.short > 0);
  if (missing)
    return {
      message: `Not enough ${missing.part.name}: ${formatQuantity(missing.short)} more needed.`,
      field: 'quantity',
    };
  if (quantity > plan.can_make)
    return { message: `The current limit is ${formatQuantity(plan.can_make)}.`, field: 'quantity' };
  if (plan.tracks_serials) {
    if (new Set(draft.serials).size !== draft.serials.length)
      return { message: 'A serial number is listed twice.', field: 'serials' };
    if (draft.serials.length !== quantity)
      return {
        message: `Enter ${formatQuantity(quantity)} serial numbers, one for each finished unit.`,
        field: 'serials',
      };
  }
  if (plan.tracks_batches && !draft.batch.trim())
    return { message: 'Name the batch of the finished units.', field: 'batch' };
  for (const { part, needed } of needs) {
    const chosen = draft.partSerials[partKey(part)]?.length ?? 0;
    if (part.tracks_serials && chosen !== needed)
      return {
        message: `Choose ${formatQuantity(needed)} serial numbers of ${part.name} (${formatQuantity(chosen)} chosen).`,
      };
  }
  return null;
}

/** "H1 (3), H2 (1)", or the serial numbers a part gave. */
export function takenFrom(part: MadeItemsPart): string {
  if (part.serial_numbers.length > 0) return part.serial_numbers.join(', ');
  return part.batches.map((b) => `${b.batch_number} (${formatQuantity(b.quantity)})`).join(', ');
}
