/**
 * compactCatalog.ts
 *
 * 4 high-impact compact promotional price tags and sticker badges inspired by
 * commercial GCC & Arabic retail discount artwork:
 * 1. Compact Tanzeelat 3D Pill (تنزيلات UP TO 80% with 3D drop shadow and confetti dots)
 * 2. 3D Speech Balloon Tanzeelat (تنزيلات 3D with circular discount badge in 3 vibrant palettes)
 * 3. Compact Khasm Discount Block (خصم with giant 25% OFF in royal cobalt)
 * 4. Dual Tilted Ardh Khas Tag (عرض خاص dual-block angled stickers with star bursts)
 */

import type {
  LabelTemplate,
  TemplateBuildResult,
  TemplateSizeContext,
  TemplateTheme,
} from './types.js';
import {
  box,
  burstFactory,
  makePt,
  priceFactory,
  rel,
  shape,
  textFactory,
  wasStyle,
} from './elements.js';

const pt = makePt(5);
const RTL_CAIRO = {
  fontToken: 'cairo' as const,
  align: 'center' as const,
  rtl: true,
  autoFit: true,
};
const text = textFactory({ pt });
const arabicText = textFactory({ pt, style: RTL_CAIRO });
const price = priceFactory({ pt, ratio: 0.78 });
const star = burstFactory(5);

/* ──────────────────────────────────────────────────────────────────────────
   Curated Compact Promo Themes
   ────────────────────────────────────────────────────────────────────────── */

interface CompactPillTheme extends TemplateTheme {
  shadow: string;
}

const PILL_THEMES: readonly CompactPillTheme[] = [
  {
    id: 'tanzeelat-yellow',
    name: 'أصفر وأحمر 3D',
    accent: '#ffeb3b',
    accentInk: '#d50000',
    ink: '#111111',
    muted: '#666666',
    paper: '#ffffff',
    shadow: '#5a0005',
  },
  {
    id: 'tanzeelat-white',
    name: 'أبيض ذهبي',
    accent: '#ffffff',
    accentInk: '#d50000',
    ink: '#111111',
    muted: '#555555',
    paper: '#fffde7',
    shadow: '#9e1c1c',
  },
  {
    id: 'tanzeelat-lime',
    name: 'ليموني ليلي',
    accent: '#ccff00',
    accentInk: '#111111',
    ink: '#ffffff',
    muted: '#aaaaaa',
    paper: '#121212',
    shadow: '#000000',
  },
];

interface CompactBubbleTheme extends TemplateTheme {
  balloonColor: string;
  textColor: string;
  textShadowColor: string;
  badgeBgColor: string;
  badgeTextColor: string;
}

const BUBBLE_THEMES: readonly CompactBubbleTheme[] = [
  {
    id: 'bubble-yellow-purple',
    name: 'أصفر وبنفسجي',
    accent: '#ffd600',
    accentInk: '#c2185b',
    ink: '#111111',
    muted: '#666666',
    paper: '#ffffff',
    balloonColor: '#ffd600',
    textColor: '#c2185b',
    textShadowColor: '#4a148c',
    badgeBgColor: '#4a148c',
    badgeTextColor: '#ffd600',
  },
  {
    id: 'bubble-purple-yellow',
    name: 'بنفسجي وذهبي',
    accent: '#6a1b9a',
    accentInk: '#ffeb3b',
    ink: '#111111',
    muted: '#666666',
    paper: '#ffffff',
    balloonColor: '#6a1b9a',
    textColor: '#ffeb3b',
    textShadowColor: '#311b92',
    badgeBgColor: '#d81b60',
    badgeTextColor: '#ffeb3b',
  },
  {
    id: 'bubble-magenta-white',
    name: 'وردي وأبيض',
    accent: '#e91e63',
    accentInk: '#ffffff',
    ink: '#111111',
    muted: '#666666',
    paper: '#ffffff',
    balloonColor: '#e91e63',
    textColor: '#ffffff',
    textShadowColor: '#4a148c',
    badgeBgColor: '#311b92',
    badgeTextColor: '#ffeb3b',
  },
];

const KHASM_THEMES: readonly TemplateTheme[] = [
  {
    id: 'khasm-cobalt',
    name: 'أزرق ملكي وذهب',
    accent: '#1e257e',
    accentInk: '#ffca28',
    ink: '#ffffff',
    muted: '#9fa8da',
    paper: '#131753',
  },
  {
    id: 'khasm-crimson',
    name: 'أحمر وياقوت',
    accent: '#b71c1c',
    accentInk: '#ffe082',
    ink: '#ffffff',
    muted: '#ef9a9a',
    paper: '#700f0f',
  },
  {
    id: 'khasm-emerald',
    name: 'زمرد وليمون',
    accent: '#004d40',
    accentInk: '#eeff41',
    ink: '#ffffff',
    muted: '#80cbc4',
    paper: '#022c25',
  },
];

interface CompactArdhTheme extends TemplateTheme {
  yellowBlock: string;
  redBlock: string;
}

const ARDH_THEMES: readonly CompactArdhTheme[] = [
  {
    id: 'ard-festival',
    name: 'أحمر وأصفر احتفالي',
    accent: '#d50000',
    accentInk: '#ffffff',
    ink: '#111111',
    muted: '#666666',
    paper: '#ffffff',
    yellowBlock: '#ffea00',
    redBlock: '#d50000',
  },
  {
    id: 'ard-cyan-orange',
    name: 'سماوي وبرتقالي',
    accent: '#ff3d00',
    accentInk: '#ffffff',
    ink: '#0a192f',
    muted: '#546e7a',
    paper: '#ffffff',
    yellowBlock: '#00e5ff',
    redBlock: '#ff3d00',
  },
  {
    id: 'ard-purple-gold',
    name: 'بنفسجي وذهب',
    accent: '#7b1fa2',
    accentInk: '#ffd600',
    ink: '#ffffff',
    muted: '#ce93d8',
    paper: '#1b0a2a',
    yellowBlock: '#ffd600',
    redBlock: '#7b1fa2',
  },
];

/* ──────────────────────────────────────────────────────────────────────────
   1. Compact Tanzeelat 3D Pill (Image 1)
   ────────────────────────────────────────────────────────────────────────── */

function buildTanzeelatPill(size: TemplateSizeContext, theme: TemplateTheme): TemplateBuildResult {
  const t = theme as CompactPillTheme;
  const shadowColor = t.shadow ?? '#5a0005';

  return {
    background: { fill: t.paper },
    elements: [
      // Surrounding confetti dots
      shape('dot-red-tl', rel(size, 0.05, 0.05, 0.06, 0.08), '#d50000', 'ellipse'),
      shape('dot-red-tc', rel(size, 0.44, 0.04, 0.05, 0.07), '#d50000', 'ellipse'),
      shape('dot-red-tr', rel(size, 0.88, 0.08, 0.05, 0.07), '#d50000', 'ellipse'),
      shape('dot-red-mr', rel(size, 0.9, 0.44, 0.06, 0.08), '#d50000', 'ellipse'),
      shape('dot-red-br', rel(size, 0.82, 0.84, 0.05, 0.07), '#d50000', 'ellipse'),
      shape('dot-yel-ml', rel(size, 0.04, 0.58, 0.05, 0.07), '#ffea00', 'ellipse'),
      shape('dot-yel-tr', rel(size, 0.74, 0.04, 0.04, 0.05), '#ffea00', 'ellipse'),
      shape('dot-yel-br', rel(size, 0.89, 0.65, 0.06, 0.08), '#ffea00', 'ellipse'),
      shape('dot-yel-bc', rel(size, 0.35, 0.88, 0.06, 0.08), '#ffea00', 'ellipse'),

      // 3D Shadow Pill underneath
      shape('pill-shadow', rel(size, 0.12, 0.14, 0.74, 0.6), shadowColor, 'rect', { radiusMm: 6 }),

      // Main Front Pill
      shape('pill-front', rel(size, 0.14, 0.11, 0.74, 0.6), t.accent, 'rect', {
        radiusMm: 6,
      }),

      // Arabic Headline "تنزيلات"
      arabicText('headline', rel(size, 0.18, 0.14, 0.66, 0.2), 'تنزيلات', {
        color: t.accentInk,
        weight: 700,
      }),

      // "UP TO" label
      text('up-to', rel(size, 0.2, 0.35, 0.2, 0.07), 'UP TO', {
        color: '#111111',
        weight: 700,
        fontToken: 'archivo',
        align: 'left',
      }),

      // Giant discount percent "80%"
      text('discount', rel(size, 0.2, 0.39, 0.6, 0.29), '-80%', {
        color: '#111111',
        weight: 700,
        fontToken: 'archivo',
        align: 'center',
      }),

      // Product Name
      arabicText('name', rel(size, 0.08, 0.7, 0.84, 0.11), '{nameAr}', {
        color: t.ink,
        weight: 700,
      }),

      // Compact Prices
      price('price', rel(size, 0.08, 0.82, 0.46, 0.14), 'price', {
        color: t.accentInk,
        weight: 700,
        align: 'center',
      }),
      price('old-price', rel(size, 0.56, 0.83, 0.36, 0.11), 'oldPrice', wasStyle(t, 'center')),
    ],
  };
}

/* ──────────────────────────────────────────────────────────────────────────
   2. 3D Speech Balloon Tanzeelat (Image 2)
   ────────────────────────────────────────────────────────────────────────── */

function buildTanzeelatBubble(
  size: TemplateSizeContext,
  theme: TemplateTheme,
): TemplateBuildResult {
  const t = theme as CompactBubbleTheme;
  const balloonColor = t.balloonColor ?? t.accent;
  const textColor = t.textColor ?? t.accentInk;
  const textShadowColor = t.textShadowColor ?? t.muted;
  const badgeBgColor = t.badgeBgColor ?? '#4a148c';
  const badgeTextColor = t.badgeTextColor ?? '#ffd600';

  return {
    background: { fill: t.paper },
    elements: [
      // Speech bubble body
      shape('bubble-body', rel(size, 0.06, 0.06, 0.88, 0.52), balloonColor, 'ellipse'),

      // Pointer tail
      shape(
        'bubble-tail',
        { ...rel(size, 0.4, 0.5, 0.16, 0.15), rotationDeg: 180 },
        balloonColor,
        'triangle',
      ),

      // 3D Text Layer 1 (Shadow offset)
      arabicText('headline-3d', rel(size, 0.11, 0.12, 0.62, 0.36), 'تنزيلات', {
        color: textShadowColor,
        weight: 700,
      }),

      // 3D Text Layer 2 (Front face)
      arabicText('headline', rel(size, 0.12, 0.1, 0.62, 0.36), 'تنزيلات', {
        color: textColor,
        weight: 700,
      }),

      // Circular Badge on side
      shape('circle-badge', rel(size, 0.68, 0.25, 0.24, 0.32), badgeBgColor, 'ellipse'),
      text('circle-pct', rel(size, 0.7, 0.33, 0.2, 0.16), '50%', {
        color: badgeTextColor,
        weight: 700,
        fontToken: 'archivo',
        align: 'center',
      }),

      // Product details
      arabicText('name', rel(size, 0.08, 0.67, 0.84, 0.11), '{nameAr}', {
        color: t.ink,
        weight: 700,
      }),

      // Prices
      price('price', rel(size, 0.08, 0.79, 0.46, 0.14), 'price', {
        color: t.accent,
        weight: 700,
        align: 'center',
      }),
      price('old-price', rel(size, 0.56, 0.81, 0.36, 0.1), 'oldPrice', wasStyle(t, 'center')),
    ],
  };
}

/* ──────────────────────────────────────────────────────────────────────────
   3. Compact Khasm Discount Block (Image 3)
   ────────────────────────────────────────────────────────────────────────── */

function buildKhasmBadge(size: TemplateSizeContext, t: TemplateTheme): TemplateBuildResult {
  return {
    background: { fill: t.paper },
    elements: [
      // Solid Colored Card
      box('card-bg', rel(size, 0.03, 0.03, 0.94, 0.94), t.accent, {
        radiusMm: 4,
      }),

      // Arabic Calligraphic "خصم"
      arabicText('khasm', rel(size, 0.1, 0.06, 0.8, 0.24), 'خصم', {
        color: t.accentInk,
        weight: 700,
      }),

      // Giant White Figure "25"
      text('figure', rel(size, 0.14, 0.28, 0.44, 0.36), '25', {
        color: '#ffffff',
        weight: 700,
        fontToken: 'archivo',
        align: 'right',
      }),

      // Vertical "OFF"
      text('off-txt', rel(size, 0.62, 0.3, 0.2, 0.14), 'OFF', {
        color: t.accentInk,
        weight: 700,
        fontToken: 'archivo',
        align: 'left',
      }),

      // Large "%" symbol
      text('percent-sym', rel(size, 0.62, 0.43, 0.22, 0.21), '%', {
        color: t.accentInk,
        weight: 700,
        fontToken: 'archivo',
        align: 'left',
      }),

      // Product Name
      arabicText('name', rel(size, 0.08, 0.67, 0.84, 0.11), '{nameAr}', {
        color: '#ffffff',
        weight: 700,
      }),

      // Price & old price
      price('price', rel(size, 0.08, 0.79, 0.46, 0.14), 'price', {
        color: t.accentInk,
        weight: 700,
        align: 'center',
      }),
      price(
        'old-price',
        rel(size, 0.56, 0.81, 0.36, 0.1),
        'oldPrice',
        wasStyle(t, 'center', { color: t.muted }),
      ),
    ],
  };
}

/* ──────────────────────────────────────────────────────────────────────────
   4. Dual Tilted Ardh Khas Tag (Image 4)
   ────────────────────────────────────────────────────────────────────────── */

function buildArdhKhas(size: TemplateSizeContext, theme: TemplateTheme): TemplateBuildResult {
  const t = theme as CompactArdhTheme;
  const yellowColor = t.yellowBlock ?? '#ffea00';
  const redColor = t.redBlock ?? '#d50000';

  return {
    background: { fill: t.paper },
    elements: [
      // Top Tilted Block (Yellow) rotated -3.5 deg
      shape(
        'box-ard',
        { ...rel(size, 0.18, 0.07, 0.64, 0.25), rotationDeg: -3.5 },
        yellowColor,
        'rect',
        { radiusMm: 2 },
      ),
      arabicText('word-ard', { ...rel(size, 0.2, 0.07, 0.6, 0.25), rotationDeg: -3.5 }, 'عرض', {
        color: '#111111',
        weight: 700,
      }),

      // Bottom Tilted Block (Red) rotated +2.5 deg
      shape(
        'box-khas',
        { ...rel(size, 0.16, 0.28, 0.68, 0.27), rotationDeg: 2.5 },
        redColor,
        'rect',
        { radiusMm: 2 },
      ),
      arabicText('word-khas', { ...rel(size, 0.18, 0.28, 0.64, 0.27), rotationDeg: 2.5 }, 'خاص', {
        color: '#ffffff',
        weight: 700,
      }),

      // Star decorations
      star('star-tr-red', rel(size, 0.8, 0.17, 0.05, 0.07), redColor),
      star('star-tr-yel', rel(size, 0.82, 0.24, 0.07, 0.09), yellowColor),
      star('star-bl-yel', rel(size, 0.08, 0.44, 0.09, 0.11), yellowColor),
      star('star-bl-red', rel(size, 0.06, 0.56, 0.05, 0.07), redColor),

      // Product details
      arabicText('name', rel(size, 0.08, 0.65, 0.84, 0.11), '{nameAr}', {
        color: t.ink,
        weight: 700,
      }),

      // Prices
      price('price', rel(size, 0.08, 0.77, 0.46, 0.15), 'price', {
        color: redColor,
        weight: 700,
        align: 'center',
      }),
      price('old-price', rel(size, 0.56, 0.79, 0.36, 0.1), 'oldPrice', wasStyle(t, 'center')),
    ],
  };
}

/* ──────────────────────────────────────────────────────────────────────────
   Template Definitions
   ────────────────────────────────────────────────────────────────────────── */

export const COMPACT_TEMPLATES: readonly LabelTemplate[] = [
  {
    id: 'compact-tanzeelat-pill',
    name: 'كبسولة تنزيلات 3D',
    category: 'sale',
    description:
      'ملصق تنزيلات مدمج بنمط كبسولة ثلاثية الأبعاد ونقاط احتفالية مع نسبة تخفيض كبرى حتى 80%',
    bestFor: 'عروض التخفيضات الكبرى، ملصقات الرفوف المدمجة وتخفيضات الأزياء والمتاجر',
    tags: ['arabic', 'sale', 'tanzeelat', 'discount', 'compact', 'badge', 'sticker', '3d'],
    defaultSizeId: 'price-cube-74x52',
    suitedSizes: ['grocery', 'clothing', 'sign', 'social', 'sheet', 'custom'],
    minSizeMm: { widthMm: 60, heightMm: 38 },
    themes: PILL_THEMES,
    defaults: {
      locale: 'ar-EG',
      currency: 'EGP',
      product: {
        name: 'Luxury Cotton Apparel',
        nameAr: 'ملابس قطنية فاخرة',
        price: 9900,
        oldPrice: 49900,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildTanzeelatPill(size, t);
    },
  },
  {
    id: 'compact-tanzeelat-bubble',
    name: 'بالون تنزيلات 3D',
    category: 'sale',
    description:
      'بالون عروض مدمج بتأثير ثلاثي الأبعاد مجسم مع شارة دائرية لنسبة الخصم بألوان جذابة',
    bestFor: 'بطاقات الأسعار للمتاجر، نقاط البيع، واجهات المحلات وملصقات الخصومات',
    tags: ['arabic', 'sale', 'bubble', 'callout', '3d', 'compact', 'tanzeelat', 'sticker'],
    defaultSizeId: 'price-cube-74x52',
    suitedSizes: ['grocery', 'clothing', 'sign', 'social', 'sheet', 'custom'],
    minSizeMm: { widthMm: 60, heightMm: 38 },
    themes: BUBBLE_THEMES,
    defaults: {
      locale: 'ar-EG',
      currency: 'EGP',
      product: {
        name: 'Casual Denim Collection',
        nameAr: 'تشكيلة جينز كاجوال',
        price: 14900,
        oldPrice: 29900,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildTanzeelatBubble(size, t);
    },
  },
  {
    id: 'compact-khasm-badge',
    name: 'شارة خصم كحلي كلاسيك',
    category: 'sale',
    description:
      'بطاقة سعر مدمجة أنيقة بلون كحلي ملكي وخط عربي مع رقم خصم كبير 25% OFF وتباين عالي',
    bestFor: 'بطاقات أسعار البوتيكات، معارض الأجهزة، متاجر الملابس والمنتجات الفاخرة',
    tags: ['arabic', 'sale', 'khasm', 'discount', 'compact', 'badge', 'minimal', 'bold'],
    defaultSizeId: 'price-cube-74x52',
    suitedSizes: ['clothing', 'grocery', 'sign', 'social', 'sheet', 'custom'],
    minSizeMm: { widthMm: 60, heightMm: 38 },
    themes: KHASM_THEMES,
    defaults: {
      locale: 'ar-EG',
      currency: 'EGP',
      product: {
        name: 'Smart Watch Elite',
        nameAr: 'ساعة ذكية فاخرة',
        price: 249900,
        oldPrice: 335000,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildKhasmBadge(size, t);
    },
  },
  {
    id: 'compact-ard-khas-stars',
    name: 'عرض خاص كتل مائلة ونجوم',
    category: 'sale',
    description:
      'بطاقة عرض خاص مدمجة بكتل لونية مائلة ديناميكية باللونين الأصفر والأحمر مع نجوم براقة',
    bestFor: 'عروض نهاية الأسبوع، الصفقات السريعة، طاولات العرض وبطاقات الأسعار الترويجية',
    tags: ['arabic', 'sale', 'ardh', 'stars', 'compact', 'bold', 'dynamic', 'sticker'],
    defaultSizeId: 'price-cube-74x52',
    suitedSizes: ['grocery', 'clothing', 'sign', 'social', 'sheet', 'custom'],
    minSizeMm: { widthMm: 60, heightMm: 38 },
    themes: ARDH_THEMES,
    defaults: {
      locale: 'ar-EG',
      currency: 'EGP',
      product: {
        name: 'Family Grocery Bundle',
        nameAr: 'سلة التوفير العائلية',
        price: 7900,
        oldPrice: 13500,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildArdhKhas(size, t);
    },
  },
];
