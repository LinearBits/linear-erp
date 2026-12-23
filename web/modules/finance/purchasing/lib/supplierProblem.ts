import type { ErpRecord } from '@erp/kit/entity';
import { str } from '@erp/kit/supplyStock';

/** Why nothing can be ordered from the supplier; blank when it can. Orders go only to active, unarchived ones. */
export function supplierProblem(vendor: ErpRecord | undefined): string {
  if (!vendor) return '';
  const status = str(vendor['status']).toLowerCase();
  if (status === 'active' && vendor['archived'] !== true) return '';
  return `This supplier is ${status === 'suspended' ? 'suspended' : 'not active'}; order from another or activate it first.`;
}
