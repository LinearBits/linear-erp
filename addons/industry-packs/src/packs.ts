import type { BundleId } from './bundles.js';
import type { Pack } from './types.js';

const packDefinitions = [
  {
    id: 'pack.retail',
    name: 'Retail starter pack',
    description:
      'A shop with a till: strict checkout, thermal receipts, promotion stacking, cash check, refund review, and low-stock reorder.',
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
    bundleIds: [
      'doc.receipt.thermal',
      'logic.pos.checkout.validate',
      'logic.promotions.stack',
      'wf.pos.cash.check',
    ],
  },
  {
    id: 'pack.wholesale',
    name: 'Wholesale starter pack',
    description:
      'A trade counter with A4 receipts, discount approval, credit limit checks, quotation follow-up, purchasing and trade customer onboarding.',
    industries: ['wholesale'],
    requiredModules: ['pos', 'inventory', 'sales', 'purchasing', 'vendors', 'customers', 'b2b'],
    bundleIds: [
      'doc.receipt.a4',
      'logic.sales.discount.approval',
      'wf.customer.onboarding',
      'wf.vip.customer.onboarding',
      'wf.credit.limit.check',
      'wf.quotation.follow.up',
      'wf.goods.received.bill',
    ],
  },
  {
    id: 'pack.ecommerce',
    name: 'Online store starter pack',
    description:
      'E-commerce storefront readiness: fulfillment handoff, RMA decision-table triage, reorder policy, tax, and failed-payment dunning.',
    industries: ['ecommerce', 'online'],
    requiredModules: [
      'catalog',
      'inventory',
      'sales',
      'promotions',
      'returns',
      'rma',
      'tax',
      'subscriptions',
      'support',
    ],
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
    description:
      'Bookings, table reservations, loyalty, tips, and customer onboarding with till cash variance alerts.',
    industries: ['services', 'hospitality', 'salon'],
    requiredModules: [
      'pos',
      'sales',
      'bookings',
      'reservations',
      'customers',
      'loyalty',
      'tips',
      'support',
    ],
    bundleIds: [
      'doc.receipt.thermal',
      'logic.pos.checkout.validate',
      'wf.pos.cash.check',
      'wf.customer.onboarding',
    ],
  },
  {
    id: 'pack.grocery',
    name: 'Grocery and convenience pack',
    description:
      'A busy till with short receipts, supplier deliveries, weekly stock reviews and a cash check at closing.',
    industries: ['grocery', 'convenience', 'supermarket'],
    requiredModules: ['pos', 'inventory', 'sales', 'purchasing', 'vendors', 'promotions'],
    bundleIds: [
      'doc.receipt.compact',
      'logic.promotions.stack',
      'wf.low.stock.reorder',
      'wf.weekly.stock.review',
      'wf.goods.received.bill',
      'wf.pos.cash.check',
    ],
  },
  {
    id: 'pack.fashion',
    name: 'Clothing and shoes pack',
    description:
      'A shop with exchanges, promotions, loyalty tiers, refund reviews and price change checks.',
    industries: ['fashion', 'clothing', 'shoes'],
    requiredModules: ['pos', 'inventory', 'sales', 'catalog', 'promotions', 'loyalty', 'returns'],
    bundleIds: [
      'doc.receipt.exchange',
      'logic.pos.return.policy',
      'logic.promotions.stack',
      'wf.low.stock.reorder',
      'wf.return.refund.review',
      'wf.loyalty.tier.up',
      'wf.price.change.review',
    ],
  },
  {
    id: 'pack.electronics',
    name: 'Electronics shop pack',
    description:
      'Proof of purchase on A4, a clear return policy, return requests, and checks on large sales and low margins.',
    industries: ['electronics', 'phones', 'appliances'],
    requiredModules: ['pos', 'inventory', 'sales', 'catalog', 'returns', 'rma', 'support'],
    bundleIds: [
      'doc.receipt.warranty',
      'logic.pos.return.policy',
      'wf.rma.eligibility.triage',
      'wf.high.value.sale',
      'wf.price.change.review',
      'wf.low.stock.reorder',
    ],
  },
  {
    id: 'pack.pharmacy',
    name: 'Pharmacy counter pack',
    description:
      'A till with a pharmacist line on the receipt, weekly stock reviews, supplier deliveries and a cash check at closing.',
    industries: ['pharmacy', 'health'],
    requiredModules: ['pos', 'inventory', 'sales', 'purchasing', 'vendors'],
    bundleIds: [
      'doc.receipt.pharmacy',
      'wf.low.stock.reorder',
      'wf.weekly.stock.review',
      'wf.goods.received.bill',
      'wf.pos.cash.check',
    ],
  },
  {
    id: 'pack.restaurant',
    name: 'Restaurant pack',
    description:
      'Tables, tips and shifts, with a large-type receipt, weekly stock reviews and a cash check at closing.',
    industries: ['restaurant', 'bar', 'hospitality'],
    requiredModules: ['pos', 'inventory', 'sales', 'reservations', 'tips', 'hr', 'scheduling'],
    bundleIds: [
      'doc.receipt.counter',
      'wf.pos.cash.check',
      'wf.weekly.stock.review',
      'wf.new.hire',
    ],
  },
  {
    id: 'pack.repair',
    name: 'Repair and workshop pack',
    description:
      'Booked jobs with an A4 proof of purchase, quotation follow-up, overdue invoices and a welcome for new customers.',
    industries: ['repair', 'workshop', 'garage'],
    requiredModules: ['pos', 'inventory', 'sales', 'customers', 'finance', 'bookings', 'support'],
    bundleIds: [
      'doc.receipt.warranty',
      'wf.customer.onboarding',
      'wf.quotation.follow.up',
      'wf.overdue.invoice',
      'wf.low.stock.reorder',
    ],
  },
  {
    id: 'pack.office',
    name: 'Office and consulting pack',
    description:
      'Work sold by quotation and invoice, with follow-ups on both, credit checks and expense reviews. No till.',
    industries: ['consulting', 'agency', 'office'],
    requiredModules: ['sales', 'customers', 'finance', 'timesheets'],
    bundleIds: [
      'doc.receipt.a4',
      'wf.quotation.follow.up',
      'wf.overdue.invoice',
      'wf.credit.limit.check',
      'wf.expense.review',
    ],
  },
  {
    id: 'pack.team',
    name: 'Team and payroll pack',
    description:
      'For any business with staff: hiring and leaving checklists, leave requests, timesheets and a second look before salaries are paid.',
    industries: ['any business', 'staff'],
    requiredModules: ['hr', 'payroll', 'timesheets', 'scheduling'],
    bundleIds: ['wf.new.hire', 'wf.leaver', 'wf.leave.review', 'wf.payroll.release'],
  },
] satisfies Array<Pack & { bundleIds: BundleId[] }>;

export const packs: Pack[] = packDefinitions;
