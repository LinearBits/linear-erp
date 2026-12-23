import { describe, expect, it } from 'vitest';
import payroll from './module';

describe('payroll module', () => {
  it('lists its entity screens in the same order', () => {
    expect(payroll.entities?.map((surface) => surface.id)).toEqual([
      'runs',
      'payslips',
      'payments',
      'pay-items',
      'loans',
      'settlements',
      'salary-components',
      'salary-assignments',
      'tax-brackets',
      'liabilities',
      'remittances',
      'leave-days',
      'paid-days',
    ]);
  });

  it('opens runs, payslips, and loans on their own pages', () => {
    const recordPages = Object.fromEntries(
      (payroll.entities ?? []).map((surface) => [surface.id, surface.recordPage]),
    );
    expect(recordPages['runs']).toBe('run-detail');
    expect(recordPages['payslips']).toBe('payslip');
    expect(recordPages['loans']).toBe('loan');
  });
});
