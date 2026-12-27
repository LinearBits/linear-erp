import { bundles, type BundleId } from './bundles.js';
import type { Bundle, BundleKind, Pack, ReceiptTemplateSpec } from './types.js';

/** What a bundle does in a company, in plain words, to read before applying it. */
export interface BundlePreview {
  /** When it acts. */
  when: string;
  /** What it does then, in order. */
  does: string[];
  /** The state it arrives in, and what is left to do. */
  arrives: string;
  /** The parts of a receipt from top to bottom, for a receipt template. */
  receipt?: string[];
}

type Described = Pick<BundlePreview, 'when' | 'does'>;

const ARRIVES: Record<BundleKind, string> = {
  receipt_template:
    'Ready to print. It becomes the default receipt only when the company has none.',
  logic: 'A draft. Nothing changes until someone publishes it under Business rules.',
  workflow: 'Switched off. Nothing runs until someone turns it on under Workflows.',
};

/** Receipts describe themselves; every other bundle says here what it does. */
const DESCRIBED: Record<Exclude<BundleId, `doc.${string}`>, Described> = {
  'logic.pos.checkout.validate': {
    when: 'Each time a sale is paid at the till.',
    does: [
      'Refuses a sale under 5.',
      'Asks for a customer on card payments and sales on account.',
      'Refuses cash that does not cover the total.',
    ],
  },
  'logic.promotions.stack': {
    when: 'Each time more than one promotion fits a sale.',
    does: ['Lets promotions add up to 70% off.', 'Keeps an exclusive promotion on its own.'],
  },
  'logic.sales.discount.approval': {
    when: 'Each time someone gives a discount.',
    does: [
      'Asks a manager above 60% off.',
      'Asks a manager when a cashier gives more than 35%.',
      'Asks a manager for more than 25% off a sale above 2,500.',
      'Lets the rest through.',
    ],
  },
  'logic.pos.return.policy': {
    when: 'Each time a return starts at the till.',
    does: [
      'Refuses final sale items and anything sold more than 30 days ago.',
      'Takes a 20% restocking fee for a change of mind after 7 days.',
      'Takes no fee for damaged items.',
    ],
  },
  'wf.low.stock.reorder': {
    when: 'A product falls to its reorder point.',
    does: [
      'Opens a reorder task with a suggested quantity.',
      'Marks it urgent and alerts the supervisors when the product is nearly out.',
    ],
  },
  'wf.low.stock.auto.po': {
    when: 'A product runs low.',
    does: [
      'Runs your reorder policy table.',
      'Opens a task to draft the purchase order. It does not order anything.',
    ],
  },
  'wf.weekly.stock.review': {
    when: 'Once a week.',
    does: [
      'Builds the low-stock report.',
      'Opens a review task when anything needs reordering.',
      'Tells the supervisors either way.',
    ],
  },
  'wf.goods.received.bill': {
    when: 'A purchase order is received.',
    does: [
      'With a goods receipt, opens a task to record the supplier bill and tells the company admins.',
      'Without one, asks the supervisors to check the stock.',
    ],
  },
  'wf.price.change.review': {
    when: 'A product’s price changes.',
    does: [
      'Alerts the company admins and opens a review task when the margin is under 15%.',
      'Otherwise reminds the supervisors to update shelf labels.',
    ],
  },
  'wf.high.value.sale': {
    when: 'A sale of 1,000 or more is made.',
    does: ['Alerts the supervisors.', 'Opens a task to check the payment and delivery.'],
  },
  'wf.quotation.follow.up': {
    when: 'Three days after a quotation is sent.',
    does: [
      'Checks whether the customer answered.',
      'Opens a follow-up task when they have not.',
      'Tells whoever sent it.',
    ],
  },
  'wf.overdue.invoice': {
    when: 'An invoice passes its due date.',
    does: [
      'Opens a collection task for a customer invoice.',
      'Emails the customer a reminder when their address is known.',
      'Opens a payment task for a supplier bill.',
    ],
  },
  'wf.credit.limit.check': {
    when: 'A customer owes more than their credit limit.',
    does: [
      'Asks a company admin whether credit sales may continue.',
      'On a no, opens a hold task and alerts the supervisors.',
    ],
  },
  'wf.expense.review': {
    when: 'An expense is submitted.',
    does: ['Alerts the company admins at 1,000 or more.', 'Opens a task to check the receipts.'],
  },
  'wf.customer.onboarding': {
    when: 'A customer is added.',
    does: [
      'Emails them a welcome when their address is known.',
      'Otherwise opens a task to ask for their contact details.',
      'Tells the supervisors.',
    ],
  },
  'wf.vip.customer.onboarding': {
    when: 'A customer is added.',
    does: [
      'Opens an onboarding task for a VIP or wholesale customer and tells the company admins.',
      'Tells the supervisors about any other.',
    ],
  },
  'wf.loyalty.tier.up': {
    when: 'A loyalty member moves to a new tier.',
    does: [
      'Emails them when their address is known.',
      'Otherwise opens a task to congratulate them in person.',
    ],
  },
  'wf.pos.cash.check': {
    when: 'A cashier closes a session.',
    does: [
      'Alerts the supervisors when the cash is off by more than 50.',
      'Opens a review task for it.',
      'Posts a summary when the cash is right.',
    ],
  },
  'wf.return.refund.review': {
    when: 'A return is completed.',
    does: [
      'Asks a supervisor to review a refund of 500 or more.',
      'On a no, opens an investigation task and alerts the company admins.',
      'Tells the supervisors about a smaller refund.',
    ],
  },
  'wf.online.order.fulfillment': {
    when: 'A sales order is confirmed.',
    does: ['Opens a pick and pack task.', 'Tells the supervisors.'],
  },
  'wf.rma.eligibility.triage': {
    when: 'A customer asks to return something.',
    does: [
      'Runs your return eligibility table.',
      'Opens a task for a request that fits it.',
      'Alerts the supervisors about one that does not.',
    ],
  },
  'wf.payment.failed.dunning': {
    when: 'A subscription payment fails.',
    does: [
      'Runs your failed payment table.',
      'Alerts the company admins with what it suggests.',
      'Opens a recovery task.',
    ],
  },
  'wf.leave.review': {
    when: 'Someone asks for leave.',
    does: [
      'Tells the supervisors about a short absence.',
      'For 5 days or more, alerts the company admins and opens a cover task.',
    ],
  },
  'wf.new.hire': {
    when: 'Someone is hired.',
    does: [
      'Opens the onboarding tasks.',
      'Tells the company admins.',
      'Opens a payroll task for a full-time hire.',
    ],
  },
  'wf.leaver': {
    when: 'Someone leaves.',
    does: ['Opens the offboarding tasks.', 'Asks a company admin to release the final settlement.'],
  },
  'wf.payroll.release': {
    when: 'A payroll run is approved.',
    does: [
      'Asks a company admin to release the payment.',
      'On a yes, opens the transfer task. It does not move money.',
      'On a no, opens a task to fix the run.',
    ],
  },
};

const PAPER: Record<ReceiptTemplateSpec['paperSize'], string> = {
  '58': 'a narrow 58 mm roll',
  '80': 'an 80 mm roll',
  A4: 'a full A4 page',
};

/** The parts of a receipt from top to bottom, as the till prints them. */
export function receiptParts(receipt: ReceiptTemplateSpec): string[] {
  const lines = (text: string | null) => (text ? text.split('\n') : []);
  return [
    ...(receipt.showCompanyLogo ? ['Your logo'] : []),
    ...(receipt.headerText ? lines(receipt.headerText) : ['Your company name and address']),
    ...(receipt.showCashierName ? ['Served by: the cashier'] : []),
    ...(receipt.showCustomerInfo ? ['The customer’s name and tax ID'] : []),
    'Items, totals and payment',
    ...lines(receipt.promotionalMessage),
    ...lines(receipt.footerText),
    ...(receipt.showBarcode ? ['Barcode'] : []),
  ];
}

export function previewBundle(bundle: Bundle): BundlePreview {
  if (bundle.kind === 'receipt_template') {
    return {
      when: 'Each time the till prints a receipt with it.',
      does: [`Prints on ${PAPER[bundle.receipt.paperSize]} in ${bundle.receipt.fontSize} type.`],
      arrives: ARRIVES.receipt_template,
      receipt: receiptParts(bundle.receipt),
    };
  }
  return { ...DESCRIBED[bundle.id as keyof typeof DESCRIBED], arrives: ARRIVES[bundle.kind] };
}

/** The preview of a bundle by id; null for one this version does not know. */
export function bundlePreview(id: string): BundlePreview | null {
  const bundle = bundles.find((item) => item.id === id);
  return bundle ? previewBundle(bundle) : null;
}

/** What is left to do by hand once a pack is applied, in order. */
export function packNextSteps(pack: Pick<Pack, 'bundleIds'>): string[] {
  const kinds = new Set(
    pack.bundleIds.map((id) => bundles.find((bundle) => bundle.id === id)?.kind),
  );
  return [
    ...(kinds.has('receipt_template')
      ? ['Print a test receipt and change its text to yours.']
      : []),
    ...(kinds.has('logic') ? ['Read each draft rule, change its numbers and publish it.'] : []),
    ...(kinds.has('workflow') ? ['Open each workflow, check who it tells and turn it on.'] : []),
  ];
}
