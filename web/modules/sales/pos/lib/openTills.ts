import type { ErpRecord } from '@erp/kit/entity';
import { currencyDecimals, roundMoney } from './checkout';
import { sortValues } from './tableSort';

export function tillFigure(value: unknown): number | null {
  if (typeof value !== 'number' && (typeof value !== 'string' || !value.trim())) return null;
  const n = Number(value);
  return Number.isFinite(n) ? n : null;
}

export function openTillTotals(rows: readonly ErpRecord[], currency: string | undefined) {
  const decimals = currencyDecimals(currency);
  const sum = (key: string) => {
    let total = 0;
    for (const row of rows) {
      const value = tillFigure(row[key]);
      if (value === null) return null;
      total += value;
    }
    return total;
  };
  const float = sum('opening_balance');
  const sales = sum('total_sales');
  return {
    float: float === null ? null : roundMoney(float, decimals),
    sales: sales === null ? null : roundMoney(sales, decimals),
    count: sum('total_transactions'),
  };
}

export function matchesTill(row: ErpRecord, term: string): boolean {
  return (
    !term ||
    ['session_number', 'register_name', 'cashier_name'].some((key) =>
      String(row[key] ?? '')
        .toLowerCase()
        .includes(term),
    )
  );
}

export const TILL_SORT = {
  session_number: (row: ErpRecord) => String(row['session_number'] ?? ''),
  register_name: (row: ErpRecord) => String(row['register_name'] ?? ''),
  cashier_name: (row: ErpRecord) => String(row['cashier_name'] ?? ''),
  opened_at: (row: ErpRecord) => Date.parse(String(row['opened_at'] ?? '')),
  opening_balance: (row: ErpRecord) => tillFigure(row['opening_balance']),
  total_transactions: (row: ErpRecord) => tillFigure(row['total_transactions']),
  total_sales: (row: ErpRecord) => tillFigure(row['total_sales']),
};
export const TILL_SORTS = sortValues(Object.keys(TILL_SORT));
