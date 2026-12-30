import { str } from '@erp/kit/supplyStock';

/**
 * The reorder plan (`getReorderPlan`): what one warehouse can spare for
 * another, then what to buy from each item's usual supplier. Each supplier's
 * lines for one warehouse become one draft order (`draftReorderOrders`).
 */

export interface PlannedTransfer {
  readonly from_warehouse_id: string;
  readonly to_warehouse_id: string;
  readonly product_id: string;
  readonly product_variant_id?: string;
  readonly name: string;
  readonly variant_name?: string;
  readonly sku?: string;
  /** What the receiving warehouse holds and its level. */
  readonly on_hand: number;
  readonly threshold: number;
  readonly spare: number;
  readonly quantity: number;
}

export interface PlannedPurchase {
  readonly product_id: string;
  readonly product_variant_id?: string;
  readonly name: string;
  readonly variant_name?: string;
  readonly sku?: string;
  /** The warehouse that is low by its own level; none when the whole company is. */
  readonly warehouse_id?: string;
  readonly supplier_id?: string;
  readonly on_hand: number;
  readonly threshold: number;
  readonly on_order: number;
  /** 0 when what is on order is enough. */
  readonly quantity: number;
  /** How pressing the company's own reorder rule says it is. */
  readonly priority?: string;
  readonly unit_cost: number;
  readonly listed: boolean;
  readonly cost_hidden?: boolean;
  readonly lead_time_days?: number;
  readonly unit_of_measure?: string;
  readonly units_per_pack?: number;
  readonly pack_quantity?: number;
  readonly pack_price?: number;
}

export interface ReorderPlan {
  readonly transfers: readonly PlannedTransfer[];
  readonly purchases: readonly PlannedPurchase[];
}

export interface Suggestion {
  /** `warehouse|product|variant`. */
  readonly key: string;
  readonly productId: string;
  readonly variantId: string;
  readonly warehouseId: string;
  readonly supplierId: string;
  readonly name: string;
  readonly variantName: string;
  readonly sku: string;
  readonly onHand: number;
  readonly threshold: number;
  readonly onOrder: number;
  /** How many to order: packs when `pack` is set, else units. 0 when covered. */
  readonly quantity: number;
  /** How pressing the company's own reorder rule says it is; blank without one. */
  readonly priority?: string;
  /** For one pack when `pack` is set, else for one unit; null when it is not for the viewer to see. */
  readonly unitCost: number | null;
  /** The supplier's own price, not the product's cost. */
  readonly listed: boolean;
  readonly leadTimeDays?: number | undefined;
  readonly pack: { readonly unit: string; readonly size: number } | null;
}

export const itemLabel = (item: { readonly name: string; readonly variant_name?: string }) =>
  item.variant_name ? `${item.name} · ${item.variant_name}` : item.name;

export const suggestionLabel = (s: Suggestion) =>
  s.variantName ? `${s.name} · ${s.variantName}` : s.name;

export function toSuggestion(p: PlannedPurchase): Suggestion {
  const packed = Boolean(p.unit_of_measure && p.units_per_pack && p.pack_quantity);
  return {
    key: [str(p.warehouse_id), p.product_id, str(p.product_variant_id)].join('|'),
    productId: p.product_id,
    variantId: str(p.product_variant_id),
    warehouseId: str(p.warehouse_id),
    supplierId: str(p.supplier_id),
    name: p.name || 'Unnamed item',
    variantName: str(p.variant_name),
    sku: str(p.sku),
    onHand: p.on_hand,
    threshold: p.threshold,
    onOrder: p.on_order,
    quantity: packed ? (p.pack_quantity ?? 0) : p.quantity,
    priority: str(p.priority),
    unitCost: p.cost_hidden ? null : packed ? (p.pack_price ?? 0) : p.unit_cost,
    listed: p.listed,
    leadTimeDays: p.lead_time_days,
    pack: packed ? { unit: str(p.unit_of_measure), size: p.units_per_pack ?? 1 } : null,
  };
}

/** Items the plan calls low: to buy, already coming, or only to be moved. */
export function lowItems(plan: ReorderPlan): number {
  return new Set(
    [...plan.transfers, ...plan.purchases].map(
      (row) => `${row.product_id}|${str(row.product_variant_id)}`,
    ),
  ).size;
}

/** What is on order brings enough of it: nothing to order now. */
export function isCovered(suggestion: Suggestion): boolean {
  return suggestion.onOrder > 0 && suggestion.quantity === 0;
}

export interface SupplierGroup {
  /** `supplier|warehouse`, each empty when there is none. */
  readonly key: string;
  readonly supplierId: string;
  readonly warehouseId: string;
  readonly suggestions: readonly Suggestion[];
}

export const groupKey = (supplierId: string, warehouseId: string) => `${supplierId}|${warehouseId}`;

/**
 * One group for each order to draft: a supplier's lines for one warehouse.
 * Those without a usual supplier come last; within a group, urgent ones and then
 * the most short first.
 */
export function groupBySupplier(suggestions: readonly Suggestion[]): SupplierGroup[] {
  const map = new Map<string, Suggestion[]>();
  for (const s of suggestions) {
    const key = groupKey(s.supplierId, s.warehouseId);
    map.set(key, [...(map.get(key) ?? []), s]);
  }
  return [...map.entries()]
    .map(([key, list]) => ({
      key,
      supplierId: list[0]?.supplierId ?? '',
      warehouseId: list[0]?.warehouseId ?? '',
      suggestions: list.toSorted(
        (a, b) =>
          Number(b.priority === 'urgent') - Number(a.priority === 'urgent') ||
          b.threshold - b.onHand - (a.threshold - a.onHand) ||
          a.name.localeCompare(b.name),
      ),
    }))
    .toSorted((a, b) => {
      if (!a.supplierId !== !b.supplierId) return a.supplierId ? -1 : 1;
      return b.suggestions.length - a.suggestions.length;
    });
}

/**
 * The groups to show and the rows of each: every row, or only those still to
 * order when covered items are hidden. A group left with no rows is dropped.
 */
export function visibleGroups(
  groups: readonly SupplierGroup[],
  showCovered: boolean,
): { readonly group: SupplierGroup; readonly rows: readonly Suggestion[] }[] {
  return groups
    .map((group) => ({
      group,
      rows: showCovered ? group.suggestions : group.suggestions.filter((s) => !isCovered(s)),
    }))
    .filter(({ rows }) => rows.length > 0);
}

/** A line of `draftReorderOrders`; without a price the server puts the usual one. */
export interface DraftLine {
  readonly product_id: string;
  readonly product_variant_id?: string;
  readonly warehouse_id?: string;
  readonly supplier_id: string;
  readonly description: string;
  readonly quantity?: number;
  readonly unit_price?: number;
  readonly unit_of_measure?: string;
  readonly pack_quantity?: number;
  readonly pack_price?: number;
}

/** What was typed over the suggestions, and what was unticked. */
export interface ReorderEdits {
  readonly unpicked: ReadonlySet<string>;
  readonly quantities: Readonly<Record<string, string>>;
  readonly costs: Readonly<Record<string, string>>;
}

export const isPicked = (s: Suggestion, edits: ReorderEdits) =>
  s.quantity > 0 && !edits.unpicked.has(s.key);

/** Incoming quantities are in stock units, while the order may be in packs. */
export function projectedStock(s: Suggestion, edits: ReorderEdits): number | null {
  const incoming = s.onHand + s.onOrder;
  if (!isPicked(s, edits)) return incoming;
  const quantity = edits.quantities[s.key] ?? String(s.quantity);
  const units = Number(quantity) * (s.pack?.size ?? 1);
  return quantity.trim() && Number.isFinite(units) && units >= 0 ? incoming + units : null;
}

/** The order lines of the ticked suggestions with a quantity above zero. */
export function draftLines(
  suggestions: readonly Suggestion[],
  edits: ReorderEdits,
  supplierId: string,
): { readonly lines: readonly DraftLine[]; readonly error?: string } {
  const lines: DraftLine[] = [];
  for (const s of suggestions) {
    if (!isPicked(s, edits)) continue;
    const typed = edits.quantities[s.key];
    const quantity = typed === undefined ? s.quantity : Number(typed);
    if (typed?.trim() === '' || !Number.isFinite(quantity) || quantity < 0)
      return { lines: [], error: `Enter a quantity of zero or more for ${suggestionLabel(s)}.` };
    if (quantity === 0) continue;
    if (!Number.isFinite(quantity * (s.pack?.size ?? 1)))
      return { lines: [], error: `Enter a smaller quantity for ${suggestionLabel(s)}.` };
    const typedCost = edits.costs[s.key]?.trim();
    // A cost the viewer does not see is left to the server unless they name one.
    const cost = typedCost === undefined ? s.unitCost : typedCost ? Number(typedCost) : null;
    if (
      cost === null ? s.unitCost !== null && typedCost === '' : !Number.isFinite(cost) || cost < 0
    )
      return { lines: [], error: `Enter a cost of zero or more for ${suggestionLabel(s)}.` };
    lines.push({
      product_id: s.productId,
      ...(s.variantId ? { product_variant_id: s.variantId } : {}),
      ...(s.warehouseId ? { warehouse_id: s.warehouseId } : {}),
      supplier_id: supplierId,
      description: suggestionLabel(s),
      ...(s.pack
        ? {
            unit_of_measure: s.pack.unit,
            pack_quantity: quantity,
            ...(cost === null ? {} : { pack_price: cost }),
          }
        : { quantity, ...(cost === null ? {} : { unit_price: cost }) }),
    });
  }
  return { lines };
}

/** What the lines cost, summed; lines whose cost is not known count as nothing. */
export function linesTotal(lines: readonly DraftLine[]): number {
  return lines.reduce(
    (sum, line) =>
      sum + (line.pack_quantity ?? line.quantity ?? 0) * (line.pack_price ?? line.unit_price ?? 0),
    0,
  );
}

/**
 * Whether the viewer has changed a line still to be drafted: its quantity or
 * cost edited away from the suggestion, or a suggested line unticked. Lines of
 * the groups in `drafted` are done.
 */
export function hasEdits(
  suggestions: readonly Suggestion[],
  edits: ReorderEdits,
  drafted: ReadonlySet<string>,
): boolean {
  return suggestions.some((s) => {
    if (drafted.has(groupKey(s.supplierId, s.warehouseId))) return false;
    const quantity = edits.quantities[s.key];
    const cost = edits.costs[s.key];
    return (
      (s.quantity > 0 && edits.unpicked.has(s.key)) ||
      (quantity !== undefined && quantity !== String(s.quantity)) ||
      (cost !== undefined && cost !== String(s.unitCost ?? ''))
    );
  });
}

export interface TransferGroup {
  readonly key: string;
  readonly from: string;
  readonly to: string;
  readonly items: readonly PlannedTransfer[];
}

/** One group for each transfer to make: what one warehouse sends another. */
export function groupTransfers(transfers: readonly PlannedTransfer[]): TransferGroup[] {
  const map = new Map<string, PlannedTransfer[]>();
  for (const t of transfers) {
    const key = `${t.from_warehouse_id}|${t.to_warehouse_id}`;
    map.set(key, [...(map.get(key) ?? []), t]);
  }
  return [...map.entries()].map(([key, items]) => ({
    key,
    from: items[0]?.from_warehouse_id ?? '',
    to: items[0]?.to_warehouse_id ?? '',
    items,
  }));
}
