import type { ErpRecord } from '@erp/kit/entity';
import { num } from '@erp/kit/salesAnalytics';
import { currencyDecimals, toMinor } from './checkout';

/**
 * The tips report (linear-erp `TipsReport` + `tipsReportPolicy`): tips earned
 * over a window, per employee. A voided sale's tip went back with the sale,
 * so it is not earned and is left out.
 */

export function isVoidedTip(entry: ErpRecord): boolean {
  return entry['voided'] === true || String(entry['status'] ?? '').toLowerCase() === 'voided';
}

export function tipCurrency(entry: ErpRecord, fallback: string): string {
  return (String(entry['currency'] ?? '').trim() || fallback).trim().toUpperCase();
}

interface CurrencyTotals {
  readonly currency: string;
  readonly total: number;
  readonly unpaid: number;
  readonly paid: number;
  /** Over employees who earned in this currency. */
  readonly perEmployee: number;
}

interface TipsSummary {
  readonly entries: number;
  readonly employees: number;
  readonly currencies: readonly CurrencyTotals[];
}

export function summarizeTips(
  entries: readonly ErpRecord[],
  fallbackCurrency: string,
): TipsSummary {
  const employees = new Set<string>();
  const groups = new Map<
    string,
    { total: number; unpaid: number; paid: number; employees: Set<string> }
  >();
  let counted = 0;
  for (const entry of entries) {
    if (isVoidedTip(entry)) continue;
    counted += 1;
    const currency = tipCurrency(entry, fallbackCurrency);
    const group = groups.get(currency) ?? { total: 0, unpaid: 0, paid: 0, employees: new Set() };
    const amount = toMinor(num(entry['amount']), currencyDecimals(currency));
    group.total += amount;
    if (String(entry['status'] ?? '').toLowerCase() === 'paid') group.paid += amount;
    else group.unpaid += amount;
    const employee = String(entry['employee_id'] ?? '');
    if (employee) {
      employees.add(employee);
      group.employees.add(employee);
    }
    groups.set(currency, group);
  }
  return {
    entries: counted,
    employees: employees.size,
    currencies: [...groups.entries()]
      .map(([currency, g]) => {
        const scale = 10 ** currencyDecimals(currency);
        return {
          currency,
          total: g.total / scale,
          unpaid: g.unpaid / scale,
          paid: g.paid / scale,
          perEmployee: g.employees.size ? g.total / scale / g.employees.size : 0,
        };
      })
      .sort((a, b) => b.total - a.total),
  };
}

interface EmployeeTips {
  readonly employeeId: string;
  readonly total: number;
  readonly unpaid: number;
  readonly count: number;
}

/** Tips per employee in one currency, largest first. */
export function tipsByEmployee(
  entries: readonly ErpRecord[],
  currency: string,
  fallbackCurrency: string,
): readonly EmployeeTips[] {
  const rows = new Map<string, { total: number; unpaid: number; count: number }>();
  const decimals = currencyDecimals(currency);
  const scale = 10 ** decimals;
  for (const entry of entries) {
    if (isVoidedTip(entry)) continue;
    if (tipCurrency(entry, fallbackCurrency) !== currency.trim().toUpperCase()) continue;
    const id = String(entry['employee_id'] ?? '');
    const row = rows.get(id) ?? { total: 0, unpaid: 0, count: 0 };
    const amount = toMinor(num(entry['amount']), decimals);
    row.total += amount;
    if (String(entry['status'] ?? '').toLowerCase() !== 'paid') row.unpaid += amount;
    row.count += 1;
    rows.set(id, row);
  }
  return [...rows.entries()]
    .map(([employeeId, row]) => ({
      employeeId,
      count: row.count,
      total: row.total / scale,
      unpaid: row.unpaid / scale,
    }))
    .sort((a, b) => b.total - a.total);
}
