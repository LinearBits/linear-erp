import { erpModulePath } from '@erp/erpPaths';

export const RUN_PAYROLL_PATH = erpModulePath('payroll', 'run');
export const RUNS_PATH = erpModulePath('payroll', 'runs');
export const PAYSLIPS_PATH = erpModulePath('payroll', 'payslips');
export const REMITTANCES_PATH = erpModulePath('payroll', 'remittances');
export const LIABILITIES_PATH = erpModulePath('payroll', 'liabilities');

export function runDetailPath(id: string): string {
  return `${erpModulePath('payroll', 'run-detail')}?id=${encodeURIComponent(id)}`;
}

export function payslipPath(id: string): string {
  return `${erpModulePath('payroll', 'payslip')}?id=${encodeURIComponent(id)}`;
}
