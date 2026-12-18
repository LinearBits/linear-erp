import type { BundleId } from './bundles.js';
import type { Pack } from './types.js';

const packDefinitions = [
  {
    id: 'pack.retail',
    name: 'Retail starter pack',
    description: 'A shop with a till: strict checkout, thermal receipts, promotion stacking, cash check, refund review, and low-stock reorder.',
    industries: ['retail'],
    requiredModules: ['pos', 'inventory', 'sales', 'promotions', 'loyalty', 'returns'],
    bundleIds: [
      'doc.receipt.thermal',
      'logic.pos.checkout.validate',
      'logic.promotions.stack',
      'wf.low.stock.reorder',
      'wf.low.stock.auto.po',
      'wf.pos.cash.check',
      'wf.return.refund.review',
    ],
  },
  {
    id: 'pack.fnb',
    name: 'F&B / café starter pack',
    description: 'A café counter with tips, thermal receipts and promotion stacking.',
    industries: ['fnb'],
    requiredModules: ['pos', 'inventory', 'sales', 'promotions', 'tips'],
    bundleIds: ['doc.receipt.thermal', 'logic.pos.checkout.validate', 'logic.promotions.stack', 'wf.pos.cash.check'],
  },
  {
    id: 'pack.wholesale',
    name: 'Wholesale starter pack',
    description: 'A trade counter with A4 receipts, discount approval thresholds, purchasing and VIP/trade customer onboarding.',
    industries: ['wholesale'],
    requiredModules: ['pos', 'inventory', 'sales', 'purchasing', 'vendors', 'b2b'],
    bundleIds: ['doc.receipt.a4', 'logic.sales.discount.approval', 'wf.customer.onboarding', 'wf.vip.customer.onboarding'],
  },
  {
    id: 'pack.ecommerce',
    name: 'Online store starter pack',
    description: 'E-commerce storefront readiness: fulfillment handoff, RMA decision-table triage, reorder policy, tax, and failed-payment dunning.',
    industries: ['ecommerce', 'online'],
    requiredModules: ['catalog', 'inventory', 'sales', 'promotions', 'returns', 'rma', 'tax', 'subscriptions', 'support'],
    bundleIds: [
      'doc.receipt.a4',
      'logic.promotions.stack',
      'wf.online.order.fulfillment',
      'wf.rma.eligibility.triage',
      'wf.low.stock.auto.po',
      'wf.payment.failed.dunning',
    ],
  },
  {
    id: 'pack.services',
    name: 'Appointments & hospitality pack',
    description: 'Bookings, table reservations, loyalty, tips, and customer onboarding with till cash variance alerts.',
    industries: ['services', 'hospitality', 'salon'],
    requiredModules: ['pos', 'bookings', 'reservations', 'customers', 'loyalty', 'tips', 'support'],
    bundleIds: [
      'doc.receipt.thermal',
      'logic.pos.checkout.validate',
      'wf.pos.cash.check',
      'wf.customer.onboarding',
    ],
  },
] satisfies Array<Pack & { bundleIds: BundleId[] }>;

export const packs: Pack[] = packDefinitions;
