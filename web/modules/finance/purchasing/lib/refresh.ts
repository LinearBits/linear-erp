import { invalidateErpResources } from '@erp-platform/api/useErpResource';

const PURCHASING_PREFIXES = [
  'entity:PurchaseOrder',
  'entity:PurchaseRequest:',
  'entity:RFQ:',
  'entity:VendorQuotation:',
  'entity:VendorItem:',
  'entity:GoodsReceipt:',
  'entity:ApprovalWorkflow:',
  'purchasing:',
];

/** Re-reads every purchasing figure and list after a lifecycle step. */
export function refreshPurchasing(): void {
  for (const prefix of PURCHASING_PREFIXES) invalidateErpResources(prefix);
}
