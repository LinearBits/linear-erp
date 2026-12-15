import type { LabelTemplate } from '../types.js';
import { rel, shape, theme } from '../elements.js';
import { pt, text, price, photo, arabicWasStyle, defaults } from './helpers.js';
import { WAREHOUSE_HAZARD, WAREHOUSE_INDUSTRIAL, TIERED_BLUE, TIERED_AMBER } from './themes.js';

export const arabicPostersPart5 = [
  {
    id: 'arabic-warehouse-liquidation',
    name: 'تصفية المستودع الكبرى',
    category: 'sale',
    description: 'تصميم صناعي ذو طابع تحذيري أصفر وأسود يعلن تصفية المستودع حتى آخر قطعة.',
    bestFor: 'مستودعات التصفية، أثاث المعارض، ومعدات البناء والأدوات',
    tags: ['عربي', 'مستودع', 'تصفية كبرى', 'أصفر', 'صناعي', 'حتى آخر قطعة'],
    defaultSizeId: 'sign-a4',
    suitedSizes: ['sign', 'custom'],
    minSizeMm: { widthMm: 60, heightMm: 80 },
    themes: [WAREHOUSE_HAZARD, WAREHOUSE_INDUSTRIAL],
    rtl: true,
    defaults: defaults('ar-SA', 'SAR', {
      name: 'Cordless Rotary Hammer Drill 20V',
      nameAr: 'دريل شحن لاسلكي احترافي ٢٠ فولت مع حقيبة ملحقات',
      price: 24900,
      oldPrice: 42000,
      unit: 'pack',
      category: 'عدد وأدوات صناعية',
      note: 'تصفية مستودعات شاملة • بيع حتى آخر قطعة',
      validUntil: 'إغلاق المستودع',
    }),
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          shape('hazard-strip', rel(size, 0, 0, 1, 0.13), t.accent),
          text('hazard-title', rel(size, 0.05, 0.02, 0.9, 0.04), '⚠️ تصفية المستودع الكبرى', {
            color: t.accentInk,
            weight: 700,
            align: 'center',
            sizePt: pt(size.heightMm * 0.035),
          }),
          text(
            'hazard-sub',
            rel(size, 0.05, 0.065, 0.9, 0.05),
            'كل شيء يجب أن يُباع • أسعار تصفية مباشرة',
            {
              color: t.accentInk,
              weight: 700,
              align: 'center',
              sizePt: pt(size.heightMm * 0.04),
            },
          ),
          photo('product-photo', rel(size, 0.08, 0.16, 0.84, 0.42)),
          text('product-name', rel(size, 0.05, 0.6, 0.9, 0.065), '{nameAr}', {
            color: t.ink,
            weight: 700,
            align: 'center',
            sizePt: pt(size.heightMm * 0.05),
          }),
          text('note', rel(size, 0.08, 0.68, 0.84, 0.035), '{note}', {
            color: t.muted,
            align: 'center',
            sizePt: pt(size.heightMm * 0.028),
          }),
          shape('price-bar', rel(size, 0.05, 0.74, 0.9, 0.22), t.accent, 'rect', { radiusMm: 2 }),
          price(
            'old-price',
            rel(size, 0.1, 0.76, 0.8, 0.045),
            'oldPrice',
            arabicWasStyle(t, { color: t.accentInk, align: 'center' }),
          ),
          price('price', rel(size, 0.08, 0.82, 0.84, 0.12), 'price', {
            color: t.accentInk,
            weight: 700,
            align: 'center',
          }),
        ],
      };
    },
  },
  {
    id: 'arabic-tiered-bulk',
    name: 'اشترِ أكثر ووفر أكثر',
    category: 'sale',
    description: 'تصميم تخفيضات الحجم والكميات التصاعدية التي تحفز الزبائن لزيادة المشتريات.',
    bestFor: 'عروض الحبة الثانية بنصف السعر، والخصم التصاعدي حسب الكمية',
    tags: ['عربي', 'وفر أكثر', 'كميات', 'توفير', 'خصم تصاعدي', 'عروض'],
    defaultSizeId: 'sign-a4',
    suitedSizes: ['grocery', 'sign', 'custom'],
    minSizeMm: { widthMm: 60, heightMm: 80 },
    themes: [TIERED_BLUE, TIERED_AMBER],
    rtl: true,
    defaults: defaults('ar-SA', 'SAR', {
      name: 'Luxury Liquid Hand Soap Refill 3L',
      nameAr: 'صابون سائل لغسيل اليدين برائحة اللافندر (٣ لتر)',
      price: 2500,
      oldPrice: 3800,
      unit: 'pc',
      category: 'عناية منزلية ونظافة',
      note: 'اشتري قطعتين بسعر ٤٠ ريال فقط',
      validUntil: 'العرض الأسبوعي',
    }),
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          shape('top-tag', rel(size, 0, 0, 1, 0.11), t.accent),
          text('tier-title', rel(size, 0.05, 0.02, 0.9, 0.04), '📈 اشترِ أكثر • وفّر أكثر!', {
            color: t.accentInk,
            weight: 700,
            align: 'center',
            sizePt: pt(size.heightMm * 0.035),
          }),
          text('tier-sub', rel(size, 0.05, 0.065, 0.9, 0.035), 'خصم تصاعدي فوري عند زيادة الكمية', {
            color: t.accentInk,
            weight: 700,
            align: 'center',
            sizePt: pt(size.heightMm * 0.026),
          }),
          photo('product-photo', rel(size, 0.08, 0.14, 0.56, 0.44)),
          shape('tier-badge', rel(size, 0.67, 0.16, 0.28, 0.14), t.accent, 'starburst', {
            points: 10,
          }),
          text('badge-txt', rel(size, 0.67, 0.19, 0.28, 0.07), 'الحبة ٢\nبنصف\nالسعر', {
            color: t.accentInk,
            weight: 700,
            align: 'center',
            lineHeight: 1.05,
            sizePt: pt(size.heightMm * 0.024),
          }),
          text('product-name', rel(size, 0.05, 0.61, 0.9, 0.065), '{nameAr}', {
            color: t.ink,
            weight: 700,
            align: 'center',
            sizePt: pt(size.heightMm * 0.05),
          }),
          text('note', rel(size, 0.08, 0.69, 0.84, 0.035), '{note}', {
            color: t.muted,
            align: 'center',
            sizePt: pt(size.heightMm * 0.028),
          }),
          shape('price-bar', rel(size, 0.06, 0.745, 0.88, 0.21), t.accent, 'rect', { radiusMm: 2 }),
          price(
            'old-price',
            rel(size, 0.1, 0.765, 0.8, 0.04),
            'oldPrice',
            arabicWasStyle(t, { color: t.accentInk, align: 'center' }),
          ),
          price('price', rel(size, 0.08, 0.815, 0.84, 0.12), 'price', {
            color: t.accentInk,
            weight: 700,
            align: 'center',
          }),
        ],
      };
    },
  },
  {
    id: 'arabic-mothers-day',
    name: 'عيد الأم',
    category: 'seasonal',
    description: 'بطاقة عيد الأم الرقيقة بدرجات الوردي الناعم مع زهور وأسعار بارزة وإطار أنيق.',
    bestFor: 'هدايا عيد الأم والعطور والمجوهرات والسبا',
    tags: ['عربي', 'عيد الأم', 'هدايا', 'وردي', "mother's day", 'gifts', 'rtl'],
    defaultSizeId: 'sign-a4',
    suitedSizes: ['sign', 'custom'],
    themes: [
      theme('mothers-blush', 'وردي ناعم', '#e91e8c', '#ffffff', '#3a0a1e', '#9e6b7e', '#fff5f9'),
      theme('mothers-lavender', 'خزامى أم', '#7c3aed', '#ffffff', '#2e1065', '#8b7fac', '#faf5ff'),
    ],
    rtl: true,
    defaults: defaults('ar-AE', 'AED', {
      name: "Mother's Day gift set",
      nameAr: 'طقم هدايا عيد الأم',
      price: 15000,
      oldPrice: 22000,
      packQty: 1,
      unit: 'pack',
      category: 'هدايا',
      note: 'كل عام وأمهاتنا بخير',
      validUntil: 'عيد الأم',
    }),
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          shape('top-band', rel(size, 0, 0, 1, 0.12), t.accent),
          shape('petal-1', rel(size, 0.0, 0.07, 0.18, 0.2), t.accent, 'ellipse', { opacity: 0.18 }),
          shape('petal-2', rel(size, 0.75, 0.06, 0.22, 0.22), t.accent, 'ellipse', {
            opacity: 0.14,
          }),
          text('occasion', rel(size, 0.06, 0.02, 0.88, 0.07), 'عيد الأم', {
            color: t.accentInk,
            weight: 700,
            align: 'center',
            sizePt: pt(size.heightMm * 0.058),
          }),
          shape('photo-frame', rel(size, 0.1, 0.15, 0.8, 0.42), '#ffffff', 'rect', {
            radiusMm: 8,
            stroke: { color: t.accent, widthMm: 0.6, dash: 'solid' },
          }),
          photo('product-photo', rel(size, 0.13, 0.17, 0.74, 0.38)),
          text('product-name', rel(size, 0.06, 0.6, 0.88, 0.07), '{nameAr}', {
            color: t.ink,
            weight: 700,
            align: 'center',
            sizePt: pt(size.heightMm * 0.055),
          }),
          text('note', rel(size, 0.08, 0.69, 0.84, 0.035), '{note}', {
            color: t.muted,
            align: 'center',
            sizePt: pt(size.heightMm * 0.028),
          }),
          price(
            'old-price',
            rel(size, 0.55, 0.74, 0.38, 0.055),
            'oldPrice',
            arabicWasStyle(t, { align: 'center' }),
          ),
          price('price', rel(size, 0.06, 0.77, 0.88, 0.16), 'price', {
            color: t.accent,
            weight: 700,
            align: 'center',
            sizePt: pt(size.heightMm * 0.13),
          }),
          text('validity', rel(size, 0.06, 0.945, 0.88, 0.035), 'ساري حتى {validUntil}', {
            color: t.muted,
            align: 'center',
            sizePt: pt(size.heightMm * 0.028),
          }),
        ],
      };
    },
  },
  {
    id: 'arabic-gold-jewelry',
    name: 'مجوهرات ذهبية',
    category: 'minimal',
    description: 'بطاقة مجوهرات راقية بذهبي فاخر وخلفية داكنة مع عرض واضح لسعر الغرام والكلي.',
    bestFor: 'محلات الذهب والمجوهرات والساعات',
    tags: ['عربي', 'ذهب', 'مجوهرات', 'فاخر', 'jewelry', 'gold', 'luxury', 'rtl'],
    defaultSizeId: 'sign-a5',
    suitedSizes: ['sign', 'custom'],
    themes: [
      theme('jewelry-midnight', 'ذهب وليل', '#c9a84c', '#0d0d0d', '#f5e6b0', '#8a7b55', '#0d0d0d'),
      theme('jewelry-ivory', 'ذهب وعاج', '#b8860b', '#1a1200', '#3d2e00', '#7a6a3a', '#fdfbf3'),
    ],
    rtl: true,
    defaults: defaults('ar-SA', 'SAR', {
      name: 'Gold ring 21K',
      nameAr: 'خاتم ذهب عيار 21',
      price: 89000,
      oldPrice: 102000,
      packQty: 1,
      unit: 'pc',
      category: 'مجوهرات',
      note: 'عيار 21 • وزن 3.5 جرام',
      validUntil: 'نهاية الشهر',
    }),
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          shape('gold-border-top', rel(size, 0, 0, 1, 0.008), t.accent),
          shape('gold-border-bottom', rel(size, 0, 0.992, 1, 0.008), t.accent),
          shape('gold-border-left', rel(size, 0, 0, 0.008, 1), t.accent),
          shape('gold-border-right', rel(size, 0.992, 0, 0.008, 1), t.accent),
          text('brand-header', rel(size, 0.06, 0.02, 0.88, 0.065), 'متجر المجوهرات الأصيلة', {
            color: t.accent,
            weight: 700,
            align: 'center',
            sizePt: pt(size.heightMm * 0.05),
          }),
          shape('divider-top', rel(size, 0.1, 0.1, 0.8, 0.004), t.accent),
          photo('product-photo', rel(size, 0.15, 0.115, 0.7, 0.38)),
          shape('divider-mid', rel(size, 0.1, 0.5, 0.8, 0.004), t.accent),
          text('product-name', rel(size, 0.06, 0.515, 0.88, 0.07), '{nameAr}', {
            color: t.ink,
            weight: 700,
            align: 'center',
            sizePt: pt(size.heightMm * 0.058),
          }),
          text('karat-note', rel(size, 0.06, 0.59, 0.88, 0.04), '{note}', {
            color: t.muted,
            align: 'center',
            sizePt: pt(size.heightMm * 0.032),
          }),
          shape('price-bg', rel(size, 0.06, 0.645, 0.88, 0.25), t.accent, 'rect', {
            radiusMm: 3,
          }),
          text('was-label', rel(size, 0.1, 0.655, 0.8, 0.04), 'السعر قبل الخصم', {
            color: t.accentInk,
            align: 'center',
            sizePt: pt(size.heightMm * 0.032),
          }),
          price(
            'old-price',
            rel(size, 0.15, 0.695, 0.7, 0.055),
            'oldPrice',
            arabicWasStyle(t, { color: t.accentInk, align: 'center' }),
          ),
          price('price', rel(size, 0.06, 0.745, 0.88, 0.12), 'price', {
            color: t.accentInk,
            weight: 700,
            align: 'center',
          }),
          text('validity', rel(size, 0.06, 0.93, 0.88, 0.04), 'صالح حتى {validUntil}', {
            color: t.muted,
            align: 'center',
            sizePt: pt(size.heightMm * 0.03),
          }),
        ],
      };
    },
  },
  {
    id: 'arabic-restaurant-menu',
    name: 'قائمة المطعم',
    category: 'grocery',
    description:
      'بطاقة قائمة مطعم أنيقة بصورة الطبق وسعر واضح مناسبة لعرض الوجبات اليومية والمميزة.',
    bestFor: 'المطاعم والكافيهات ومحلات الوجبات السريعة',
    tags: ['عربي', 'مطعم', 'قائمة طعام', 'وجبات', 'restaurant', 'menu', 'food', 'rtl'],
    defaultSizeId: 'sign-a5',
    suitedSizes: ['sign', 'custom'],
    themes: [
      theme(
        'menu-mahogany',
        'ماهوغني الأناقة',
        '#8b1a1a',
        '#ffffff',
        '#2d0a0a',
        '#886060',
        '#fff8f5',
      ),
      theme('menu-basil', 'ريحان الطازج', '#2d6a4f', '#ffffff', '#0f2d1f', '#60806f', '#f0faf4'),
    ],
    rtl: true,
    defaults: defaults('ar-SA', 'SAR', {
      name: 'Grilled lamb chops',
      nameAr: 'ضلوع خروف مشوية',
      price: 8900,
      oldPrice: 10500,
      packQty: 1,
      unit: 'pc',
      category: 'المشويات',
      note: 'يُقدَّم مع الخبز والسلطة',
      validUntil: 'اليوم فقط',
    }),
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          shape('header-bar', rel(size, 0, 0, 1, 0.13), t.accent),
          text('restaurant-name', rel(size, 0.06, 0.015, 0.88, 0.05), '{store}', {
            color: t.accentInk,
            weight: 700,
            align: 'center',
            sizePt: pt(size.heightMm * 0.04),
          }),
          text('header-title', rel(size, 0.06, 0.065, 0.88, 0.055), 'طبق اليوم', {
            color: t.accentInk,
            weight: 700,
            align: 'center',
            sizePt: pt(size.heightMm * 0.045),
          }),
          photo('dish-photo', rel(size, 0.05, 0.145, 0.9, 0.4)),
          shape('photo-overlay', rel(size, 0.05, 0.145, 0.9, 0.4), 'transparent', 'rect', {
            stroke: { color: t.accent, widthMm: 0.5, dash: 'solid' },
          }),
          text('dish-name', rel(size, 0.06, 0.56, 0.88, 0.07), '{nameAr}', {
            color: t.ink,
            weight: 700,
            align: 'center',
            sizePt: pt(size.heightMm * 0.057),
          }),
          text('dish-desc', rel(size, 0.08, 0.635, 0.84, 0.04), '{note}', {
            color: t.muted,
            align: 'center',
            sizePt: pt(size.heightMm * 0.032),
          }),
          shape('price-strip', rel(size, 0.06, 0.69, 0.88, 0.22), t.accent, 'rect', {
            radiusMm: 4,
          }),
          text('price-label', rel(size, 0.1, 0.7, 0.8, 0.04), 'السعر الخاص', {
            color: t.accentInk,
            align: 'center',
            sizePt: pt(size.heightMm * 0.033),
          }),
          price(
            'old-price',
            rel(size, 0.55, 0.74, 0.37, 0.055),
            'oldPrice',
            arabicWasStyle(t, { color: t.accentInk, align: 'center' }),
          ),
          price('price', rel(size, 0.06, 0.775, 0.88, 0.11), 'price', {
            color: t.accentInk,
            weight: 700,
            align: 'center',
          }),
          text('validity', rel(size, 0.06, 0.94, 0.88, 0.04), 'متوفر {validUntil}', {
            color: t.muted,
            align: 'center',
            sizePt: pt(size.heightMm * 0.032),
          }),
        ],
      };
    },
  },
  {
    id: 'arabic-electronics-bundle',
    name: 'باقة الإلكترونيات',
    category: 'bold',
    description: 'بطاقة باقة إلكترونيات جريئة بلون تقني بارز وعرض متعدد الوحدات مع سعر الباقة.',
    bestFor: 'محلات الإلكترونيات والاتصالات والأجهزة الذكية',
    tags: ['عربي', 'إلكترونيات', 'باقة', 'عرض', 'electronics', 'bundle', 'bold', 'rtl'],
    defaultSizeId: 'sign-a4',
    suitedSizes: ['sign', 'custom'],
    themes: [
      theme('elec-cobalt', 'كوبالت تقني', '#0050ef', '#ffffff', '#001133', '#5072a0', '#f0f5ff'),
      theme('elec-graphite', 'جرافيت تقني', '#1a1a2e', '#ffffff', '#0d0d1a', '#606080', '#e8e8f0'),
    ],
    rtl: true,
    defaults: defaults('ar-AE', 'AED', {
      name: 'Smart home bundle 3 devices',
      nameAr: 'باقة المنزل الذكي ٣ أجهزة',
      price: 49900,
      oldPrice: 69900,
      packQty: 3,
      unit: 'pc',
      category: 'الإلكترونيات',
      note: 'ضمان سنتين • شحن مجاني',
      validUntil: 'نهاية الأسبوع',
    }),
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          shape('top-accent', rel(size, 0, 0, 1, 0.1), t.accent),
          shape('bundle-badge', rel(size, 0.68, 0.02, 0.28, 0.2), '#ff4500', 'starburst', {
            points: 12,
          }),
          text('badge-text', rel(size, 0.69, 0.06, 0.27, 0.1), 'وفّر\n٢٨٪', {
            color: '#ffffff',
            weight: 700,
            align: 'center',
            sizePt: pt(size.heightMm * 0.038),
            lineHeight: 1.1,
          }),
          text('headline', rel(size, 0.05, 0.015, 0.6, 0.07), 'باقة الإلكترونيات', {
            color: t.accentInk,
            weight: 700,
            align: 'right',
            sizePt: pt(size.heightMm * 0.055),
          }),
          photo('product-photo', rel(size, 0.06, 0.12, 0.88, 0.42)),
          text('product-name', rel(size, 0.06, 0.56, 0.88, 0.07), '{nameAr}', {
            color: t.ink,
            weight: 700,
            align: 'center',
            sizePt: pt(size.heightMm * 0.055),
          }),
          text('product-note', rel(size, 0.08, 0.635, 0.84, 0.04), '{note}', {
            color: t.muted,
            align: 'center',
            sizePt: pt(size.heightMm * 0.032),
          }),
          shape('price-bar', rel(size, 0.04, 0.685, 0.92, 0.24), t.accent, 'rect', {
            radiusMm: 5,
          }),
          text('was-label', rel(size, 0.08, 0.695, 0.84, 0.04), 'السعر الأصلي للباقة', {
            color: t.accentInk,
            align: 'center',
            sizePt: pt(size.heightMm * 0.032),
          }),
          price(
            'old-price',
            rel(size, 0.55, 0.733, 0.38, 0.055),
            'oldPrice',
            arabicWasStyle(t, { color: t.accentInk, align: 'center' }),
          ),
          price('price', rel(size, 0.06, 0.785, 0.88, 0.12), 'price', {
            color: t.accentInk,
            weight: 700,
            align: 'center',
          }),
          text('validity', rel(size, 0.06, 0.95, 0.88, 0.035), 'العرض ساري حتى {validUntil}', {
            color: t.muted,
            align: 'center',
            sizePt: pt(size.heightMm * 0.028),
          }),
        ],
      };
    },
  },
  {
    id: 'arabic-summer-splash',
    name: 'سبلاش الصيف',
    category: 'seasonal',
    description: 'بطاقة صيفية منعشة بألوان المحيط والرمال مع خصومات بارزة وطاقة تبريد لافتة.',
    bestFor: 'عروض الصيف والملابس الشاطئية والإلكترونيات والمشروبات',
    tags: ['عربي', 'صيف', 'عروض صيفية', 'شاطئ', 'summer', 'seasonal', 'fresh', 'rtl'],
    defaultSizeId: 'sign-a4',
    suitedSizes: ['sign', 'custom'],
    themes: [
      theme('summer-ocean', 'أزرق المحيط', '#0284c7', '#ffffff', '#0c2340', '#4d7a9e', '#f0f9ff'),
      theme('summer-coral', 'مرجاني الصيف', '#f43f5e', '#ffffff', '#3b0a18', '#9c6470', '#fff1f4'),
    ],
    rtl: true,
    defaults: defaults('ar-AE', 'AED', {
      name: 'Portable air cooler',
      nameAr: 'مبرد هواء محمول',
      price: 24900,
      oldPrice: 34900,
      packQty: 1,
      unit: 'pc',
      category: 'كهربائيات',
      note: 'برودة فورية • كتيم للماء',
      validUntil: 'نهاية الصيف',
    }),
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          shape('sky-band', rel(size, 0, 0, 1, 0.14), t.accent),
          shape('wave-1', rel(size, 0, 0.1, 0.5, 0.09), t.accent, 'ellipse', {
            opacity: 0.35,
          }),
          shape('wave-2', rel(size, 0.5, 0.1, 0.5, 0.09), t.accent, 'ellipse', {
            opacity: 0.25,
          }),
          text('season', rel(size, 0.06, 0.015, 0.88, 0.06), 'تخفيضات الصيف 🌊', {
            color: t.accentInk,
            weight: 700,
            align: 'center',
            sizePt: pt(size.heightMm * 0.05),
          }),
          shape('pct-badge', rel(size, 0.04, 0.08, 0.24, 0.2), '#ffcf44', 'starburst', {
            points: 10,
          }),
          text('pct-text', rel(size, 0.055, 0.115, 0.21, 0.12), 'خصم\n{pctOff}٪', {
            color: '#1a1a1a',
            weight: 700,
            align: 'center',
            sizePt: pt(size.heightMm * 0.038),
            lineHeight: 1.05,
          }),
          photo('product-photo', rel(size, 0.05, 0.21, 0.9, 0.38)),
          text('product-name', rel(size, 0.06, 0.6, 0.88, 0.07), '{nameAr}', {
            color: t.ink,
            weight: 700,
            align: 'center',
            sizePt: pt(size.heightMm * 0.055),
          }),
          text('product-note', rel(size, 0.08, 0.675, 0.84, 0.04), '{note}', {
            color: t.muted,
            align: 'center',
            sizePt: pt(size.heightMm * 0.032),
          }),
          shape('price-zone', rel(size, 0.04, 0.725, 0.92, 0.22), t.accent, 'rect', {
            radiusMm: 5,
          }),
          price(
            'old-price',
            rel(size, 0.08, 0.735, 0.84, 0.055),
            'oldPrice',
            arabicWasStyle(t, { color: t.accentInk, align: 'center' }),
          ),
          price('price', rel(size, 0.06, 0.79, 0.88, 0.13), 'price', {
            color: t.accentInk,
            weight: 700,
            align: 'center',
          }),
          text('validity', rel(size, 0.06, 0.95, 0.88, 0.035), 'ساري حتى {validUntil}', {
            color: t.muted,
            align: 'center',
            sizePt: pt(size.heightMm * 0.028),
          }),
        ],
      };
    },
  },
  {
    id: 'arabic-back-to-eid',
    name: 'تصفية ما بعد العيد',
    category: 'sale',
    description: 'بطاقة تصفية ما بعد العيد بألوان احتفالية خافتة وخصومات كبيرة وإطار مزركش.',
    bestFor: 'تصفية ما بعد العيد وبقايا الموسم الاحتفالي',
    tags: ['عربي', 'تصفية', 'ما بعد العيد', 'خصومات', 'post-eid', 'clearance', 'sale', 'rtl'],
    defaultSizeId: 'sign-a4',
    suitedSizes: ['sign', 'custom'],
    themes: [
      theme(
        'post-eid-teal',
        'فيروزي احتفالي',
        '#0d9488',
        '#ffffff',
        '#042f2e',
        '#4d7a77',
        '#f0fdfa',
      ),
      theme(
        'post-eid-amber',
        'عنبر احتفالي',
        '#d97706',
        '#ffffff',
        '#361d00',
        '#80673f',
        '#fffbeb',
      ),
    ],
    rtl: true,
    defaults: defaults('ar-SA', 'SAR', {
      name: 'Celebration gift wrap',
      nameAr: 'ورق تغليف هدايا احتفالية',
      price: 1500,
      oldPrice: 3500,
      packQty: 10,
      unit: 'pc',
      category: 'مستلزمات العيد',
      note: 'تصفية بعد العيد',
      validUntil: 'نفاد الكمية',
    }),
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          shape('header', rel(size, 0, 0, 1, 0.15), t.accent),
          shape('corner-ornament-tl', rel(size, 0, 0, 0.15, 0.1), t.accentInk, 'ellipse', {
            opacity: 0.1,
          }),
          shape('corner-ornament-tr', rel(size, 0.85, 0, 0.15, 0.1), t.accentInk, 'ellipse', {
            opacity: 0.1,
          }),
          text('clear-headline', rel(size, 0.05, 0.015, 0.9, 0.065), 'تصفية ما بعد العيد', {
            color: t.accentInk,
            weight: 700,
            align: 'center',
            sizePt: pt(size.heightMm * 0.054),
          }),
          shape('big-discount', rel(size, 0.65, 0.07, 0.28, 0.24), '#ff3d00', 'starburst', {
            points: 14,
          }),
          text('big-pct', rel(size, 0.66, 0.1, 0.27, 0.15), 'خصم\nحتى\n٧٠٪', {
            color: '#ffffff',
            weight: 700,
            align: 'center',
            sizePt: pt(size.heightMm * 0.03),
            lineHeight: 1.05,
          }),
          photo('product-photo', rel(size, 0.05, 0.18, 0.55, 0.38)),
          text('product-name', rel(size, 0.06, 0.58, 0.88, 0.07), '{nameAr}', {
            color: t.ink,
            weight: 700,
            align: 'center',
            sizePt: pt(size.heightMm * 0.055),
          }),
          text('product-note', rel(size, 0.08, 0.655, 0.84, 0.04), '{note}', {
            color: t.muted,
            align: 'center',
            sizePt: pt(size.heightMm * 0.032),
          }),
          shape('price-area', rel(size, 0.04, 0.71, 0.92, 0.235), t.accent, 'rect', {
            radiusMm: 5,
          }),
          price(
            'old-price',
            rel(size, 0.08, 0.72, 0.84, 0.055),
            'oldPrice',
            arabicWasStyle(t, { color: t.accentInk, align: 'center' }),
          ),
          price('price', rel(size, 0.06, 0.775, 0.88, 0.13), 'price', {
            color: t.accentInk,
            weight: 700,
            align: 'center',
          }),
          text('validity', rel(size, 0.06, 0.95, 0.88, 0.035), 'حتى {validUntil}', {
            color: t.muted,
            align: 'center',
            sizePt: pt(size.heightMm * 0.028),
          }),
        ],
      };
    },
  },
  {
    id: 'arabic-real-estate',
    name: 'عقارات للبيع',
    category: 'ads',
    description: 'بطاقة عقارية احترافية بلون موثوق مع صورة العقار والسعر الإجمالي والموقع.',
    bestFor: 'شركات العقارات والتطوير العمراني وإعلانات البيع والإيجار',
    tags: ['عربي', 'عقارات', 'بيع', 'شقة', 'real estate', 'property', 'ads', 'rtl'],
    defaultSizeId: 'sign-a4',
    suitedSizes: ['sign', 'custom'],
    themes: [
      theme('realty-navy', 'كحلي الثقة', '#1e3a5f', '#ffffff', '#0a1a2e', '#607080', '#f5f8fc'),
      theme('realty-forest', 'أخضر العمران', '#1d5c3a', '#ffffff', '#0a2518', '#5a7a65', '#f2f9f5'),
    ],
    rtl: true,
    defaults: defaults('ar-AE', 'AED', {
      name: '3BR luxury apartment',
      nameAr: 'شقة فاخرة ٣ غرف',
      price: 85000000,
      oldPrice: 95000000,
      packQty: 1,
      unit: 'pc',
      category: 'عقارات',
      note: 'الموقع: وسط المدينة • ٢٠٠ م²',
      validUntil: 'نهاية الشهر',
    }),
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          shape('top-bar', rel(size, 0, 0, 1, 0.1), t.accent),
          text('agency-name', rel(size, 0.06, 0.01, 0.88, 0.05), '{store}', {
            color: t.accentInk,
            weight: 700,
            align: 'center',
            sizePt: pt(size.heightMm * 0.04),
          }),
          text('for-sale', rel(size, 0.06, 0.055, 0.88, 0.04), 'للبيع / للإيجار', {
            color: t.accentInk,
            align: 'center',
            sizePt: pt(size.heightMm * 0.033),
          }),
          photo('property-photo', rel(size, 0.04, 0.12, 0.92, 0.42)),
          shape('photo-badge', rel(size, 0.04, 0.12, 0.28, 0.1), t.accent, 'rect', { radiusMm: 2 }),
          text('type-badge', rel(size, 0.05, 0.13, 0.25, 0.08), 'شقة فاخرة', {
            color: t.accentInk,
            weight: 700,
            align: 'center',
            sizePt: pt(size.heightMm * 0.042),
          }),
          text('property-name', rel(size, 0.06, 0.55, 0.88, 0.07), '{nameAr}', {
            color: t.ink,
            weight: 700,
            align: 'center',
            sizePt: pt(size.heightMm * 0.056),
          }),
          text('location-note', rel(size, 0.08, 0.625, 0.84, 0.04), '{note}', {
            color: t.muted,
            align: 'center',
            sizePt: pt(size.heightMm * 0.032),
          }),
          shape('price-panel', rel(size, 0.04, 0.675, 0.92, 0.245), t.accent, 'rect', {
            radiusMm: 5,
          }),
          text('price-label', rel(size, 0.08, 0.685, 0.84, 0.04), 'السعر', {
            color: t.accentInk,
            weight: 700,
            align: 'center',
            sizePt: pt(size.heightMm * 0.033),
          }),
          price(
            'old-price',
            rel(size, 0.55, 0.725, 0.38, 0.05),
            'oldPrice',
            arabicWasStyle(t, { color: t.accentInk, align: 'center' }),
          ),
          price('price', rel(size, 0.05, 0.77, 0.9, 0.12), 'price', {
            color: t.accentInk,
            weight: 700,
            align: 'center',
          }),
          text('validity', rel(size, 0.06, 0.945, 0.88, 0.035), 'متاح حتى {validUntil}', {
            color: t.muted,
            align: 'center',
            sizePt: pt(size.heightMm * 0.028),
          }),
        ],
      };
    },
  },
  {
    id: 'arabic-pharmacy-combo',
    name: 'عرض الصيدلية',
    category: 'grocery',
    description: 'بطاقة صيدلية موثوقة بألوان طبية نظيفة مع عرض كومبو وسعر جملة وشارة التوفير.',
    bestFor: 'الصيدليات ومحلات الأدوية والمستلزمات الصحية',
    tags: ['عربي', 'صيدلية', 'صحة', 'دواء', 'pharmacy', 'health', 'combo', 'rtl'],
    defaultSizeId: 'sign-a5',
    suitedSizes: ['sign', 'custom'],
    themes: [
      theme('pharma-teal', 'فيروزي صحي', '#0891b2', '#ffffff', '#0a2d3a', '#4d7a8a', '#f0fbff'),
      theme('pharma-green', 'أخضر الصحة', '#059669', '#ffffff', '#02301f', '#4d7a68', '#f0fdf8'),
    ],
    rtl: true,
    defaults: defaults('ar-SA', 'SAR', {
      name: 'Vitamin C + Zinc combo',
      nameAr: 'كومبو فيتامين ج + زنك',
      price: 4900,
      oldPrice: 6500,
      packQty: 2,
      unit: 'pack',
      category: 'مكملات غذائية',
      note: 'تحت إشراف صيدلاني • عبوتان',
      validUntil: 'نهاية الشهر',
    }),
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          shape('header', rel(size, 0, 0, 1, 0.13), t.accent),
          text('pharma-title', rel(size, 0.06, 0.015, 0.88, 0.055), 'عرض الصيدلية', {
            color: t.accentInk,
            weight: 700,
            align: 'center',
            sizePt: pt(size.heightMm * 0.045),
          }),
          text('combo-label', rel(size, 0.06, 0.07, 0.88, 0.05), 'عرض الكومبو الصحي', {
            color: t.accentInk,
            align: 'center',
            sizePt: pt(size.heightMm * 0.04),
          }),
          shape('save-badge', rel(size, 0.68, 0.01, 0.26, 0.2), '#f59e0b', 'starburst', {
            points: 10,
          }),
          text('save-text', rel(size, 0.69, 0.04, 0.25, 0.14), 'وفّر\n{save}', {
            color: '#1a1a1a',
            weight: 700,
            align: 'center',
            sizePt: pt(size.heightMm * 0.036),
            lineHeight: 1.1,
          }),
          photo('product-photo', rel(size, 0.06, 0.15, 0.88, 0.38)),
          text('product-name', rel(size, 0.06, 0.545, 0.88, 0.065), '{nameAr}', {
            color: t.ink,
            weight: 700,
            align: 'center',
            sizePt: pt(size.heightMm * 0.052),
          }),
          text('pharma-note', rel(size, 0.08, 0.615, 0.84, 0.04), '{note}', {
            color: t.muted,
            align: 'center',
            sizePt: pt(size.heightMm * 0.032),
          }),
          shape('price-box', rel(size, 0.04, 0.67, 0.92, 0.255), t.accent, 'rect', {
            radiusMm: 4,
          }),
          price(
            'old-price',
            rel(size, 0.08, 0.68, 0.84, 0.055),
            'oldPrice',
            arabicWasStyle(t, { color: t.accentInk, align: 'center' }),
          ),
          price('price', rel(size, 0.06, 0.735, 0.88, 0.13), 'price', {
            color: t.accentInk,
            weight: 700,
            align: 'center',
          }),
          text('validity', rel(size, 0.06, 0.935, 0.88, 0.04), 'الصلاحية: حتى {validUntil}', {
            color: t.muted,
            align: 'center',
            sizePt: pt(size.heightMm * 0.03),
          }),
        ],
      };
    },
  },
  {
    id: 'arabic-kids-party',
    name: 'حفلة الأطفال',
    category: 'bold',
    description: 'بطاقة مرحة وملونة لمستلزمات حفلات الأطفال بألوان زاهية وأشكال مبهجة.',
    bestFor: 'محلات ألعاب الأطفال ومستلزمات الحفلات والهدايا',
    tags: ['عربي', 'أطفال', 'حفلة', 'ألعاب', 'kids', 'party', 'fun', 'bold', 'rtl'],
    defaultSizeId: 'sign-a4',
    suitedSizes: ['sign', 'custom'],
    themes: [
      theme(
        'kids-rainbow',
        'قوس قزح الأطفال',
        '#f97316',
        '#ffffff',
        '#1a0a00',
        '#8a6050',
        '#fffbf5',
      ),
      theme('kids-bubblegum', 'علكة وردية', '#ec4899', '#ffffff', '#3b0a20', '#9c6080', '#fff0f8'),
    ],
    rtl: true,
    defaults: defaults('ar-SA', 'SAR', {
      name: 'Party decoration set',
      nameAr: 'طقم زينة حفلة',
      price: 2900,
      oldPrice: 4500,
      packQty: 20,
      unit: 'pc',
      category: 'مستلزمات الحفلات',
      note: '٢٠ قطعة • مناسب لجميع الأعمار',
      validUntil: 'نفاد الكمية',
    }),
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          shape('fun-top', rel(size, 0, 0, 1, 0.12), t.accent),
          shape('balloon-1', rel(size, 0.04, 0.0, 0.14, 0.2), '#ffcf44', 'ellipse', {
            opacity: 0.7,
          }),
          shape('balloon-2', rel(size, 0.82, 0.0, 0.14, 0.2), '#22d3ee', 'ellipse', {
            opacity: 0.7,
          }),
          text('party-headline', rel(size, 0.18, 0.015, 0.64, 0.065), 'حفلة مميزة! 🎉', {
            color: t.accentInk,
            weight: 700,
            align: 'center',
            sizePt: pt(size.heightMm * 0.053),
          }),
          shape('photo-card', rel(size, 0.05, 0.135, 0.9, 0.43), '#ffffff', 'rect', {
            radiusMm: 10,
            stroke: { color: t.accent, widthMm: 0.7, dash: 'solid' },
          }),
          photo('product-photo', rel(size, 0.08, 0.155, 0.84, 0.39)),
          text('product-name', rel(size, 0.06, 0.575, 0.88, 0.07), '{nameAr}', {
            color: t.ink,
            weight: 700,
            align: 'center',
            sizePt: pt(size.heightMm * 0.055),
          }),
          text('party-note', rel(size, 0.08, 0.65, 0.84, 0.04), '{note}', {
            color: t.muted,
            align: 'center',
            sizePt: pt(size.heightMm * 0.032),
          }),
          shape('price-zone', rel(size, 0.04, 0.7, 0.92, 0.245), t.accent, 'rect', {
            radiusMm: 8,
          }),
          price(
            'old-price',
            rel(size, 0.08, 0.71, 0.84, 0.055),
            'oldPrice',
            arabicWasStyle(t, { color: t.accentInk, align: 'center' }),
          ),
          price('price', rel(size, 0.06, 0.765, 0.88, 0.13), 'price', {
            color: t.accentInk,
            weight: 700,
            align: 'center',
          }),
          text('validity', rel(size, 0.06, 0.948, 0.88, 0.035), 'متاح حتى {validUntil}', {
            color: t.muted,
            align: 'center',
            sizePt: pt(size.heightMm * 0.028),
          }),
        ],
      };
    },
  },
  {
    id: 'arabic-travel-tourism',
    name: 'عروض السفر والسياحة',
    category: 'ads',
    description: 'بطاقة إعلانية للرحلات والسياحة بصورة وجهة ملهمة وسعر الباقة السياحية بارز.',
    bestFor: 'وكالات السفر وشركات السياحة والفنادق والمنتجعات',
    tags: ['عربي', 'سفر', 'سياحة', 'رحلات', 'travel', 'tourism', 'holiday', 'ads', 'rtl'],
    defaultSizeId: 'sign-a4',
    suitedSizes: ['sign', 'custom'],
    themes: [
      theme('travel-sky', 'سماء السفر', '#0369a1', '#ffffff', '#0a1f35', '#4d6f8a', '#f0f7ff'),
      theme('travel-sand', 'رمال الرحلة', '#92400e', '#ffffff', '#2d1500', '#80634f', '#fffbf0'),
    ],
    rtl: true,
    defaults: defaults('ar-AE', 'AED', {
      name: '7-night Maldives package',
      nameAr: 'باقة المالديف ٧ ليالٍ',
      price: 350000,
      oldPrice: 480000,
      packQty: 2,
      unit: 'pc',
      category: 'رحلات سياحية',
      note: 'يشمل الفندق والطيران والإفطار',
      validUntil: '٣١ ديسمبر',
    }),
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          shape('sky-header', rel(size, 0, 0, 1, 0.11), t.accent),
          text('agency-name', rel(size, 0.06, 0.01, 0.88, 0.05), '{store}', {
            color: t.accentInk,
            weight: 700,
            align: 'center',
            sizePt: pt(size.heightMm * 0.04),
          }),
          text('offer-type', rel(size, 0.06, 0.06, 0.88, 0.04), 'عرض سياحي مميز', {
            color: t.accentInk,
            align: 'center',
            sizePt: pt(size.heightMm * 0.033),
          }),
          photo('destination-photo', rel(size, 0.03, 0.125, 0.94, 0.43)),
          shape('overlay-badge', rel(size, 0.03, 0.125, 0.32, 0.12), t.accent, 'rect', {
            radiusMm: 3,
            opacity: 0.9,
          }),
          text('nights-badge', rel(size, 0.04, 0.13, 0.3, 0.1), '٧ ليالٍ فاخرة', {
            color: t.accentInk,
            weight: 700,
            align: 'center',
            sizePt: pt(size.heightMm * 0.04),
          }),
          text('dest-name', rel(size, 0.05, 0.565, 0.9, 0.07), '{nameAr}', {
            color: t.ink,
            weight: 700,
            align: 'center',
            sizePt: pt(size.heightMm * 0.057),
          }),
          text('includes', rel(size, 0.06, 0.64, 0.88, 0.04), '{note}', {
            color: t.muted,
            align: 'center',
            sizePt: pt(size.heightMm * 0.032),
          }),
          shape('price-panel', rel(size, 0.04, 0.69, 0.92, 0.245), t.accent, 'rect', {
            radiusMm: 5,
          }),
          text('per-person', rel(size, 0.08, 0.7, 0.84, 0.04), 'سعر الباقة للشخص', {
            color: t.accentInk,
            align: 'center',
            sizePt: pt(size.heightMm * 0.033),
          }),
          price(
            'old-price',
            rel(size, 0.55, 0.74, 0.38, 0.05),
            'oldPrice',
            arabicWasStyle(t, { color: t.accentInk, align: 'center' }),
          ),
          price('price', rel(size, 0.05, 0.785, 0.9, 0.12), 'price', {
            color: t.accentInk,
            weight: 700,
            align: 'center',
          }),
          text('validity', rel(size, 0.06, 0.946, 0.88, 0.035), 'احجز قبل {validUntil}', {
            color: t.muted,
            align: 'center',
            sizePt: pt(size.heightMm * 0.028),
          }),
        ],
      };
    },
  },
] as const satisfies readonly LabelTemplate[];
