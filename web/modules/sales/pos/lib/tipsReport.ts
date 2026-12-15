import type { ErpRecord } from '@erp/kit/entity';
import { num } from '@erp/kit/salesAnalytics';

/**
 * The tips report (linear-erp `TipsReport` + `tipsReportPolicy`): tips earned
 * over a window, per employee. A voided sale's tip went back with the sale,
 * so it is not earned and is left out.
 */

export function isVoidedTip(entry: ErpRecord): boolean {
  return entry['voided'] === true || String(entry['status'] ?? '').toLowerCase() === 'voided';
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
    const currency =
      String(entry['currency'] ?? '')
        .trim()
        .toUpperCase() || fallbackCurrency;
    const group = groups.get(currency) ?? { total: 0, unpaid: 0, paid: 0, employees: new Set() };
    const amount = num(entry['amount']);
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
      .map(([currency, g]) => ({
        currency,
        total: g.total,
        unpaid: g.unpaid,
        paid: g.paid,
        perEmployee: g.employees.size ? g.total / g.employees.size : 0,
      }))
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
  for (const entry of entries) {
    if (isVoidedTip(entry)) continue;
    const entryCurrency =
      String(entry['currency'] ?? '')
        .trim()
        .toUpperCase() || fallbackCurrency;
    if (entryCurrency !== currency) continue;
    const id = String(entry['employee_id'] ?? '');
    const row = rows.get(id) ?? { total: 0, unpaid: 0, count: 0 };
    const amount = num(entry['amount']);
    row.total += amount;
    if (String(entry['status'] ?? '').toLowerCase() !== 'paid') row.unpaid += amount;
    row.count += 1;
    rows.set(id, row);
  }
  return [...rows.entries()]
    .map(([employeeId, row]) => ({ employeeId, ...row }))
    .sort((a, b) => b.total - a.total);
}
