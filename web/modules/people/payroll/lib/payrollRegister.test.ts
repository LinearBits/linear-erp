import { describe, expect, it } from 'vitest';
import {
  filterRegister,
  missingNumbers,
  monthSpan,
  readMonth,
  readPayrollRegister,
  registerCsvHeader,
  registerCsvRows,
  registerFields,
  sortRegister,
  stepMonth,
  sumField,
} from './payrollRegister';

const REGISTER = {
  period_from: '2026-06-01',
  period_to: '2026-06-30',
  currency: 'USD',
  columns: [
    { key: 'base', label: 'Base pay', kind: 'pay', total: 5000 },
    { key: 'unpaid_leave', label: 'Unpaid leave', kind: 'pay_cut', total: 100 },
    {
      key: 'deduction:c1',
      label: 'Fund',
      kind: 'deduction',
      component_id: 'c1',
      statutory_code: 'social_insurance',
      total: 245,
    },
    {
      key: 'employer_contribution:c2',
      label: 'Fund, company',
      kind: 'employer',
      component_id: 'c2',
      statutory_code: 'social_insurance',
      total: 400,
    },
  ],
  employees: [
    {
      employee_id: 'e-1',
      employee_name: 'Mona Ali',
      employee_number: 'E-1',
      tax_id: 'TX-1',
      social_security_number: 'SI-1',
      nationality: 'EG',
      hire_date: '2025-01-01',
      payslips: 1,
      totals: {
        gross: 2900,
        taxable: 2755,
        tax: 275.5,
        deductions: 145,
        net: 2479.5,
        employer_contributions: 240,
      },
      amounts: {
        base: 3000,
        unpaid_leave: 100,
        'deduction:c1': 145,
        'employer_contribution:c2': 240,
      },
    },
    {
      employee_id: 'e-2',
      employee_name: 'Omar Said',
      employee_number: 'E-2',
      tax_id: '',
      social_security_number: '',
      nationality: '',
      hire_date: '2025-01-01',
      payslips: 1,
      totals: {
        gross: 2000,
        taxable: 1900,
        tax: 190,
        deductions: 100,
        net: 1710,
        employer_contributions: 160,
      },
      amounts: { base: 2000, 'deduction:c1': 100, 'employer_contribution:c2': 160 },
      missing: ['social_security_number', 'tax_id'],
    },
  ],
  totals: {
    gross: 4900,
    taxable: 4655,
    tax: 465.5,
    deductions: 245,
    net: 4189.5,
    employer_contributions: 400,
  },
  statutory: [{ code: 'social_insurance', employee: 245, employer: 400 }],
  owed: { income_tax: 465.5, deductions: 245, benefits: 0, employer_contributions: 400 },
  runs: [{ id: 'r-1', run_number: 'PR-2026-06', run_type: 'regular', status: 'approved' }],
  differences: [],
};

describe('payroll register', () => {
  const register = readPayrollRegister(REGISTER);

  it('lists every component between the totals, and takes unpaid leave off', () => {
    const fields = registerFields(register, 'full');
    expect(registerCsvHeader(fields)).toEqual([
      'Employee',
      'Employee code',
      'Base pay',
      'Unpaid leave',
      'Gross pay',
      'Taxable pay',
      'Tax withheld',
      'Fund',
      'Deductions',
      'Net pay',
      'Fund, company',
      'Employer contributions',
    ]);
    expect(registerCsvRows(register.employees, fields)[0]).toEqual([
      'Mona Ali',
      'E-1',
      3000,
      -100,
      2900,
      2755,
      275.5,
      145,
      145,
      2479.5,
      240,
      240,
    ]);
    expect(
      sumField(
        register.employees,
        fields.find((f) => f.key === 'net')!,
      ),
    ).toBe(4189.5);
  });

  it('makes the tax and the insurance return from the same rows', () => {
    expect(registerCsvRows(register.employees, registerFields(register, 'tax'))[0]).toEqual([
      'Mona Ali',
      'E-1',
      'TX-1',
      'EG',
      2900,
      2755,
      275.5,
    ]);
    const insurance = registerFields(register, 'insurance');
    expect(insurance.slice(-3).map((f) => f.label)).toEqual([
      'Social insurance, employee',
      'Social insurance, employer',
      'Social insurance, total',
    ]);
    expect(registerCsvRows(register.employees, insurance)[1]).toEqual([
      'Omar Said',
      'E-2',
      '',
      '2025-01-01',
      '',
      2000,
      100,
      160,
      260,
    ]);
  });

  it('names who lacks a number and finds people by one', () => {
    expect(missingNumbers(register).taxId.map((e) => e.name)).toEqual(['Omar Said']);
    expect(filterRegister(register.employees, 'si-1').map((e) => e.id)).toEqual(['e-1']);
    expect(filterRegister(register.employees, ' ')).toHaveLength(2);
  });

  it('filters employees by filing gaps and orders dynamic component amounts numerically', () => {
    const rows = register.employees;
    expect(filterRegister(rows, '', 'tax').map((e) => e.id)).toEqual(['e-2']);
    expect(filterRegister(rows, 'Mona', 'insurance')).toEqual([]);
    expect(filterRegister([{ ...rows[0]!, payslips: 2 }, rows[1]!], '', 'multiple')).toHaveLength(
      1,
    );
    const fields = registerFields(register, 'full');
    expect(sortRegister(rows, fields, 'deduction:c1').map((e) => e.id)).toEqual(['e-2', 'e-1']);
    expect(sortRegister(rows, fields, '-net').map((e) => e.id)).toEqual(['e-1', 'e-2']);
  });

  it('steps whole months', () => {
    expect(monthSpan('2028-02')).toEqual({ from: '2028-02-01', to: '2028-02-29' });
    expect(stepMonth('2026-01', -1)).toBe('2025-12');
    expect(stepMonth('2026-12', 1)).toBe('2027-01');
    expect(readMonth('2026-05', '2026-06')).toBe('2026-05');
    expect(readMonth('2026-13', '2026-06')).toBe('2026-06');
    expect(readMonth('2027-01', '2026-06')).toBe('2026-06');
  });

  it('survives an empty answer', () => {
    const empty = readPayrollRegister(null);
    expect(empty.employees).toEqual([]);
    expect(registerFields(empty, 'full').length).toBeGreaterThan(0);
  });
});
