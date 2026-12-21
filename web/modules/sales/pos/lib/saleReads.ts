import { invalidateErpResources } from '@erp-platform/api/useErpResource';

const SALE_READS = [
  'entity:Sale:',
  'entity:Return:',
  'entity:CashierSession:',
  'pos:shift-report:',
  'pos:till-summary:',
  'pos:stock:',
  'pos:customer:',
  'pos:loyalty:',
  'pos:exchange-credit:',
  'pos:return-preview:',
  'pos:bookings-to-charge:',
];

/** What the till has read that a sale, a refund, a void, or a payout changes. */
export function invalidateSaleReads(): void {
  for (const key of SALE_READS) invalidateErpResources(key);
}
