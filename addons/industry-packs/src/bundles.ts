import type { Bundle, ReceiptTemplateSpec } from './types.js';

function receiptSpec(
  paperSize: ReceiptTemplateSpec['paperSize'],
  footerText: string,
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
    id: 'logic.pos.checkout.validate',
    kind: 'logic',
    name: 'Strict POS checkout',
    description: 'Checkout validation with a minimum order total, a customer for card payments and full cash coverage.',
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
    description: 'Higher discount thresholds that approve themselves, for cashiers and large orders.',
    logicKey: 'sales.discount_approval',
    template: 'variant:sales.discount.generous',
  },
  {
    id: 'wf.low.stock.reorder',
    kind: 'workflow',
    name: 'Low stock: reorder or escalate',
    description: 'Opens a reorder task when a product reaches its reorder point, and alerts the supervisors when it is nearly out.',
    template: 'erp-low-stock-alert',
  },
  {
    id: 'wf.customer.onboarding',
    kind: 'workflow',
    name: 'Welcome new customers',
    description: 'Emails a new customer a welcome, or opens a task to collect their contact details.',
    template: 'erp-customer-welcome',
  },
  {
    id: 'wf.pos.cash.check',
    kind: 'workflow',
    name: 'POS session cash check',
    description: 'Alerts supervisors and opens a review task when a register closes off by more than 50.',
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
    description: 'Creates a pick-and-pack task and notifies supervisors when an order is confirmed.',
    template: 'erp-online-order-fulfillment',
  },
  {
    id: 'wf.rma.eligibility.triage',
    kind: 'workflow',
    name: 'RMA eligibility triage',
    description: 'Runs the RMA eligibility decision table when a return authorization is submitted.',
    template: 'erp-rma-eligibility-triage',
  },
  {
    id: 'wf.low.stock.auto.po',
    kind: 'workflow',
    name: 'Low stock reorder policy triage',
    description: 'Runs the reorder policy decision table on low-stock events and creates a draft PO task.',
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
] as const satisfies readonly Bundle[];

export type BundleId = (typeof bundleDefinitions)[number]['id'];
export const bundles: Bundle[] = [...bundleDefinitions];
