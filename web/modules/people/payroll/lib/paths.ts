import { erpModulePath } from '@erp/erpPaths';

export const RUN_PAYROLL_PATH = erpModulePath('payroll', 'run');
export const RUNS_PATH = erpModulePath('payroll', 'runs');
export const PAYSLIPS_PATH = erpModulePath('payroll', 'payslips');
export const PAY_ITEMS_PATH = erpModulePath('payroll', 'pay-items');
export const IMPORT_PAY_ITEMS_PATH = erpModulePath('payroll', 'import-pay-items');
export const LOANS_PATH = erpModulePath('payroll', 'loans');
export const TIME_CLOCK_PATH = erpModulePath('hr', 'time-clock');
export const REMITTANCES_PATH = erpModulePath('payroll', 'remittances');
export const LIABILITIES_PATH = erpModulePath('payroll', 'liabilities');

export const SETTLEMENTS_PATH = erpModulePath('payroll', 'settlements');

export const TAX_BRACKETS_PATH = erpModulePath('payroll', 'tax-brackets');

export const REGISTER_PATH = erpModulePath('payroll', 'register');

export function runDetailPath(id: string): string {
  return `${erpModulePath('payroll', 'run-detail')}?id=${encodeURIComponent(id)}`;
}

/** The final settlement of somebody who leaves. */
export function settlementPath(employeeId: string): string {
  return `${erpModulePath('payroll', 'final-settlement')}?employee=${encodeURIComponent(employeeId)}`;
}

/** Run payroll, ready to calculate the final pay of one person. */
export function finalPayPath(employeeId: string, lastDay: string): string {
  return `${RUN_PAYROLL_PATH}?final=${encodeURIComponent(employeeId)}&day=${encodeURIComponent(lastDay)}`;
}

export function payslipPath(id: string): string {
  return `${erpModulePath('payroll', 'payslip')}?id=${encodeURIComponent(id)}`;
}
