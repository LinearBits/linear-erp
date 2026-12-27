import { erpModulePath } from '@erp/erpPaths';
import type { ErpEntityField, ErpRecord } from '@erp/kit/entity';
import { withFieldLink } from '@erp/kit/fieldLinks';
import { rawPayload } from './expenses';

/**
 * What the budget check said about an expense or a bill that went over a
 * budget, or near its limit: in the answer of the function that booked it
 * (`budget_warnings`), and kept on the record afterwards (`raw_payload`).
 */
export function budgetWarnings(of: unknown): string[] {
  if (!of || typeof of !== 'object') return [];
  const said = (of as ErpRecord)['budget_warnings'] ?? rawPayload(of)['budget_warnings'];
  return Array.isArray(said)
    ? said.filter((line): line is string => typeof line === 'string' && line.trim() !== '')
    : [];
}

/** On a record's detail: what it did to its budget, leading to the budgets. */
export const budgetField: ErpEntityField = withFieldLink(
  { key: 'budget_warnings', label: 'Budget', type: 'text', column: false, readOnly: true },
  (record) => {
    const said = budgetWarnings(record);
    return said.length > 0 ? { to: erpModulePath('budgeting'), label: said.join('; ') } : null;
  },
);
