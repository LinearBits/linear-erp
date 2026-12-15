import type { LabelTemplate, TemplateDefaults } from './types.js';
import { barcode, qrcode, makePt, priceFactory, rel, textFactory, theme } from './elements.js';

const pt = makePt(5);
const text = textFactory({ pt });
const price = priceFactory({ pt, ratio: 0.72 });

const defaults = (
  locale: string,
  currency: TemplateDefaults['currency'],
  product: TemplateDefaults['product'],
): TemplateDefaults => ({ locale, currency, product });

const T_JEWEL = theme('t-jewel', 'Jewelry', '#000000', '#ffffff', '#000000', '#777777', '#ffffff');

export const SPECIALTY_TEMPLATES: readonly LabelTemplate[] = [
  {
    id: 'specialty-jewelry',
    name: 'Jewelry Tag',
    category: 'labels',
    description: 'Elegant, minimal tag for jewelry.',
    bestFor: 'Dumbbell or barbell jewelry tags',
    tags: ['jewelry', 'small', 'elegant', 'barcode'],
    defaultSizeId: 'roll-dk-11204',
    suitedSizes: ['roll', 'custom'],
    minSizeMm: { widthMm: 20, heightMm: 10 },
    themes: [T_JEWEL],
    seedProduct: true,
    defaults: defaults('en-US', 'USD', {
      name: '18k Gold Ring',
      price: 250000,
      sku: 'RNG-01',
      barcode: '2001234567893',
    }),
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          text('name', rel(size, 0.05, 0.05, 0.9, 0.3), '{name}', {
            color: t.ink,
            weight: 700,
            align: 'center',
          }),
          price('price', rel(size, 0.05, 0.35, 0.9, 0.3), 'price', {
            color: t.ink,
            align: 'center',
          }),
          barcode('barcode', rel(size, 0.1, 0.7, 0.8, 0.25)),
        ],
      };
    },
  },
  {
    id: 'specialty-electronics',
    name: 'Electronics Tag',
    category: 'labels',
    description: 'Tech-focused tag with prominent specs and QR code.',
    bestFor: 'Store displays, shelf tags',
    tags: ['electronics', 'tech', 'specs', 'qrcode'],
    defaultSizeId: 'roll-dk-11201',
    suitedSizes: ['roll', 'custom'],
    minSizeMm: { widthMm: 40, heightMm: 29 },
    themes: [T_JEWEL],
    seedProduct: true,
    defaults: defaults('en-US', 'USD', {
      name: 'Smartphone X Pro',
      price: 99900,
      sku: 'PHN-X',
      note: '128GB Storage, 8GB RAM',
      barcode: '0987654321',
    }),
    build(size, t) {
      const qrSide = Math.min(size.widthMm * 0.3, size.heightMm * 0.5);
      return {
        background: { fill: t.paper },
        elements: [
          text('name', rel(size, 0.05, 0.05, 0.9, 0.2), '{name}', {
            color: t.ink,
            weight: 700,
            align: 'left',
          }),
          text('specs', rel(size, 0.05, 0.25, 0.9, 0.2), '{note}', {
            color: t.muted,
            weight: 400,
            align: 'left',
            sizePt: pt(size.heightMm * 0.1),
          }),
          price('price', rel(size, 0.05, 0.45, 0.5, 0.4), 'price', {
            color: t.accent,
            align: 'left',
          }),
          qrcode(
            'qr',
            {
              xMm: size.widthMm * 0.8 - qrSide / 2,
              yMm: size.heightMm * 0.45,
              wMm: qrSide,
              hMm: qrSide,
            },
            t.ink,
          ),
        ],
      };
    },
  },
  {
    id: 'specialty-furniture',
    name: 'Furniture Tag',
    category: 'labels',
    description: 'Large, elegant tag for furniture showrooms.',
    bestFor: 'Sofas, beds, dining tables',
    tags: ['furniture', 'large', 'elegant', 'specs'],
    defaultSizeId: 'roll-thermal-100x150mm',
    suitedSizes: ['roll', 'custom'],
    minSizeMm: { widthMm: 74, heightMm: 105 },
    themes: [T_JEWEL],
    seedProduct: true,
    defaults: defaults('en-US', 'USD', {
      name: 'Modern Velvet Sofa',
      price: 129900,
      sku: 'SOFA-VEL-BLU',
      note: 'Color: Midnight Blue\nDimensions: 220x90x85cm',
      brand: 'Luxe Living',
      barcode: '123456789012',
    }),
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          text('brand', rel(size, 0.1, 0.1, 0.8, 0.1), '{brand}', {
            color: t.muted,
            weight: 700,
            align: 'center',
            textCase: 'uppercase',
            letterSpacing: 200,
          }),
          text('name', rel(size, 0.1, 0.2, 0.8, 0.15), '{name}', {
            color: t.ink,
            weight: 700,
            align: 'center',
          }),
          text('specs', rel(size, 0.1, 0.35, 0.8, 0.2), '{note}', {
            color: t.ink,
            weight: 400,
            align: 'center',
            sizePt: pt(size.heightMm * 0.05),
          }),
          price('price', rel(size, 0.1, 0.6, 0.8, 0.15), 'price', {
            color: t.accent,
            align: 'center',
          }),
          barcode('barcode', rel(size, 0.2, 0.8, 0.6, 0.15)),
        ],
      };
    },
  },
  {
    id: 'specialty-bakery',
    name: 'Bakery Card',
    category: 'labels',
    description: 'Charming tag for baked goods and cafes.',
    bestFor: 'Pastries, breads, cakes',
    tags: ['bakery', 'food', 'cafe'],
    defaultSizeId: 'roll-thermal-50x30mm',
    suitedSizes: ['roll', 'custom'],
    minSizeMm: { widthMm: 52, heightMm: 74 },
    themes: [T_JEWEL],
    seedProduct: true,
    defaults: defaults('en-US', 'USD', {
      name: 'Artisan Sourdough',
      price: 650,
      note: 'Contains: Gluten. Baked fresh daily.',
    }),
    build(size, t) {
      return {
        background: { fill: t.paper, borderColor: t.ink, borderWidthMm: 1 },
        elements: [
          text('name', rel(size, 0.1, 0.15, 0.8, 0.25), '{name}', {
            color: t.ink,
            weight: 700,
            align: 'center',
          }),
          price('price', rel(size, 0.1, 0.45, 0.8, 0.2), 'price', {
            color: t.accent,
            align: 'center',
          }),
          text('allergens', rel(size, 0.1, 0.7, 0.8, 0.2), '{note}', {
            color: t.muted,
            weight: 400,
            align: 'center',
            sizePt: pt(size.heightMm * 0.07),
          }),
        ],
      };
    },
  },
  {
    id: 'specialty-fashion',
    name: 'Fashion Tag',
    category: 'labels',
    description: 'Minimalist tag for clothing and apparel.',
    bestFor: 'Shirts, dresses, jackets',
    tags: ['fashion', 'clothing', 'apparel'],
    defaultSizeId: 'roll-thermal-50x30mm',
    suitedSizes: ['roll', 'custom'],
    minSizeMm: { widthMm: 40, heightMm: 20 },
    themes: [T_JEWEL],
    seedProduct: true,
    defaults: defaults('en-US', 'USD', {
      name: 'Cotton Crewneck T-Shirt',
      price: 2990,
      sku: 'TSH-COT-WHT',
      note: 'Size: M\nColor: White',
    }),
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          text('name', rel(size, 0.05, 0.1, 0.9, 0.3), '{name}', {
            color: t.ink,
            weight: 700,
            align: 'center',
          }),
          price('price', rel(size, 0.05, 0.45, 0.9, 0.3), 'price', {
            color: t.accent,
            align: 'center',
          }),
          text('specs', rel(size, 0.1, 0.75, 0.8, 0.2), '{note}', {
            color: t.muted,
            weight: 400,
            align: 'center',
            sizePt: pt(size.heightMm * 0.1),
          }),
        ],
      };
    },
  },
  {
    id: 'specialty-grocery',
    name: 'Grocery Tag',
    category: 'labels',
    description: 'Clear and readable tag for supermarket shelves.',
    bestFor: 'Produce, pantry items',
    tags: ['grocery', 'food', 'supermarket'],
    defaultSizeId: 'roll-dk-11204',
    suitedSizes: ['roll', 'custom'],
    minSizeMm: { widthMm: 30, heightMm: 17 },
    themes: [T_JEWEL],
    seedProduct: true,
    defaults: defaults('en-US', 'USD', {
      name: 'Organic Avocados',
      price: 450,
      sku: 'PROD-AVO-ORG',
      note: 'Grown in Mexico',
    }),
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          text('name', rel(size, 0.05, 0.1, 0.9, 0.3), '{name}', {
            color: t.ink,
            weight: 700,
            align: 'center',
          }),
          price('price', rel(size, 0.05, 0.45, 0.9, 0.3), 'price', {
            color: t.accent,
            align: 'center',
          }),
          text('specs', rel(size, 0.1, 0.75, 0.8, 0.2), '{note}', {
            color: t.muted,
            weight: 400,
            align: 'center',
            sizePt: pt(size.heightMm * 0.1),
          }),
        ],
      };
    },
  },
  {
    id: 'specialty-pharmacy',
    name: 'Pharmacy Label',
    category: 'labels',
    description: 'High-contrast label for medicines and supplements.',
    bestFor: 'Vitamins, OTC meds',
    tags: ['pharmacy', 'medicine', 'health'],
    defaultSizeId: 'roll-dk-11204',
    suitedSizes: ['roll', 'custom'],
    minSizeMm: { widthMm: 40, heightMm: 17 },
    themes: [T_JEWEL],
    seedProduct: true,
    defaults: defaults('en-US', 'USD', {
      name: 'Vitamin C 1000mg',
      price: 1250,
      sku: 'VIT-C-100',
      note: '100 Tablets',
    }),
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          text('name', rel(size, 0.05, 0.1, 0.9, 0.3), '{name}', {
            color: t.ink,
            weight: 700,
            align: 'center',
          }),
          price('price', rel(size, 0.05, 0.45, 0.9, 0.3), 'price', {
            color: t.accent,
            align: 'center',
          }),
          text('specs', rel(size, 0.1, 0.75, 0.8, 0.2), '{note}', {
            color: t.muted,
            weight: 400,
            align: 'center',
            sizePt: pt(size.heightMm * 0.1),
          }),
        ],
      };
    },
  },
  {
    id: 'specialty-liquor',
    name: 'Liquor Store Tag',
    category: 'labels',
    description: 'Elegant tag for wine and spirits.',
    bestFor: 'Wine bottles, craft beer',
    tags: ['liquor', 'wine', 'spirits'],
    defaultSizeId: 'roll-thermal-50x30mm',
    suitedSizes: ['roll', 'custom'],
    minSizeMm: { widthMm: 30, heightMm: 30 },
    themes: [T_JEWEL],
    seedProduct: true,
    defaults: defaults('en-US', 'USD', {
      name: 'Pinot Noir Reserve',
      price: 2490,
      sku: 'WINE-PN-RES',
      note: 'Vintage 2018',
    }),
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          text('name', rel(size, 0.05, 0.1, 0.9, 0.3), '{name}', {
            color: t.ink,
            weight: 700,
            align: 'center',
          }),
          price('price', rel(size, 0.05, 0.45, 0.9, 0.3), 'price', {
            color: t.accent,
            align: 'center',
          }),
          text('specs', rel(size, 0.1, 0.75, 0.8, 0.2), '{note}', {
            color: t.muted,
            weight: 400,
            align: 'center',
            sizePt: pt(size.heightMm * 0.1),
          }),
        ],
      };
    },
  },
  {
    id: 'specialty-cosmetics',
    name: 'Cosmetics Label',
    category: 'labels',
    description: 'Chic and compact tag for beauty products.',
    bestFor: 'Lipstick, skincare',
    tags: ['cosmetics', 'beauty', 'makeup'],
    defaultSizeId: 'roll-thermal-50x30mm',
    suitedSizes: ['roll', 'custom'],
    minSizeMm: { widthMm: 30, heightMm: 20 },
    themes: [T_JEWEL],
    seedProduct: true,
    defaults: defaults('en-US', 'USD', {
      name: 'Matte Liquid Lipstick',
      price: 1800,
      sku: 'LIP-MAT-RED',
      note: 'Color: Crimson',
    }),
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          text('name', rel(size, 0.05, 0.1, 0.9, 0.3), '{name}', {
            color: t.ink,
            weight: 700,
            align: 'center',
          }),
          price('price', rel(size, 0.05, 0.45, 0.9, 0.3), 'price', {
            color: t.accent,
            align: 'center',
          }),
          text('specs', rel(size, 0.1, 0.75, 0.8, 0.2), '{note}', {
            color: t.muted,
            weight: 400,
            align: 'center',
            sizePt: pt(size.heightMm * 0.1),
          }),
        ],
      };
    },
  },
  {
    id: 'specialty-hardware',
    name: 'Hardware Tag',
    category: 'labels',
    description: 'Durable and utilitarian tag for tools and materials.',
    bestFor: 'Tools, lumber, hardware',
    tags: ['hardware', 'tools', 'diy'],
    defaultSizeId: 'roll-dk-11201',
    suitedSizes: ['roll', 'custom'],
    minSizeMm: { widthMm: 40, heightMm: 20 },
    themes: [T_JEWEL],
    seedProduct: true,
    defaults: defaults('en-US', 'USD', {
      name: 'Claw Hammer 16oz',
      price: 1599,
      sku: 'TOOL-HAM-16',
      note: 'Fiberglass handle',
    }),
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          text('name', rel(size, 0.05, 0.1, 0.9, 0.3), '{name}', {
            color: t.ink,
            weight: 700,
            align: 'center',
          }),
          price('price', rel(size, 0.05, 0.45, 0.9, 0.3), 'price', {
            color: t.accent,
            align: 'center',
          }),
          text('specs', rel(size, 0.1, 0.75, 0.8, 0.2), '{note}', {
            color: t.muted,
            weight: 400,
            align: 'center',
            sizePt: pt(size.heightMm * 0.1),
          }),
        ],
      };
    },
  },
  {
    id: 'specialty-garden',
    name: 'Garden Center Tag',
    category: 'labels',
    description: 'Weather-resistant style tag for plants and supplies.',
    bestFor: 'Potted plants, seeds',
    tags: ['garden', 'plants', 'outdoor'],
    defaultSizeId: 'roll-thermal-50x30mm',
    suitedSizes: ['roll', 'custom'],
    minSizeMm: { widthMm: 40, heightMm: 20 },
    themes: [T_JEWEL],
    seedProduct: true,
    defaults: defaults('en-US', 'USD', {
      name: 'Monstera Deliciosa',
      price: 3500,
      sku: 'PLNT-MON-DEL',
      note: 'Light: Bright indirect',
    }),
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          text('name', rel(size, 0.05, 0.1, 0.9, 0.3), '{name}', {
            color: t.ink,
            weight: 700,
            align: 'center',
          }),
          price('price', rel(size, 0.05, 0.45, 0.9, 0.3), 'price', {
            color: t.accent,
            align: 'center',
          }),
          text('specs', rel(size, 0.1, 0.75, 0.8, 0.2), '{note}', {
            color: t.muted,
            weight: 400,
            align: 'center',
            sizePt: pt(size.heightMm * 0.1),
          }),
        ],
      };
    },
  },
  {
    id: 'specialty-pet',
    name: 'Pet Store Label',
    category: 'labels',
    description: 'Friendly tag for pet food and accessories.',
    bestFor: 'Dog food, toys',
    tags: ['pet', 'animals', 'toys'],
    defaultSizeId: 'roll-dk-11204',
    suitedSizes: ['roll', 'custom'],
    minSizeMm: { widthMm: 40, heightMm: 17 },
    themes: [T_JEWEL],
    seedProduct: true,
    defaults: defaults('en-US', 'USD', {
      name: 'Premium Dog Kibble',
      price: 4500,
      sku: 'PET-DOG-KIB',
      note: '15lb bag',
    }),
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          text('name', rel(size, 0.05, 0.1, 0.9, 0.3), '{name}', {
            color: t.ink,
            weight: 700,
            align: 'center',
          }),
          price('price', rel(size, 0.05, 0.45, 0.9, 0.3), 'price', {
            color: t.accent,
            align: 'center',
          }),
          text('specs', rel(size, 0.1, 0.75, 0.8, 0.2), '{note}', {
            color: t.muted,
            weight: 400,
            align: 'center',
            sizePt: pt(size.heightMm * 0.1),
          }),
        ],
      };
    },
  },
  {
    id: 'specialty-auto',
    name: 'Auto Parts Tag',
    category: 'labels',
    description: 'Industrial tag for automotive parts and tools.',
    bestFor: 'Motor oil, filters',
    tags: ['auto', 'parts', 'tools'],
    defaultSizeId: 'roll-dk-11201',
    suitedSizes: ['roll', 'custom'],
    minSizeMm: { widthMm: 40, heightMm: 20 },
    themes: [T_JEWEL],
    seedProduct: true,
    defaults: defaults('en-US', 'USD', {
      name: 'Synthetic Motor Oil 5W-30',
      price: 899,
      sku: 'AUTO-OIL-5W30',
      note: '1 Quart',
    }),
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          text('name', rel(size, 0.05, 0.1, 0.9, 0.3), '{name}', {
            color: t.ink,
            weight: 700,
            align: 'center',
          }),
          price('price', rel(size, 0.05, 0.45, 0.9, 0.3), 'price', {
            color: t.accent,
            align: 'center',
          }),
          text('specs', rel(size, 0.1, 0.75, 0.8, 0.2), '{note}', {
            color: t.muted,
            weight: 400,
            align: 'center',
            sizePt: pt(size.heightMm * 0.1),
          }),
        ],
      };
    },
  },
  {
    id: 'specialty-toy',
    name: 'Toy Store Tag',
    category: 'labels',
    description: 'Playful and colorful tag for toys and games.',
    bestFor: 'Board games, action figures',
    tags: ['toy', 'games', 'kids'],
    defaultSizeId: 'roll-thermal-50x30mm',
    suitedSizes: ['roll', 'custom'],
    minSizeMm: { widthMm: 40, heightMm: 20 },
    themes: [T_JEWEL],
    seedProduct: true,
    defaults: defaults('en-US', 'USD', {
      name: 'Classic Board Game',
      price: 2500,
      sku: 'TOY-BRD-CLS',
      note: 'Ages 8+',
    }),
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          text('name', rel(size, 0.05, 0.1, 0.9, 0.3), '{name}', {
            color: t.ink,
            weight: 700,
            align: 'center',
          }),
          price('price', rel(size, 0.05, 0.45, 0.9, 0.3), 'price', {
            color: t.accent,
            align: 'center',
          }),
          text('specs', rel(size, 0.1, 0.75, 0.8, 0.2), '{note}', {
            color: t.muted,
            weight: 400,
            align: 'center',
            sizePt: pt(size.heightMm * 0.1),
          }),
        ],
      };
    },
  },
  {
    id: 'specialty-book',
    name: 'Bookstore Tag',
    category: 'labels',
    description: 'Classic and refined tag for books and stationery.',
    bestFor: 'Novels, notebooks',
    tags: ['book', 'stationery', 'reading'],
    defaultSizeId: 'roll-thermal-50x30mm',
    suitedSizes: ['roll', 'custom'],
    minSizeMm: { widthMm: 30, heightMm: 20 },
    themes: [T_JEWEL],
    seedProduct: true,
    defaults: defaults('en-US', 'USD', {
      name: 'The Great Gatsby',
      price: 1099,
      sku: 'BOOK-FIC-GTG',
      note: 'Author: F. Scott Fitzgerald',
    }),
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          text('name', rel(size, 0.05, 0.1, 0.9, 0.3), '{name}', {
            color: t.ink,
            weight: 700,
            align: 'center',
          }),
          price('price', rel(size, 0.05, 0.45, 0.9, 0.3), 'price', {
            color: t.accent,
            align: 'center',
          }),
          text('specs', rel(size, 0.1, 0.75, 0.8, 0.2), '{note}', {
            color: t.muted,
            weight: 400,
            align: 'center',
            sizePt: pt(size.heightMm * 0.1),
          }),
        ],
      };
    },
  },
  {
    id: 'specialty-sport',
    name: 'Sporting Goods Tag',
    category: 'labels',
    description: 'Dynamic tag for sports equipment and apparel.',
    bestFor: 'Balls, bats, jerseys',
    tags: ['sport', 'equipment', 'fitness'],
    defaultSizeId: 'roll-dk-11201',
    suitedSizes: ['roll', 'custom'],
    minSizeMm: { widthMm: 40, heightMm: 20 },
    themes: [T_JEWEL],
    seedProduct: true,
    defaults: defaults('en-US', 'USD', {
      name: 'Pro Basketball',
      price: 2999,
      sku: 'SPRT-BSK-PRO',
      note: 'Size 7 (Official)',
    }),
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          text('name', rel(size, 0.05, 0.1, 0.9, 0.3), '{name}', {
            color: t.ink,
            weight: 700,
            align: 'center',
          }),
          price('price', rel(size, 0.05, 0.45, 0.9, 0.3), 'price', {
            color: t.accent,
            align: 'center',
          }),
          text('specs', rel(size, 0.1, 0.75, 0.8, 0.2), '{note}', {
            color: t.muted,
            weight: 400,
            align: 'center',
            sizePt: pt(size.heightMm * 0.1),
          }),
        ],
      };
    },
  },
  {
    id: 'specialty-music',
    name: 'Music Store Label',
    category: 'labels',
    description: 'Creative tag for instruments and vinyl records.',
    bestFor: 'Guitars, vinyls',
    tags: ['music', 'instruments', 'vinyl'],
    defaultSizeId: 'roll-thermal-50x30mm',
    suitedSizes: ['roll', 'custom'],
    minSizeMm: { widthMm: 40, heightMm: 20 },
    themes: [T_JEWEL],
    seedProduct: true,
    defaults: defaults('en-US', 'USD', {
      name: 'Acoustic Guitar Strings',
      price: 1250,
      sku: 'MUS-GTR-STR',
      note: 'Light Gauge',
    }),
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          text('name', rel(size, 0.05, 0.1, 0.9, 0.3), '{name}', {
            color: t.ink,
            weight: 700,
            align: 'center',
          }),
          price('price', rel(size, 0.05, 0.45, 0.9, 0.3), 'price', {
            color: t.accent,
            align: 'center',
          }),
          text('specs', rel(size, 0.1, 0.75, 0.8, 0.2), '{note}', {
            color: t.muted,
            weight: 400,
            align: 'center',
            sizePt: pt(size.heightMm * 0.1),
          }),
        ],
      };
    },
  },
  {
    id: 'specialty-optic',
    name: 'Optical Store Tag',
    category: 'labels',
    description: 'Clean and precise tag for eyewear.',
    bestFor: 'Glasses, sunglasses',
    tags: ['optic', 'eyewear', 'glasses'],
    defaultSizeId: 'roll-dk-11204',
    suitedSizes: ['roll', 'custom'],
    minSizeMm: { widthMm: 30, heightMm: 15 },
    themes: [T_JEWEL],
    seedProduct: true,
    defaults: defaults('en-US', 'USD', {
      name: 'Aviator Sunglasses',
      price: 15000,
      sku: 'OPT-SUN-AVI',
      note: 'Polarized Lenses',
    }),
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          text('name', rel(size, 0.05, 0.1, 0.9, 0.3), '{name}', {
            color: t.ink,
            weight: 700,
            align: 'center',
          }),
          price('price', rel(size, 0.05, 0.45, 0.9, 0.3), 'price', {
            color: t.accent,
            align: 'center',
          }),
          text('specs', rel(size, 0.1, 0.75, 0.8, 0.2), '{note}', {
            color: t.muted,
            weight: 400,
            align: 'center',
            sizePt: pt(size.heightMm * 0.1),
          }),
        ],
      };
    },
  },
  {
    id: 'specialty-shoe',
    name: 'Shoe Store Tag',
    category: 'labels',
    description: 'Structured tag for footwear displays.',
    bestFor: 'Sneakers, boots',
    tags: ['shoe', 'footwear', 'sneakers'],
    defaultSizeId: 'roll-thermal-50x30mm',
    suitedSizes: ['roll', 'custom'],
    minSizeMm: { widthMm: 40, heightMm: 20 },
    themes: [T_JEWEL],
    seedProduct: true,
    defaults: defaults('en-US', 'USD', {
      name: 'Running Shoes',
      price: 12000,
      sku: 'SHOE-RUN-BLU',
      note: 'Size: 10 US',
    }),
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          text('name', rel(size, 0.05, 0.1, 0.9, 0.3), '{name}', {
            color: t.ink,
            weight: 700,
            align: 'center',
          }),
          price('price', rel(size, 0.05, 0.45, 0.9, 0.3), 'price', {
            color: t.accent,
            align: 'center',
          }),
          text('specs', rel(size, 0.1, 0.75, 0.8, 0.2), '{note}', {
            color: t.muted,
            weight: 400,
            align: 'center',
            sizePt: pt(size.heightMm * 0.1),
          }),
        ],
      };
    },
  },
  {
    id: 'specialty-watch',
    name: 'Watch Boutique Tag',
    category: 'labels',
    description: 'Luxurious and tiny tag for timepieces.',
    bestFor: 'Watches, straps',
    tags: ['watch', 'luxury', 'timepiece'],
    defaultSizeId: 'roll-dk-11204',
    suitedSizes: ['roll', 'custom'],
    minSizeMm: { widthMm: 20, heightMm: 10 },
    themes: [T_JEWEL],
    seedProduct: true,
    defaults: defaults('en-US', 'USD', {
      name: 'Chronograph Watch',
      price: 45000,
      sku: 'WTCH-CHR-SLV',
      note: 'Stainless Steel',
    }),
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          text('name', rel(size, 0.05, 0.1, 0.9, 0.3), '{name}', {
            color: t.ink,
            weight: 700,
            align: 'center',
          }),
          price('price', rel(size, 0.05, 0.45, 0.9, 0.3), 'price', {
            color: t.accent,
            align: 'center',
          }),
          text('specs', rel(size, 0.1, 0.75, 0.8, 0.2), '{note}', {
            color: t.muted,
            weight: 400,
            align: 'center',
            sizePt: pt(size.heightMm * 0.1),
          }),
        ],
      };
    },
  },
  {
    id: 'specialty-gift',
    name: 'Gift Shop Card',
    category: 'labels',
    description: 'Decorative tag for souvenirs and gifts.',
    bestFor: 'Mugs, postcards, trinkets',
    tags: ['gift', 'souvenir', 'decor'],
    defaultSizeId: 'roll-thermal-50x30mm',
    suitedSizes: ['roll', 'custom'],
    minSizeMm: { widthMm: 30, heightMm: 20 },
    themes: [T_JEWEL],
    seedProduct: true,
    defaults: defaults('en-US', 'USD', {
      name: 'Ceramic City Mug',
      price: 1500,
      sku: 'GIFT-MUG-CTY',
      note: 'Dishwasher Safe',
    }),
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          text('name', rel(size, 0.05, 0.1, 0.9, 0.3), '{name}', {
            color: t.ink,
            weight: 700,
            align: 'center',
          }),
          price('price', rel(size, 0.05, 0.45, 0.9, 0.3), 'price', {
            color: t.accent,
            align: 'center',
          }),
          text('specs', rel(size, 0.1, 0.75, 0.8, 0.2), '{note}', {
            color: t.muted,
            weight: 400,
            align: 'center',
            sizePt: pt(size.heightMm * 0.1),
          }),
        ],
      };
    },
  },
  {
    id: 'specialty-art',
    name: 'Art Supply Tag',
    category: 'labels',
    description: 'Inspiring tag for paints and canvases.',
    bestFor: 'Paints, brushes, canvas',
    tags: ['art', 'crafts', 'paint'],
    defaultSizeId: 'roll-thermal-50x30mm',
    suitedSizes: ['roll', 'custom'],
    minSizeMm: { widthMm: 30, heightMm: 20 },
    themes: [T_JEWEL],
    seedProduct: true,
    defaults: defaults('en-US', 'USD', {
      name: 'Acrylic Paint Set',
      price: 2400,
      sku: 'ART-PNT-ACR',
      note: '24 Colors, 12ml tubes',
    }),
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          text('name', rel(size, 0.05, 0.1, 0.9, 0.3), '{name}', {
            color: t.ink,
            weight: 700,
            align: 'center',
          }),
          price('price', rel(size, 0.05, 0.45, 0.9, 0.3), 'price', {
            color: t.accent,
            align: 'center',
          }),
          text('specs', rel(size, 0.1, 0.75, 0.8, 0.2), '{note}', {
            color: t.muted,
            weight: 400,
            align: 'center',
            sizePt: pt(size.heightMm * 0.1),
          }),
        ],
      };
    },
  },
  {
    id: 'specialty-plant',
    name: 'Plant Nursery Label',
    category: 'labels',
    description: 'Green-friendly tag for indoor and outdoor plants.',
    bestFor: 'Houseplants, succulents',
    tags: ['plant', 'nursery', 'green'],
    defaultSizeId: 'roll-dk-11204',
    suitedSizes: ['roll', 'custom'],
    minSizeMm: { widthMm: 30, heightMm: 17 },
    themes: [T_JEWEL],
    seedProduct: true,
    defaults: defaults('en-US', 'USD', {
      name: 'Snake Plant',
      price: 1800,
      sku: 'PLNT-SNK',
      note: 'Low light tolerant',
    }),
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          text('name', rel(size, 0.05, 0.1, 0.9, 0.3), '{name}', {
            color: t.ink,
            weight: 700,
            align: 'center',
          }),
          price('price', rel(size, 0.05, 0.45, 0.9, 0.3), 'price', {
            color: t.accent,
            align: 'center',
          }),
          text('specs', rel(size, 0.1, 0.75, 0.8, 0.2), '{note}', {
            color: t.muted,
            weight: 400,
            align: 'center',
            sizePt: pt(size.heightMm * 0.1),
          }),
        ],
      };
    },
  },
];
