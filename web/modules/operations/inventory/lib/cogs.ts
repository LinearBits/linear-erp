import { addDays } from '@erp/kit/days';
import { num, str } from '@erp/kit/supplyStock';

export const COGS_RANGES = [
  { value: '30', label: '30 days' },
  { value: '90', label: '90 days' },
  { value: 'year', label: 'This year' },
  { value: 'all', label: 'All time' },
] as const;

export type CogsRange = (typeof COGS_RANGES)[number]['value'];

/** The inclusive company-day window (`YYYY-MM-DD`) a preset covers; all time is open. */
export function cogsWindow(range: CogsRange, today: string): { from: string; to: string } {
  switch (range) {
    case '30':
      return { from: addDays(today, -29), to: today };
    case '90':
      return { from: addDays(today, -89), to: today };
    case 'year':
      return { from: `${today.slice(0, 4)}-01-01`, to: today };
    case 'all':
      return { from: '', to: '' };
  }
}

export interface CogsRow {
  readonly productId: string;
  readonly name: string;
  readonly sku: string;
  readonly category: string;
  readonly units: number;
  readonly cogs: number;
  readonly avgUnitCost: number;
}

export interface CogsReport {
  readonly rows: readonly CogsRow[];
  readonly total: number;
  readonly truncated: boolean;
}

const UNCATEGORIZED = 'Uncategorized';

export function normalizeCogs(raw: unknown): CogsReport {
  const body = (raw && typeof raw === 'object' ? raw : {}) as Record<string, unknown>;
  const list = Array.isArray(body['rows']) ? (body['rows'] as Record<string, unknown>[]) : [];
  return {
    rows: list.map((row) => ({
      productId: str(row['product_id']),
      name: str(row['product_name']) || 'Product unavailable',
      sku: str(row['sku']),
      category: str(row['category']) || UNCATEGORIZED,
      units: num(row['units_sold']),
      cogs: num(row['cogs']),
      avgUnitCost: num(row['avg_unit_cost']),
    })),
    total: num(body['total_cogs']),
    truncated: body['truncated'] === true,
  };
}

export function filterCogs(
  rows: readonly CogsRow[],
  filter: { readonly query: string; readonly category: string },
): CogsRow[] {
  const needle = filter.query.trim().toLowerCase();
  return rows.filter(
    (row) =>
      (!filter.category || row.category === filter.category) &&
      (!needle ||
        row.name.toLowerCase().includes(needle) ||
        row.sku.toLowerCase().includes(needle)),
  );
}

export interface CogsSummary {
  readonly cogs: number;
  readonly units: number;
  readonly products: number;
  /** Cost per unit over all rows; 0 without units. */
  readonly avgUnitCost: number;
}

export function summarizeCogs(rows: readonly CogsRow[]): CogsSummary {
  const cogs = rows.reduce((s, r) => s + r.cogs, 0);
  const units = rows.reduce((s, r) => s + r.units, 0);
  return { cogs, units, products: rows.length, avgUnitCost: units !== 0 ? cogs / units : 0 };
}

export interface CategoryCogs {
  readonly name: string;
  readonly cogs: number;
  readonly units: number;
  readonly products: number;
}

/** COGS per category, largest first. */
export function cogsByCategory(rows: readonly CogsRow[]): CategoryCogs[] {
  const map = new Map<string, { cogs: number; units: number; products: number }>();
  for (const row of rows) {
    const entry = map.get(row.category) ?? { cogs: 0, units: 0, products: 0 };
    entry.cogs += row.cogs;
    entry.units += row.units;
    entry.products += 1;
    map.set(row.category, entry);
  }
  return [...map.entries()]
    .map(([name, e]) => ({ name, ...e }))
    .sort((a, b) => b.cogs - a.cogs || a.name.localeCompare(b.name));
}
