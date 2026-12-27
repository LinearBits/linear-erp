import type { ErpStarterTemplate } from '@erp/kit/entity';

export interface ReceiptDraft {
  readonly name: string;
  readonly paper_size: '80' | '58' | 'A4';
  readonly font_size: 'small' | 'medium' | 'large';
  readonly is_default: boolean;
  readonly is_active: boolean;
  /** Replaces the company's name and address at the top; the tax number still prints. */
  readonly header_text: string;
  readonly footer_text: string;
  readonly promotional_message: string;
  readonly show_company_logo: boolean;
  readonly show_barcode: boolean;
  readonly show_customer_info: boolean;
  readonly show_cashier_name: boolean;
}

const BASE: ReceiptDraft = {
  name: '',
  paper_size: '80',
  font_size: 'medium',
  is_default: false,
  is_active: true,
  header_text: '',
  footer_text: '',
  promotional_message: '',
  show_company_logo: true,
  show_barcode: true,
  show_customer_info: true,
  show_cashier_name: true,
};

export interface ReceiptStarter extends ErpStarterTemplate {
  readonly payload: ReceiptDraft & Readonly<Record<string, unknown>>;
}

function starter(
  id: string,
  name: string,
  description: string,
  fields: Partial<ReceiptDraft>,
): ReceiptStarter {
  return { id, label: name, description, payload: { ...BASE, ...fields, name } };
}

/**
 * Receipts for the usual kinds of shop. Their texts are complete: installing
 * one from the table asks nothing. Return days, Wi-Fi names and other facts
 * of one shop are offered in `receiptTexts.ts`, never written here.
 */
export const RECEIPT_TEMPLATE_STARTERS: readonly ReceiptStarter[] = [
  starter(
    'standard-80mm',
    'Standard 80mm Retail Thermal',
    'Most shops with an 80 mm printer. Logo, barcode, customer and cashier.',
    {
      is_default: true,
      footer_text: 'Thank you for shopping with us.\nPlease keep this receipt for exchanges.',
    },
  ),
  starter(
    'compact-58mm',
    'Compact 58mm Express Till',
    'Portable printers and fast lines. Narrow paper, small type, no logo.',
    {
      paper_size: '58',
      font_size: 'small',
      footer_text: 'Thank you. Please keep this receipt.',
      show_company_logo: false,
      show_customer_info: false,
    },
  ),
  starter(
    'full-page-a4',
    'Full-Page A4 Trade Receipt',
    'Wholesale and business customers who file a full page.',
    {
      paper_size: 'A4',
      footer_text: 'Goods received in good condition.\nThank you for your business.',
    },
  ),
  starter(
    'hospitality-cafe',
    'Hospitality / Café Receipt',
    'Cafés and restaurants. No barcode, and a line about your loyalty program.',
    {
      footer_text: 'We hope you enjoyed your visit. See you again soon.',
      promotional_message: 'Ask us how to collect points on your next order.',
      show_barcode: false,
    },
  ),
  starter(
    'grocery',
    'Grocery and Supermarket',
    'Long baskets. Small type keeps the paper short, and the barcode speeds up returns.',
    {
      font_size: 'small',
      footer_text:
        'Please check your change and your items before you leave.\nFresh food cannot be exchanged after you leave the store.',
      show_customer_info: false,
    },
  ),
  starter('fashion', 'Fashion and Shoes', 'Shops where people come back for another size.', {
    footer_text:
      'Another size or color? Bring this receipt and the item with its tags on.\nSale items are exchanged, not refunded.',
    promotional_message: 'New pieces arrive every week. Come and see them first.',
  }),
  starter(
    'electronics',
    'Electronics and Repairs',
    'The receipt is the proof of warranty, so the customer’s name stays on it.',
    {
      footer_text:
        'This receipt is your proof of purchase and warranty. Please keep it safe.\nBring it with the device if anything goes wrong.',
      show_barcode: true,
    },
  ),
  starter('pharmacy', 'Pharmacy and Health', 'Clear type, a reminder to ask, and no promotion.', {
    footer_text:
      'Questions about your medicine? Ask our pharmacist.\nKeep all medicines away from children.\nWe wish you good health.',
  }),
  starter(
    'salon',
    'Salon and Spa',
    'Visits by appointment. Shows who served, and invites the next visit.',
    {
      footer_text: 'Thank you for your visit.\nNot fully happy? Tell us and we will put it right.',
      promotional_message: 'Book your next visit before you leave to keep your favorite time.',
      show_barcode: false,
    },
  ),
  starter(
    'market-stall',
    'Market Stall and Kiosk',
    'The shortest receipt there is: items, total, thank you.',
    {
      paper_size: '58',
      footer_text: 'Thank you.',
      show_company_logo: false,
      show_barcode: false,
      show_customer_info: false,
      show_cashier_name: false,
    },
  ),
  starter(
    'large-print',
    'Large Print, Easy to Read',
    'Older customers, or a counter with little light.',
    {
      font_size: 'large',
      footer_text: 'Thank you. If anything is not clear, please ask us.',
    },
  ),
  starter(
    'bilingual-greeting',
    'Arabic and English Greeting',
    'Both languages in the closing line. The rest follows the language of the till.',
    {
      footer_text: 'شكرًا لزيارتكم، ونسعد بخدمتكم دائمًا\nThank you for your visit',
      promotional_message: 'احتفظ بالإيصال للاستبدال\nKeep this receipt for exchanges',
    },
  ),
  starter(
    'holiday',
    'Holiday Season',
    'Eid, Christmas and New Year. Turn it off again after the season.',
    {
      footer_text: 'Happy holidays from all of us.\nThank you for being our customer this year.',
      promotional_message: 'Giving it as a gift? Keep this receipt for an exchange.',
    },
  ),
];
