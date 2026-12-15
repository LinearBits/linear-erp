import type { Frame } from './model.js';
import type { LabelTemplate, TemplateTheme } from './types.js';
import {
  box,
  burstFactory,
  makePt,
  photoFactory,
  priceFactory,
  rel,
  ruleFactory,
  shape,
  textFactory,
  wasStyle,
} from './elements.js';

const pt = makePt(6);
const text = textFactory({ pt });
const price = priceFactory({ pt, ratio: 0.78 });
const burst = burstFactory(16);
const photo = photoFactory({
  fit: 'cover',
  radiusMm: 2,
  name: 'Product photo',
});
const rule = ruleFactory(0.45);

const GROCERY_RED: TemplateTheme = {
  id: 'market-red',
  name: 'Market red',
  accent: '#ef3f2f',
  accentInk: '#ffffff',
  ink: '#17211a',
  muted: '#647067',
  paper: '#fffdf5',
};

const GROCERY_GREEN: TemplateTheme = {
  id: 'market-green',
  name: 'Market green',
  accent: '#16835f',
  accentInk: '#ffffff',
  ink: '#163126',
  muted: '#66786f',
  paper: '#f7fbf3',
};

const GROCERY_BLUE: TemplateTheme = {
  id: 'market-blue',
  name: 'Market blue',
  accent: '#1769e0',
  accentInk: '#ffffff',
  ink: '#101d36',
  muted: '#60708c',
  paper: '#f6f9ff',
};

const FASHION_INK: TemplateTheme = {
  id: 'editorial-ink',
  name: 'Editorial ink',
  accent: '#171717',
  accentInk: '#ffffff',
  ink: '#171717',
  muted: '#6b6b67',
  paper: '#f4f1e8',
};

const FASHION_ROSE: TemplateTheme = {
  id: 'editorial-rose',
  name: 'Editorial rose',
  accent: '#f04474',
  accentInk: '#ffffff',
  ink: '#2a1320',
  muted: '#83586a',
  paper: '#fff4f7',
};

const FASHION_COBALT: TemplateTheme = {
  id: 'editorial-cobalt',
  name: 'Editorial cobalt',
  accent: '#2f4de0',
  accentInk: '#ffffff',
  ink: '#111a48',
  muted: '#6670a2',
  paper: '#f2f4ff',
};

const NIGHT: TemplateTheme = {
  id: 'night',
  name: 'Night',
  accent: '#f8de4b',
  accentInk: '#171717',
  ink: '#ffffff',
  muted: '#c5c5c5',
  paper: '#171717',
};

export const AD_TEMPLATES: readonly LabelTemplate[] = [
  {
    id: 'grocery-hero-ad',
    name: 'Grocery Hero Flyer',
    category: 'ads',
    description:
      'A polished full-page grocery ad with a product-photo drop zone, offer badge and complete price lockup.',
    bestFor: 'Weekly grocery features',
    tags: ['ad', 'grocery', 'flyer', 'photo', 'weekly', 'poster'],
    defaultSizeId: 'sign-a4',
    suitedSizes: ['sign', 'custom'],
    themes: [GROCERY_RED, GROCERY_GREEN, GROCERY_BLUE],
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          box('top-band', rel(size, 0, 0, 1, 0.12), t.accent),
          text('store', rel(size, 0.06, 0.025, 0.45, 0.065), '{store}', {
            color: t.accentInk,
            weight: 700,
            align: 'left',
            letterSpacing: 220,
            uppercase: true,
          }),
          text('campaign', rel(size, 0.52, 0.025, 0.42, 0.065), 'FRESH DEALS', {
            color: t.accentInk,
            fontToken: 'oswald',
            weight: 700,
            align: 'right',
            letterSpacing: 160,
          }),
          box('photo-mat', rel(size, 0.055, 0.155, 0.89, 0.43), '#ffffff', {
            radiusMm: 4,
            stroke: { color: '#e4e8e3', widthMm: 0.5, dash: 'solid' },
          }),
          photo('product-photo', rel(size, 0.07, 0.17, 0.86, 0.4), 'contain', 3),
          burst('discount-burst', rel(size, 0.69, 0.12, 0.25, 0.18), t.accent),
          text('discount', rel(size, 0.75, 0.18, 0.13, 0.06), '-{pctOff}%\nOFF', {
            color: t.accentInk,
            fontToken: 'archivo',
            weight: 700,
            align: 'center',
            lineHeight: 0.88,
          }),
          text('name', rel(size, 0.07, 0.62, 0.86, 0.1), '{name}', {
            color: t.ink,
            fontToken: 'archivo',
            weight: 700,
            align: 'center',
          }),
          price('was', rel(size, 0.06, 0.735, 0.26, 0.065), 'oldPrice', wasStyle(t, 'right')),
          price('price', rel(size, 0.34, 0.7, 0.53, 0.15), 'price', {
            color: t.accent,
            align: 'center',
          }),
          box('footer', rel(size, 0.055, 0.89, 0.89, 0.07), t.ink, {
            radiusMm: 99,
          }),
          text(
            'footer-copy',
            rel(size, 0.08, 0.904, 0.84, 0.04),
            'SHOP TODAY · WHILE STOCKS LAST',
            {
              color: '#ffffff',
              fontToken: 'oswald',
              weight: 700,
              align: 'center',
              letterSpacing: 130,
            },
          ),
          text('terms', rel(size, 0.08, 0.968, 0.84, 0.018), 'Offer ends {validUntil}', {
            color: t.muted,
            align: 'center',
            sizePt: pt(size.heightMm * 0.014),
          }),
        ],
      };
    },
  },
  {
    id: 'grocery-landscape-ad',
    name: 'Aisle Deal Poster',
    category: 'ads',
    description:
      'A high-impact landscape poster that keeps the product photo, saving and selling price readable at a distance.',
    bestFor: 'Aisles, end caps and windows',
    tags: ['ad', 'grocery', 'landscape', 'photo', 'aisle', 'poster'],
    defaultSizeId: 'sign-a4-land',
    suitedSizes: ['sign', 'custom'],
    themes: [GROCERY_GREEN, GROCERY_RED, GROCERY_BLUE],
    build(size, t) {
      // A round burst on portrait signs too, with the saving copy wide and
      // short enough in it that the amount never wraps under its currency.
      const burstSide = Math.min(size.widthMm * 0.26, size.heightMm * 0.3);
      const burstFrame: Frame = {
        xMm: size.widthMm * 0.975 - burstSide,
        yMm: size.heightMm * 0.035,
        wMm: burstSide,
        hMm: burstSide,
      };
      return {
        background: { fill: t.paper },
        elements: [
          box('accent-rail', rel(size, 0, 0, 0.035, 1), t.accent),
          text('eyebrow', rel(size, 0.08, 0.08, 0.38, 0.07), 'DEAL OF THE WEEK', {
            color: t.accent,
            fontToken: 'oswald',
            weight: 700,
            align: 'left',
            letterSpacing: 180,
          }),
          text('name', rel(size, 0.08, 0.17, 0.4, 0.2), '{name}', {
            color: t.ink,
            fontToken: 'archivo',
            weight: 700,
            align: 'left',
            valign: 'top',
          }),
          text('origin', rel(size, 0.08, 0.39, 0.36, 0.06), '{origin}', {
            color: t.muted,
            align: 'left',
          }),
          price('was', rel(size, 0.08, 0.5, 0.18, 0.09), 'oldPrice', wasStyle(t, 'left')),
          price('price', rel(size, 0.08, 0.59, 0.36, 0.2), 'price', {
            color: t.accent,
            align: 'left',
          }),
          text('unit', rel(size, 0.08, 0.8, 0.3, 0.05), '{unitPrice}', {
            color: t.muted,
            align: 'left',
          }),
          box('photo-mat', rel(size, 0.51, 0.07, 0.43, 0.79), '#ffffff', {
            radiusMm: 5,
            stroke: { color: '#e1e6e1', widthMm: 0.5, dash: 'solid' },
          }),
          photo('product-photo', rel(size, 0.525, 0.085, 0.4, 0.76), 'contain', 4),
          burst('discount', burstFrame, t.accent),
          text(
            'discount-copy',
            {
              xMm: burstFrame.xMm + burstSide * 0.21,
              yMm: burstFrame.yMm + burstSide * 0.4,
              wMm: burstSide * 0.58,
              hMm: burstSide * 0.2,
            },
            'SAVE\n{save}',
            {
              color: t.accentInk,
              fontToken: 'archivo',
              weight: 700,
              align: 'center',
              lineHeight: 0.9,
            },
          ),
          box('cta', rel(size, 0.08, 0.89, 0.86, 0.055), t.ink, {
            radiusMm: 99,
          }),
          text('cta-copy', rel(size, 0.1, 0.898, 0.82, 0.038), 'LIMITED TIME · SHOP NOW', {
            color: '#ffffff',
            fontToken: 'oswald',
            weight: 700,
            align: 'center',
            letterSpacing: 160,
          }),
        ],
      };
    },
  },
  {
    id: 'fashion-editorial-ad',
    name: 'Fashion Editorial',
    category: 'ads',
    description:
      'A premium fashion layout with a full-bleed photo zone, restrained typography and a clean product price.',
    bestFor: 'Boutique launches and lookbooks',
    tags: ['ad', 'fashion', 'clothing', 'editorial', 'photo', 'poster'],
    defaultSizeId: 'sign-a4',
    suitedSizes: ['sign', 'custom'],
    themes: [FASHION_INK, FASHION_ROSE, FASHION_COBALT],
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          text('brand', rel(size, 0.07, 0.035, 0.54, 0.055), '{brand}', {
            color: t.ink,
            weight: 700,
            align: 'left',
            uppercase: true,
            letterSpacing: 320,
          }),
          text('season', rel(size, 0.62, 0.035, 0.31, 0.055), 'NEW COLLECTION', {
            color: t.muted,
            align: 'right',
            letterSpacing: 160,
          }),
          box('photo-mat', rel(size, 0.07, 0.12, 0.86, 0.56), '#dedbd2'),
          photo('product-photo', rel(size, 0.07, 0.12, 0.86, 0.56), 'cover', 0),
          box('number-chip', rel(size, 0.73, 0.64, 0.15, 0.075), t.accent, {
            radiusMm: 99,
          }),
          text('number', rel(size, 0.75, 0.653, 0.11, 0.046), '01 / 24', {
            color: t.accentInk,
            weight: 700,
            align: 'center',
          }),
          text('name', rel(size, 0.07, 0.735, 0.62, 0.1), '{name}', {
            color: t.ink,
            fontToken: 'archivo',
            weight: 700,
            align: 'left',
            valign: 'top',
          }),
          price('price', rel(size, 0.69, 0.73, 0.24, 0.1), 'price', {
            color: t.ink,
            align: 'right',
            centsStyle: 'inline',
            fontToken: 'inter',
          }),
          rule('divider', rel(size, 0.07, 0.86, 0.86, 0.002), t.ink, 0.35),
          text('sizes', rel(size, 0.07, 0.88, 0.48, 0.045), 'AVAILABLE IN {sizes}', {
            color: t.muted,
            align: 'left',
            letterSpacing: 100,
          }),
          text('cta', rel(size, 0.55, 0.88, 0.38, 0.045), 'DISCOVER THE EDIT', {
            color: t.accent,
            fontToken: 'oswald',
            weight: 700,
            align: 'right',
            letterSpacing: 130,
          }),
          text('sku', rel(size, 0.07, 0.95, 0.86, 0.025), 'STYLE {sku}', {
            color: t.muted,
            align: 'center',
            letterSpacing: 120,
          }),
        ],
      };
    },
  },
  {
    id: 'fashion-sale-ad',
    name: 'Fashion Sale Drop',
    category: 'ads',
    description:
      'A bold fashion markdown poster with a photo, oversized discount and clear was-now pricing.',
    bestFor: 'Seasonal clothing sales',
    tags: ['ad', 'fashion', 'clothing', 'sale', 'discount', 'photo'],
    defaultSizeId: 'sign-a5',
    suitedSizes: ['sign', 'custom'],
    themes: [FASHION_ROSE, FASHION_COBALT, NIGHT],
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          box('headline-panel', rel(size, 0, 0, 1, 0.2), t.accent),
          text('sale', rel(size, 0.06, 0.03, 0.88, 0.115), 'SALE DROP', {
            color: t.accentInk,
            fontToken: 'archivo',
            weight: 700,
            align: 'center',
            letterSpacing: -30,
          }),
          text('season', rel(size, 0.08, 0.145, 0.84, 0.035), 'LIMITED EDIT · THIS WEEK ONLY', {
            color: t.accentInk,
            align: 'center',
            letterSpacing: 170,
          }),
          box('photo-mat', rel(size, 0.055, 0.235, 0.89, 0.42), '#ffffff', {
            radiusMm: 3,
          }),
          photo('product-photo', rel(size, 0.055, 0.235, 0.89, 0.42), 'cover', 3),
          burst('discount', rel(size, 0.68, 0.57, 0.27, 0.18), t.accent),
          text('discount-copy', rel(size, 0.715, 0.61, 0.2, 0.1), '-{pctOff}%', {
            color: t.accentInk,
            fontToken: 'archivo',
            weight: 700,
            align: 'center',
          }),
          text('name', rel(size, 0.07, 0.69, 0.57, 0.085), '{name}', {
            color: t.ink,
            fontToken: 'archivo',
            weight: 700,
            align: 'left',
          }),
          price('was', rel(size, 0.07, 0.79, 0.23, 0.055), 'oldPrice', wasStyle(t, 'left')),
          price('price', rel(size, 0.325, 0.765, 0.595, 0.11), 'price', {
            color: t.accent,
            align: 'right',
          }),
          box('cta', rel(size, 0.07, 0.9, 0.86, 0.065), t.ink, {
            radiusMm: 99,
          }),
          text('cta-copy', rel(size, 0.11, 0.913, 0.78, 0.04), 'SHOP THE SALE', {
            color: t.paper,
            fontToken: 'oswald',
            weight: 700,
            align: 'center',
            letterSpacing: 240,
          }),
        ],
      };
    },
  },
  {
    id: 'price-first-ad',
    name: 'Price-First Campaign',
    category: 'ads',
    description:
      'A flexible campaign canvas where the offer price is the hero and the uploaded product image supports it.',
    bestFor: 'Single-product campaigns',
    tags: ['ad', 'price', 'campaign', 'photo', 'retail', 'poster'],
    defaultSizeId: 'sign-a4',
    suitedSizes: ['sign', 'custom'],
    themes: [NIGHT, GROCERY_BLUE, GROCERY_RED],
    build(size, t) {
      const dark = t.id === 'night';
      return {
        background: { fill: t.paper },
        elements: [
          text('eyebrow', rel(size, 0.07, 0.05, 0.86, 0.05), "THIS WEEK'S HERO", {
            color: t.accent,
            fontToken: 'oswald',
            weight: 700,
            align: 'center',
            letterSpacing: 260,
          }),
          text('name', rel(size, 0.07, 0.11, 0.86, 0.12), '{name}', {
            color: t.ink,
            fontToken: 'archivo',
            weight: 700,
            align: 'center',
          }),
          box('photo-halo', rel(size, 0.16, 0.25, 0.68, 0.35), t.accent, {
            shape: 'ellipse',
            opacity: 0.14,
          }),
          photo('product-photo', rel(size, 0.17, 0.23, 0.66, 0.39), 'contain', 0),
          text('only', rel(size, 0.06, 0.65, 0.2, 0.05), 'ONLY', {
            color: t.muted,
            fontToken: 'oswald',
            weight: 700,
            align: 'right',
            letterSpacing: 140,
          }),
          price('price', rel(size, 0.28, 0.61, 0.64, 0.18), 'price', {
            color: t.accent,
            align: 'center',
          }),
          price('was', rel(size, 0.3, 0.79, 0.4, 0.055), 'oldPrice', wasStyle(t, 'center')),
          box('footer', rel(size, 0, 0.88, 1, 0.12), t.accent),
          text('footer-copy', rel(size, 0.06, 0.9, 0.88, 0.05), 'MAKE IT YOURS TODAY', {
            color: t.accentInk,
            fontToken: 'archivo',
            weight: 700,
            align: 'center',
            letterSpacing: 90,
          }),
          text(
            'terms',
            rel(size, 0.08, 0.957, 0.84, 0.024),
            'Ends {validUntil} · While stocks last',
            {
              color: dark ? '#4b4330' : t.accentInk,
              align: 'center',
            },
          ),
        ],
      };
    },
  },
  {
    id: 'ad-svg-splash',
    name: 'SVG Splash Ad',
    category: 'ads',
    description: 'An ad featuring an energetic SVG splash shape.',
    bestFor: 'Flash sales and energetic branding',
    tags: ['ad', 'sale', 'splash', 'svg', 'dynamic'],
    defaultSizeId: 'sign-a4',
    suitedSizes: ['sign', 'sheet', 'custom'],
    minSizeMm: { widthMm: 100, heightMm: 140 },
    themes: [GROCERY_RED, FASHION_COBALT, NIGHT],
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          shape('splash-bg', rel(size, 0.1, 0.1, 0.8, 0.4), t.accent, 'path', {
            vertices: [
              { x: 0.1, y: 0.2 },
              { x: 0.3, y: 0.05 },
              { x: 0.5, y: 0.25 },
              { x: 0.7, y: 0.0 },
              { x: 0.9, y: 0.3 },
              { x: 1.0, y: 0.7 },
              { x: 0.8, y: 0.9 },
              { x: 0.4, y: 1.0 },
              { x: 0.1, y: 0.8 },
              { x: 0.0, y: 0.5 },
            ],
          }),
          text('sale', rel(size, 0.3, 0.26, 0.36, 0.12), 'FLASH SALE', {
            color: t.accentInk,
            align: 'center',
            weight: 700,
            fontToken: 'oswald',
          }),
          photo('product-photo', rel(size, 0.1, 0.55, 0.8, 0.3)),
          price('price', rel(size, 0.3, 0.88, 0.4, 0.1), 'price', {
            color: t.accent,
            align: 'center',
          }),
        ],
      };
    },
  },
] as const;
