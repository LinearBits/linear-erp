import { currencyDecimals } from '../checkout';
import { DOTS_PER_COLUMN, encodeZatcaTlvBase64, EscPosBuilder } from './escpos';
import type { OrderType } from '../tableService';
import type { RasterRenderer } from './raster';

export type ReceiptLanguage = 'en' | 'ar' | 'bilingual';

export interface EscPosReceiptItem {
  readonly name: string;
  readonly quantity: number;
  /** What the goods are measured in ("kg"); unset for goods sold by the piece. */
  readonly unit?: string | undefined;
  readonly unitPrice: number;
  readonly total: number;
  readonly discount?: number | undefined;
  readonly note?: string | undefined;
  /** The company's service charge, named in the receipt's language. */
  readonly serviceCharge?: boolean | undefined;
}

export interface EscPosReceiptData {
  readonly store: {
    readonly name: string;
    readonly address?: string | undefined;
    readonly phone?: string | undefined;
    readonly taxId?: string | undefined;
  };
  readonly receipt: {
    readonly number: string;
    readonly date: string;
    readonly time: string;
    readonly timestampIso?: string | undefined;
    readonly cashier?: string | undefined;
    readonly register?: string | undefined;
    readonly customer?: string | undefined;
    readonly orderType?: OrderType | undefined;
  };
  readonly items: readonly EscPosReceiptItem[];
  readonly totals: {
    readonly subtotal: number;
    readonly discount?: number | undefined;
    readonly tax: number;
    readonly tip?: number | undefined;
    readonly total: number;
    readonly taxIncluded?: boolean | undefined;
  };
  readonly payments: readonly {
    readonly method: string;
    readonly amount: number;
    readonly reference?: string | undefined;
  }[];
  readonly change?: number | undefined;
  readonly footer?: readonly string[] | undefined;
  readonly barcode?: string | undefined;
  readonly qrData?: string | undefined;
}

export interface EscPosReceiptOptions {
  /** Paper width in columns (32 for 58mm, 48 for 80mm). */
  readonly width?: number | undefined;
  readonly cut?: boolean | undefined;
  readonly openDrawer?: boolean | undefined;
  readonly currency?: string | undefined;
  readonly decimals?: number | undefined;
  readonly language?: ReceiptLanguage | undefined;
  /** Draws the rows the printer has no characters for (Arabic); a canvas unless a test passes its own. */
  readonly raster?: RasterRenderer | null | undefined;
}

interface ReceiptStrings {
  readonly receipt: string;
  readonly cashier: string;
  readonly register: string;
  readonly customer: string;
  readonly item: string;
  readonly qtyTotal: string;
  readonly discount: string;
  readonly subtotal: string;
  readonly tax: string;
  readonly taxIncluded: string;
  readonly tip: string;
  readonly total: string;
  readonly change: string;
  readonly order: string;
  readonly orderTypes: Readonly<Record<OrderType, string>>;
  readonly serviceCharge: string;
  readonly footer: readonly string[];
}

const LABELS: Readonly<Record<ReceiptLanguage, ReceiptStrings>> = {
  en: {
    receipt: 'Receipt',
    cashier: 'Cashier',
    register: 'Register',
    customer: 'Customer',
    item: 'Item',
    qtyTotal: 'Qty Total',
    discount: 'Discount',
    subtotal: 'Subtotal',
    tax: 'Tax',
    taxIncluded: 'VAT included',
    tip: 'Tip',
    total: 'TOTAL',
    change: 'Change',
    order: 'Order',
    orderTypes: { dine_in: 'Dine in', takeaway: 'Takeaway', delivery: 'Delivery' },
    serviceCharge: 'Service charge',
    footer: ['Thank you for your purchase!', 'Please come again'],
  },
  ar: {
    receipt: 'الإيصال',
    cashier: 'أمين الصندوق',
    register: 'نقطة البيع',
    customer: 'العميل',
    item: 'الصنف',
    qtyTotal: 'الكمية الإجمالي',
    discount: 'الخصم',
    subtotal: 'المجموع الفرعي',
    tax: 'الضريبة',
    taxIncluded: 'شامل ضريبة القيمة المضافة',
    tip: 'الإكرامية',
    total: 'الإجمالي',
    change: 'الباقي',
    order: 'نوع الطلب',
    orderTypes: { dine_in: 'داخل المطعم', takeaway: 'سفري', delivery: 'توصيل' },
    serviceCharge: 'رسوم الخدمة',
    footer: ['شكراً لتسوقكم معنا!', 'نتطلع لزيارتكم مرة أخرى'],
  },
  bilingual: {
    receipt: 'Receipt / الإيصال',
    cashier: 'Cashier / الكاشير',
    register: 'Register / الصندوق',
    customer: 'Customer / العميل',
    item: 'Item / الصنف',
    qtyTotal: 'Total / الإجمالي',
    discount: 'Discount / الخصم',
    subtotal: 'Subtotal / الفرعي',
    tax: 'VAT / الضريبة',
    taxIncluded: 'VAT incl. / شامل الضريبة',
    tip: 'Tip / الإكرامية',
    total: 'TOTAL / الإجمالي',
    change: 'Change / الباقي',
    order: 'Order / الطلب',
    orderTypes: {
      dine_in: 'Dine in / داخل المطعم',
      takeaway: 'Takeaway / سفري',
      delivery: 'Delivery / توصيل',
    },
    serviceCharge: 'Service charge / رسوم الخدمة',
    footer: ['Thank you! / شكراً لتسوقكم معنا!'],
  },
};

const ARABIC_UNITS: Readonly<Record<string, string>> = {
  kg: 'كجم',
  g: 'جم',
  l: 'لتر',
  ml: 'مل',
  lb: 'رطل',
  oz: 'أونصة',
  m: 'متر',
};

function fmtQty(n: number): string {
  return Number.isInteger(n) ? String(n) : n.toFixed(3).replace(/\.?0+$/, '');
}

/** Builds a raw ESC/POS binary buffer for a 58mm or 80mm thermal receipt printer. */
export function buildEscPosReceipt(
  data: EscPosReceiptData,
  options: EscPosReceiptOptions = {},
): Uint8Array {
  const width = options.width ?? 48;
  const currency = options.currency ?? '$';
  const decimals = options.decimals ?? currencyDecimals(currency);
  const lang = options.language ?? 'en';
  const s = LABELS[lang];
  const prefix = currency.length > 1 ? `${currency} ` : currency;
  const fmt = (n: number) => `${prefix}${n.toFixed(decimals)}`;

  const b = new EscPosBuilder({ dots: width * DOTS_PER_COLUMN, raster: options.raster });

  b.align('center').size('double').bold().line(data.store.name).bold(false).size('normal');
  if (data.store.address) b.line(data.store.address);
  if (data.store.phone) b.line(`Tel: ${data.store.phone}`);
  if (data.store.taxId) {
    b.line(
      lang === 'en' ? `Tax ID: ${data.store.taxId}` : `VAT / الرقم الضريبي: ${data.store.taxId}`,
    );
  }

  b.emptyLine().align('left').separator('-', width);

  b.twoColumns(`${s.receipt}: ${data.receipt.number}`, data.receipt.date, width);
  b.twoColumns(
    data.receipt.cashier ? `${s.cashier}: ${data.receipt.cashier}` : '',
    data.receipt.time,
    width,
  );
  if (data.receipt.register) b.line(`${s.register}: ${data.receipt.register}`);
  if (data.receipt.customer) b.line(`${s.customer}: ${data.receipt.customer}`);
  if (data.receipt.orderType) b.line(`${s.order}: ${s.orderTypes[data.receipt.orderType]}`);

  b.separator('-', width);
  b.bold().twoColumns(s.item, s.qtyTotal, width).bold(false).separator('.', width);

  const maxNameLen = Math.max(10, width - 20);
  for (const line of data.items) {
    const item = line.serviceCharge
      ? { ...line, name: line.name.replace(/^Service charge/, s.serviceCharge) }
      : line;
    const qtyStr = item.quantity === 1 ? '' : `${fmtQty(item.quantity)}x`;
    const priceStr = fmt(item.total);
    if (item.unit) {
      const unit = (lang === 'ar' && ARABIC_UNITS[item.unit]) || item.unit;
      b.line(item.name);
      b.twoColumns(
        `  ${fmtQty(item.quantity)} ${unit} @ ${fmt(item.unitPrice)}/${unit}`,
        priceStr,
        width,
      );
    } else if ([...item.name].length > maxNameLen) {
      b.line(item.name);
      b.twoColumns(`  ${qtyStr} @ ${fmt(item.unitPrice)}`, priceStr, width);
    } else {
      b.twoColumns(item.name, (qtyStr ? `${qtyStr} ` : '') + priceStr, width);
    }
    if (item.discount && item.discount > 0) {
      b.line(`  ${s.discount}: -${fmt(item.discount)}`);
    }
    if (item.note) {
      b.line(`  * ${item.note}`);
    }
  }

  b.separator('-', width);
  b.twoColumns(s.subtotal, fmt(data.totals.subtotal), width);
  if (data.totals.discount && data.totals.discount > 0) {
    b.twoColumns(s.discount, `-${fmt(data.totals.discount)}`, width);
  }
  b.twoColumns(data.totals.taxIncluded ? s.taxIncluded : s.tax, fmt(data.totals.tax), width);
  if (data.totals.tip && data.totals.tip > 0) {
    b.twoColumns(s.tip, fmt(data.totals.tip), width);
  }

  b.separator('-', width)
    .bold()
    .size('double-height')
    .twoColumns(s.total, fmt(data.totals.total), width)
    .size('normal')
    .bold(false)
    .separator('-', width);

  for (const payment of data.payments) {
    const label = payment.method.charAt(0).toUpperCase() + payment.method.slice(1);
    b.twoColumns(label, fmt(payment.amount), width);
    if (payment.reference) b.line(`  Ref: ${payment.reference}`);
  }

  if (data.change !== undefined && data.change > 0) {
    b.bold().twoColumns(s.change, fmt(data.change), width).bold(false);
  }

  b.separator('-', width).emptyLine().align('center');
  for (const line of data.footer ?? s.footer) {
    b.line(line);
  }
  b.emptyLine();

  const qrPayload =
    data.qrData?.trim() ||
    (data.store.taxId
      ? encodeZatcaTlvBase64({
          sellerName: data.store.name,
          taxNumber: data.store.taxId,
          timestampIso: data.receipt.timestampIso ?? new Date().toISOString(),
          totalWithVat: data.totals.total.toFixed(decimals),
          vatTotal: data.totals.tax.toFixed(decimals),
        })
      : '');
  if (qrPayload) {
    b.align('center').qrCode(qrPayload);
  }
  if (data.barcode) {
    b.align('center').barcode(data.barcode);
  }

  b.emptyLine().emptyLine();
  if (options.openDrawer) b.openDrawer();
  if (options.cut !== false) b.cut();
  return b.build();
}
