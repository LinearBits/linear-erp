import { describe, expect, it } from 'vitest';
import {
  clampPayrollYear,
  effectiveTaxRate,
  employerCost,
  filterYearEmployees,
  readYearSort,
  readYearSummary,
  sortYearEmployees,
  sumYearEmployees,
  YEAR_SUMMARY_CSV_HEADER,
  yearSummaryCsvRows,
} from './yearSummary';

const raw = {
  year: 2026,
  employees: [
    {
      employee_id: 'b',
      employee_name: 'Bo',
      payslips: 12,
      totals: {
        gross: 1200,
        taxable: 1100,
        tax: 120,
        deductions: 30,
        net: 1050,
        employer_contributions: 60,
      },
    },
    { employee_id: 'a', employee_name: ' ', payslips: 3, totals: { gross: '300', tax: null } },
    null,
  ],
  totals: {
    gross: 1500,
    taxable: 1100,
    tax: 120,
    deductions: 30,
    net: 1050,
    employer_contributions: 60,
  },
};

describe('payroll year summary', () => {
  it('reads the response, tolerating nulls, strings and blank names', () => {
    const summary = readYearSummary(raw, 2026);
    expect(summary.employees).toHaveLength(2);
    expect(summary.employees[1]).toEqual(
      expect.objectContaining({
        name: 'a',
        payslips: 3,
        totals: expect.objectContaining({ gross: 300, tax: 0 }),
      }),
    );
    expect(summary.payslips).toBe(15);
    expect(readYearSummary({ employees: null, totals: null }, 2024)).toEqual({
      year: 2024,
      employees: [],
      totals: { gross: 0, taxable: 0, tax: 0, deductions: 0, net: 0, employer_contributions: 0 },
      payslips: 0,
    });
  });

  it('derives employer cost and the effective tax rate', () => {
    const { totals } = readYearSummary(raw, 2026);
    expect(employerCost(totals)).toBe(1560);
    expect(effectiveTaxRate(totals)).toBeCloseTo(0.08);
    expect(effectiveTaxRate({ ...totals, gross: 0 })).toBe(0);
  });

  it('sorts by any column with the name as tie-break', () => {
    const { employees } = readYearSummary(raw, 2026);
    expect(sortYearEmployees(employees, 'gross', true).map((e) => e.employeeId)).toEqual([
      'b',
      'a',
    ]);
    expect(sortYearEmployees(employees, 'name', false).map((e) => e.name)).toEqual(['a', 'Bo']);
  });

  it('clamps the year to the server range and this year', () => {
    expect(clampPayrollYear('2031', 2026)).toBe(2026);
    expect(clampPayrollYear('1999', 2026)).toBe(2000);
    expect(clampPayrollYear('abc', 2026)).toBe(2026);
    expect(clampPayrollYear(2024, 2026)).toBe(2024);
  });

  it('reads a table sort, falling back to gross for an unknown column', () => {
    expect(readYearSort('-net')).toEqual({ key: 'net', desc: true });
    expect(readYearSort('name')).toEqual({ key: 'name', desc: false });
    expect(readYearSort('-share')).toEqual({ key: 'gross', desc: true });
  });

  it('filters employees by name, ignoring case and blanks', () => {
    const { employees } = readYearSummary(raw, 2026);
    expect(filterYearEmployees(employees, '  ')).toBe(employees);
    expect(filterYearEmployees(employees, 'bO').map((e) => e.employeeId)).toEqual(['b']);
    expect(filterYearEmployees(employees, 'zz')).toEqual([]);
  });

  it('adds up the payslips and totals of the rows shown', () => {
    const { employees } = readYearSummary(raw, 2026);
    const sum = sumYearEmployees(employees);
    expect(sum.payslips).toBe(15);
    expect(sum.totals.gross).toBe(1500);
    expect(sum.totals.tax).toBe(120);
    expect(sumYearEmployees([]).totals.net).toBe(0);
  });

  it('exports one CSV row per employee in the table columns', () => {
    const { employees } = readYearSummary(raw, 2026);
    expect(YEAR_SUMMARY_CSV_HEADER).toHaveLength(8);
    expect(yearSummaryCsvRows(employees.slice(0, 1))).toEqual([
      ['Bo', 12, 1200, 1100, 120, 30, 1050, 60],
    ]);
  });
});
