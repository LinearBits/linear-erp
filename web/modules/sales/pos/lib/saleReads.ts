import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { refreshRegisterStock } from './useRegisterStock';

const SALE_READS = [
  'entity:Sale:',
  'entity:Return:',
  'entity:CashierSession:',
  'pos:shift-report:',
  'pos:till-summary:',
  'pos:customer:',
  'pos:loyalty:',
  'pos:exchange-credit:',
  'pos:return-preview:',
  'pos:bookings-to-charge:',
  'inventory:sellable:',
  'inventory:sellable-serials:',
];

/**
 * What the till has read that a sale, a refund, a void, or a payout changes.
 * Stock is read again only for the products that moved, or all when unnamed.
 */
export function invalidateSaleReads(movedProducts?: readonly string[]): void {
  for (const key of SALE_READS) invalidateErpResources(key);
  refreshRegisterStock(movedProducts);
}
