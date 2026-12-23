import { localDayOf } from './days';
import type { ErpRecord, ErpTone } from './entity';

/**
 * Pure stock helpers shared by the supply screens (inventory, catalog,
 * purchasing): reading ERP rows, the movement ledger's vocabulary, stock
 * health against a reorder level, and per-day flow for charts.
 */

export const num = (value: unknown): number => {
  const n = typeof value === 'number' ? value : Number(value);
  return Number.isFinite(n) ? n : 0;
};

export const str = (value: unknown): string => (typeof value === 'string' ? value.trim() : '');

/** Whether a backend module code is on; an empty or missing set means the bootstrap listed none. */
export function isBackendOn(enabled: ReadonlySet<string> | undefined, code: string): boolean {
  return !enabled || enabled.size === 0 || enabled.has(code);
}

const MOVEMENT_TYPES: Readonly<Record<string, { label: string; tone: ErpTone }>> = {
  goods_receipt: { label: 'Goods receipt', tone: 'good' },
  sale: { label: 'Sale', tone: 'accent' },
  void_reversal: { label: 'Sale voided', tone: 'neutral' },
  return_restock: { label: 'Customer return', tone: 'good' },
  supplier_return: { label: 'Returned to supplier', tone: 'warn' },
  transfer_out: { label: 'Transfer out', tone: 'warn' },
  transfer_in: { label: 'Transfer in', tone: 'good' },
  transfer_rollback: { label: 'Transfer cancelled', tone: 'neutral' },
  adjustment: { label: 'Adjustment', tone: 'warn' },
  assembly_use: { label: 'Used to make items', tone: 'accent' },
  assembly_make: { label: 'Made from parts', tone: 'good' },
  assembly_unmake: { label: 'Making undone', tone: 'neutral' },
  assembly_return: { label: 'Part put back', tone: 'neutral' },
};

export function movementType(type: unknown): { label: string; tone: ErpTone } {
  const key = str(type);
  return (
    MOVEMENT_TYPES[key] ?? {
      label: key ? key.replace(/_/g, ' ').replace(/^\w/, (c) => c.toUpperCase()) : 'Movement',
      tone: 'neutral',
    }
  );
}

export type StockHealth = 'out' | 'low' | 'ok';

/** Out at or below zero; low at or below a positive reorder level. */
export function stockHealth(onHand: number, reorderLevel: number): StockHealth {
  if (onHand <= 0) return 'out';
  if (reorderLevel > 0 && onHand <= reorderLevel) return 'low';
  return 'ok';
}

export const HEALTH_TONE: Readonly<Record<StockHealth, ErpTone>> = {
  out: 'bad',
  low: 'warn',
  ok: 'good',
};

export const HEALTH_LABEL: Readonly<Record<StockHealth, string>> = {
  out: 'Out of stock',
  low: 'Low',
  ok: 'In stock',
};

export interface StockQuantities {
  readonly onHand: number;
  readonly reserved: number;
  readonly available: number;
}

const ZERO: StockQuantities = { onHand: 0, reserved: 0, available: 0 };

function add(a: StockQuantities, row: ErpRecord): StockQuantities {
  return {
    onHand: a.onHand + num(row['quantity_on_hand']),
    reserved: a.reserved + num(row['quantity_reserved']),
    available: a.available + num(row['quantity_available']),
  };
}

/** Stock levels (one per product, variant and warehouse) summed per warehouse. */
export function stockByWarehouse(levels: readonly ErpRecord[]): Map<string, StockQuantities> {
  const out = new Map<string, StockQuantities>();
  for (const row of levels) {
    const warehouse = str(row['warehouse_id']);
    if (!warehouse) continue;
    out.set(warehouse, add(out.get(warehouse) ?? ZERO, row));
  }
  return out;
}

/** On-hand per product, then per warehouse within it (variants summed). */
export function stockMatrix(levels: readonly ErpRecord[]): Map<string, Map<string, number>> {
  const out = new Map<string, Map<string, number>>();
  for (const row of levels) {
    const product = str(row['product_id']);
    const warehouse = str(row['warehouse_id']);
    if (!product || !warehouse) continue;
    let cells = out.get(product);
    if (!cells) out.set(product, (cells = new Map()));
    cells.set(warehouse, (cells.get(warehouse) ?? 0) + num(row['quantity_on_hand']));
  }
  return out;
}

export interface FlowDay {
  readonly day: string;
  /** Units into stock (positive movements). */
  readonly in: number;
  /** Units out of stock, as a positive number. */
  readonly out: number;
  readonly count: number;
}

/** The company calendar day a movement happened on (when moved, else when recorded). */
export function movementDay(movement: ErpRecord): string {
  return localDayOf(str(movement['moved_at'])) ?? localDayOf(str(movement['created_at'])) ?? '';
}

/**
 * Movement quantities per company calendar day: the ledger signs a movement
 * (in positive, out negative). Movements outside `days` are ignored.
 */
export function dailyFlow(movements: readonly ErpRecord[], days: readonly string[]): FlowDay[] {
  const index = new Map(days.map((day, i) => [day, i]));
  const rows = days.map((day) => ({ day, in: 0, out: 0, count: 0 }));
  for (const movement of movements) {
    const i = index.get(movementDay(movement));
    if (i === undefined) continue;
    const row = rows[i]!;
    const quantity = num(movement['quantity']);
    if (quantity >= 0) row.in += quantity;
    else row.out -= quantity;
    row.count += 1;
  }
  return rows;
}

export interface Mover {
  readonly productId: string;
  readonly name: string;
  readonly in: number;
  readonly out: number;
  readonly moves: number;
}

/** Products by units moved out (then in), from a sample of movements. */
export function topMovers(movements: readonly ErpRecord[], limit = 5): Mover[] {
  const byProduct = new Map<string, { name: string; in: number; out: number; moves: number }>();
  for (const movement of movements) {
    const id = str(movement['product_id']);
    if (!id) continue;
    const entry = byProduct.get(id) ?? {
      name: str(movement['product_name']) || 'Unnamed item',
      in: 0,
      out: 0,
      moves: 0,
    };
    const quantity = num(movement['quantity']);
    if (quantity >= 0) entry.in += quantity;
    else entry.out -= quantity;
    entry.moves += 1;
    byProduct.set(id, entry);
  }
  return [...byProduct.entries()]
    .map(([productId, e]) => ({ productId, ...e }))
    .sort((a, b) => b.out - a.out || b.in - a.in || a.name.localeCompare(b.name))
    .slice(0, limit);
}

/** One or two letters for a tile when a record has no picture. */
export function monogram(name: string): string {
  const words = name
    .replace(/[^\p{L}\p{N}\s]/gu, ' ')
    .split(/\s+/)
    .filter(Boolean);
  if (words.length === 0) return '?';
  const first = [...words[0]!][0] ?? '';
  const second = words.length > 1 ? ([...words[1]!][0] ?? '') : ([...words[0]!][1] ?? '');
  return (first + second).toUpperCase();
}

/** Gross margin of a price over its cost, as a percent; null without both. */
export function marginPercent(price: number, cost: number): number | null {
  if (price <= 0 || cost <= 0) return null;
  return ((price - cost) / price) * 100;
}
