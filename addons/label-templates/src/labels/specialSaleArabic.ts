import type { LabelTemplate } from '../types.js';
import { barcode, box, rel } from '../elements.js';
import { pt, text, price, rule, defaults, wasStyle, arabicText, arabicPrice, arabicWasStyle } from './helpers.js';
import { LBL_WHITE, LBL_RED, LBL_GREEN, LBL_BLACK, LBL_ORANGE, LBL_YELLOW, LBL_NAVY, LBL_TEAL } from './themes.js';

export const LABEL_TEMPLATES_SPECIAL: readonly LabelTemplate[] = [
  {
    id: 'lbl-thermal-1-5x1-barcode',
    name: 'Barcode Label 1.5x1 in',
    category: 'labels',
    description: 'Small 1.5 x 1 inch barcode sticker. Name, price and a full barcode.',
    bestFor: '1.5x1 in thermal labels · Zebra ZD410',
    tags: ['label', 'barcode', '1.5x1', 'inch', 'small', 'thermal'],
    defaultSizeId: 'roll-thermal-1.5x1in',
    suitedSizes: ['roll', 'custom'],
    minSizeMm: { widthMm: 30, heightMm: 18 },
    themes: [LBL_WHITE, LBL_BLACK, LBL_RED],
    seedProduct: true,
    defaults: defaults('en-US', 'USD', {
      name: 'AA Battery 4pk',
      price: 299,
      sku: 'BAT-AA4',
      barcode: '0012345600012',
    }),
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          text('name', rel(size, 0.04, 0.06, 0.62, 0.38), '{name}', {
            color: t.ink,
            weight: 700,
            align: 'left',
            sizePt: pt(size.heightMm * 0.28),
          }),
          price('price', rel(size, 0.64, 0.06, 0.34, 0.44), 'price', {
            color: t.accent,
            align: 'right',
          }),
          barcode('barcode', rel(size, 0.04, 0.52, 0.94, 0.44)),
        ],
      };
    },
  },
  {
    id: 'lbl-thermal-2x1-barcode',
    name: 'Barcode Label 2x1 in',
    category: 'labels',
    description: '2 x 1 inch barcode label for retail shelves and inventory tracking.',
    bestFor: '2x1 in thermal labels · price guns · 2-inch printers',
    tags: ['label', 'barcode', '2x1', 'inch', 'thermal', 'inventory'],
    defaultSizeId: 'roll-thermal-2x1in',
    suitedSizes: ['roll', 'custom'],
    minSizeMm: { widthMm: 40, heightMm: 20 },
    themes: [LBL_WHITE, LBL_RED, LBL_BLACK],
    seedProduct: true,
    defaults: defaults('en-US', 'USD', {
      name: 'Instant Noodles',
      price: 149,
      sku: 'NDL-INST',
      barcode: '8850987654329',
    }),
    build(size, t) {
      return {
        background: {
          fill: t.paper,
          borderColor: '#d7dce3',
          borderWidthMm: 0.2,
        },
        elements: [
          text('name', rel(size, 0.04, 0.06, 0.56, 0.42), '{name}', {
            color: t.ink,
            weight: 700,
            align: 'left',
            sizePt: pt(size.heightMm * 0.3),
          }),
          price('price', rel(size, 0.6, 0.04, 0.38, 0.48), 'price', {
            color: t.accent,
            align: 'right',
          }),
          barcode('barcode', rel(size, 0.04, 0.54, 0.92, 0.42)),
        ],
      };
    },
  },
  {
    id: 'lbl-thermal-2-25x1-25-barcode',
    name: 'Barcode Label 2.25x1.25 in',
    category: 'labels',
    description:
      '2.25 x 1.25 inch barcode label - the de-facto standard for most thermal desktop label printers.',
    bestFor: '2.25x1.25 in thermal labels · Zebra · Honeywell',
    tags: ['label', 'barcode', '2.25x1.25', 'inch', 'thermal', 'standard'],
    defaultSizeId: 'roll-thermal-2.25x1.25in',
    suitedSizes: ['roll', 'custom'],
    minSizeMm: { widthMm: 50, heightMm: 28 },
    themes: [LBL_WHITE, LBL_BLACK, LBL_RED, LBL_GREEN],
    seedProduct: true,
    defaults: defaults('en-US', 'USD', {
      name: 'Bottled Spring Water 500ml',
      price: 129,
      sku: 'WTR-500ML',
      barcode: '0049000042566',
    }),
    build(size, t) {
      return {
        background: {
          fill: t.paper,
          borderColor: '#d7dce3',
          borderWidthMm: 0.2,
        },
        elements: [
          box('accent-edge', rel(size, 0, 0, 0.008, 1), t.accent),
          text('name', rel(size, 0.04, 0.06, 0.6, 0.38), '{name}', {
            color: t.ink,
            weight: 700,
            align: 'left',
            valign: 'top',
          }),
          price('price', rel(size, 0.64, 0.06, 0.34, 0.46), 'price', {
            color: t.accent,
            align: 'right',
          }),
          barcode('barcode', rel(size, 0.04, 0.52, 0.56, 0.42)),
          text('sku', rel(size, 0.62, 0.62, 0.36, 0.26), '{sku}', {
            color: t.muted,
            align: 'right',
            sizePt: pt(size.heightMm * 0.18),
          }),
        ],
      };
    },
  },
];

export const LABEL_TEMPLATES_SALE: readonly LabelTemplate[] = [
  {
    id: 'lbl-sale-sticker-62mm',
    name: 'Sale Sticker 62 mm Roll',
    category: 'labels',
    description:
      'Vibrant was/now sale sticker for 62 mm Brother rolls. Bold price, was price and name.',
    bestFor: 'Brother DK-22205 (62 mm continuous) · QL-700 / QL-800',
    tags: ['label', 'sale', 'was now', 'brother', '62mm', 'continuous'],
    defaultSizeId: 'shelf-60x30',
    suitedSizes: ['roll', 'grocery', 'custom'],
    minSizeMm: { widthMm: 40, heightMm: 24 },
    themes: [LBL_RED, LBL_ORANGE, LBL_YELLOW],
    seedProduct: true,
    defaults: defaults('en-US', 'USD', {
      name: 'Cheddar Cheese 400g',
      price: 599,
      oldPrice: 849,
      sku: 'CHE-400',
      barcode: '5000077007488',
    }),
    build(size, t) {
      const onAccent = t.id === 'lbl-yellow';
      return {
        background: {
          fill: onAccent ? t.accent : t.paper,
          borderColor: t.accent,
          borderWidthMm: 0.5,
        },
        elements: [
          box('header', rel(size, 0, 0, 1, 0.2), onAccent ? '#d92c2c' : t.accent),
          text('offer-text', rel(size, 0.04, 0.02, 0.6, 0.16), 'SPECIAL OFFER', {
            color: '#ffffff',
            weight: 700,
            align: 'left',
            letterSpacing: 80,
            sizePt: pt(size.heightMm * 0.13),
          }),
          text('name', rel(size, 0.04, 0.24, 0.72, 0.24), '{name}', {
            color: onAccent ? t.accentInk : t.ink,
            weight: 700,
            align: 'left',
            valign: 'top',
          }),
          price('was', rel(size, 0.04, 0.52, 0.32, 0.16), 'oldPrice', {
            ...wasStyle(t, { align: 'left' }),
          }),
          price('price', rel(size, 0.36, 0.44, 0.62, 0.38), 'price', {
            color: onAccent ? t.accentInk : t.accent,
            align: 'right',
          }),
          text('sku', rel(size, 0.04, 0.88, 0.4, 0.1), '{sku}', {
            color: t.muted,
            align: 'left',
            sizePt: pt(size.heightMm * 0.09),
          }),
        ],
      };
    },
  },
  {
    id: 'lbl-clearance-dot-label',
    name: 'Clearance Dot Label',
    category: 'labels',
    description:
      'A bright clearance sticker for end-of-line or damaged stock. Huge CLEARANCE banner and price.',
    bestFor: '50x30 mm · 60x40 mm · 40x30 mm thermal rolls',
    tags: ['label', 'clearance', 'sale', 'sticker', 'thermal'],
    defaultSizeId: 'roll-thermal-50x30mm',
    suitedSizes: ['roll', 'custom'],
    minSizeMm: { widthMm: 38, heightMm: 24 },
    themes: [LBL_RED, LBL_ORANGE, LBL_YELLOW],
    seedProduct: true,
    defaults: defaults('en-US', 'USD', {
      name: 'Mixed Nuts 200g',
      price: 299,
      oldPrice: 699,
      sku: 'NUT-MIX',
    }),
    build(size, t) {
      const bannerFill = t.id === 'lbl-yellow' ? '#d92c2c' : t.accent;
      return {
        background: { fill: t.id === 'lbl-yellow' ? t.accent : t.paper },
        elements: [
          box('header', rel(size, 0, 0, 1, 0.24), bannerFill),
          text('clearance-text', rel(size, 0.04, 0.02, 0.92, 0.2), 'CLEARANCE', {
            color: '#ffffff',
            weight: 700,
            align: 'center',
            letterSpacing: 120,
          }),
          text('name', rel(size, 0.04, 0.28, 0.92, 0.24), '{name}', {
            color: t.id === 'lbl-yellow' ? t.accentInk : t.ink,
            weight: 700,
            align: 'center',
          }),
          price('was', rel(size, 0.04, 0.56, 0.46, 0.18), 'oldPrice', {
            ...wasStyle(t, { align: 'center' }),
          }),
          price('price', rel(size, 0.5, 0.5, 0.48, 0.32), 'price', {
            color: bannerFill,
            align: 'right',
          }),
        ],
      };
    },
  },
];

export const LABEL_TEMPLATES_ARABIC: readonly LabelTemplate[] = [
  {
    id: 'lbl-arabic-price-sticker',
    name: 'بطاقة سعر عربية',
    category: 'labels',
    description: 'بطاقة سعر عربية للطابعات الحرارية وطابعات Brother QL. اسم المنتج والسعر بالعربي.',
    bestFor: 'لفائف بروذر Brother DK · طابعات الحرارية 40x30 · 50x30',
    tags: ['label', 'arabic', 'عربي', 'سعر', 'rtl', 'brother', 'thermal'],
    defaultSizeId: 'roll-thermal-50x30mm',
    suitedSizes: ['roll', 'custom'],
    minSizeMm: { widthMm: 36, heightMm: 20 },
    themes: [LBL_RED, LBL_GREEN, LBL_BLACK, LBL_ORANGE],
    rtl: true,
    seedProduct: true,
    defaults: defaults('ar-EG', 'EGP', {
      name: 'زيت زيتون بكر 1 لتر',
      nameAr: 'زيت زيتون بكر ممتاز',
      price: 18999,
      oldPrice: 25000,
      sku: 'OO-EV-1L',
      barcode: '6223002001002',
      category: 'بقالة',
    }),
    build(size, t) {
      return {
        background: {
          fill: t.paper,
          borderColor: '#d7dce3',
          borderWidthMm: 0.25,
        },
        elements: [
          box('header', rel(size, 0, 0, 1, 0.2), t.accent),
          arabicText('category', rel(size, 0.04, 0.02, 0.92, 0.16), '{category}', {
            color: t.accentInk,
            weight: 700,
            align: 'right',
            letterSpacing: 40,
            sizePt: pt(size.heightMm * 0.13),
          }),
          arabicText('name', rel(size, 0.04, 0.24, 0.7, 0.28), '{nameAr}', {
            color: t.ink,
            weight: 700,
            align: 'right',
          }),
          arabicPrice(
            'was',
            rel(size, 0.04, 0.56, 0.28, 0.16),
            'oldPrice',
            arabicWasStyle(t, { align: 'right' }),
          ),
          arabicPrice('price', rel(size, 0.34, 0.48, 0.62, 0.24), 'price', {
            color: t.accent,
            align: 'right',
          }),
          barcode('barcode', rel(size, 0.02, 0.72, 0.6, 0.24)),
          arabicText('sku', rel(size, 0.64, 0.82, 0.34, 0.12), '{sku}', {
            color: t.muted,
            align: 'right',
            sizePt: pt(size.heightMm * 0.1),
          }),
        ],
      };
    },
  },
  {
    id: 'lbl-arabic-shipping',
    name: 'بطاقة شحن عربية',
    category: 'labels',
    description: 'بطاقة شحن باللغتين العربية والإنجليزية للطلبات الإلكترونية والتوصيل.',
    bestFor: 'بروذر DK-11202 (62x100 ملم) · لفائف الشحن الحرارية',
    tags: ['label', 'shipping', 'arabic', 'عربي', 'شحن', 'rtl', 'bilingual'],
    defaultSizeId: 'roll-dk-11202',
    suitedSizes: ['roll', 'custom'],
    minSizeMm: { widthMm: 50, heightMm: 70 },
    themes: [LBL_NAVY, LBL_BLACK, LBL_TEAL],
    rtl: true,
    seedProduct: true,
    defaults: defaults('ar-EG', 'EGP', {
      name: 'أحمد محمد الكريم, 45 شارع التحرير, القاهرة 11511',
      price: 0,
      brand: 'متجر LinearBits · القاهرة',
      nameAr: 'أحمد محمد الكريم',
      category: 'STANDARD',
      sku: 'ORD-EG-2024-0847',
      barcode: '6223000000847',
      note: 'يرجى التسليم للعنوان فقط',
    }),
    build(size, t) {
      const isUpright = size.heightMm > size.widthMm;
      const hdr = isUpright ? 0.12 : 0.18;
      return {
        background: {
          fill: t.paper,
          borderColor: '#16191d',
          borderWidthMm: 0.6,
        },
        elements: [
          box('header', rel(size, 0, 0, 1, hdr), t.accent),
          arabicText('carrier', rel(size, 0.04, 0.01, 0.92, hdr - 0.01), '{category}', {
            color: t.accentInk,
            weight: 700,
            align: 'right',
            letterSpacing: 80,
          }),
          arabicText('from-lbl', rel(size, 0.04, hdr + 0.02, 0.16, 0.05), 'من', {
            color: t.muted,
            weight: 700,
            align: 'right',
            sizePt: pt(size.heightMm * 0.04),
          }),
          arabicText(
            'sender',
            rel(size, 0.04, hdr + 0.08, 0.92, isUpright ? 0.1 : 0.14),
            '{brand}',
            {
              color: t.ink,
              align: 'right',
              sizePt: pt(size.heightMm * (isUpright ? 0.04 : 0.06)),
            },
          ),
          rule('divider', rel(size, 0.04, hdr + (isUpright ? 0.2 : 0.25), 0.92, 0.006), '#d7dce3'),
          arabicText(
            'to-lbl',
            rel(size, 0.04, hdr + (isUpright ? 0.23 : 0.28), 0.08, 0.05),
            'إلى',
            {
              color: t.muted,
              weight: 700,
              align: 'right',
              sizePt: pt(size.heightMm * 0.04),
            },
          ),
          arabicText(
            'recipient',
            rel(size, 0.04, hdr + (isUpright ? 0.29 : 0.35), 0.92, isUpright ? 0.26 : 0.22),
            '{name}',
            {
              color: t.ink,
              weight: 700,
              align: 'right',
              sizePt: pt(size.heightMm * (isUpright ? 0.055 : 0.075)),
            },
          ),
          arabicText(
            'note',
            rel(
              size,
              isUpright ? 0.04 : 0.52,
              hdr + (isUpright ? 0.57 : 0.59),
              isUpright ? 0.92 : 0.44,
              isUpright ? 0.06 : 0.07,
            ),
            '{note}',
            {
              color: t.muted,
              align: 'right',
              sizePt: pt(size.heightMm * (isUpright ? 0.04 : 0.05)),
            },
          ),
          arabicText(
            'order-ref',
            rel(
              size,
              isUpright ? 0.04 : 0.52,
              hdr + (isUpright ? 0.64 : 0.68),
              isUpright ? 0.55 : 0.44,
              isUpright ? 0.055 : 0.06,
            ),
            '{sku}',
            {
              color: t.muted,
              align: isUpright ? 'left' : 'right',
              sizePt: pt(size.heightMm * (isUpright ? 0.036 : 0.045)),
            },
          ),
          // Lying down, it sits left of the note on this right-to-left label.
          barcode(
            'barcode',
            isUpright
              ? rel(size, 0.04, hdr + 0.71, 0.92, 0.13)
              : rel(size, 0.04, hdr + 0.59, 0.44, 0.19),
          ),
        ],
      };
    },
  },
  {
    id: 'lbl-arabic-product-60x40',
    name: 'بطاقة منتج عربية 60x40',
    category: 'labels',
    description: 'بطاقة منتج ثنائية اللغة (عربي وإنجليزي) مع الباركود والسعر للطابعات الحرارية.',
    bestFor: 'لفائف 60x40 ملم · طابعات حرارية 3 إنش',
    tags: ['label', 'product', 'arabic', 'عربي', 'bilingual', 'rtl', '60x40'],
    defaultSizeId: 'roll-thermal-60x40mm',
    suitedSizes: ['roll', 'custom'],
    minSizeMm: { widthMm: 48, heightMm: 28 },
    themes: [LBL_GREEN, LBL_RED, LBL_NAVY, LBL_BLACK],
    rtl: true,
    seedProduct: true,
    defaults: defaults('ar-SA', 'SAR', {
      name: 'Medjool Dates 500g',
      nameAr: 'تمر مجدول فاخر 500 غ',
      price: 3500,
      oldPrice: 4800,
      sku: 'TMR-MJD-500',
      barcode: '6291103050557',
      category: 'تمور',
    }),
    build(size, t) {
      return {
        background: {
          fill: t.paper,
          borderColor: '#d7dce3',
          borderWidthMm: 0.25,
        },
        elements: [
          box('header', rel(size, 0, 0, 1, 0.2), t.accent),
          arabicText('category', rel(size, 0.04, 0.02, 0.92, 0.16), '{category}', {
            color: t.accentInk,
            weight: 700,
            align: 'right',
            sizePt: pt(size.heightMm * 0.14),
          }),
          arabicText('name-ar', rel(size, 0.04, 0.22, 0.92, 0.22), '{nameAr}', {
            color: t.ink,
            weight: 700,
            align: 'right',
          }),
          text('name-en', rel(size, 0.04, 0.44, 0.92, 0.12), '{name}', {
            color: t.muted,
            align: 'left',
            sizePt: pt(size.heightMm * 0.1),
          }),
          arabicPrice(
            'was',
            rel(size, 0.56, 0.82, 0.4, 0.13),
            'oldPrice',
            arabicWasStyle(t, { align: 'right' }),
          ),
          arabicPrice('price', rel(size, 0.56, 0.57, 0.4, 0.25), 'price', {
            color: t.accent,
            align: 'right',
          }),
          barcode('barcode', rel(size, 0.03, 0.58, 0.5, 0.38)),
        ],
      };
    },
  },
];
