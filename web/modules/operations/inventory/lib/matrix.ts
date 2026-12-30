import { erpModulePath } from '@erp/erpPaths';
import type { ErpRecord } from '@erp/kit/entity';
import { num, stockHealth, stockMatrix, str, type StockHealth } from '@erp/kit/supplyStock';
import type { LowStockItem, LowStockResponse } from './lowStock';

export interface MatrixRow {
  readonly complete: boolean;
  readonly id: string;
  readonly name: string;
  readonly sku: string;
  readonly unit: string;
  readonly reorderLevel: number;
  /** On hand per warehouse id (variants summed); a warehouse without a level is absent. */
  readonly cells: ReadonlyMap<string, number>;
  readonly total: number;
  readonly health: StockHealth;
  readonly lowItem?: LowStockItem;
}

/** One row per product, in the products' order, with its stock in each warehouse. */
export function buildMatrixRows(
  products: readonly ErpRecord[],
  levels: readonly ErpRecord[],
  covered?: ReadonlySet<string>,
): MatrixRow[] {
  const matrix = stockMatrix(levels);
  return products.map((product) => {
    const id = str(product.id);
    const cells = matrix.get(id) ?? new Map<string, number>();
    const total = [...cells.values()].reduce((sum, q) => sum + q, 0);
    const reorderLevel = num(product['reorder_level']);
    return {
      complete: covered?.has(id) ?? true,
      id,
      name: str(product['name']) || 'Unnamed product',
      sku: str(product['sku']),
      unit: str(product['unit_of_measure']),
      reorderLevel,
      cells,
      total,
      health: stockHealth(total, reorderLevel),
    };
  });
}

/**
 * Rows the server reported low (`getLowStockItems`): low or out whatever the
 * product's own reorder level says, since a variant's level or the company's
 * low-stock level can make a product low.
 */
export function markLow(rows: readonly MatrixRow[]): MatrixRow[] {
  return rows.map((row) => ({ ...row, health: row.total <= 0 ? 'out' : 'low' }));
}

/**
 * Every row as the low stock list has it (`getLowStockItems` by product), with
 * the level it is low by; by its own level where the list was cut short.
 */
export function markListed(
  rows: readonly MatrixRow[],
  list: LowStockResponse | undefined,
): MatrixRow[] {
  const items = list?.items;
  if (!items) return [...rows];
  const low = new Map(items.map((item) => [item.product_id, item]));
  const cut = (list.count ?? 0) > items.length;
  return rows.map((row) => {
    const item = low.get(row.id);
    if (!item && cut) return row;
    return {
      ...row,
      ...(item && { lowItem: item }),
      reorderLevel:
        item && !item.warehouse_id && !item.variant_id ? item.threshold : row.reorderLevel,
      health: row.total <= 0 ? 'out' : item ? 'low' : 'ok',
    };
  });
}

export function movementPath(productId: string, warehouseId: string): string {
  const params = new URLSearchParams({ 'f.product_id': productId, 'f.warehouse_id': warehouseId });
  return `${erpModulePath('inventory', 'movements')}?${params}`;
}

/** Rows whose name or SKU contains the query (case-insensitive). */
export function filterRows<T extends { readonly name: string; readonly sku: string }>(
  rows: readonly T[],
  query: string,
): T[] {
  const needle = query.trim().toLowerCase();
  if (!needle) return [...rows];
  return rows.filter(
    (row) => row.name.toLowerCase().includes(needle) || row.sku.toLowerCase().includes(needle),
  );
}

/** Per-warehouse column totals over the rows shown. */
export function columnTotals(
  rows: readonly MatrixRow[],
  warehouseIds: readonly string[],
): Map<string, number> {
  const totals = new Map<string, number>(warehouseIds.map((id) => [id, 0]));
  for (const row of rows) {
    for (const id of warehouseIds) totals.set(id, (totals.get(id) ?? 0) + (row.cells.get(id) ?? 0));
  }
  return totals;
}
