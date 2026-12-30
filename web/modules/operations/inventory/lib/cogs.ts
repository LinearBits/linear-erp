import { addDays, isIsoDay } from '@erp/kit/days';
import { num, str } from '@erp/kit/supplyStock';

export const COGS_RANGES = [
  { value: '30', label: '30 days' },
  { value: '90', label: '90 days' },
  { value: 'year', label: 'This year' },
  { value: 'all', label: 'All time' },
] as const;

export type CogsRange = (typeof COGS_RANGES)[number]['value'];

/** The immediately preceding interval with the same number of company days. */
export function previousCogsPeriod({ from, to }: { readonly from: string; readonly to: string }) {
  if (!isIsoDay(from) || !isIsoDay(to) || from > to) return null;
  const delta = (Date.parse(to) - Date.parse(from)) / 86_400_000 + 1;
  const start = addDays(from, -delta);
  return isIsoDay(start) ? { from: start, to: addDays(from, -1) } : null;
}

export const COGS_FILTERS = [
  { value: '', label: 'All products' },
  { value: 'returns', label: 'Net returns' },
  { value: 'zero-units', label: 'Zero net units' },
  { value: 'zero-cost', label: 'Zero cost' },
] as const;
export type CogsFilter = (typeof COGS_FILTERS)[number]['value'];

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
  filter: { readonly query: string; readonly category: string; readonly kind?: CogsFilter },
): CogsRow[] {
  const needle = filter.query.trim().toLowerCase();
  return rows.filter(
    (row) =>
      (!filter.category || row.category === filter.category) &&
      (filter.kind !== 'returns' || row.units < 0) &&
      (filter.kind !== 'zero-units' || row.units === 0) &&
      (filter.kind !== 'zero-cost' || row.cogs === 0) &&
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

export function summarizeCogs(rows: readonly CogsRow[], decimals = 2): CogsSummary {
  const scale = 10 ** decimals;
  const cogs = rows.reduce((s, r) => s + Math.round(r.cogs * scale), 0) / scale;
  const units = Number(rows.reduce((s, r) => s + r.units, 0).toFixed(8));
  return { cogs, units, products: rows.length, avgUnitCost: units !== 0 ? cogs / units : 0 };
}

export interface CategoryCogs {
  readonly name: string;
  readonly cogs: number;
  readonly units: number;
  readonly products: number;
}

/** COGS per category, largest first. */
export function cogsByCategory(rows: readonly CogsRow[], decimals = 2): CategoryCogs[] {
  const map = new Map<string, CogsRow[]>();
  for (const row of rows) {
    const group = map.get(row.category) ?? [];
    group.push(row);
    map.set(row.category, group);
  }
  return [...map.entries()]
    .map(([name, group]) => ({ name, ...summarizeCogs(group, decimals) }))
    .sort((a, b) => b.cogs - a.cogs || a.name.localeCompare(b.name));
}
