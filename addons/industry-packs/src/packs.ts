import type { BundleId } from './bundles.js';
import type { Pack } from './types.js';

const packDefinitions = [
  {
    id: 'pack.retail',
    name: 'Retail starter pack',
    description: 'A shop with a till: strict checkout, thermal receipts, promotion stacking and low-stock reorder.',
    industries: ['retail'],
    requiredModules: ['pos', 'inventory', 'sales', 'promotions', 'loyalty'],
    bundleIds: ['doc.receipt.thermal', 'logic.pos.checkout.validate', 'logic.promotions.stack', 'wf.low.stock.reorder'],
  },
  {
    id: 'pack.fnb',
    name: 'F&B / café starter pack',
    description: 'A café counter with tips, thermal receipts and promotion stacking.',
    industries: ['fnb'],
    requiredModules: ['pos', 'inventory', 'sales', 'promotions', 'tips'],
    bundleIds: ['doc.receipt.thermal', 'logic.pos.checkout.validate', 'logic.promotions.stack'],
  },
  {
    id: 'pack.wholesale',
    name: 'Wholesale starter pack',
    description: 'A trade counter with A4 receipts, discount approval thresholds, purchasing and a welcome for new customers.',
    industries: ['wholesale'],
    requiredModules: ['pos', 'inventory', 'sales', 'purchasing', 'vendors'],
    bundleIds: ['doc.receipt.a4', 'logic.sales.discount.approval', 'wf.customer.onboarding'],
  },
] satisfies Array<Pack & { bundleIds: BundleId[] }>;

export const packs: Pack[] = packDefinitions;
