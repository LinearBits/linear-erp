import type { Frame, PriceStyle, ShapeElement, TextElement } from '../model.js';
import type { LabelTemplate } from '../types.js';
import { TEMPLATE_PT_PER_MM, onSaleOnly, rel, shape } from '../elements.js';
import { pt, text, price, photo, line, arabicWasStyle, defaults, THURSDAY_GOLD, onPoster, splash } from './helpers.js';
import { SOUQ_RED, SOUQ_GREEN, RAMADAN_NAVY, RAMADAN_EMERALD, EID_TURQUOISE, EID_BERRY, WHITE_FRIDAY, WHITE_FRIDAY_MAGENTA, FASHION_SAND, FASHION_ROSE, TECH_BLUE, TECH_LIME, FRESH_CITRUS, FRESH_MINT, OPENING_RED, OPENING_BLUE, SCHOOL_BLUE, SCHOOL_CORAL, THURSDAY_TEAL, THURSDAY_NAVY } from './themes.js';

export const arabicPostersPart1 = [
  {
    id: 'arabic-weekly-grocery',
    name: 'عروض الأسبوع',
    category: 'ads',
    description: 'نشرة عربية واضحة للعروض الأسبوعية مع صورة كبيرة وسعر بارز وشارة خصم.',
    bestFor: 'عروض السوبرماركت والبقالة الأسبوعية',
    tags: ['عربي', 'عروض الأسبوع', 'بقالة', 'سوبرماركت', 'grocery', 'weekly', 'rtl'],
    defaultSizeId: 'sign-a4',
    suitedSizes: ['sign', 'custom'],
    themes: [SOUQ_RED, SOUQ_GREEN],
    rtl: true,
    defaults: defaults('ar-SA', 'SAR', {
      name: 'Extra virgin olive oil',
      nameAr: 'زيت زيتون بكر ممتاز',
      price: 2995,
      oldPrice: 3995,
      packQty: 750,
      unit: 'ml',
      category: 'المواد الغذائية',
      note: 'الكمية محدودة',
      validUntil: 'نهاية الأسبوع',
    }),
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          shape('header', rel(size, 0, 0, 1, 0.15), t.accent),
          text('store', rel(size, 0.55, 0.025, 0.39, 0.045), '{store}', {
            color: t.accentInk,
            weight: 700,
          }),
          text('headline', rel(size, 0.06, 0.065, 0.88, 0.065), 'عروض الأسبوع', {
            color: t.accentInk,
            weight: 700,
            sizePt: pt(size.heightMm * 0.055),
          }),
          shape('photo-card', rel(size, 0.05, 0.18, 0.9, 0.45), '#ffffff', 'rect', {
            radiusMm: 5,
            stroke: { color: '#dfe7df', widthMm: 0.55, dash: 'solid' },
          }),
          photo('product-photo', rel(size, 0.075, 0.2, 0.85, 0.41)),
          shape('discount', rel(size, 0.065, 0.14, 0.24, 0.18), t.accent, 'starburst', {
            points: 18,
          }),
          text('discount-copy', rel(size, 0.09, 0.185, 0.19, 0.08), 'خصم {pctOff}٪', {
            color: t.accentInk,
            weight: 700,
            align: 'center',
          }),
          text('product', rel(size, 0.42, 0.66, 0.52, 0.08), '{nameAr}', {
            color: t.ink,
            weight: 700,
            sizePt: pt(size.heightMm * 0.065),
          }),
          price(
            'old-price',
            rel(size, 0.62, 0.75, 0.32, 0.06),
            'oldPrice',
            arabicWasStyle(t, { sizePt: pt(size.heightMm * 0.045) }),
          ),
          price('price', rel(size, 0.34, 0.79, 0.6, 0.15), 'price', {
            color: t.accent,
            weight: 700,
            sizePt: pt(size.heightMm * 0.13),
          }),
          text('validity', rel(size, 0.06, 0.945, 0.88, 0.035), 'العرض ساري حتى {validUntil}', {
            color: t.muted,
            align: 'center',
            sizePt: pt(size.heightMm * 0.03),
          }),
        ],
      };
    },
  },
  {
    id: 'arabic-ramadan-lantern',
    name: 'ليالي رمضان',
    category: 'seasonal',
    description: 'تصميم رمضاني أصلي بدرجات الليل والذهب مع إيقاع هندسي وفانوس تجريدي.',
    bestFor: 'عروض رمضان والمواد الغذائية والهدايا',
    tags: ['عربي', 'رمضان', 'فانوس', 'ramadan', 'seasonal', 'rtl'],
    defaultSizeId: 'sign-a4',
    suitedSizes: ['sign', 'custom'],
    themes: [RAMADAN_NAVY, RAMADAN_EMERALD],
    rtl: true,
    defaults: defaults('ar-AE', 'AED', {
      name: 'Premium dates gift box',
      nameAr: 'علبة تمر فاخر',
      price: 4500,
      oldPrice: 6000,
      packQty: 1,
      unit: 'pack',
      category: 'ضيافة رمضان',
      note: 'رمضان كريم',
      validUntil: 'آخر أيام رمضان',
    }),
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          shape('gold-rail', rel(size, 0.91, 0, 0.09, 1), t.accent),
          shape('moon', rel(size, 0.08, 0.04, 0.2, 0.14), t.accent, 'ellipse'),
          shape('moon-cut', rel(size, 0.055, 0.025, 0.17, 0.125), t.paper, 'ellipse'),
          line('lantern-cord', rel(size, 0.77, 0, 0.003, 0.08), t.accent, 0.7),
          shape('lantern', rel(size, 0.715, 0.07, 0.115, 0.12), t.accent, 'rect', {
            radiusMm: 3,
          }),
          text('kareem', rel(size, 0.31, 0.055, 0.56, 0.07), 'رمضان كريم', {
            color: t.ink,
            weight: 700,
            sizePt: pt(size.heightMm * 0.06),
          }),
          text('headline', rel(size, 0.12, 0.15, 0.75, 0.08), 'ليالي رمضان', {
            color: t.accent,
            weight: 700,
            sizePt: pt(size.heightMm * 0.072),
          }),
          shape('photo-glow', rel(size, 0.09, 0.25, 0.78, 0.42), '#ffffff', 'rect', {
            radiusMm: 6,
            opacity: 0.96,
          }),
          photo('product-photo', rel(size, 0.115, 0.27, 0.73, 0.38)),
          text('product', rel(size, 0.42, 0.7, 0.45, 0.07), '{nameAr}', {
            color: t.ink,
            weight: 700,
          }),
          text('save', rel(size, 0.11, 0.7, 0.27, 0.055), 'وفّر {save}', {
            color: t.accent,
            weight: 700,
            align: 'center',
          }),
          price('price', rel(size, 0.27, 0.77, 0.6, 0.16), 'price', {
            color: t.accent,
            sizePt: pt(size.heightMm * 0.14),
          }),
          price(
            'old-price',
            rel(size, 0.1, 0.81, 0.2, 0.06),
            'oldPrice',
            arabicWasStyle(t, { align: 'center' }),
          ),
          text('footer', rel(size, 0.1, 0.95, 0.77, 0.03), 'تسوّق بفرح • {store}', {
            color: t.muted,
            align: 'center',
            sizePt: pt(size.heightMm * 0.027),
          }),
        ],
      };
    },
  },
  {
    id: 'arabic-eid-celebration',
    name: 'فرحة العيد',
    category: 'seasonal',
    description: 'بطاقة عيد مرحة بأقواس وزخارف نقطية ومساحة منتج نظيفة قابلة للتبديل.',
    bestFor: 'هدايا العيد والحلويات والعروض العائلية',
    tags: ['عربي', 'العيد', 'عيد مبارك', 'eid', 'gifts', 'rtl'],
    defaultSizeId: 'sign-a5',
    suitedSizes: ['sign', 'custom'],
    themes: [EID_TURQUOISE, EID_BERRY],
    rtl: true,
    defaults: defaults('ar-EG', 'EGP', {
      name: 'Eid chocolate collection',
      nameAr: 'تشكيلة شوكولاتة العيد',
      price: 34900,
      oldPrice: 44900,
      unit: 'pack',
      category: 'هدايا العيد',
      note: 'تغليف هدية مجاني',
      validUntil: 'رابع أيام العيد',
    }),
    build(size, t) {
      return {
        background: {
          fill: t.paper,
          borderColor: t.accent,
          borderWidthMm: 1.1,
        },
        elements: [
          shape('top-arch', rel(size, 0.03, 0.02, 0.94, 0.25), t.accent, 'ellipse'),
          shape('arch-cut', rel(size, 0.1, 0.13, 0.8, 0.19), t.paper, 'ellipse'),
          text('greeting', rel(size, 0.13, 0.065, 0.74, 0.08), 'عيد مبارك', {
            color: t.accentInk,
            weight: 700,
            align: 'center',
            sizePt: pt(size.heightMm * 0.07),
          }),
          shape('confetti-one', rel(size, 0.07, 0.29, 0.035, 0.025), t.accent, 'ellipse'),
          shape('confetti-two', rel(size, 0.89, 0.33, 0.045, 0.03), t.accent, 'ellipse'),
          shape('photo-card', rel(size, 0.09, 0.27, 0.82, 0.39), '#ffffff', 'rect', {
            radiusMm: 8,
            stroke: { color: t.accent, widthMm: 0.45, dash: 'dotted' },
          }),
          photo('product-photo', rel(size, 0.12, 0.29, 0.76, 0.35)),
          text('product', rel(size, 0.13, 0.68, 0.74, 0.07), '{nameAr}', {
            color: t.ink,
            weight: 700,
            align: 'center',
          }),
          price('old-price', rel(size, 0.57, 0.76, 0.3, 0.055), 'oldPrice', arabicWasStyle(t)),
          price('price', rel(size, 0.16, 0.79, 0.71, 0.14), 'price', {
            color: t.accent,
            align: 'center',
            sizePt: pt(size.heightMm * 0.12),
          }),
          text('gift-note', rel(size, 0.16, 0.94, 0.68, 0.035), '{note}', {
            color: t.muted,
            align: 'center',
            sizePt: pt(size.heightMm * 0.03),
          }),
        ],
      };
    },
  },
  {
    id: 'arabic-white-friday',
    name: 'الجمعة البيضاء',
    category: 'sale',
    description: 'إعلان عالي التباين للجمعة البيضاء بكتلة سعر ضخمة وشارة خصم حادة.',
    bestFor: 'حملات الجمعة البيضاء والتخفيضات السريعة',
    tags: ['عربي', 'الجمعة البيضاء', 'تخفيضات', 'white friday', 'sale', 'rtl'],
    defaultSizeId: 'sign-a4',
    suitedSizes: ['sign', 'custom'],
    themes: [WHITE_FRIDAY, WHITE_FRIDAY_MAGENTA],
    rtl: true,
    defaults: defaults('ar-AE', 'AED', {
      name: 'Wireless noise-cancelling headphones',
      nameAr: 'سماعات لاسلكية عازلة للضوضاء',
      price: 29900,
      oldPrice: 54900,
      unit: 'pc',
      category: 'إلكترونيات',
      note: 'لفترة محدودة',
      validUntil: 'نفاد الكمية',
    }),
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          shape('accent-slash', rel(size, 0, 0, 0.16, 1), t.accent),
          text('eyebrow', rel(size, 0.22, 0.04, 0.7, 0.045), 'أكبر عروض السنة', {
            color: t.accent,
            weight: 700,
          }),
          text('headline', rel(size, 0.2, 0.085, 0.72, 0.105), 'الجمعة البيضاء', {
            color: t.ink,
            weight: 700,
            sizePt: pt(size.heightMm * 0.09),
          }),
          line('headline-rule', rel(size, 0.2, 0.205, 0.72, 0.003), t.accent, 1.1),
          photo('product-photo', rel(size, 0.2, 0.24, 0.72, 0.39), 'contain', 0),
          shape('discount', rel(size, 0.05, 0.18, 0.24, 0.18), t.accent, 'starburst', {
            points: 12,
          }),
          text('discount-copy', rel(size, 0.08, 0.225, 0.18, 0.08), 'خصم {pctOff}٪', {
            color: t.accentInk,
            weight: 700,
            align: 'center',
          }),
          text('product', rel(size, 0.25, 0.66, 0.67, 0.065), '{nameAr}', {
            color: t.ink,
            weight: 700,
          }),
          price('old-price', rel(size, 0.6, 0.73, 0.32, 0.055), 'oldPrice', arabicWasStyle(t)),
          price('price', rel(size, 0.24, 0.78, 0.68, 0.15), 'price', {
            color: t.accent,
            sizePt: pt(size.heightMm * 0.135),
          }),
          text('urgency', rel(size, 0.24, 0.945, 0.68, 0.035), 'لفترة محدودة • {validUntil}', {
            color: t.muted,
            align: 'center',
            sizePt: pt(size.heightMm * 0.029),
          }),
        ],
      };
    },
  },
  {
    id: 'arabic-fashion-edit',
    name: 'إطلالة الموسم',
    category: 'clothing',
    description: 'إعلان أزياء تحريري هادئ بصورة عمودية ومساحة عربية أنيقة للعلامة والسعر.',
    bestFor: 'الأزياء والعبايات والإكسسوارات',
    tags: ['عربي', 'أزياء', 'عبايات', 'fashion', 'clothing', 'rtl'],
    defaultSizeId: 'sign-a4',
    suitedSizes: ['sign', 'custom'],
    themes: [FASHION_SAND, FASHION_ROSE],
    rtl: true,
    defaults: defaults('ar-SA', 'SAR', {
      name: 'Embroidered abaya',
      nameAr: 'عباية مطرزة بقصّة عصرية',
      price: 32900,
      oldPrice: 44900,
      unit: 'pc',
      sizes: ['S', 'M', 'L', 'XL'],
      brand: 'دار الأناقة',
      category: 'أزياء نسائية',
      note: 'توصيل مجاني',
      validUntil: 'نهاية الموسم',
    }),
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          shape('photo-mat', rel(size, 0.05, 0.04, 0.53, 0.92), '#ffffff', 'rect', {
            radiusMm: 2,
          }),
          photo('product-photo', rel(size, 0.065, 0.055, 0.5, 0.89), 'cover', 1.5),
          text('brand', rel(size, 0.63, 0.07, 0.31, 0.04), '{brand}', {
            color: t.muted,
            weight: 700,
            letterSpacing: 120,
          }),
          line('brand-rule', rel(size, 0.63, 0.13, 0.31, 0.003), t.accent, 0.8),
          text('headline', rel(size, 0.63, 0.18, 0.31, 0.13), 'إطلالة\nالموسم', {
            color: t.ink,
            weight: 700,
            lineHeight: 1.05,
            sizePt: pt(size.heightMm * 0.1),
          }),
          text('product', rel(size, 0.63, 0.39, 0.31, 0.1), '{nameAr}', {
            color: t.ink,
            weight: 700,
          }),
          text('sizes', rel(size, 0.63, 0.51, 0.31, 0.045), 'المقاسات: {sizes}', {
            color: t.muted,
            sizePt: pt(size.heightMm * 0.035),
          }),
          price('old-price', rel(size, 0.63, 0.62, 0.31, 0.05), 'oldPrice', arabicWasStyle(t)),
          price('price', rel(size, 0.63, 0.68, 0.31, 0.13), 'price', {
            color: t.accent,
            sizePt: pt(size.heightMm * 0.105),
          }),
          shape('shop-band', rel(size, 0.63, 0.86, 0.31, 0.07), t.accent, 'rect', {
            radiusMm: 2,
          }),
          text('shop-now', rel(size, 0.66, 0.875, 0.25, 0.04), 'تسوّقي الآن', {
            color: t.accentInk,
            weight: 700,
            align: 'center',
          }),
        ],
      };
    },
  },
  {
    id: 'arabic-electronics-flash',
    name: 'تقنية بسعر أقوى',
    category: 'ads',
    description: 'تخطيط إلكترونيات ديناميكي بخطوط رقمية وبطاقة سعر لامعة وصورة منتج واسعة.',
    bestFor: 'الهواتف والكمبيوترات والأجهزة المنزلية',
    tags: ['عربي', 'إلكترونيات', 'تقنية', 'electronics', 'tech', 'rtl'],
    defaultSizeId: 'sign-a4-land',
    suitedSizes: ['sign', 'custom'],
    themes: [TECH_BLUE, TECH_LIME],
    rtl: true,
    defaults: defaults('ar-EG', 'EGP', {
      name: '5G smartphone 256 GB',
      nameAr: 'هاتف ذكي ٥G سعة ٢٥٦ جيجابايت',
      price: 1899900,
      oldPrice: 2199900,
      unit: 'pc',
      category: 'هواتف ذكية',
      note: 'ضمان سنتين',
      validUntil: 'نفاد الكمية',
    }),
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          line('circuit-one', rel(size, 0.04, 0.12, 0.25, 0.003), t.accent, 0.8),
          line('circuit-two', rel(size, 0.82, 0.08, 0.003, 0.22), t.accent, 0.8),
          shape('circuit-dot-one', rel(size, 0.28, 0.103, 0.025, 0.035), t.accent, 'ellipse'),
          shape('circuit-dot-two', rel(size, 0.807, 0.28, 0.025, 0.035), t.accent, 'ellipse'),
          text('headline', rel(size, 0.55, 0.08, 0.39, 0.11), 'تقنية بسعر أقوى', {
            color: t.ink,
            weight: 700,
            sizePt: pt(size.heightMm * 0.09),
          }),
          text('warranty', rel(size, 0.57, 0.21, 0.37, 0.045), '{note}', {
            color: t.accent,
            weight: 700,
          }),
          shape('photo-card', rel(size, 0.05, 0.19, 0.46, 0.67), '#ffffff', 'rect', {
            radiusMm: 5,
          }),
          photo('product-photo', rel(size, 0.075, 0.22, 0.41, 0.61)),
          text('product', rel(size, 0.55, 0.32, 0.39, 0.1), '{nameAr}', {
            color: t.ink,
            weight: 700,
          }),
          shape('discount-pill', rel(size, 0.7, 0.45, 0.24, 0.09), t.accent, 'rect', {
            radiusMm: 20,
          }),
          text('discount', rel(size, 0.73, 0.47, 0.18, 0.05), 'خصم {pctOff}٪', {
            color: t.accentInk,
            weight: 700,
            align: 'center',
          }),
          price('old-price', rel(size, 0.72, 0.58, 0.22, 0.06), 'oldPrice', arabicWasStyle(t)),
          price('price', rel(size, 0.53, 0.64, 0.41, 0.17), 'price', {
            color: t.accent,
            sizePt: pt(size.heightMm * 0.145),
          }),
          text('cta', rel(size, 0.55, 0.84, 0.39, 0.05), 'اطلبه الآن من {store}', {
            color: t.muted,
            align: 'center',
          }),
        ],
      };
    },
  },
  {
    id: 'arabic-fresh-market',
    name: 'طازج كل يوم',
    category: 'grocery',
    description: 'إعلان سوق طازج بألوان طبيعية وشكل عضوي وسعر مناسب للبيع بالوزن.',
    bestFor: 'الخضار والفواكه والمخابز والمنتجات الطازجة',
    tags: ['عربي', 'سوق طازج', 'خضار', 'فواكه', 'fresh market', 'rtl'],
    defaultSizeId: 'sign-a5',
    suitedSizes: ['grocery', 'sign', 'custom'],
    minSizeMm: { widthMm: 74, heightMm: 52 },
    themes: [FRESH_CITRUS, FRESH_MINT],
    rtl: true,
    defaults: defaults('ar-MA', 'MAD', {
      name: 'Fresh Moroccan oranges',
      nameAr: 'برتقال مغربي طازج',
      price: 1290,
      oldPrice: 1690,
      packQty: 1,
      unit: 'kg',
      origin: 'المغرب',
      category: 'فواكه طازجة',
      note: 'مختار اليوم',
      validUntil: 'حسب التوفر',
    }),
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          shape('leaf-one', rel(size, 0.78, 0.01, 0.22, 0.17), t.accent, 'ellipse', {
            opacity: 0.18,
          }),
          shape('leaf-two', rel(size, -0, 0.43, 0.19, 0.14), t.accent, 'ellipse', {
            opacity: 0.16,
          }),
          text('headline', rel(size, 0.39, 0.055, 0.55, 0.09), 'طازج كل يوم', {
            color: t.ink,
            weight: 700,
            sizePt: pt(size.heightMm * 0.075),
          }),
          text('subhead', rel(size, 0.51, 0.15, 0.43, 0.045), 'من المزرعة إلى مائدتك', {
            color: t.accent,
            weight: 700,
          }),
          shape('photo-blob', rel(size, 0.07, 0.21, 0.86, 0.43), '#ffffff', 'ellipse'),
          photo('product-photo', rel(size, 0.12, 0.23, 0.76, 0.39), 'contain', 24),
          text('product', rel(size, 0.43, 0.67, 0.5, 0.07), '{nameAr}', {
            color: t.ink,
            weight: 700,
          }),
          text('origin', rel(size, 0.56, 0.745, 0.37, 0.04), 'المنشأ: {origin}', {
            color: t.muted,
          }),
          shape('price-panel', rel(size, 0.07, 0.68, 0.43, 0.24), t.accent, 'rect', {
            radiusMm: 6,
          }),
          price('price', rel(size, 0.1, 0.72, 0.37, 0.12), 'price', {
            color: t.accentInk,
            align: 'center',
            sizePt: pt(size.heightMm * 0.1),
          }),
          text('per-kilo', rel(size, 0.13, 0.84, 0.31, 0.04), 'للكيلوغرام', {
            color: t.accentInk,
            align: 'center',
          }),
          text('picked', rel(size, 0.53, 0.84, 0.4, 0.045), '{note}', {
            color: t.accent,
            weight: 700,
          }),
          line('footer-rule', rel(size, 0.07, 0.945, 0.86, 0.003), t.accent, 0.55),
        ],
      };
    },
  },
  {
    id: 'arabic-grand-opening',
    name: 'الافتتاح الكبير',
    category: 'bold',
    description: 'ملصق افتتاح احتفالي بشرائط هندسية وعرض ترحيبي واضح من مسافة بعيدة.',
    bestFor: 'افتتاح المتاجر والفروع والعروض الترحيبية',
    tags: ['عربي', 'افتتاح', 'فرع جديد', 'grand opening', 'retail', 'rtl'],
    defaultSizeId: 'sign-a3',
    suitedSizes: ['sign', 'custom'],
    themes: [OPENING_RED, OPENING_BLUE],
    rtl: true,
    defaults: defaults('ar-JO', 'JOD', {
      name: 'House coffee welcome offer',
      nameAr: 'قهوة الدار الخاصة',
      price: 1990,
      oldPrice: 3500,
      unit: 'pc',
      category: 'عرض الافتتاح',
      note: 'هدية لأول ١٠٠ زائر',
      validUntil: 'أسبوع الافتتاح',
    }),
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          shape('top-ribbon', rel(size, 0, 0.03, 1, 0.13), t.accent, 'ribbon'),
          text('headline', rel(size, 0.11, 0.055, 0.78, 0.075), 'الافتتاح الكبير', {
            color: t.accentInk,
            weight: 700,
            align: 'center',
            sizePt: pt(size.heightMm * 0.065),
          }),
          text('welcome', rel(size, 0.14, 0.18, 0.72, 0.05), 'أهلاً بكم في فرعنا الجديد', {
            color: t.ink,
            align: 'center',
            weight: 700,
          }),
          shape('photo-frame', rel(size, 0.09, 0.26, 0.82, 0.39), '#ffffff', 'rect', {
            radiusMm: 4,
            stroke: { color: t.accent, widthMm: 0.8, dash: 'solid' },
          }),
          photo('product-photo', rel(size, 0.12, 0.285, 0.76, 0.34)),
          shape('welcome-burst', rel(size, 0.065, 0.21, 0.25, 0.18), t.accent, 'starburst', {
            points: 20,
          }),
          text('welcome-offer', rel(size, 0.095, 0.255, 0.19, 0.08), 'عرض ترحيبي', {
            color: t.accentInk,
            align: 'center',
            weight: 700,
          }),
          text('product', rel(size, 0.44, 0.68, 0.47, 0.07), '{nameAr}', {
            color: t.ink,
            weight: 700,
          }),
          price('old-price', rel(size, 0.65, 0.75, 0.26, 0.05), 'oldPrice', arabicWasStyle(t)),
          price('price', rel(size, 0.34, 0.78, 0.57, 0.13), 'price', {
            color: t.accent,
            sizePt: pt(size.heightMm * 0.115),
          }),
          text('gift', rel(size, 0.09, 0.83, 0.25, 0.055), '{note}', {
            color: t.accent,
            align: 'center',
            weight: 700,
          }),
          text('store', rel(size, 0.12, 0.94, 0.76, 0.035), '{store} • ننتظركم', {
            color: t.muted,
            align: 'center',
            sizePt: pt(size.heightMm * 0.03),
          }),
        ],
      };
    },
  },
  {
    id: 'arabic-back-to-school',
    name: 'العودة للمدرسة',
    category: 'seasonal',
    description: 'إعلان مدرسي مرح مستوحى من الدفاتر مع ألوان واضحة وبطاقة سعر عملية.',
    bestFor: 'القرطاسية والحقائب والزي المدرسي',
    tags: ['عربي', 'العودة للمدرسة', 'قرطاسية', 'school', 'education', 'rtl'],
    defaultSizeId: 'sign-a4',
    suitedSizes: ['sign', 'custom'],
    themes: [SCHOOL_BLUE, SCHOOL_CORAL],
    rtl: true,
    defaults: defaults('ar-KW', 'KWD', {
      name: 'Ergonomic school backpack',
      nameAr: 'حقيبة مدرسية مريحة',
      price: 7990,
      oldPrice: 10990,
      unit: 'pc',
      category: 'مستلزمات مدرسية',
      note: 'مع مقلمة هدية',
      validUntil: 'بداية العام الدراسي',
    }),
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          line('notebook-one', rel(size, 0.05, 0.19, 0.9, 0.003), '#d6e1f3', 0.45),
          line('notebook-two', rel(size, 0.05, 0.25, 0.9, 0.003), '#d6e1f3', 0.45),
          line('notebook-three', rel(size, 0.05, 0.31, 0.9, 0.003), '#d6e1f3', 0.45),
          shape('pencil', rel(size, 0.04, 0.04, 0.12, 0.45), t.accent, 'rect', {
            radiusMm: 3,
          }),
          shape('pencil-tip', rel(size, 0.04, 0.47, 0.12, 0.08), t.muted, 'triangle'),
          text('headline', rel(size, 0.22, 0.05, 0.72, 0.09), 'العودة للمدرسة', {
            color: t.ink,
            weight: 700,
            sizePt: pt(size.heightMm * 0.078),
          }),
          text('subhead', rel(size, 0.28, 0.14, 0.66, 0.045), 'كل ما يحتاجه أبطال الغد', {
            color: t.accent,
            weight: 700,
          }),
          shape('photo-card', rel(size, 0.2, 0.23, 0.74, 0.4), '#ffffff', 'rect', {
            radiusMm: 5,
            stroke: { color: t.accent, widthMm: 0.55, dash: 'dashed' },
          }),
          photo('product-photo', rel(size, 0.23, 0.25, 0.68, 0.36)),
          shape('gift-pill', rel(size, 0.04, 0.59, 0.29, 0.09), t.accent, 'rect', {
            radiusMm: 18,
          }),
          text('gift', rel(size, 0.07, 0.61, 0.23, 0.05), '{note}', {
            color: t.accentInk,
            align: 'center',
            weight: 700,
          }),
          text('product', rel(size, 0.39, 0.67, 0.55, 0.07), '{nameAr}', {
            color: t.ink,
            weight: 700,
          }),
          price('old-price', rel(size, 0.65, 0.75, 0.29, 0.055), 'oldPrice', arabicWasStyle(t)),
          price('price', rel(size, 0.36, 0.8, 0.58, 0.13), 'price', {
            color: t.accent,
            sizePt: pt(size.heightMm * 0.11),
          }),
          text('validity', rel(size, 0.19, 0.95, 0.75, 0.03), 'العرض ساري حتى {validUntil}', {
            color: t.muted,
            align: 'center',
            sizePt: pt(size.heightMm * 0.027),
          }),
        ],
      };
    },
  },
  {
    id: 'arabic-thursday-offer',
    name: 'عرض يوم الخميس',
    category: 'ads',
    description:
      'ملصق عطارة بلافتة حمراء وحروف بارزة وبطاقة سعر قبل وبعد ومساحة كبيرة لصورة المنتج.',
    bestFor: 'عروض العطارة والزيوت والبقالة على السوشيال ميديا',
    tags: [
      'عربي',
      'عرض يوم الخميس',
      'عطارة',
      'زيوت',
      'وفرت',
      'thursday offer',
      'social',
      'poster',
      'rtl',
    ],
    defaultSizeId: 'sign-3x4',
    suitedSizes: ['sign', 'custom'],
    themes: [THURSDAY_TEAL, THURSDAY_NAVY],
    rtl: true,
    seedProduct: true,
    defaults: defaults('ar-EG', 'EGP', {
      name: 'Afia corn oil and Shatara oil',
      nameAr: 'زيت عافية ذرة وزيت شطارة',
      price: 7000,
      oldPrice: 7500,
      unit: 'pc',
      brand: 'عطارة النور',
      category: 'زيوت',
      note: 'عرض يوم الخميس',
      validUntil: 'يوم الخميس',
    }),
    build(size, t) {
      const px = Math.min(size.widthMm / 1200, size.heightMm / 1600);
      /** Type size for a font `refPx` pixels tall on the reference artboard. */
      const fontPt = (refPx: number) => refPx * px * TEMPLATE_PT_PER_MM;
      const night = t.id === THURSDAY_NAVY.id;
      const ring = (color: string, widthPx: number): Partial<ShapeElement> => ({
        stroke: { color, widthMm: widthPx * px, dash: 'solid' },
      });
      const sticker = (
        id: string,
        frame: Frame,
        content: string,
        fontPx: number,
        color: string,
        edge: string,
        depth: string,
      ): TextElement =>
        text(id, frame, content, {
          color,
          weight: 700,
          align: 'center',
          lineHeight: 1,
          sizePt: fontPt(fontPx),
          stroke: { color: edge, widthMm: Math.max(10, fontPx * 0.08) * px },
          shadow: {
            dxMm: 0,
            dyMm: Math.max(8, fontPx * 0.07) * px,
            blurMm: 0,
            color: depth,
          },
        });
      const money = (fontPx: number): Partial<PriceStyle> => ({
        color: t.ink,
        align: 'center',
        lineHeight: 1,
        sizePt: fontPt(fontPx),
        arabicNumerals: false,
        currencyDisplay: 'none',
        hideZeroCents: true,
        // Western digits read left to right, so the cents stay after the pounds.
        rtl: false,
      });

      return {
        background: { fill: t.paper },
        elements: [
          shape('store-glow', onPoster(size, 640, 40, 540, 520), '#ffffff', 'ellipse', {
            opacity: night ? 0.06 : 0.12,
          }),
          shape(
            'doodle-ring',
            onPoster(size, 24, 1270, 150, 150),
            'transparent',
            'ellipse',
            ring(t.muted, 6),
          ),
          shape(
            'swirl-arc',
            onPoster(size, 600, 1360, 590, 240),
            'transparent',
            'ellipse',
            ring(THURSDAY_GOLD, 14),
          ),
          shape(
            'swirl-loop',
            onPoster(size, 868, 1282, 150, 120),
            'transparent',
            'ellipse',
            ring(THURSDAY_GOLD, 14),
          ),
          shape('floor', onPoster(size, 0, 1480, 1200, 120), night ? '#0e2340' : '#35577f'),
          shape('banner', onPoster(size, 78, 0, 558, 1160), t.accent),
          shape('banner-tip', onPoster(size, 78, 1150, 558, 140, 180), t.accent, 'triangle'),
          ...splash(size, 'headline-splash-left', 124, 232, 'left'),
          ...splash(size, 'headline-splash-right', 588, 196, 'right'),
          sticker(
            'headline',
            onPoster(size, 90, 110, 534, 210),
            'عرض',
            185,
            t.accentInk,
            '#a3151b',
            '#6d0b0f',
          ),
          sticker(
            'day',
            onPoster(size, 78, 352, 558, 120),
            'يوم الخميس',
            96,
            THURSDAY_GOLD,
            '#c62a1f',
            '#6d0b0f',
          ),
          ...splash(size, 'store-splash-left', 712, 290, 'left'),
          ...splash(size, 'store-splash-right', 1135, 290, 'right'),
          sticker(
            'store-top',
            onPoster(size, 705, 110, 440, 150),
            'عطارة',
            124,
            '#ffffff',
            '#d9a42a',
            '#8a5c0c',
          ),
          sticker(
            'store-bottom',
            onPoster(size, 695, 213, 440, 200),
            'النور',
            177,
            THURSDAY_GOLD,
            '#b27812',
            '#6f4708',
          ),
          shape('sparkle', onPoster(size, 704, 452, 64, 64), '#f2782c', 'starburst', { points: 5 }),
          shape('price-card', onPoster(size, 140, 628, 462, 380), t.ink, 'rect', {
            radiusMm: 44 * px,
          }),
          onSaleOnly(
            text('saved', onPoster(size, 182, 653, 200, 80), 'وفرت', {
              color: '#ffffff',
              weight: 700,
              align: 'center',
              lineHeight: 1,
              sizePt: fontPt(64),
            }),
          ),
          shape('old-price-depth', onPoster(size, 366, 704, 214, 104, -7), '#e0452b', 'rect', {
            radiusMm: 52 * px,
          }),
          shape('old-price-pill', onPoster(size, 376, 690, 214, 104, -7), THURSDAY_GOLD, 'rect', {
            radiusMm: 52 * px,
          }),
          price('old-price', onPoster(size, 398, 697, 170, 90, -7), 'oldPrice', money(82)),
          shape('price-panel', onPoster(size, 146, 800, 456, 206), '#ffffff', 'rect', {
            radiusMm: 44 * px,
            shadow: { dxMm: 0, dyMm: 8 * px, blurMm: 0, color: '#b8cbe2' },
          }),
          ...splash(size, 'price-splash-left', 215, 905, 'left', 44),
          ...splash(size, 'price-splash-right', 540, 905, 'right', 44),
          price('price', onPoster(size, 222, 788, 304, 240), 'price', money(227)),
          text('product', onPoster(size, 108, 1022, 498, 176), 'زيت عافية ذرة\nوزيت شطارة', {
            color: t.accentInk,
            weight: 700,
            align: 'center',
            lineHeight: 1.3,
            sizePt: fontPt(61),
          }),
          photo('product-photo', onPoster(size, 650, 520, 530, 800), 'contain', 0),
        ],
      };
    },
  },
  {
    id: 'arabic-summer-sale',
    name: 'عروض الصيف',
    category: 'seasonal',
    description: 'إعلان صيفي مشرق بألوان دافئة وتخفيضات موسمية.',
    bestFor: 'الأزياء الصيفية ومستلزمات السفر والمسبح',
    tags: ['عربي', 'صيف', 'عروض الصيف', 'summer', 'sale', 'rtl'],
    defaultSizeId: 'sign-a4',
    suitedSizes: ['sign', 'custom'],
    themes: [FRESH_CITRUS, FASHION_SAND],
    rtl: true,
    defaults: defaults('ar-AE', 'AED', {
      name: 'Summer beach towel',
      nameAr: 'منشفة بحر صيفية',
      price: 4500,
      oldPrice: 6500,
      unit: 'pc',
      category: 'مستلزمات صيفية',
      note: 'ألوان متعددة',
      validUntil: 'نهاية الصيف',
    }),
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          shape('sun', rel(size, 0.05, 0.05, 0.25, 0.25), t.accent, 'starburst', { points: 16 }),
          text('headline', rel(size, 0.35, 0.08, 0.6, 0.08), 'عروض الصيف', {
            color: t.ink,
            weight: 700,
            sizePt: pt(size.heightMm * 0.07),
          }),
          shape('photo-card', rel(size, 0.1, 0.25, 0.8, 0.4), '#ffffff', 'rect', {
            radiusMm: 8,
            stroke: { color: t.accent, widthMm: 1, dash: 'solid' },
          }),
          photo('product-photo', rel(size, 0.15, 0.28, 0.7, 0.34)),
          text('product', rel(size, 0.2, 0.68, 0.6, 0.06), '{nameAr}', {
            color: t.ink,
            weight: 700,
            align: 'center',
          }),
          price('old-price', rel(size, 0.55, 0.76, 0.3, 0.05), 'oldPrice', arabicWasStyle(t)),
          price('price', rel(size, 0.15, 0.8, 0.7, 0.12), 'price', {
            color: t.accent,
            align: 'center',
            sizePt: pt(size.heightMm * 0.1),
          }),
          text('note', rel(size, 0.2, 0.94, 0.6, 0.03), '{note} • {validUntil}', {
            color: t.muted,
            align: 'center',
          }),
        ],
      };
    },
  },
  {
    id: 'arabic-pharmacy-wellness',
    name: 'عناية وصحة',
    category: 'minimal',
    description: 'قالب صيدلية نظيف وموثوق مع تركيز على الصحة والعناية الشخصية.',
    bestFor: 'الصيدليات، المكملات الغذائية، والعناية بالبشرة',
    tags: ['عربي', 'صيدلية', 'صحة', 'pharmacy', 'health', 'rtl'],
    defaultSizeId: 'sign-a5',
    suitedSizes: ['sign', 'custom'],
    themes: [TECH_BLUE, FRESH_MINT],
    rtl: true,
    defaults: defaults('ar-SA', 'SAR', {
      name: 'Vitamin C Complex',
      nameAr: 'فيتامين سي كومبلكس ١٠٠٠ ملجم',
      price: 8500,
      oldPrice: 12000,
      unit: 'pc',
      category: 'فيتامينات',
      note: 'يقوي المناعة',
      validUntil: 'نهاية الشهر',
    }),
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          shape('header-bar', rel(size, 0, 0, 1, 0.12), t.accent, 'rect'),
          text('headline', rel(size, 0.1, 0.03, 0.8, 0.06), 'عناية وصحة', {
            color: t.accentInk,
            weight: 700,
            align: 'center',
          }),
          shape('cross', rel(size, 0.05, 0.03, 0.06, 0.06), t.accentInk, 'rect', { radiusMm: 1 }),
          shape('cross-h', rel(size, 0.04, 0.045, 0.08, 0.03), t.accentInk, 'rect', {
            radiusMm: 1,
          }),
          photo('product-photo', rel(size, 0.2, 0.2, 0.6, 0.4)),
          text('product', rel(size, 0.1, 0.65, 0.8, 0.06), '{nameAr}', {
            color: t.ink,
            weight: 700,
            align: 'center',
          }),
          text('benefits', rel(size, 0.2, 0.72, 0.6, 0.04), '{note}', {
            color: t.accent,
            align: 'center',
            weight: 700,
          }),
          price('old-price', rel(size, 0.6, 0.78, 0.3, 0.04), 'oldPrice', arabicWasStyle(t)),
          price('price', rel(size, 0.2, 0.82, 0.6, 0.1), 'price', {
            color: t.ink,
            align: 'center',
            sizePt: pt(size.heightMm * 0.09),
          }),
        ],
      };
    },
  },
] as const satisfies readonly LabelTemplate[];
