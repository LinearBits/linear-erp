import type { Bundle, ReceiptTemplateSpec } from './types.js';

function receiptSpec(
  paperSize: ReceiptTemplateSpec['paperSize'],
  footerText: string,
  changes: Partial<ReceiptTemplateSpec> = {},
): ReceiptTemplateSpec {
  return {
    paperSize,
    fontSize: 'medium',
    headerText: null,
    footerText,
    promotionalMessage: null,
    showCompanyLogo: true,
    showBarcode: true,
    showCustomerInfo: true,
    showCashierName: true,
    ...changes,
  };
}

// Receipt texts are the generic lines of the receipt templates the LinearBits
// companies print with; the till prints the company's own name and address
// above them. Workflow and logic bundles install the ERP's built-in templates.
const bundleDefinitions = [
  {
    id: 'doc.receipt.thermal',
    kind: 'receipt_template',
    name: 'Thermal receipt',
    description: 'An 80 mm till receipt with the logo, barcode, customer and cashier.',
    receipt: receiptSpec('80', 'Thank you for shopping with us!\nPlease come again.'),
  },
  {
    id: 'doc.receipt.a4',
    kind: 'receipt_template',
    name: 'A4 receipt',
    description: 'A full-page A4 receipt for trade customers, with the customer block and barcode.',
    receipt: receiptSpec('A4', 'Thank you for your business.'),
  },
  {
    id: 'doc.receipt.compact',
    kind: 'receipt_template',
    name: 'Compact receipt',
    description: 'A short receipt for a narrow 58 mm printer, with the barcode and cashier only.',
    receipt: receiptSpec('58', 'Thank you. See you soon.', {
      fontSize: 'small',
      showCompanyLogo: false,
      showCustomerInfo: false,
    }),
  },
  {
    id: 'doc.receipt.counter',
    kind: 'receipt_template',
    name: 'Café and restaurant receipt',
    description:
      'An 80 mm receipt in large type with the logo and the name of whoever served, and no barcode.',
    receipt: receiptSpec('80', 'Thank you for visiting.\nWe hope to see you again soon.', {
      fontSize: 'large',
      showBarcode: false,
      showCustomerInfo: false,
    }),
  },
  {
    id: 'doc.receipt.exchange',
    kind: 'receipt_template',
    name: 'Receipt with a returns note',
    description: 'An 80 mm receipt that asks the customer to keep it for returns and exchanges.',
    receipt: receiptSpec(
      '80',
      'Thank you for shopping with us.\nPlease keep this receipt for returns and exchanges.',
    ),
  },
  {
    id: 'doc.receipt.warranty',
    kind: 'receipt_template',
    name: 'A4 proof of purchase',
    description:
      'A full-page A4 receipt with the customer block and barcode, to keep with a product or a repair.',
    receipt: receiptSpec('A4', 'Please keep this page as your proof of purchase.'),
  },
  {
    id: 'doc.receipt.pharmacy',
    kind: 'receipt_template',
    name: 'Pharmacy receipt',
    description:
      'An 80 mm receipt without the customer’s details, with a line that points questions to the pharmacist.',
    receipt: receiptSpec('80', 'Questions about your medicine?\nPlease ask our pharmacist.', {
      showCustomerInfo: false,
    }),
  },
  {
    id: 'logic.pos.checkout.validate',
    kind: 'logic',
    name: 'Strict POS checkout',
    description:
      'Checkout validation with a minimum order total, a customer for card payments and full cash coverage.',
    logicKey: 'pos.checkout.validate',
    template: 'variant:pos.checkout.strict',
  },
  {
    id: 'logic.promotions.stack',
    kind: 'logic',
    name: 'Permissive promotion stacking',
    description: 'Promotions stack until the total discount passes 70%.',
    logicKey: 'promotions.stack_policy',
    template: 'variant:promotions.stack.permissive',
  },
  {
    id: 'logic.sales.discount.approval',
    kind: 'logic',
    name: 'Generous discount approval',
    description:
      'Higher discount thresholds that approve themselves, for cashiers and large orders.',
    logicKey: 'sales.discount_approval',
    template: 'variant:sales.discount.generous',
  },
  {
    id: 'logic.pos.return.policy',
    kind: 'logic',
    name: 'Strict return policy',
    description:
      'Returns within 30 days, with a 20% restocking fee for a change of mind after a week.',
    logicKey: 'pos.return.policy',
    template: 'variant:pos.return.strict',
  },
  {
    id: 'wf.low.stock.reorder',
    kind: 'workflow',
    name: 'Low stock: reorder or escalate',
    description:
      'Opens a reorder task when a product reaches its reorder point, and alerts the supervisors when it is nearly out.',
    template: 'erp-low-stock-alert',
  },
  {
    id: 'wf.customer.onboarding',
    kind: 'workflow',
    name: 'Welcome new customers',
    description:
      'Emails a new customer a welcome, or opens a task to collect their contact details.',
    template: 'erp-customer-welcome',
  },
  {
    id: 'wf.pos.cash.check',
    kind: 'workflow',
    name: 'POS session cash check',
    description:
      'Alerts supervisors and opens a review task when a register closes off by more than 50.',
    template: 'erp-pos-session-closed',
  },
  {
    id: 'wf.return.refund.review',
    kind: 'workflow',
    name: 'Large refund review',
    description: 'Routes large refunds for approval so store managers review high-value returns.',
    template: 'erp-return-refund-review',
  },
  {
    id: 'wf.online.order.fulfillment',
    kind: 'workflow',
    name: 'Online order fulfillment handoff',
    description:
      'Creates a pick-and-pack task and notifies supervisors when an order is confirmed.',
    template: 'erp-online-order-fulfillment',
  },
  {
    id: 'wf.rma.eligibility.triage',
    kind: 'workflow',
    name: 'RMA eligibility triage',
    description:
      'Runs the RMA eligibility decision table when a return authorization is submitted.',
    template: 'erp-rma-eligibility-triage',
  },
  {
    id: 'wf.low.stock.auto.po',
    kind: 'workflow',
    name: 'Low stock reorder policy triage',
    description:
      'Runs the reorder policy decision table on low-stock events and creates a draft PO task.',
    template: 'erp-low-stock-auto-po',
  },
  {
    id: 'wf.payment.failed.dunning',
    kind: 'workflow',
    name: 'Payment failed dunning follow-up',
    description: 'Evaluates the subscription dunning decision table when a payment fails.',
    template: 'erp-payment-failed-dunning',
  },
  {
    id: 'wf.vip.customer.onboarding',
    kind: 'workflow',
    name: 'VIP & wholesale onboarding',
    description: 'Opens dedicated onboarding tasks for VIP and wholesale customers.',
    template: 'erp-vip-customer-welcome',
  },
  {
    id: 'wf.weekly.stock.review',
    kind: 'workflow',
    name: 'Weekly stock review',
    description:
      'Builds the low-stock report every week and opens a review task when anything needs reordering.',
    template: 'erp-weekly-stock-review',
  },
  {
    id: 'wf.goods.received.bill',
    kind: 'workflow',
    name: 'Goods received: record the bill',
    description: 'Opens a task to record the supplier bill when a purchase order is received.',
    template: 'erp-po-received-bill',
  },
  {
    id: 'wf.price.change.review',
    kind: 'workflow',
    name: 'Price change check',
    description:
      'Checks the margin when a price changes, and reminds supervisors to update the shelf labels.',
    template: 'erp-price-change-review',
  },
  {
    id: 'wf.high.value.sale',
    kind: 'workflow',
    name: 'High-value sale check',
    description:
      'Alerts the supervisors and opens a verification task for a sale of 1,000 or more.',
    template: 'erp-high-value-sale-alert',
  },
  {
    id: 'wf.quotation.follow.up',
    kind: 'workflow',
    name: 'Quotation follow-up',
    description:
      'Opens a follow-up task when a customer has not answered a quotation after three days.',
    template: 'erp-quotation-follow-up',
  },
  {
    id: 'wf.overdue.invoice',
    kind: 'workflow',
    name: 'Overdue invoice follow-up',
    description:
      'Opens a collection or payment task when an invoice passes its due date, and reminds the customer by email.',
    template: 'erp-overdue-invoice-follow-up',
  },
  {
    id: 'wf.credit.limit.check',
    kind: 'workflow',
    name: 'Customer over the credit limit',
    description:
      'Asks a company admin whether credit sales may continue when a customer owes more than their limit.',
    template: 'erp-credit-limit-exceeded',
  },
  {
    id: 'wf.expense.review',
    kind: 'workflow',
    name: 'Large expense check',
    description:
      'Alerts the company admins and opens a receipts check for an expense of 1,000 or more.',
    template: 'erp-expense-review',
  },
  {
    id: 'wf.loyalty.tier.up',
    kind: 'workflow',
    name: 'Loyalty tier upgrade',
    description: 'Congratulates a member who moves to a new loyalty tier.',
    template: 'erp-loyalty-tier-up',
  },
  {
    id: 'wf.leave.review',
    kind: 'workflow',
    name: 'Leave request triage',
    description:
      'Tells the right people about a leave request, and plans cover for five days or more.',
    template: 'erp-leave-request-review',
  },
  {
    id: 'wf.new.hire',
    kind: 'workflow',
    name: 'New hire onboarding',
    description: 'Opens the onboarding tasks when someone is hired and tells the company admins.',
    template: 'erp-new-hire-onboarding',
  },
  {
    id: 'wf.leaver',
    kind: 'workflow',
    name: 'Leaver offboarding',
    description:
      'Opens the offboarding tasks when someone leaves and asks an admin to release the final settlement.',
    template: 'erp-leaver-offboarding',
  },
  {
    id: 'wf.payroll.release',
    kind: 'workflow',
    name: 'Payroll approved: release the payment',
    description:
      'Asks a company admin to release the salary payment once a payroll run is approved.',
    template: 'erp-payroll-approved-payment',
  },
] as const satisfies readonly Bundle[];

export type BundleId = (typeof bundleDefinitions)[number]['id'];
export const bundles: Bundle[] = [...bundleDefinitions];
