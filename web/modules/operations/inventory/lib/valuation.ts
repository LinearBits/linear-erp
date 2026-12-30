import { num, str } from '@erp/kit/supplyStock';
import { matchTerms } from '@erp/kit/termSearch';

/** One stock level valued at its unit cost (`getInventoryValuation`). */
export interface ValuationRow {
  readonly productId: string;
  readonly productName: string;
  readonly warehouseId: string;
  readonly warehouseName: string;
  readonly quantity: number;
  readonly unitCost: number;
  readonly value: number;
  readonly status: 'valued' | 'no_cost' | 'negative';
  /** Stock still held by a deleted product. */
  readonly deleted: boolean;
  readonly missingCost?: boolean;
}

export interface ValuationReport {
  readonly rows: readonly ValuationRow[];
  readonly total: number;
  readonly method: string;
  readonly incomplete: boolean;
}

const METHOD_LABELS: Readonly<Record<string, string>> = {
  fifo: 'First in, first out',
  lifo: 'Last in, first out',
  weighted_average: 'Moving average cost',
  product_cost: 'Product cost price',
};

export function valuationMethodLabel(method: string): string {
  return METHOD_LABELS[method] ?? (method ? method.replace(/_/g, ' ') : 'Moving average cost');
}

/**
 * The server's report, read defensively: a row sold below zero is flagged and
 * keeps the (negative) value the server gives it, the cost its sales already
 * took out of the inventory account, so the total agrees with the ledger; a
 * quantity without a cost is flagged rather than shown as worth nothing.
 */
export function normalizeValuation(raw: unknown): ValuationReport {
  const body = (raw && typeof raw === 'object' ? raw : {}) as Record<string, unknown>;
  const list = Array.isArray(body['rows']) ? (body['rows'] as Record<string, unknown>[]) : [];
  const rows = list.map((row): ValuationRow => {
    const quantity = num(row['quantity']);
    const unitCost = num(row['unit_cost']);
    const negative = row['negative_stock'] === true || quantity < 0;
    const missingCost =
      typeof row['cost_unknown'] === 'boolean'
        ? row['cost_unknown']
        : quantity !== 0 && unitCost === 0;
    return {
      productId: str(row['product_id']),
      productName: str(row['product_name']) || 'Product unavailable',
      warehouseId: str(row['warehouse_id']),
      warehouseName: str(row['warehouse_name']) || 'No warehouse',
      quantity,
      unitCost,
      // A negative line at zero cost comes back as -0 ("-EGP 0.00").
      value: num(row['total_value']) || 0,
      status: negative ? 'negative' : missingCost ? 'no_cost' : 'valued',
      missingCost,
      deleted: row['product_deleted'] === true,
    };
  });
  return {
    rows,
    total: num(body['total_value']),
    method: str(body['valuation_method']),
    incomplete: body['incomplete'] === true,
  };
}

/** One inventory account's ledger balance beside the stock carried in it. */
export interface AccountComparison {
  readonly id: string;
  readonly name: string;
  readonly stock: number;
  readonly ledger: number;
  readonly difference: number;
}

/** What stock was worth when a day ended (`getStockValueAsOf`). */
export interface ClosingValuation extends ValuationReport {
  readonly closing: {
    readonly asOf: string;
    /** Worked back from `valuedAt` instead of recorded when the day ended. */
    readonly estimated: boolean;
    readonly valuedAt: string;
    readonly inTransit: number;
    readonly lateCount: number;
    readonly lateValue: number;
    readonly total: number;
    readonly accounts: readonly AccountComparison[];
  };
}

export function normalizeClosingValuation(raw: unknown): ClosingValuation {
  const body = (raw && typeof raw === 'object' ? raw : {}) as Record<string, unknown>;
  const late = (body['late_entries'] ?? {}) as Record<string, unknown>;
  const accounts = Array.isArray(body['accounts'])
    ? (body['accounts'] as Record<string, unknown>[])
    : [];
  return {
    ...normalizeValuation(raw),
    closing: {
      asOf: str(body['as_of']),
      estimated: body['estimated'] === true,
      valuedAt: str(body['valued_at']),
      inTransit: num(body['in_transit_value']),
      lateCount: num(late['count']),
      lateValue: num(late['value']),
      total: num(body['closing_value']),
      accounts: accounts.map((account) => ({
        id: str(account['account_id']) || str(account['account_name']),
        name: [str(account['account_code']), str(account['account_name'])]
          .filter(Boolean)
          .join(' '),
        stock: num(account['stock_value']),
        ledger: num(account['ledger_balance']),
        difference: num(account['difference']),
      })),
    },
  };
}

export interface WarehouseValue {
  readonly id: string;
  readonly name: string;
  readonly value: number;
  readonly quantity: number;
  readonly lines: number;
}

/** Value and units per warehouse, largest value first. */
export function valueByWarehouse(rows: readonly ValuationRow[]): WarehouseValue[] {
  const map = new Map<string, { name: string; value: number; quantity: number; lines: number }>();
  for (const row of rows) {
    const key = row.warehouseId || row.warehouseName;
    const entry = map.get(key) ?? { name: row.warehouseName, value: 0, quantity: 0, lines: 0 };
    entry.value += row.value;
    entry.quantity += row.quantity;
    entry.lines += 1;
    map.set(key, entry);
  }
  return [...map.entries()]
    .map(([id, e]) => ({ id, ...e }))
    .sort((a, b) => b.value - a.value || a.name.localeCompare(b.name));
}

export interface ValuationFilter {
  readonly query: string;
  readonly warehouseId: string;
  readonly status: '' | ValuationRow['status'];
  readonly productId?: string;
  readonly issue?: string;
}

export function needsCost(row: ValuationRow): boolean {
  return row.missingCost ?? row.status === 'no_cost';
}

export function filterValuation(
  rows: readonly ValuationRow[],
  filter: ValuationFilter,
): ValuationRow[] {
  const matches = matchTerms(filter.query);
  return rows.filter(
    (row) =>
      (!filter.warehouseId || (row.warehouseId || row.warehouseName) === filter.warehouseId) &&
      (!filter.status || row.status === filter.status) &&
      (!filter.productId || filter.productId === row.productId) &&
      (filter.issue !== 'deleted' || row.deleted) &&
      (filter.issue !== 'cost' || needsCost(row)) &&
      (filter.issue !== 'review' || row.deleted || needsCost(row) || row.status === 'negative') &&
      matches(row.productName, row.productId, row.warehouseName),
  );
}

export function countByStatus(
  rows: readonly ValuationRow[],
): Record<ValuationRow['status'], number> {
  const out = { valued: 0, no_cost: 0, negative: 0 };
  for (const row of rows) out[row.status] += 1;
  return out;
}
