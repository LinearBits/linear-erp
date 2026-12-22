import { invalidateErpResources } from '@erp-platform/api/useErpResource';

const PURCHASING_PREFIXES = [
  'entity:PurchaseOrder',
  'entity:RFQ:',
  'entity:VendorQuotation:',
  'entity:VendorItem:',
  'purchasing:',
];

/** Re-reads every purchasing figure and list after a lifecycle step. */
export function refreshPurchasing(): void {
  for (const prefix of PURCHASING_PREFIXES) invalidateErpResources(prefix);
}
