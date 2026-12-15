import type { TextStyle } from './model.js';
import type { LabelTemplate, TemplateCategory, TemplateTheme } from './types.js';
import { AD_TEMPLATES } from './adCatalog.js';
import { ARABIC_TEMPLATES } from './arabicCatalog.js';
import { CLOTHES_TEMPLATES } from './clothesCatalog.js';
import { COMPACT_TEMPLATES } from './compactCatalog.js';
import { LABEL_TEMPLATES } from './labelCatalog.js';
import { SPECIALTY_TEMPLATES } from './specialtyCatalog.js';
import {
  barcode,
  box,
  burstFactory,
  defineThemes,
  makePt,
  onSaleOnly,
  priceFactory,
  rel,
  ruleFactory,
  shape,
  textFactory,
  wasStyle,
} from './elements.js';
import { PROMO_TEMPLATES } from './promoCatalog.js';

const pt = makePt(5);
const text = textFactory({ pt });
const price = priceFactory({ pt, ratio: 0.78 });
const burst = burstFactory(14);
const rule = ruleFactory(0.35);

const {
  red: RED,
  blue: BLUE,
  green: GREEN,
  orange: ORANGE,
  yellow: YELLOW,
  black: BLACK,
  kraft: KRAFT,
  rose: ROSE,
  navy: NAVY,
  ramadan: RAMADAN,
  eid: EID,
  xmas: XMAS,
} = defineThemes({
  red: ['Market red', '#d92c2c', '#ffffff', '#16191d', '#5c6570', '#ffffff'],
  blue: ['Fresh blue', '#0b57d0', '#ffffff', '#16191d', '#5c6570', '#ffffff'],
  green: ['Farm green', '#1a7f37', '#ffffff', '#14321f', '#4e6a58', '#ffffff'],
  orange: ['Citrus', '#e8590c', '#ffffff', '#231a12', '#7a5c43', '#fff8f0'],
  yellow: ['Deal yellow', '#ffd21e', '#16191d', '#16191d', '#5c5322', '#ffffff'],
  black: ['Ink', '#16191d', '#ffffff', '#16191d', '#5c6570', '#ffffff'],
  kraft: ['Kraft', '#8a5a2b', '#ffffff', '#3d2c1c', '#7d6a55', '#f4e9d8'],
  rose: ['Boutique rose', '#c2255c', '#ffffff', '#2b141d', '#8a5c6c', '#fff5f8'],
  navy: ['Navy', '#1b2a4a', '#ffffff', '#1b2a4a', '#5a6b85', '#ffffff'],
  ramadan: ['Ramadan night', '#123a5c', '#f7d774', '#123a5c', '#4f6b84', '#fdf8ec'],
  eid: ['Eid gold', '#8a6d1f', '#ffffff', '#3c2f0d', '#7a6a3a', '#fffdf4'],
  xmas: ['Holiday red', '#a61e2a', '#ffffff', '#25161a', '#7a5158', '#fdf6f0'],
});

function withInk(themeRef: TemplateTheme, style: Partial<TextStyle> = {}): Partial<TextStyle> {
  return { color: themeRef.ink, ...style };
}

const TAG_TEMPLATES: readonly LabelTemplate[] = [
  {
    id: 'shelf-classic',
    name: 'Shelf Classic',
    category: 'grocery',
    description: 'The everyday supermarket shelf label: name, big price, unit price and barcode.',
    bestFor: 'Grocery shelf rails',
    tags: ['shelf', 'grocery', 'barcode', 'unit price'],
    defaultSizeId: 'shelf-60x30',
    suitedSizes: ['grocery', 'sheet', 'roll', 'custom'],
    minSizeMm: { widthMm: 45, heightMm: 25 },
    themes: [BLUE, RED, GREEN, BLACK],
    build(size, t) {
      return {
        background: {
          fill: t.paper,
          borderColor: '#d7dce3',
          borderWidthMm: 0.3,
        },
        elements: [
          box('accent', rel(size, 0, 0, 1, 0.09), t.accent),
          text('name', rel(size, 0.04, 0.12, 0.92, 0.3), '{name}', {
            ...withInk(t),
            weight: 700,
            align: 'left',
            valign: 'top',
          }),
          price('price', rel(size, 0.55, 0.42, 0.41, 0.42), 'price', {
            color: t.ink,
            align: 'right',
          }),
          text('unit-price', rel(size, 0.04, 0.72, 0.48, 0.16), '{unitPrice}', {
            color: t.muted,
            align: 'left',
            sizePt: pt(size.heightMm * 0.14),
          }),
          barcode('barcode', rel(size, 0.03, 0.42, 0.5, 0.28)),
          text('sku', rel(size, 0.04, 0.9, 0.5, 0.09), '{sku}', {
            color: t.muted,
            align: 'left',
            sizePt: pt(size.heightMm * 0.08),
          }),
        ],
      };
    },
  },
  {
    id: 'shelf-sale',
    name: 'Shelf Sale',
    category: 'sale',
    description: 'Was/now pricing with a percent-off burst for promotions.',
    bestFor: 'Weekly offers',
    tags: ['sale', 'discount', 'was now', 'shelf'],
    defaultSizeId: 'shelf-70x38',
    suitedSizes: ['grocery', 'sheet', 'roll', 'custom'],
    minSizeMm: { widthMm: 38, heightMm: 25 },
    themes: [RED, ORANGE, YELLOW],
    build(size, t) {
      const burstFrame = rel(size, 0.72, 0.02, 0.26, 0.42);
      // "-99%" in Archivo Black is about 3 mm wide at the 4pt floor. A
      // 12%-wide box is narrower than that on a 24 mm roll, so the percent
      // was split into "-9" and "9%". Keep the usual box, and widen it only
      // enough to hold one line, centered on the burst.
      const pctH = size.heightMm * 0.17;
      const pctW = Math.min(burstFrame.wMm * 0.72, Math.max(size.widthMm * 0.12, 3.4));
      const pctFrame = {
        xMm: burstFrame.xMm + (burstFrame.wMm - pctW) / 2,
        yMm: burstFrame.yMm + (burstFrame.hMm - pctH) / 2,
        wMm: pctW,
        hMm: pctH,
      };
      return {
        background: {
          fill: t.paper,
          borderColor: t.accent,
          borderWidthMm: 0.6,
        },
        elements: [
          box('banner', rel(size, 0, 0, 1, 0.2), t.accent),
          text('banner-text', rel(size, 0.03, 0.01, 0.6, 0.18), 'SPECIAL OFFER', {
            color: t.accentInk,
            weight: 700,
            align: 'left',
            letterSpacing: 80,
            fontToken: 'oswald',
          }),
          burst('burst', burstFrame, t.accent === YELLOW.accent ? '#d92c2c' : t.accent),
          text('pct', pctFrame, '-{pctOff}%', {
            color: '#ffffff',
            weight: 700,
            fontToken: 'archivo',
            align: 'center',
          }),
          text('name', rel(size, 0.04, 0.24, 0.64, 0.26), '{name}', {
            ...withInk(t),
            weight: 700,
            align: 'left',
            valign: 'top',
          }),
          price('was', rel(size, 0.04, 0.56, 0.3, 0.18), 'oldPrice', wasStyle(t, 'left')),
          price('price', rel(size, 0.36, 0.5, 0.6, 0.4), 'price', {
            color: t.accent,
            align: 'right',
          }),
          text('unit-price', rel(size, 0.04, 0.78, 0.34, 0.14), '{unitPrice}', {
            color: t.muted,
            align: 'left',
            sizePt: pt(size.heightMm * 0.11),
          }),
        ],
      };
    },
  },
  {
    id: 'shelf-bilingual',
    name: 'Bilingual Shelf',
    category: 'grocery',
    description: 'Arabic and English product names side by side with a clear price.',
    bestFor: 'Bilingual stores',
    tags: ['arabic', 'bilingual', 'shelf', 'rtl', 'ثنائي اللغة', 'رف', 'بطاقة سعر'],
    defaultSizeId: 'shelf-70x38',
    suitedSizes: ['grocery', 'sheet', 'roll', 'custom'],
    minSizeMm: { widthMm: 45, heightMm: 25 },
    themes: [GREEN, BLUE, BLACK],
    rtl: true,
    build(size, t) {
      return {
        background: {
          fill: t.paper,
          borderColor: '#d7dce3',
          borderWidthMm: 0.3,
        },
        elements: [
          text('name-ar', rel(size, 0.04, 0.05, 0.92, 0.24), '{nameAr}', {
            ...withInk(t),
            weight: 700,
            align: 'right',
            rtl: true,
            fontToken: 'cairo',
          }),
          text('name', rel(size, 0.04, 0.31, 0.92, 0.17), '{name}', {
            color: t.muted,
            align: 'right',
          }),
          rule('divider', rel(size, 0.04, 0.51, 0.92, 0.01), '#d7dce3'),
          price('price', rel(size, 0.5, 0.55, 0.46, 0.4), 'price', {
            color: t.accent,
            align: 'right',
          }),
          text('unit-price', rel(size, 0.04, 0.56, 0.43, 0.14), '{unitPrice}', {
            color: t.muted,
            align: 'left',
            sizePt: pt(size.heightMm * 0.11),
          }),
          barcode('barcode', rel(size, 0.04, 0.73, 0.43, 0.23)),
        ],
      };
    },
  },
  {
    id: 'fresh-market',
    name: 'Fresh Market',
    category: 'grocery',
    description: 'A produce-style card with a friendly header band and honest pricing.',
    bestFor: 'Fruit & veg, bakery, deli',
    tags: ['produce', 'fresh', 'talker'],
    defaultSizeId: 'shelf-talker-100x75',
    suitedSizes: ['grocery', 'sign', 'custom'],
    minSizeMm: { widthMm: 60, heightMm: 30 },
    themes: [GREEN, ORANGE, KRAFT],
    build(size, t) {
      return {
        background: { fill: t.paper, radiusMm: 2 },
        elements: [
          box('header', rel(size, 0, 0, 1, 0.2), t.accent, { radiusMm: 0 }),
          text('header-text', rel(size, 0.04, 0.02, 0.92, 0.16), 'FRESH TODAY', {
            color: t.accentInk,
            weight: 700,
            align: 'center',
            fontToken: 'oswald',
            letterSpacing: 140,
          }),
          text('name', rel(size, 0.05, 0.24, 0.9, 0.22), '{name}', {
            ...withInk(t),
            weight: 700,
            align: 'center',
          }),
          price('price', rel(size, 0.1, 0.48, 0.8, 0.34), 'pricePerPack', {
            color: t.accent,
            align: 'center',
          }),
          text('origin', rel(size, 0.05, 0.85, 0.9, 0.1), '{origin}', {
            color: t.muted,
            align: 'center',
            sizePt: pt(size.heightMm * 0.08),
          }),
        ],
      };
    },
  },
  {
    id: 'price-cube',
    name: 'Big Price Cube',
    category: 'bold',
    description: 'Price first, everything else second. Readable from across the aisle.',
    bestFor: 'End caps and stacks',
    tags: ['bold', 'price', 'cube'],
    defaultSizeId: 'price-cube-74x52',
    suitedSizes: ['grocery', 'sign', 'sheet', 'roll', 'custom'],
    minSizeMm: { widthMm: 38, heightMm: 20 },
    themes: [YELLOW, RED, BLUE],
    build(size, t) {
      const onAccent = t.id === 'yellow';
      return {
        background: { fill: onAccent ? t.accent : t.paper },
        elements: [
          text('name', rel(size, 0.04, 0.05, 0.92, 0.18), '{name}', {
            color: onAccent ? t.accentInk : t.ink,
            weight: 700,
            align: 'center',
          }),
          price('price', rel(size, 0.05, 0.26, 0.9, 0.5), 'price', {
            color: onAccent ? t.accentInk : t.accent,
            align: 'center',
          }),
          text('unit-price', rel(size, 0.05, 0.8, 0.9, 0.13), '{unitPrice}', {
            color: onAccent ? t.accentInk : t.muted,
            align: 'center',
            sizePt: pt(size.heightMm * 0.1),
          }),
        ],
      };
    },
  },
  {
    id: 'shelf-strip',
    name: 'Rail Strip',
    category: 'grocery',
    description: 'A full-width strip for shelf rails: name left, code centre, price right.',
    bestFor: 'Shelf edge rails',
    tags: ['strip', 'rail', 'shelf'],
    defaultSizeId: 'shelf-strip-210x26',
    suitedSizes: ['grocery', 'custom'],
    minSizeMm: { widthMm: 100, heightMm: 20 },
    themes: [BLUE, BLACK, GREEN],
    build(size, t) {
      return {
        background: {
          fill: t.paper,
          borderColor: '#d7dce3',
          borderWidthMm: 0.3,
        },
        elements: [
          box('edge', rel(size, 0, 0, 0.012, 1), t.accent),
          text('name', rel(size, 0.03, 0.12, 0.4, 0.5), '{name}', {
            ...withInk(t),
            weight: 700,
            align: 'left',
          }),
          text('sku', rel(size, 0.03, 0.66, 0.3, 0.24), '{sku}', {
            color: t.muted,
            align: 'left',
            sizePt: pt(size.heightMm * 0.18),
          }),
          barcode('barcode', rel(size, 0.47, 0.14, 0.16, 0.72)),
          text('unit-price', rel(size, 0.66, 0.3, 0.14, 0.4), '{unitPrice}', {
            color: t.muted,
            align: 'right',
            sizePt: pt(size.heightMm * 0.22),
          }),
          price('price', rel(size, 0.8, 0.08, 0.18, 0.84), 'price', {
            color: t.ink,
            align: 'right',
          }),
        ],
      };
    },
  },
  {
    id: 'promo-burst',
    name: 'Promo Burst',
    category: 'sale',
    description: 'A loud percent-off starburst with the deal price front and centre.',
    bestFor: 'Flash deals',
    tags: ['burst', 'discount', 'loud'],
    defaultSizeId: 'promo-burst-90x90',
    suitedSizes: ['grocery', 'sign', 'custom'],
    minSizeMm: { widthMm: 60, heightMm: 30 },
    themes: [RED, ORANGE, YELLOW],
    build(size, t) {
      const burstFill = t.id === 'yellow' ? '#d92c2c' : t.accent;
      return {
        background: { fill: t.id === 'yellow' ? t.accent : t.paper },
        elements: [
          burst('burst', rel(size, 0.08, 0.03, 0.84, 0.62), burstFill, 16),
          text('pct', rel(size, 0.22, 0.2, 0.56, 0.24), '{pctOff}%', {
            color: '#ffffff',
            fontToken: 'archivo',
            weight: 700,
            align: 'center',
          }),
          onSaleOnly(
            text('off', rel(size, 0.28, 0.44, 0.44, 0.1), 'OFF', {
              color: '#ffffff',
              fontToken: 'oswald',
              weight: 700,
              align: 'center',
              letterSpacing: 220,
            }),
          ),
          text('name', rel(size, 0.06, 0.66, 0.88, 0.12), '{name}', {
            color: t.id === 'yellow' ? t.accentInk : t.ink,
            weight: 700,
            align: 'center',
          }),
          price('was', rel(size, 0.14, 0.79, 0.32, 0.09), 'oldPrice', wasStyle(t, 'right')),
          price('price', rel(size, 0.5, 0.76, 0.4, 0.16), 'price', {
            color: t.id === 'yellow' ? t.accentInk : burstFill,
            align: 'left',
          }),
        ],
      };
    },
  },
  {
    id: 'clearance-sign',
    name: 'Clearance Sign',
    category: 'sale',
    description: 'A poster-size sign with was/now pricing and an urgency footer.',
    bestFor: 'A5/A4 window and stack signs',
    tags: ['clearance', 'poster', 'sign'],
    defaultSizeId: 'sign-a5',
    suitedSizes: ['sign', 'custom'],
    themes: [RED, BLACK, ORANGE],
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          box('header', rel(size, 0, 0, 1, 0.18), t.accent),
          text('header-text', rel(size, 0.04, 0.03, 0.92, 0.12), 'CLEARANCE', {
            color: t.accentInk,
            fontToken: 'archivo',
            align: 'center',
            letterSpacing: 120,
          }),
          text('name', rel(size, 0.06, 0.23, 0.88, 0.14), '{name}', {
            ...withInk(t),
            weight: 700,
            align: 'center',
          }),
          price('was', rel(size, 0.2, 0.4, 0.6, 0.1), 'oldPrice', wasStyle(t, 'center')),
          price('price', rel(size, 0.08, 0.5, 0.84, 0.28), 'price', {
            color: t.accent,
            align: 'center',
          }),
          text('save', rel(size, 0.1, 0.8, 0.8, 0.07), 'YOU SAVE {save}', {
            color: t.ink,
            weight: 700,
            align: 'center',
            fontToken: 'oswald',
            letterSpacing: 60,
          }),
          text('until', rel(size, 0.1, 0.89, 0.8, 0.06), 'Offer valid until {validUntil}', {
            color: t.muted,
            align: 'center',
            sizePt: pt(size.heightMm * 0.045),
          }),
        ],
      };
    },
  },
  {
    id: 'percent-banner',
    name: 'Percent Banner',
    category: 'sale',
    description: 'Just the number. A huge percent-off wall banner.',
    bestFor: 'Window stickers, sale walls',
    tags: ['percent', 'banner', 'sale'],
    defaultSizeId: 'sign-a6',
    suitedSizes: ['sign', 'grocery', 'sheet', 'roll', 'custom'],
    minSizeMm: { widthMm: 38, heightMm: 25 },
    themes: [RED, YELLOW, BLACK],
    build(size, t) {
      return {
        background: { fill: t.accent },
        elements: [
          text('sale', rel(size, 0.08, 0.06, 0.84, 0.1), 'SALE', {
            color: t.accentInk,
            fontToken: 'oswald',
            weight: 700,
            align: 'center',
            letterSpacing: 400,
          }),
          text('pct', rel(size, 0.05, 0.2, 0.9, 0.44), '{pctOff}%', {
            color: t.accentInk,
            fontToken: 'archivo',
            align: 'center',
          }),
          onSaleOnly(
            text('off', rel(size, 0.2, 0.66, 0.6, 0.12), 'OFF', {
              color: t.accentInk,
              fontToken: 'archivo',
              align: 'center',
              letterSpacing: 300,
            }),
          ),
          text('name', rel(size, 0.08, 0.84, 0.84, 0.08), '{name}', {
            color: t.accentInk,
            align: 'center',
            sizePt: pt(size.heightMm * 0.06),
          }),
        ],
      };
    },
  },
  {
    id: 'hangtag-classic',
    name: 'Hang Tag Classic',
    category: 'clothing',
    description: 'A clean boutique hang tag: brand up top, price at the bottom.',
    bestFor: 'Clothing racks',
    tags: ['hang tag', 'clothing', 'boutique'],
    defaultSizeId: 'hangtag-50x90',
    suitedSizes: ['clothing', 'custom'],
    minSizeMm: { widthMm: 40, heightMm: 60 },
    themes: [BLACK, KRAFT, ROSE],
    build(size, t) {
      return {
        background: {
          fill: t.paper,
          borderColor: '#d7dce3',
          borderWidthMm: 0.3,
          radiusMm: 2,
        },
        punchHole: { diameterMm: 5, offsetMm: 7, align: 'center' },
        elements: [
          text('brand', rel(size, 0.06, 0.14, 0.88, 0.08), '{brand}', {
            color: t.muted,
            align: 'center',
            letterSpacing: 300,
            uppercase: true,
            sizePt: pt(size.heightMm * 0.05),
          }),
          rule('divider-top', rel(size, 0.2, 0.24, 0.6, 0.004), '#d7dce3'),
          text('name', rel(size, 0.07, 0.28, 0.86, 0.16), '{name}', {
            ...withInk(t),
            weight: 700,
            align: 'center',
          }),
          text('sizes', rel(size, 0.07, 0.46, 0.86, 0.07), '{sizes}', {
            color: t.muted,
            align: 'center',
            sizePt: pt(size.heightMm * 0.05),
          }),
          price('price', rel(size, 0.08, 0.56, 0.84, 0.16), 'price', {
            color: t.accent,
            align: 'center',
          }),
          barcode('barcode', rel(size, 0.14, 0.76, 0.72, 0.13)),
          text('sku', rel(size, 0.07, 0.9, 0.86, 0.05), '{sku}', {
            color: t.muted,
            align: 'center',
            sizePt: pt(size.heightMm * 0.035),
          }),
        ],
      };
    },
  },
  {
    id: 'hangtag-sale',
    name: 'Hang Tag Sale',
    category: 'clothing',
    description: 'Sale hang tag with was/now pricing and a bold percent flash.',
    bestFor: 'Markdowns',
    tags: ['hang tag', 'sale', 'discount', 'clothing'],
    defaultSizeId: 'hangtag-50x90',
    suitedSizes: ['clothing', 'custom'],
    minSizeMm: { widthMm: 40, heightMm: 60 },
    themes: [RED, ROSE, BLACK],
    build(size, t) {
      return {
        background: { fill: t.accent, radiusMm: 2 },
        punchHole: { diameterMm: 5, offsetMm: 7, align: 'center' },
        elements: [
          text('sale', rel(size, 0.06, 0.13, 0.88, 0.09), 'SALE', {
            color: t.accentInk,
            fontToken: 'archivo',
            align: 'center',
            letterSpacing: 260,
          }),
          box('panel', rel(size, 0.08, 0.26, 0.84, 0.62), t.paper, {
            radiusMm: 1.5,
          }),
          text('name', rel(size, 0.12, 0.3, 0.76, 0.12), '{name}', {
            ...withInk(t),
            weight: 700,
            align: 'center',
          }),
          text('sizes', rel(size, 0.12, 0.43, 0.76, 0.06), '{sizes}', {
            color: t.muted,
            align: 'center',
            sizePt: pt(size.heightMm * 0.045),
          }),
          price('was', rel(size, 0.12, 0.52, 0.76, 0.08), 'oldPrice', wasStyle(t, 'center')),
          price('price', rel(size, 0.12, 0.61, 0.76, 0.15), 'price', {
            color: t.accent,
            align: 'center',
          }),
          text('pct', rel(size, 0.12, 0.78, 0.76, 0.07), '-{pctOff}%', {
            color: t.ink,
            weight: 700,
            fontToken: 'oswald',
            align: 'center',
          }),
          text('until', rel(size, 0.06, 0.91, 0.88, 0.05), '{validUntil}', {
            color: t.accentInk,
            align: 'center',
            sizePt: pt(size.heightMm * 0.035),
          }),
        ],
      };
    },
  },
  {
    id: 'hangtag-minimal',
    name: 'Hang Tag Minimal',
    category: 'minimal',
    description: 'Quiet typography and plenty of air. Lets the garment speak.',
    bestFor: 'Premium boutiques',
    tags: ['minimal', 'hang tag', 'clothing'],
    defaultSizeId: 'hangtag-40x90',
    suitedSizes: ['clothing', 'custom'],
    minSizeMm: { widthMm: 40, heightMm: 60 },
    themes: [BLACK, KRAFT, NAVY],
    build(size, t) {
      return {
        background: {
          fill: t.paper,
          borderColor: t.ink,
          borderWidthMm: 0.35,
          radiusMm: 0,
        },
        punchHole: { diameterMm: 4, offsetMm: 6, align: 'center' },
        elements: [
          text('brand', rel(size, 0.08, 0.16, 0.84, 0.06), '{brand}', {
            ...withInk(t),
            uppercase: true,
            align: 'center',
            letterSpacing: 350,
            sizePt: pt(size.heightMm * 0.04),
          }),
          text('name', rel(size, 0.08, 0.4, 0.84, 0.12), '{name}', {
            ...withInk(t),
            align: 'center',
            weight: 400,
          }),
          rule('divider', rel(size, 0.3, 0.56, 0.4, 0.003), t.ink, 0.25),
          price('price', rel(size, 0.08, 0.6, 0.84, 0.1), 'price', {
            color: t.ink,
            align: 'center',
            fontToken: 'inter',
            weight: 400,
            centsStyle: 'inline',
          }),
          text('sku', rel(size, 0.08, 0.88, 0.84, 0.045), '{sku}', {
            color: t.muted,
            align: 'center',
            letterSpacing: 200,
            sizePt: pt(size.heightMm * 0.03),
          }),
        ],
      };
    },
  },
  {
    id: 'size-run',
    name: 'Size Run Tag',
    category: 'clothing',
    description: 'Size-first tag for folded stacks and shelves of the same garment.',
    bestFor: 'Folded stacks, shelf bins',
    tags: ['sizes', 'clothing', 'stack'],
    defaultSizeId: 'hangtag-70x70',
    suitedSizes: ['clothing', 'grocery', 'sheet', 'roll', 'custom'],
    minSizeMm: { widthMm: 38, heightMm: 25 },
    themes: [NAVY, BLACK, ROSE],
    build(size, t) {
      return {
        background: {
          fill: t.paper,
          borderColor: '#d7dce3',
          borderWidthMm: 0.3,
          radiusMm: 1.5,
        },
        punchHole: { diameterMm: 5, offsetMm: 6, align: 'center' },
        elements: [
          text('name', rel(size, 0.06, 0.12, 0.88, 0.12), '{name}', {
            ...withInk(t),
            weight: 700,
            align: 'center',
          }),
          box('size-band', rel(size, 0.06, 0.28, 0.88, 0.3), t.accent, {
            radiusMm: 1.5,
          }),
          text('sizes', rel(size, 0.08, 0.32, 0.84, 0.22), '{sizes}', {
            color: t.accentInk,
            fontToken: 'oswald',
            weight: 700,
            align: 'center',
            letterSpacing: 120,
          }),
          price('price', rel(size, 0.08, 0.62, 0.84, 0.2), 'price', {
            color: t.ink,
            align: 'center',
          }),
          barcode('barcode', rel(size, 0.2, 0.84, 0.6, 0.11)),
        ],
      };
    },
  },
  {
    id: 'jewelry-barbell',
    name: 'Jewellery Barbell',
    category: 'clothing',
    description: 'A tiny fold-over tag for jewellery and accessories.',
    bestFor: 'Rings, chains, watches',
    tags: ['jewellery', 'jewelry', 'barbell', 'tiny'],
    defaultSizeId: 'jewelry-45x10',
    suitedSizes: ['custom'],
    themes: [BLACK, KRAFT, ROSE],
    build(size, t) {
      return {
        background: {
          fill: t.paper,
          borderColor: '#d7dce3',
          borderWidthMm: 0.2,
          radiusMm: 1.2,
        },
        foldLine: true,
        elements: [
          text('sku', rel(size, 0.03, 0.16, 0.44, 0.34), '{sku}', {
            color: t.muted,
            align: 'center',
            sizePt: pt(size.heightMm * 0.3),
          }),
          text('name', rel(size, 0.03, 0.52, 0.44, 0.32), '{name}', {
            ...withInk(t),
            align: 'center',
            sizePt: pt(size.heightMm * 0.28),
          }),
          price('price', rel(size, 0.53, 0.14, 0.44, 0.72), 'price', {
            color: t.ink,
            align: 'center',
            centsStyle: 'inline',
            fontToken: 'inter',
          }),
        ],
      };
    },
  },
  {
    id: 'ramadan-offer',
    name: 'Ramadan Offer',
    category: 'seasonal',
    description: 'Ramadan Kareem promo card with bilingual greeting and offer price.',
    bestFor: 'Ramadan promotions',
    tags: ['ramadan', 'seasonal', 'arabic', 'offer', 'رمضان', 'عروض رمضان', 'رمضان كريم'],
    defaultSizeId: 'shelf-talker-100x75',
    suitedSizes: ['grocery', 'sign', 'sheet', 'roll', 'custom'],
    minSizeMm: { widthMm: 60, heightMm: 30 },
    themes: [RAMADAN, EID, GREEN],
    rtl: true,
    build(size, t) {
      return {
        background: {
          fill: t.paper,
          borderColor: t.accent,
          borderWidthMm: 0.6,
          radiusMm: 2,
        },
        elements: [
          box('header', rel(size, 0, 0, 1, 0.22), t.accent),
          text('greeting-ar', rel(size, 0.04, 0.02, 0.92, 0.12), 'عروض رمضان', {
            color: t.id === 'ramadan' ? '#f7d774' : t.accentInk,
            fontToken: 'cairo',
            weight: 700,
            align: 'center',
            rtl: true,
          }),
          text('greeting', rel(size, 0.04, 0.14, 0.92, 0.06), 'RAMADAN OFFERS', {
            color: t.accentInk,
            fontToken: 'oswald',
            align: 'center',
            letterSpacing: 260,
            sizePt: pt(size.heightMm * 0.045),
          }),
          text('name-ar', rel(size, 0.05, 0.28, 0.9, 0.14), '{nameAr}', {
            ...withInk(t),
            fontToken: 'cairo',
            weight: 700,
            align: 'center',
            rtl: true,
          }),
          text('name', rel(size, 0.05, 0.43, 0.9, 0.08), '{name}', {
            color: t.muted,
            align: 'center',
            sizePt: pt(size.heightMm * 0.06),
          }),
          price('was', rel(size, 0.1, 0.55, 0.35, 0.1), 'oldPrice', wasStyle(t, 'center')),
          price('price', rel(size, 0.45, 0.52, 0.45, 0.24), 'price', {
            color: t.accent,
            align: 'center',
            arabicNumerals: true,
            currencyPosition: 'after',
          }),
          text('until', rel(size, 0.05, 0.85, 0.9, 0.08), 'العرض ساري حتى {validUntil}', {
            color: t.muted,
            fontToken: 'cairo',
            align: 'center',
            rtl: true,
            sizePt: pt(size.heightMm * 0.05),
          }),
        ],
      };
    },
  },
  {
    id: 'holiday-deal',
    name: 'Holiday Deal',
    category: 'seasonal',
    description: 'A festive frame for end-of-year promotions.',
    bestFor: 'Christmas and New Year sales',
    tags: ['holiday', 'christmas', 'seasonal'],
    defaultSizeId: 'price-cube-74x52',
    suitedSizes: ['grocery', 'sign', 'sheet', 'roll', 'custom'],
    minSizeMm: { widthMm: 38, heightMm: 25 },
    themes: [XMAS, GREEN, BLACK],
    build(size, t) {
      return {
        background: {
          fill: t.paper,
          borderColor: t.accent,
          borderWidthMm: 1,
          radiusMm: 2,
        },
        elements: [
          text('header', rel(size, 0.05, 0.05, 0.9, 0.1), 'HOLIDAY DEAL', {
            color: t.accent,
            fontToken: 'oswald',
            weight: 700,
            align: 'center',
            letterSpacing: 220,
          }),
          text('name', rel(size, 0.05, 0.18, 0.9, 0.16), '{name}', {
            ...withInk(t),
            weight: 700,
            align: 'center',
          }),
          price('price', rel(size, 0.08, 0.38, 0.84, 0.32), 'price', {
            color: t.accent,
            align: 'center',
          }),
          price('was', rel(size, 0.25, 0.72, 0.5, 0.1), 'oldPrice', wasStyle(t, 'center')),
          text('until', rel(size, 0.05, 0.86, 0.9, 0.08), 'Ends {validUntil}', {
            color: t.muted,
            align: 'center',
            sizePt: pt(size.heightMm * 0.06),
          }),
        ],
      };
    },
  },
  {
    id: 'premium-shield-badge',
    name: 'Premium Shield Badge',
    category: 'minimal',
    description:
      'A world-class, premium badge featuring a custom shield shape and elegant layout for luxury goods.',
    bestFor: 'Luxury goods, fine wine, artisan products',
    tags: ['premium', 'shield', 'badge', 'luxury', 'svg', 'custom shape'],
    defaultSizeId: 'hangtag-70x70',
    suitedSizes: ['clothing', 'custom'],
    minSizeMm: { widthMm: 40, heightMm: 40 },
    themes: [BLACK, NAVY, ROSE],
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          shape('shield', rel(size, 0.1, 0.1, 0.8, 0.8), t.paper, 'path', {
            stroke: { color: t.accent, widthMm: 0.7, dash: 'solid' },
            vertices: [
              { x: 0.5, y: 0.05 },
              { x: 0.9, y: 0.2 },
              { x: 0.9, y: 0.6 },
              { x: 0.5, y: 0.95 },
              { x: 0.1, y: 0.6 },
              { x: 0.1, y: 0.2 },
            ],
          }),
          text('brand', rel(size, 0.28, 0.32, 0.44, 0.1), '{brand}', {
            ...withInk(t),
            uppercase: true,
            align: 'center',
            letterSpacing: 120,
            sizePt: pt(size.heightMm * 0.04),
          }),
          text('name', rel(size, 0.28, 0.45, 0.44, 0.11), '{name}', {
            ...withInk(t),
            align: 'center',
            weight: 700,
          }),
          price('price', rel(size, 0.31, 0.57, 0.38, 0.11), 'price', {
            color: t.accent,
            align: 'center',
          }),
        ],
      };
    },
  },
  {
    id: 'sale-ribbon-badge',
    name: 'Sale Ribbon Badge',
    category: 'sale',
    description: 'Features an eye-catching ribbon shape for sales.',
    bestFor: 'Clearance, big promotions',
    tags: ['ribbon', 'sale', 'svg', 'clearance', 'premium'],
    defaultSizeId: 'price-cube-74x52',
    suitedSizes: ['sign', 'custom', 'clothing'],
    minSizeMm: { widthMm: 40, heightMm: 30 },
    themes: [RED, YELLOW, BLACK],
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          shape('ribbon', rel(size, 0, 0, 0.45, 0.4), t.accent, 'path', {
            vertices: [
              { x: 0, y: 0 },
              { x: 1, y: 0 },
              { x: 0.8, y: 0.5 },
              { x: 1, y: 1 },
              { x: 0, y: 1 },
            ],
          }),
          text('sale', rel(size, 0.04, 0.08, 0.28, 0.24), 'SALE', {
            color: t.paper,
            align: 'center',
            weight: 700,
          }),
          text('name', rel(size, 0.5, 0.1, 0.45, 0.25), '{name}', {
            ...withInk(t),
            weight: 700,
            align: 'left',
          }),
          price('price', rel(size, 0.5, 0.45, 0.45, 0.4), 'price', {
            color: t.accent,
            align: 'left',
          }),
        ],
      };
    },
  },
] as const;

export const TEMPLATES: readonly LabelTemplate[] = [
  ...AD_TEMPLATES,
  ...ARABIC_TEMPLATES,
  ...PROMO_TEMPLATES,
  ...COMPACT_TEMPLATES,
  ...CLOTHES_TEMPLATES,
  ...TAG_TEMPLATES,
];

export { LABEL_TEMPLATES } from './labelCatalog.js';

export const ALL_TEMPLATES: readonly LabelTemplate[] = [
  ...TEMPLATES,
  ...LABEL_TEMPLATES,
  ...SPECIALTY_TEMPLATES,
];

const DEFAULT_TEMPLATE_ID = 'shelf-classic';
const templatesById = new Map(ALL_TEMPLATES.map((template) => [template.id, template]));
const defaultTemplate = templatesById.get(DEFAULT_TEMPLATE_ID) ?? ALL_TEMPLATES[0]!;

export function getTemplate(id: string | null): LabelTemplate {
  const [templateId = ''] = (id ?? '').split(':', 1);
  return templatesById.get(templateId) ?? defaultTemplate;
}

export const TEMPLATE_CATEGORIES: ReadonlyArray<{
  id: TemplateCategory | 'all';
  name: string;
}> = [
  { id: 'all', name: 'All' },
  { id: 'ads', name: 'Ad designs' },
  { id: 'grocery', name: 'Grocery' },
  { id: 'clothing', name: 'Clothing' },
  { id: 'sale', name: 'Sale' },
  { id: 'seasonal', name: 'Seasonal' },
  { id: 'minimal', name: 'Minimal' },
  { id: 'bold', name: 'Bold' },
];

export const LABEL_CATEGORIES: ReadonlyArray<{
  id:
    | 'all'
    | 'shipping'
    | 'address'
    | 'barcode'
    | 'product'
    | 'badges'
    | 'sale'
    | 'brother'
    | 'thermal';
  name: string;
}> = [
  { id: 'all', name: 'All' },
  { id: 'shipping', name: 'Shipping' },
  { id: 'address', name: 'Address' },
  { id: 'barcode', name: 'Barcode' },
  { id: 'product', name: 'Product & Shelf' },
  { id: 'badges', name: 'Badges' },
  { id: 'sale', name: 'Sale & Price' },
  { id: 'brother', name: 'Brother DK' },
  { id: 'thermal', name: 'Thermal Rolls' },
];
