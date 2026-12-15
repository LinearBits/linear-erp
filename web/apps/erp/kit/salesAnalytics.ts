import { humanize } from './entity';

type Row = Readonly<Record<string, unknown>>;

export const num = (value: unknown): number => {
  const n = typeof value === 'number' ? value : Number(value);
  return Number.isFinite(n) ? n : 0;
};

const text = (value: unknown): string => (typeof value === 'string' ? value.trim() : '');

export interface TopProduct {
  readonly id: string;
  readonly name: string;
  readonly sku: string;
  readonly quantity: number;
  readonly revenue: number;
}

export interface TenderShare {
  readonly method: string;
  readonly label: string;
  readonly net: number;
}

/** Best sellers from the ERP's sales functions, highest revenue first. */
export function mapTopProducts(rows: readonly Row[] | null | undefined): TopProduct[] {
  return (rows ?? [])
    .map((row) => ({
      id: text(row['product_id']),
      name: text(row['name']) || 'Unnamed product',
      sku: text(row['sku']),
      quantity: num(row['quantity']),
      revenue: num(row['revenue']),
    }))
    .sort((a, b) => b.revenue - a.revenue);
}

/** Payment methods from the ERP's sales functions, largest first; zero rows dropped. */
export function mapTenders(rows: readonly Row[] | null | undefined): TenderShare[] {
  return (rows ?? [])
    .map((row) => {
      const method = text(row['method']) || 'other';
      return { method, label: humanize(method), net: num(row['net']) };
    })
    .filter((t) => t.net !== 0)
    .sort((a, b) => b.net - a.net);
}

/** Share of the largest value (0–1), for bar lengths. */
export function shareOfMax(value: number, values: readonly number[]): number {
  const max = Math.max(0, ...values);
  return max > 0 ? Math.max(0, value) / max : 0;
}
