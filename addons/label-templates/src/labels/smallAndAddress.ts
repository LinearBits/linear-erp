import type { LabelTemplate } from '../types.js';
import { barcode, box, rel, shape } from '../elements.js';
import { pt, text, price, rule, defaults } from './helpers.js';
import { LBL_WHITE, LBL_RED, LBL_GREEN, LBL_BLACK, LBL_ORANGE, LBL_NAVY, LBL_TEAL, LBL_PURPLE } from './themes.js';

export const LABEL_TEMPLATES_SMALL_PRICE: readonly LabelTemplate[] = [
  {
    id: 'lbl-small-price-sticker',
    name: 'Small Price Sticker',
    category: 'labels',
    description:
      'Compact price sticker for jars, packets and small items. Name on the left, big price on the right.',
    bestFor: 'Brother DK-11204 (17x54 mm) · 30x20 mm thermal rolls',
    tags: ['label', 'price', 'sticker', 'small', 'barcode'],
    defaultSizeId: 'roll-dk-11204',
    suitedSizes: ['roll', 'sheet', 'custom'],
    minSizeMm: { widthMm: 30, heightMm: 14 },
    themes: [LBL_WHITE, LBL_RED, LBL_GREEN, LBL_BLACK],
    seedProduct: true,
    defaults: defaults('en-US', 'USD', {
      name: 'Organic Honey',
      price: 699,
      oldPrice: 899,
      sku: 'HON-001',
      barcode: '5901234123457',
    }),
    build(size, t) {
      return {
        background: {
          fill: t.paper,
          borderColor: '#d7dce3',
          borderWidthMm: 0.25,
        },
        elements: [
          box('accent-bar', rel(size, 0, 0, 0.012, 1), t.accent),
          text('name', rel(size, 0.04, 0.08, 0.52, 0.45), '{name}', {
            color: t.ink,
            weight: 700,
            align: 'left',
            valign: 'top',
          }),
          text('sku', rel(size, 0.04, 0.62, 0.5, 0.3), '{sku}', {
            color: t.muted,
            align: 'left',
            sizePt: pt(size.heightMm * 0.22),
          }),
          price('price', rel(size, 0.56, 0.1, 0.42, 0.78), 'price', {
            color: t.accent,
            align: 'right',
          }),
        ],
      };
    },
  },
  {
    id: 'lbl-thermal-30x20-barcode',
    name: 'Barcode Price Sticker 30x20',
    category: 'labels',
    description:
      'Tiny barcode sticker for warehouse shelves. Name and price on top, an EAN-8 barcode across the bottom.',
    bestFor: '30x20 mm thermal rolls · price guns · items with an EAN-8 code',
    tags: ['label', 'barcode', 'thermal', '30x20', 'small'],
    defaultSizeId: 'roll-thermal-30x20mm',
    suitedSizes: ['roll', 'custom'],
    minSizeMm: { widthMm: 28, heightMm: 16 },
    themes: [LBL_WHITE, LBL_BLACK, LBL_RED],
    seedProduct: true,
    defaults: defaults('en-US', 'USD', {
      name: 'Canned Tomatoes',
      price: 149,
      sku: 'TOM-400',
      barcode: '96385074',
    }),
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          text('name', rel(size, 0.05, 0.06, 0.5, 0.36), '{name}', {
            color: t.ink,
            weight: 700,
            align: 'left',
            sizePt: pt(size.heightMm * 0.28),
          }),
          price('price', rel(size, 0.55, 0.05, 0.4, 0.38), 'price', {
            color: t.accent,
            align: 'right',
          }),
          // A full EAN-13 is about 30 mm wide at its smallest, wider than the
          // printable 28 mm of this roll; EAN-8 fits with room to spare.
          barcode('barcode', rel(size, 0.05, 0.46, 0.9, 0.48), { symbology: 'EAN8' }),
        ],
      };
    },
  },
  {
    id: 'lbl-thermal-40x30-product',
    name: 'Product Sticker 40x30',
    category: 'labels',
    description:
      'Standard product label for shelves. Name at the top, price beside the SKU, a full-width barcode below.',
    bestFor: '40x30 mm thermal rolls',
    tags: ['label', 'product', 'thermal', '40x30', 'barcode'],
    defaultSizeId: 'roll-thermal-40x30mm',
    suitedSizes: ['roll', 'custom'],
    minSizeMm: { widthMm: 36, heightMm: 24 },
    themes: [LBL_WHITE, LBL_RED, LBL_GREEN],
    seedProduct: true,
    defaults: defaults('en-US', 'USD', {
      name: 'Pasta Penne 500g',
      price: 249,
      sku: 'PAS-500',
      barcode: '8001505005592',
    }),
    build(size, t) {
      return {
        background: {
          fill: t.paper,
          borderColor: '#d7dce3',
          borderWidthMm: 0.2,
        },
        elements: [
          box('header', rel(size, 0, 0, 1, 0.22), t.accent),
          text('name', rel(size, 0.04, 0.03, 0.92, 0.16), '{name}', {
            color: t.accentInk,
            weight: 700,
            align: 'left',
          }),
          text('sku', rel(size, 0.04, 0.3, 0.4, 0.2), '{sku}', {
            color: t.muted,
            align: 'left',
            sizePt: pt(size.heightMm * 0.1),
          }),
          price('price', rel(size, 0.44, 0.24, 0.52, 0.34), 'price', {
            color: t.accent,
            align: 'right',
          }),
          barcode('barcode', rel(size, 0.04, 0.6, 0.92, 0.36)),
        ],
      };
    },
  },
];

export const LABEL_TEMPLATES_MEDIUM: readonly LabelTemplate[] = [
  {
    id: 'lbl-dk11209-small-address',
    name: 'Small Address Label',
    category: 'labels',
    description: 'Compact address label with store name at the top and a clear SKU/barcode row.',
    bestFor: 'Brother DK-11209 (62x29 mm) · DYMO Small 30336',
    tags: ['label', 'address', 'brother', 'dk11209', 'dymo'],
    defaultSizeId: 'roll-dk-11209',
    suitedSizes: ['roll', 'custom'],
    minSizeMm: { widthMm: 50, heightMm: 22 },
    themes: [LBL_WHITE, LBL_BLACK, LBL_NAVY],
    seedProduct: true,
    defaults: defaults('en-US', 'USD', {
      name: 'Ahmed Al-Rashidi',
      price: 0,
      sku: 'INV-0047',
      barcode: '9781234567897',
      note: '123 Nile St, Cairo 11511',
      brand: 'LinearBits',
    }),
    build(size, t) {
      return {
        background: {
          fill: t.paper,
          borderColor: '#d7dce3',
          borderWidthMm: 0.25,
        },
        elements: [
          box('brand-bar', rel(size, 0, 0, 1, 0.22), t.accent),
          text('brand', rel(size, 0.04, 0.02, 0.92, 0.18), '{brand}', {
            color: t.accentInk,
            weight: 700,
            align: 'left',
            letterSpacing: 80,
          }),
          text('name', rel(size, 0.04, 0.26, 0.42, 0.28), '{name}', {
            color: t.ink,
            weight: 700,
            align: 'left',
          }),
          text('note', rel(size, 0.04, 0.56, 0.42, 0.2), '{note}', {
            color: t.muted,
            align: 'left',
            sizePt: pt(size.heightMm * 0.14),
          }),
          text('sku', rel(size, 0.04, 0.8, 0.42, 0.16), '{sku}', {
            color: t.muted,
            align: 'left',
            sizePt: pt(size.heightMm * 0.13),
          }),
          barcode('barcode', rel(size, 0.48, 0.26, 0.49, 0.62)),
        ],
      };
    },
  },

  {
    id: 'lbl-thermal-50x25-barcode',
    name: 'Barcode Label 50x25',
    category: 'labels',
    description:
      'Standard barcode label for supermarket shelves. Wide barcode strip with name and price.',
    bestFor: '50x25 mm thermal rolls · Zebra ZD410',
    tags: ['label', 'barcode', 'thermal', '50x25', 'shelf'],
    defaultSizeId: 'roll-thermal-50x25mm',
    suitedSizes: ['roll', 'custom'],
    minSizeMm: { widthMm: 44, heightMm: 20 },
    themes: [LBL_WHITE, LBL_BLACK, LBL_RED],
    seedProduct: true,
    defaults: defaults('en-US', 'USD', {
      name: 'Olive Oil Extra Virgin 1L',
      price: 1299,
      sku: 'OO-EV-1L',
      barcode: '8001255908044',
    }),
    build(size, t) {
      return {
        background: {
          fill: t.paper,
          borderColor: '#d7dce3',
          borderWidthMm: 0.2,
        },
        elements: [
          text('name', rel(size, 0.03, 0.06, 0.6, 0.36), '{name}', {
            color: t.ink,
            weight: 700,
            align: 'left',
            valign: 'top',
          }),
          price('price', rel(size, 0.62, 0.06, 0.36, 0.44), 'price', {
            color: t.accent,
            align: 'right',
          }),
          barcode('barcode', rel(size, 0.02, 0.5, 0.6, 0.45)),
          text('sku', rel(size, 0.64, 0.6, 0.34, 0.26), '{sku}', {
            color: t.muted,
            align: 'right',
            sizePt: pt(size.heightMm * 0.2),
          }),
        ],
      };
    },
  },
  {
    id: 'lbl-thermal-50x30-product',
    name: 'Product Label 50x30',
    category: 'labels',
    description: 'Versatile product label: accent banner, name, barcode and price side by side.',
    bestFor: '50x30 mm thermal rolls · Phomemo M220',
    tags: ['label', 'product', 'thermal', '50x30'],
    defaultSizeId: 'roll-thermal-50x30mm',
    suitedSizes: ['roll', 'custom'],
    minSizeMm: { widthMm: 44, heightMm: 24 },
    themes: [LBL_WHITE, LBL_GREEN, LBL_ORANGE, LBL_BLACK],
    seedProduct: true,
    defaults: defaults('en-US', 'USD', {
      name: 'Green Tea Bags 25pk',
      price: 349,
      sku: 'TEA-GT25',
      barcode: '4056489306962',
      category: 'Beverages',
    }),
    build(size, t) {
      return {
        background: {
          fill: t.paper,
          borderColor: '#d7dce3',
          borderWidthMm: 0.2,
        },
        elements: [
          box('header', rel(size, 0, 0, 1, 0.2), t.accent),
          text('category', rel(size, 0.04, 0.02, 0.92, 0.16), '{category}', {
            color: t.accentInk,
            weight: 700,
            align: 'left',
            letterSpacing: 60,
            sizePt: pt(size.heightMm * 0.14),
          }),
          text('name', rel(size, 0.04, 0.24, 0.7, 0.28), '{name}', {
            color: t.ink,
            weight: 700,
            align: 'left',
            valign: 'top',
          }),
          price('price', rel(size, 0.72, 0.22, 0.26, 0.38), 'price', {
            color: t.accent,
            align: 'right',
          }),
          barcode('barcode', rel(size, 0.03, 0.56, 0.6, 0.4)),
          text('sku', rel(size, 0.65, 0.7, 0.33, 0.18), '{sku}', {
            color: t.muted,
            align: 'right',
            sizePt: pt(size.heightMm * 0.14),
          }),
        ],
      };
    },
  },
];

export const LABEL_TEMPLATES_ADDRESS: readonly LabelTemplate[] = [
  {
    id: 'lbl-dk11201-address',
    name: 'Standard Address Label',
    category: 'labels',
    description:
      'Classic address label with brand name, recipient name, address note and an optional barcode.',
    bestFor: 'Brother DK-11201 (29x90 mm) · DYMO 99010 Address',
    tags: ['label', 'address', 'standard', 'brother', 'dk11201', 'dymo'],
    defaultSizeId: 'roll-dk-11201',
    suitedSizes: ['roll', 'custom'],
    minSizeMm: { widthMm: 70, heightMm: 26 },
    themes: [LBL_WHITE, LBL_BLACK, LBL_NAVY, LBL_TEAL],
    seedProduct: true,
    defaults: defaults('en-US', 'USD', {
      name: 'Sarah Johnson',
      price: 0,
      brand: 'LinearBits Store',
      note: '45 Oxford Street, London W1D 2DZ',
      sku: 'ORD-20240915-007',
      barcode: '9781234567897',
    }),
    build(size, t) {
      const isUpright = size.heightMm > size.widthMm;
      return {
        background: {
          fill: t.paper,
          borderColor: '#d7dce3',
          borderWidthMm: 0.25,
        },
        elements: [
          box('brand-header', rel(size, 0, 0, 1, isUpright ? 0.14 : 0.18), t.accent),
          text('brand', rel(size, 0.06, 0.02, 0.88, isUpright ? 0.1 : 0.14), '{brand}', {
            color: t.accentInk,
            weight: 700,
            align: 'left',
            letterSpacing: 60,
          }),
          text(
            'recipient',
            rel(size, 0.06, isUpright ? 0.17 : 0.2, 0.88, isUpright ? 0.15 : 0.15),
            '{name}',
            {
              color: t.ink,
              weight: 700,
              align: 'left',
            },
          ),
          text(
            'address',
            rel(size, 0.06, isUpright ? 0.34 : 0.37, 0.88, isUpright ? 0.38 : 0.26),
            '{note}',
            {
              color: t.muted,
              align: 'left',
              sizePt: pt(size.heightMm * (isUpright ? 0.06 : 0.1)),
            },
          ),
          rule('divider', rel(size, 0.06, isUpright ? 0.74 : 0.66, 0.88, 0.008), '#d7dce3'),
          text(
            'order-id',
            rel(size, 0.06, isUpright ? 0.77 : 0.69, 0.6, isUpright ? 0.09 : 0.1),
            '{sku}',
            {
              color: t.muted,
              align: 'left',
              sizePt: pt(size.heightMm * (isUpright ? 0.05 : 0.08)),
            },
          ),
          barcode('barcode', rel(size, 0.06, isUpright ? 0.87 : 0.8, 0.88, isUpright ? 0.1 : 0.18)),
        ],
      };
    },
  },
  {
    id: 'lbl-dk11208-large-address',
    name: 'Large Address Label',
    category: 'labels',
    description: 'Bigger address label with plenty of room for a long address, barcode and brand.',
    bestFor: 'Brother DK-11208 (38x90 mm) · DYMO 99012 Large Address',
    tags: ['label', 'address', 'large', 'brother', 'dk11208', 'dymo'],
    defaultSizeId: 'roll-dk-11208',
    suitedSizes: ['roll', 'custom'],
    minSizeMm: { widthMm: 80, heightMm: 35 },
    themes: [LBL_WHITE, LBL_NAVY, LBL_BLACK, LBL_TEAL],
    seedProduct: true,
    defaults: defaults('en-US', 'USD', {
      name: 'Mohammed Al-Sayed',
      price: 0,
      brand: 'My Online Shop',
      note: 'Villa 7, Palm Street, Dubai, UAE',
      sku: 'ORD-2024-0388',
      barcode: '9780140449136',
      category: 'EXPRESS',
    }),
    build(size, t) {
      const isUpright = size.heightMm > size.widthMm;
      return {
        background: { fill: t.paper },
        elements: [
          shape('top-band', rel(size, 0, 0, 1, isUpright ? 0.12 : 0.18), t.accent),
          text('brand', rel(size, 0.05, 0.01, 0.6, isUpright ? 0.09 : 0.15), '{brand}', {
            color: t.accentInk,
            weight: 700,
            align: 'left',
            letterSpacing: 40,
          }),
          shape(
            'type-badge',
            rel(size, 0.72, 0.02, 0.26, isUpright ? 0.08 : 0.14),
            '#ffffff',
            'rect',
            { radiusMm: 1.5, opacity: 0.25 },
          ),
          text('type', rel(size, 0.73, 0.02, 0.24, isUpright ? 0.08 : 0.14), '{category}', {
            color: t.accentInk,
            weight: 700,
            align: 'center',
            sizePt: pt(size.heightMm * (isUpright ? 0.05 : 0.09)),
          }),
          text(
            'recipient',
            rel(size, 0.05, isUpright ? 0.15 : 0.22, 0.9, isUpright ? 0.1 : 0.14),
            '{name}',
            {
              color: t.ink,
              weight: 700,
              align: 'left',
            },
          ),
          text(
            'address',
            rel(size, 0.05, isUpright ? 0.27 : 0.38, 0.9, isUpright ? 0.34 : 0.26),
            '{note}',
            {
              color: t.muted,
              align: 'left',
              sizePt: pt(size.heightMm * (isUpright ? 0.055 : 0.085)),
            },
          ),
          rule('divider', rel(size, 0.05, isUpright ? 0.65 : 0.68, 0.9, 0.006), '#d7dce3'),
          text(
            'order-ref',
            rel(size, 0.05, isUpright ? 0.68 : 0.72, 0.55, isUpright ? 0.07 : 0.09),
            '{sku}',
            {
              color: t.muted,
              align: 'left',
              sizePt: pt(size.heightMm * (isUpright ? 0.045 : 0.07)),
            },
          ),
          barcode('barcode', rel(size, 0.05, isUpright ? 0.77 : 0.83, 0.9, isUpright ? 0.2 : 0.14)),
        ],
      };
    },
  },
  {
    id: 'lbl-dk11203-file-folder',
    name: 'File Folder Label',
    category: 'labels',
    description: 'Narrow file-folder label with category colour band and label text.',
    bestFor: 'Brother DK-11203 (17x87 mm) · File folders and binders',
    tags: ['label', 'file', 'folder', 'narrow', 'brother', 'dk11203'],
    defaultSizeId: 'roll-dk-11203',
    suitedSizes: ['roll', 'custom'],
    minSizeMm: { widthMm: 70, heightMm: 14 },
    themes: [LBL_RED, LBL_GREEN, LBL_NAVY, LBL_PURPLE, LBL_ORANGE],
    seedProduct: true,
    defaults: defaults('en-US', 'USD', {
      name: 'Q3 2024 Invoices',
      price: 0,
      brand: 'Accounts',
      category: 'FINANCE',
      note: 'Box 4',
    }),
    build(size, t) {
      const isUpright = size.heightMm > size.widthMm;
      return {
        background: { fill: t.paper },
        elements: [
          shape('color-tab', rel(size, 0, 0, 1, isUpright ? 0.08 : 0.18), t.accent),
          text('dept', rel(size, 0.06, 0.005, 0.88, isUpright ? 0.07 : 0.16), '{category}', {
            color: t.accentInk,
            weight: 700,
            align: 'center',
            letterSpacing: 100,
            sizePt: pt(size.heightMm * (isUpright ? 0.05 : 0.12)),
          }),
          rule('div', rel(size, 0.06, isUpright ? 0.12 : 0.22, 0.88, 0.008), t.accent),
          text(
            'title',
            rel(size, 0.06, isUpright ? 0.15 : 0.26, 0.88, isUpright ? 0.52 : 0.42),
            '{name}',
            {
              color: t.ink,
              weight: 700,
              align: 'center',
            },
          ),
          text(
            'sub',
            rel(size, 0.06, isUpright ? 0.72 : 0.74, 0.88, isUpright ? 0.1 : 0.12),
            '{brand}  ·  {note}',
            {
              color: t.muted,
              align: 'center',
              sizePt: pt(size.heightMm * (isUpright ? 0.06 : 0.1)),
            },
          ),
        ],
      };
    },
  },
];
