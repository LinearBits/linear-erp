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
] as const satisfies readonly Bundle[];

export type BundleId = (typeof bundleDefinitions)[number]['id'];
export const bundles: Bundle[] = [...bundleDefinitions];
