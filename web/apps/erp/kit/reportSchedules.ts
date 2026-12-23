import { erpModulePath } from '../erpPaths';

/** The report screens whose report can go out by email on a schedule. */
export type SchedulableReport =
  | 'sales'
  | 'profit_loss'
  | 'balance_sheet'
  | 'cash_flow'
  | 'trial_balance'
  | 'ar_aging'
  | 'ap_aging'
  | 'tax_summary'
  | 'transaction_report'
  | 'low_stock'
  | 'inventory_valuation';

/** The email schedules page with a new schedule of `report` open. */
export function scheduleReportPath(report: SchedulableReport): string {
  return `${erpModulePath('reports', 'schedules')}?new=${report}`;
}
