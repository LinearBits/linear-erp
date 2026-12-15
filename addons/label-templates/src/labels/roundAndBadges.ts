import type { LabelTemplate } from '../types.js';
import { barcode, qrcode, rel, shape } from '../elements.js';
import { pt, text, price, rule, defaults } from './helpers.js';
import { LBL_WHITE, LBL_RED, LBL_BLACK, LBL_ORANGE, LBL_YELLOW, LBL_NAVY, LBL_TEAL, LBL_PURPLE } from './themes.js';

export const LABEL_TEMPLATES_ROUND: readonly LabelTemplate[] = [
  {
    id: 'lbl-round-sale',
    name: 'Round Sale Badge',
    category: 'labels',
    description: 'A circular badge with a large discount offer.',
    bestFor: 'Brother DK-11218 (O24 mm) · DYMO Round',
    tags: ['label', 'round', 'sale', 'brother', 'dk11218'],
    defaultSizeId: 'roll-dk-11218',
    suitedSizes: ['roll', 'custom'],
    minSizeMm: { widthMm: 24, heightMm: 24 },
    themes: [LBL_RED, LBL_YELLOW, LBL_BLACK],
    seedProduct: true,
    defaults: defaults('en-US', 'USD', {
      name: 'Special Deal',
      price: 999,
      oldPrice: 1499,
      sku: 'DEAL-01',
      barcode: '12345670',
    }),
    build(size, t) {
      const side = Math.min(size.widthMm, size.heightMm);
      // The square that fits in the round die. A full-width line is cut off
      // by the circle before it reaches the label's square edge.
      const box = side * 0.62;
      const originX = (size.widthMm - box) / 2;
      const originY = (size.heightMm - box) / 2;
      const row = (top: number, height: number) => ({
        xMm: originX,
        yMm: originY + box * top,
        wMm: box,
        hMm: box * height,
      });
      return {
        background: { fill: t.accent, radiusMm: side / 2 },
        elements: [
          text('sale', row(0.06, 0.22), 'SALE', {
            color: t.accentInk,
            fontToken: 'oswald',
            weight: 700,
            align: 'center',
            letterSpacing: 200,
          }),
          price('price', row(0.3, 0.38), 'price', {
            color: t.accentInk,
            align: 'center',
          }),
          text('pct', row(0.7, 0.24), '-{pctOff}%', {
            color: t.accentInk,
            weight: 700,
            fontToken: 'archivo',
            align: 'center',
          }),
        ],
      };
    },
  },
  {
    id: 'lbl-round-qr',
    name: 'Round QR Code',
    category: 'labels',
    description: 'A circular sticker with a QR code and product name.',
    bestFor: 'Brother DK-11218 (O24 mm) · Promotions',
    tags: ['label', 'round', 'qr', 'qrcode', 'brother', 'dk11218'],
    defaultSizeId: 'roll-dk-11218',
    suitedSizes: ['roll', 'custom'],
    minSizeMm: { widthMm: 24, heightMm: 24 },
    themes: [LBL_WHITE, LBL_BLACK, LBL_TEAL],
    seedProduct: true,
    defaults: defaults('en-US', 'USD', {
      name: 'Scan Me!',
      price: 0,
      barcode: 'https://linearbits.com',
    }),
    build(size, t) {
      const side = Math.min(size.widthMm, size.heightMm);
      const qr = side * 0.42;
      const qrFrame = {
        xMm: (size.widthMm - qr) / 2,
        yMm: size.heightMm / 2 - qr * 0.35,
        wMm: qr,
        hMm: qr,
      };
      const nameW = side * 0.55;
      const nameH = side * 0.16;
      const nameFrame = {
        xMm: (size.widthMm - nameW) / 2,
        yMm: qrFrame.yMm - nameH - side * 0.03,
        wMm: nameW,
        hMm: nameH,
      };
      return {
        background: { fill: t.paper, radiusMm: side / 2 },
        elements: [
          shape(
            'border',
            {
              xMm: (size.widthMm - side * 0.88) / 2,
              yMm: (size.heightMm - side * 0.88) / 2,
              wMm: side * 0.88,
              hMm: side * 0.88,
            },
            'transparent',
            'ellipse',
            { stroke: { color: t.accent, widthMm: 0.4, dash: 'solid' } },
          ),
          text('name', nameFrame, '{name}', {
            color: t.ink,
            weight: 700,
            align: 'center',
          }),
          qrcode('qr', qrFrame, t.ink),
        ],
      };
    },
  },
];

export const LABEL_TEMPLATES_NAME_BADGE: readonly LabelTemplate[] = [
  {
    id: 'lbl-dk11234-name-badge',
    name: 'Name Badge',
    category: 'labels',
    description: 'Professional name badge with company logo band, name, job title and barcode.',
    bestFor: 'Brother DK-11234 (60x86 mm name badge labels)',
    tags: ['label', 'badge', 'name', 'event', 'brother', 'dk11234'],
    defaultSizeId: 'roll-dk-11234',
    suitedSizes: ['roll', 'custom'],
    minSizeMm: { widthMm: 50, heightMm: 70 },
    themes: [LBL_NAVY, LBL_BLACK, LBL_TEAL, LBL_PURPLE],
    seedProduct: true,
    defaults: defaults('en-US', 'USD', {
      name: 'Ahmed Karim',
      price: 0,
      brand: 'Acme Corp',
      note: 'Senior Developer',
      category: 'STAFF',
      sku: 'EMP-0047',
      barcode: '0000000047005',
    }),
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          shape('header-band', rel(size, 0, 0, 1, 0.18), t.accent),
          text('company', rel(size, 0.06, 0.02, 0.88, 0.13), '{brand}', {
            color: t.accentInk,
            weight: 700,
            align: 'center',
            letterSpacing: 100,
          }),
          shape('role-badge', rel(size, 0.12, 0.21, 0.76, 0.1), t.accent, 'rect', {
            radiusMm: 2,
            opacity: 0.15,
          }),
          text('role-type', rel(size, 0.12, 0.22, 0.76, 0.08), '{category}', {
            color: t.accent,
            weight: 700,
            align: 'center',
            letterSpacing: 120,
            sizePt: pt(size.heightMm * 0.045),
          }),
          text('person-name', rel(size, 0.06, 0.34, 0.88, 0.2), '{name}', {
            color: t.ink,
            weight: 700,
            align: 'center',
          }),
          text('title', rel(size, 0.08, 0.56, 0.84, 0.1), '{note}', {
            color: t.muted,
            align: 'center',
            sizePt: pt(size.heightMm * 0.055),
          }),
          rule('divider', rel(size, 0.1, 0.69, 0.8, 0.006), '#d7dce3'),
          text('emp-id', rel(size, 0.06, 0.72, 0.52, 0.07), '{sku}', {
            color: t.muted,
            align: 'left',
            sizePt: pt(size.heightMm * 0.04),
          }),
          barcode('barcode', rel(size, 0.08, 0.8, 0.84, 0.16)),
        ],
      };
    },
  },
  {
    id: 'lbl-dk11234-event-badge',
    name: 'Event Badge',
    category: 'labels',
    description:
      'Colourful event / conference badge with full name, session type and QR-friendly barcode.',
    bestFor: 'Brother DK-11234 (60x86 mm) · Conferences and events',
    tags: ['label', 'badge', 'event', 'conference', 'brother', 'dk11234'],
    defaultSizeId: 'roll-dk-11234',
    suitedSizes: ['roll', 'custom'],
    minSizeMm: { widthMm: 50, heightMm: 70 },
    themes: [LBL_ORANGE, LBL_PURPLE, LBL_TEAL, LBL_RED],
    seedProduct: true,
    defaults: defaults('en-US', 'USD', {
      name: 'Fatima Al-Rashid',
      price: 0,
      brand: 'TechConf 2025',
      note: 'Keynote Speaker',
      category: 'VIP',
      sku: 'TKT-00219',
      barcode: '0000000219006',
    }),
    build(size, t) {
      return {
        background: { fill: t.accent },
        elements: [
          text('event-name', rel(size, 0.06, 0.04, 0.88, 0.1), '{brand}', {
            color: t.accentInk,
            weight: 700,
            align: 'center',
            letterSpacing: 60,
          }),
          shape('white-panel', rel(size, 0.06, 0.18, 0.88, 0.66), t.paper, 'rect', {
            radiusMm: 3,
          }),
          shape('type-chip', rel(size, 0.2, 0.22, 0.6, 0.1), t.accent, 'rect', {
            radiusMm: 2,
          }),
          text('type', rel(size, 0.2, 0.23, 0.6, 0.08), '{category}', {
            color: t.accentInk,
            weight: 700,
            align: 'center',
            letterSpacing: 100,
            sizePt: pt(size.heightMm * 0.045),
          }),
          text('person-name', rel(size, 0.1, 0.35, 0.8, 0.2), '{name}', {
            color: t.ink,
            weight: 700,
            align: 'center',
          }),
          text('role', rel(size, 0.1, 0.57, 0.8, 0.08), '{note}', {
            color: t.muted,
            align: 'center',
            sizePt: pt(size.heightMm * 0.045),
          }),
          barcode('barcode', rel(size, 0.1, 0.68, 0.8, 0.14)),
          text('ticket-id', rel(size, 0.06, 0.88, 0.88, 0.08), '{sku}', {
            color: t.accentInk,
            align: 'center',
            sizePt: pt(size.heightMm * 0.04),
          }),
        ],
      };
    },
  },
];
