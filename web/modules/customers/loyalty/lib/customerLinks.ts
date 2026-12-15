import { erpModulePath } from '@erp/erpPaths';
import type { ErpEntityField } from '@erp/kit/entity';

/** The customer reference loyalty rows carry, for `useRefLabels`. */
export const CUSTOMER_REF: readonly ErpEntityField[] = [
  { key: 'customer_id', label: 'Customer', type: 'ref', refEntity: 'Customer' },
];

export function customerProfilePath(customerId: string): string {
  return `${erpModulePath('customers', 'profile')}?id=${encodeURIComponent(customerId)}`;
}
