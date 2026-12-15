import type { LabelTemplate } from '../types.js';
import { barcode, box, rel, shape } from '../elements.js';
import { pt, text, price, rule, defaults, wasStyle } from './helpers.js';
import { LBL_WHITE, LBL_RED, LBL_GREEN, LBL_BLACK, LBL_ORANGE, LBL_NAVY, LBL_TEAL } from './themes.js';

export const LABEL_TEMPLATES_SHIPPING: readonly LabelTemplate[] = [
  {
    id: 'lbl-dk11202-shipping',
    name: 'Shipping Label',
    category: 'labels',
    description: 'Standard shipping label with sender, recipient, order reference and barcode.',
    bestFor: 'Brother DK-11202 (62x100 mm) · DYMO Shipping 30323',
    tags: ['label', 'shipping', 'parcel', 'brother', 'dk11202', 'dymo'],
    defaultSizeId: 'roll-dk-11202',
    suitedSizes: ['roll', 'custom'],
    minSizeMm: { widthMm: 55, heightMm: 80 },
    themes: [LBL_WHITE, LBL_BLACK, LBL_NAVY],
    seedProduct: true,
    defaults: defaults('en-US', 'USD', {
      name: 'Omar Hussain, 15 Al-Nahda St, Dubai, UAE',
      price: 0,
      brand: 'LinearBits Ltd · 1 Tech Park, Cairo',
      category: 'STANDARD',
      sku: 'ORD-2024-08-1147',
      barcode: '9780000000002',
      note: 'Fragile - Handle with care',
    }),
    build(size, t) {
      const isUpright = size.heightMm > size.widthMm;
      const hSplit = isUpright ? 0.12 : 0.2;
      return {
        background: {
          fill: t.paper,
          borderColor: '#16191d',
          borderWidthMm: 0.6,
        },
        elements: [
          box('header', rel(size, 0, 0, 1, hSplit), t.accent),
          text('carrier-type', rel(size, 0.04, 0.01, 0.5, hSplit - 0.02), '{category}', {
            color: t.accentInk,
            weight: 700,
            align: 'left',
            letterSpacing: 120,
          }),
          text('from-label', rel(size, 0.04, hSplit + 0.02, 0.14, 0.06), 'FROM', {
            color: t.muted,
            weight: 700,
            align: 'left',
            letterSpacing: 80,
            sizePt: pt(size.heightMm * 0.04),
          }),
          text('sender', rel(size, 0.04, hSplit + 0.08, 0.92, isUpright ? 0.12 : 0.16), '{brand}', {
            color: t.ink,
            align: 'left',
            sizePt: pt(size.heightMm * (isUpright ? 0.05 : 0.07)),
          }),
          rule(
            'divider',
            rel(size, 0.04, hSplit + (isUpright ? 0.22 : 0.26), 0.92, 0.006),
            '#d7dce3',
          ),
          text(
            'to-label',
            rel(size, 0.04, hSplit + (isUpright ? 0.24 : 0.28), 0.14, isUpright ? 0.05 : 0.06),
            'TO',
            {
              color: t.muted,
              weight: 700,
              align: 'left',
              letterSpacing: 80,
              sizePt: pt(size.heightMm * 0.04),
            },
          ),
          text(
            'recipient',
            rel(size, 0.04, hSplit + (isUpright ? 0.3 : 0.35), 0.92, isUpright ? 0.26 : 0.22),
            '{name}',
            {
              color: t.ink,
              weight: 700,
              align: 'left',
              sizePt: pt(size.heightMm * (isUpright ? 0.065 : 0.09)),
            },
          ),
          text(
            'note',
            rel(
              size,
              0.04,
              hSplit + (isUpright ? 0.58 : 0.59),
              isUpright ? 0.92 : 0.44,
              isUpright ? 0.06 : 0.07,
            ),
            '{note}',
            {
              color: t.muted,
              align: 'left',
              sizePt: pt(size.heightMm * (isUpright ? 0.04 : 0.05)),
            },
          ),
          text(
            'order-ref',
            rel(
              size,
              0.04,
              hSplit + (isUpright ? 0.65 : 0.68),
              isUpright ? 0.5 : 0.44,
              isUpright ? 0.055 : 0.06,
            ),
            '{sku}',
            {
              color: t.muted,
              align: 'left',
              sizePt: pt(size.heightMm * (isUpright ? 0.04 : 0.05)),
            },
          ),
          barcode(
            'barcode',
            isUpright
              ? rel(size, 0.04, hSplit + 0.72, 0.92, 0.12)
              : rel(size, 0.52, hSplit + 0.59, 0.44, 0.17),
          ),
        ],
      };
    },
  },
  {
    id: 'lbl-dk11240-wide-multipurpose',
    name: 'Wide Multi-Purpose Label',
    category: 'labels',
    description:
      'Wide label for carton lids and crate fronts. Product name, quantity and a full-width barcode.',
    bestFor: 'Brother DK-11240 (102x51 mm) · Carton labelling',
    tags: ['label', 'wide', 'carton', 'multipurpose', 'brother', 'dk11240'],
    defaultSizeId: 'roll-dk-11240',
    suitedSizes: ['roll', 'custom'],
    minSizeMm: { widthMm: 80, heightMm: 38 },
    themes: [LBL_WHITE, LBL_BLACK, LBL_NAVY, LBL_ORANGE],
    seedProduct: true,
    defaults: defaults('en-US', 'USD', {
      name: 'Premium Dates Box 1 kg',
      price: 0,
      brand: 'Al-Wadi Foods',
      category: 'GROCERY',
      sku: 'DATES-1KG',
      barcode: '6281062123454',
      note: 'Batch: 2025-01-A  Best before: 2026-01',
    }),
    build(size, t) {
      return {
        background: {
          fill: t.paper,
          borderColor: '#d7dce3',
          borderWidthMm: 0.3,
        },
        elements: [
          box('accent-bar', rel(size, 0, 0, 0.008, 1), t.accent),
          text('brand', rel(size, 0.03, 0.06, 0.55, 0.22), '{brand}', {
            color: t.muted,
            align: 'left',
            letterSpacing: 60,
            sizePt: pt(size.heightMm * 0.14),
          }),
          text('name', rel(size, 0.03, 0.06, 0.6, 0.5), '{name}', {
            color: t.ink,
            weight: 700,
            align: 'left',
            valign: 'middle',
          }),
          barcode('barcode', rel(size, 0.62, 0.06, 0.36, 0.56)),
          text('note', rel(size, 0.03, 0.76, 0.58, 0.18), '{note}', {
            color: t.muted,
            align: 'left',
            sizePt: pt(size.heightMm * 0.1),
          }),
        ],
      };
    },
  },
  {
    id: 'lbl-dk11241-large-shipping',
    name: 'Large Shipping Label 102x152',
    category: 'labels',
    description:
      'Big shipping label with all the details - sender, recipient, handling note, barcode.',
    bestFor: 'Brother DK-11241 (102x152 mm) · QL-1100/QL-1110NWB',
    tags: ['label', 'shipping', 'large', 'brother', 'dk11241', 'ql1100'],
    defaultSizeId: 'roll-dk-11241',
    suitedSizes: ['roll', 'custom'],
    minSizeMm: { widthMm: 80, heightMm: 120 },
    themes: [LBL_WHITE, LBL_BLACK, LBL_NAVY, LBL_TEAL],
    seedProduct: true,
    defaults: defaults('en-US', 'USD', {
      name: 'Youssef Al-Masri, 42 Tahrir Square, Cairo, Egypt 11511',
      price: 0,
      brand: 'LinearBits Ltd, One Tech Park, Cairo 11535',
      category: 'EXPRESS',
      sku: 'ORD-2025-03-4892',
      barcode: '9780000048929',
      note: 'Fragile - This Side Up - Keep Dry',
    }),
    build(size, t) {
      const isUpright = size.heightMm > size.widthMm;
      const hdr = isUpright ? 0.1 : 0.16;
      return {
        background: {
          fill: t.paper,
          borderColor: '#16191d',
          borderWidthMm: 0.8,
        },
        elements: [
          box('hdr', rel(size, 0, 0, 1, hdr), t.accent),
          text('carrier', rel(size, 0.04, 0.01, 0.6, hdr - 0.01), '{category}', {
            color: t.accentInk,
            weight: 700,
            align: 'left',
            letterSpacing: 140,
          }),
          text('from-lbl', rel(size, 0.04, hdr + 0.02, 0.1, 0.04), 'FROM', {
            color: t.muted,
            weight: 700,
            align: 'left',
            sizePt: pt(size.heightMm * 0.03),
            letterSpacing: 80,
          }),
          text('sender', rel(size, 0.04, hdr + 0.06, 0.92, isUpright ? 0.1 : 0.14), '{brand}', {
            color: t.ink,
            align: 'left',
            sizePt: pt(size.heightMm * (isUpright ? 0.038 : 0.05)),
          }),
          rule('div1', rel(size, 0.04, hdr + (isUpright ? 0.18 : 0.22), 0.92, 0.005), '#d7dce3'),
          text('to-lbl', rel(size, 0.04, hdr + (isUpright ? 0.21 : 0.25), 0.08, 0.04), 'TO', {
            color: t.muted,
            weight: 700,
            align: 'left',
            sizePt: pt(size.heightMm * 0.03),
            letterSpacing: 80,
          }),
          text(
            'recipient',
            rel(size, 0.04, hdr + (isUpright ? 0.26 : 0.3), 0.92, isUpright ? 0.24 : 0.24),
            '{name}',
            {
              color: t.ink,
              weight: 700,
              align: 'left',
              sizePt: pt(size.heightMm * (isUpright ? 0.05 : 0.065)),
            },
          ),
          shape(
            'note-box',
            rel(size, 0.04, hdr + (isUpright ? 0.52 : 0.56), isUpright ? 0.92 : 0.44, 0.08),
            t.accent,
            'rect',
            { radiusMm: 2, opacity: 0.12 },
          ),
          text(
            'note',
            rel(size, 0.06, hdr + (isUpright ? 0.53 : 0.57), isUpright ? 0.88 : 0.4, 0.06),
            '{note}',
            {
              color: t.ink,
              weight: 700,
              align: 'center',
              sizePt: pt(size.heightMm * (isUpright ? 0.036 : 0.045)),
            },
          ),
          text(
            'order-ref',
            rel(size, 0.04, hdr + (isUpright ? 0.62 : 0.66), isUpright ? 0.55 : 0.44, 0.05),
            '{sku}',
            {
              color: t.muted,
              align: 'left',
              sizePt: pt(size.heightMm * (isUpright ? 0.032 : 0.04)),
            },
          ),
          barcode(
            'barcode',
            isUpright
              ? rel(size, 0.04, hdr + 0.7, 0.92, 0.16)
              : rel(size, 0.52, hdr + 0.56, 0.44, 0.24),
          ),
        ],
      };
    },
  },
  {
    id: 'lbl-thermal-100x150-photo',
    name: 'Thermal Photo Card',
    category: 'labels',
    description: 'A large thermal card featuring a product photo, price and barcode.',
    bestFor: '100x150 mm thermal rolls',
    tags: ['label', 'photo', 'image', 'thermal', 'large'],
    defaultSizeId: 'roll-thermal-100x150mm',
    suitedSizes: ['roll', 'sheet', 'custom'],
    minSizeMm: { widthMm: 80, heightMm: 100 },
    themes: [LBL_WHITE, LBL_BLACK],
    seedProduct: true,
    defaults: defaults('en-US', 'USD', {
      name: 'Handcrafted Ceramic Vase',
      price: 4999,
      sku: 'VASE-001',
      barcode: '1234567890128',
    }),
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          {
            id: 'photo',
            type: 'image',
            name: 'Product Photo',
            frame: rel(size, 0.05, 0.05, 0.9, 0.5),
            src: '',
            fit: 'cover',
            radiusMm: 4,
          },
          text('name', rel(size, 0.05, 0.6, 0.9, 0.1), '{name}', {
            color: t.ink,
            weight: 700,
            align: 'center',
          }),
          price('price', rel(size, 0.05, 0.72, 0.9, 0.1), 'price', {
            color: t.accent,
            align: 'center',
          }),
          barcode('barcode', rel(size, 0.2, 0.85, 0.6, 0.1)),
        ],
      };
    },
  },
  {
    id: 'lbl-thermal-100x150-shipping',
    name: 'Thermal Shipping Label 100x150',
    category: 'labels',
    description:
      '4x6-inch equivalent shipping label for Zebra, Rollo and MUNBYN printers. Full address block and barcode.',
    bestFor: '100x150 mm thermal rolls · Zebra GK420d · Rollo · MUNBYN',
    tags: ['label', 'shipping', 'thermal', '4x6', 'zebra', 'rollo', 'munbyn'],
    defaultSizeId: 'roll-thermal-100x150mm',
    suitedSizes: ['roll', 'custom'],
    minSizeMm: { widthMm: 80, heightMm: 120 },
    themes: [LBL_WHITE],
    seedProduct: true,
    defaults: defaults('en-US', 'USD', {
      name: 'James R. Wilson, 202 Maple Avenue, Boston, MA 02101, USA',
      price: 0,
      brand: 'My Store · 1 Commerce St, New York, NY 10001',
      category: 'PRIORITY MAIL',
      sku: 'ORD-US-109482',
      barcode: '9400111108997090209897',
      note: 'Leave at front door if no answer',
    }),
    build(size, t) {
      const isUpright = size.heightMm > size.widthMm;
      const hdr = isUpright ? 0.09 : 0.14;
      return {
        background: {
          fill: t.paper,
          borderColor: '#16191d',
          borderWidthMm: 0.8,
        },
        elements: [
          box('hdr', rel(size, 0, 0, 1, hdr), t.ink),
          text('carrier-class', rel(size, 0.04, 0.01, 0.92, hdr - 0.01), '{category}', {
            color: '#ffffff',
            weight: 700,
            align: 'center',
            letterSpacing: 120,
          }),
          text('from-lbl', rel(size, 0.04, hdr + 0.02, 0.1, isUpright ? 0.04 : 0.05), 'FROM', {
            color: t.muted,
            weight: 700,
            align: 'left',
            sizePt: pt(size.heightMm * 0.025),
            letterSpacing: 80,
          }),
          text('sender', rel(size, 0.04, hdr + 0.06, 0.92, isUpright ? 0.1 : 0.13), '{brand}', {
            color: t.ink,
            align: 'left',
            sizePt: pt(size.heightMm * (isUpright ? 0.035 : 0.045)),
          }),
          rule('div1', rel(size, 0.04, hdr + (isUpright ? 0.18 : 0.21), 0.92, 0.005), '#16191d'),
          text(
            'to-lbl',
            rel(size, 0.04, hdr + (isUpright ? 0.21 : 0.24), 0.08, isUpright ? 0.04 : 0.04),
            'TO',
            {
              color: t.muted,
              weight: 700,
              align: 'left',
              sizePt: pt(size.heightMm * 0.025),
              letterSpacing: 80,
            },
          ),
          text(
            'recipient',
            rel(size, 0.04, hdr + (isUpright ? 0.26 : 0.29), 0.92, isUpright ? 0.24 : 0.26),
            '{name}',
            {
              color: t.ink,
              weight: 700,
              align: 'left',
              sizePt: pt(size.heightMm * (isUpright ? 0.048 : 0.06)),
            },
          ),
          rule('div2', rel(size, 0.04, hdr + (isUpright ? 0.52 : 0.57), 0.92, 0.005), '#d7dce3'),
          text(
            'instr',
            rel(size, 0.04, hdr + (isUpright ? 0.54 : 0.59), isUpright ? 0.92 : 0.44, 0.05),
            '{note}',
            {
              color: t.muted,
              align: 'left',
              sizePt: pt(size.heightMm * (isUpright ? 0.032 : 0.038)),
            },
          ),
          text(
            'order-ref',
            rel(
              size,
              0.04,
              hdr + (isUpright ? 0.61 : 0.66),
              isUpright ? 0.6 : 0.44,
              isUpright ? 0.04 : 0.045,
            ),
            '{sku}',
            {
              color: t.muted,
              align: 'left',
              sizePt: pt(size.heightMm * (isUpright ? 0.028 : 0.035)),
            },
          ),
          // The sample is a 22-digit tracking number, too long for a GTIN.
          barcode(
            'barcode',
            isUpright
              ? rel(size, 0.04, hdr + 0.67, 0.92, 0.21)
              : rel(size, 0.52, hdr + 0.59, 0.44, 0.24),
            { symbology: 'CODE128' },
          ),
        ],
      };
    },
  },
  {
    id: 'lbl-thermal-4x6-shipping',
    name: 'Thermal Shipping Label 4x6 in',
    category: 'labels',
    description:
      'Standard 4x6 inch shipping label for Zebra, Rollo, and MUNBYN printers. Full address block and barcode.',
    bestFor: '4x6 in thermal rolls · Zebra · Rollo · MUNBYN',
    tags: ['label', 'shipping', 'thermal', '4x6', 'zebra', 'rollo', 'munbyn'],
    defaultSizeId: 'roll-thermal-4x6in',
    suitedSizes: ['roll', 'custom'],
    minSizeMm: { widthMm: 80, heightMm: 120 },
    themes: [LBL_WHITE],
    seedProduct: true,
    defaults: defaults('en-US', 'USD', {
      name: 'Jane Doe, 123 Main St, Springfield, IL 62701, USA',
      price: 0,
      brand: 'LinearBits · 456 Elm St, Chicago, IL 60601',
      category: 'PRIORITY MAIL',
      sku: 'ORD-US-987654',
      barcode: '9400111108997090209897',
      note: 'Leave at front door',
    }),
    build(size, t) {
      const isUpright = size.heightMm > size.widthMm;
      const hdr = isUpright ? 0.09 : 0.14;
      return {
        background: {
          fill: t.paper,
          borderColor: '#16191d',
          borderWidthMm: 0.8,
        },
        elements: [
          shape('header-bg', rel(size, 0, 0, 1, hdr), t.ink, 'rect'),
          text('brand', rel(size, 0.041, 0.015, 0.92, hdr * 0.7), '{brand}', {
            color: t.paper,
            align: 'left',
            sizePt: pt(size.heightMm * (isUpright ? 0.025 : 0.035)),
          }),
          text('to', rel(size, 0.04, hdr + 0.04, 0.92, 0.05), 'SHIP TO:', {
            color: t.muted,
            weight: 700,
            align: 'left',
            sizePt: pt(size.heightMm * (isUpright ? 0.022 : 0.03)),
          }),
          text(
            'name',
            rel(size, 0.04, hdr + (isUpright ? 0.11 : 0.12), 0.92, isUpright ? 0.35 : 0.4),
            '{name}',
            {
              color: t.ink,
              weight: 700,
              align: 'left',
              sizePt: pt(size.heightMm * (isUpright ? 0.048 : 0.06)),
            },
          ),
          rule('div2', rel(size, 0.04, hdr + (isUpright ? 0.52 : 0.57), 0.92, 0.005), '#d7dce3'),
          text(
            'instr',
            rel(size, 0.04, hdr + (isUpright ? 0.54 : 0.59), isUpright ? 0.92 : 0.44, 0.05),
            '{note}',
            {
              color: t.muted,
              align: 'left',
              sizePt: pt(size.heightMm * (isUpright ? 0.032 : 0.038)),
            },
          ),
          text(
            'order-ref',
            rel(
              size,
              0.04,
              hdr + (isUpright ? 0.61 : 0.66),
              isUpright ? 0.6 : 0.44,
              isUpright ? 0.04 : 0.045,
            ),
            '{sku}',
            {
              color: t.muted,
              align: 'left',
              sizePt: pt(size.heightMm * (isUpright ? 0.028 : 0.035)),
            },
          ),
          // The sample is a 22-digit tracking number, too long for a GTIN.
          barcode(
            'barcode',
            isUpright
              ? rel(size, 0.04, hdr + 0.67, 0.92, 0.21)
              : rel(size, 0.52, hdr + 0.59, 0.44, 0.24),
            { symbology: 'CODE128' },
          ),
        ],
      };
    },
  },
  {
    id: 'lbl-dk11247-large-shipping',
    name: 'Large Shipping Label 103x164',
    category: 'labels',
    description: 'Large shipping label optimized for Brother QL-1100 and QL-1110NWB printers.',
    bestFor: 'Brother DK-11247 (103x164 mm)',
    tags: ['label', 'shipping', 'brother', 'dk11247'],
    defaultSizeId: 'roll-dk-11247',
    suitedSizes: ['roll', 'custom'],
    minSizeMm: { widthMm: 80, heightMm: 120 },
    themes: [LBL_WHITE],
    seedProduct: true,
    defaults: defaults('en-US', 'USD', {
      name: 'Ali Hassan, 789 Pine St, Seattle, WA 98101, USA',
      price: 0,
      brand: 'LinearBits · 456 Elm St, Chicago, IL 60601',
      category: 'EXPRESS MAIL',
      sku: 'ORD-US-112233',
      barcode: '9400111108997090201122',
      note: 'Do not crush',
    }),
    build(size, t) {
      const isUpright = size.heightMm > size.widthMm;
      const hdr = isUpright ? 0.09 : 0.14;
      return {
        background: {
          fill: t.paper,
          borderColor: '#16191d',
          borderWidthMm: 0.8,
        },
        elements: [
          shape('header-bg', rel(size, 0, 0, 1, hdr), t.ink, 'rect'),
          text('brand', rel(size, 0.05, 0.015, 0.92, hdr * 0.7), '{brand}', {
            color: t.paper,
            align: 'left',
            sizePt: pt(size.heightMm * (isUpright ? 0.025 : 0.035)),
          }),
          text('to', rel(size, 0.04, hdr + 0.04, 0.92, 0.05), 'SHIP TO:', {
            color: t.muted,
            weight: 700,
            align: 'left',
            sizePt: pt(size.heightMm * (isUpright ? 0.022 : 0.03)),
          }),
          text(
            'name',
            rel(size, 0.04, hdr + (isUpright ? 0.11 : 0.12), 0.92, isUpright ? 0.35 : 0.4),
            '{name}',
            {
              color: t.ink,
              weight: 700,
              align: 'left',
              sizePt: pt(size.heightMm * (isUpright ? 0.048 : 0.06)),
            },
          ),
          rule('div2', rel(size, 0.04, hdr + (isUpright ? 0.52 : 0.57), 0.92, 0.005), '#d7dce3'),
          text(
            'instr',
            rel(size, 0.04, hdr + (isUpright ? 0.54 : 0.59), isUpright ? 0.92 : 0.44, 0.05),
            '{note}',
            {
              color: t.muted,
              align: 'left',
              sizePt: pt(size.heightMm * (isUpright ? 0.032 : 0.038)),
            },
          ),
          text(
            'order-ref',
            rel(
              size,
              0.04,
              hdr + (isUpright ? 0.61 : 0.66),
              isUpright ? 0.6 : 0.44,
              isUpright ? 0.04 : 0.045,
            ),
            '{sku}',
            {
              color: t.muted,
              align: 'left',
              sizePt: pt(size.heightMm * (isUpright ? 0.028 : 0.035)),
            },
          ),
          // The sample is a 22-digit tracking number, too long for a GTIN.
          barcode(
            'barcode',
            isUpright
              ? rel(size, 0.04, hdr + 0.67, 0.92, 0.21)
              : rel(size, 0.52, hdr + 0.59, 0.44, 0.24),
            { symbology: 'CODE128' },
          ),
        ],
      };
    },
  },
];

export const LABEL_TEMPLATES_PRODUCT_THERMAL: readonly LabelTemplate[] = [
  {
    id: 'lbl-thermal-60x40-product',
    name: 'Product Label 60x40',
    category: 'labels',
    description: 'Spacious product label with accent header, name, was/now price and barcode.',
    bestFor: '60x40 mm thermal rolls · 3-inch thermal printers',
    tags: ['label', 'product', 'thermal', '60x40', 'sale'],
    defaultSizeId: 'roll-thermal-60x40mm',
    suitedSizes: ['roll', 'custom'],
    minSizeMm: { widthMm: 50, heightMm: 32 },
    themes: [LBL_RED, LBL_GREEN, LBL_ORANGE, LBL_BLACK],
    seedProduct: true,
    defaults: defaults('en-US', 'USD', {
      name: 'Greek Yoghurt 500g',
      price: 399,
      oldPrice: 549,
      sku: 'YOG-GK-500',
      barcode: '5059522001205',
      category: 'Dairy',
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
          text('category', rel(size, 0.04, 0.02, 0.55, 0.16), '{category}', {
            color: t.accentInk,
            weight: 700,
            align: 'left',
            letterSpacing: 60,
            sizePt: pt(size.heightMm * 0.13),
          }),
          text('name', rel(size, 0.04, 0.24, 0.72, 0.25), '{name}', {
            color: t.ink,
            weight: 700,
            align: 'left',
            valign: 'top',
          }),
          price('was', rel(size, 0.04, 0.52, 0.3, 0.16), 'oldPrice', {
            ...wasStyle(t, { align: 'left' }),
          }),
          price('price', rel(size, 0.35, 0.46, 0.62, 0.32), 'price', {
            color: t.accent,
            align: 'right',
          }),
          barcode('barcode', rel(size, 0.04, 0.72, 0.56, 0.24)),
          text('sku', rel(size, 0.62, 0.82, 0.36, 0.12), '{sku}', {
            color: t.muted,
            align: 'right',
            sizePt: pt(size.heightMm * 0.1),
          }),
        ],
      };
    },
  },
  {
    id: 'lbl-thermal-3x2-product',
    name: 'Product Label 3x2 in',
    category: 'labels',
    description:
      '3 x 2 inch product label popular in North America. Name, price and a large barcode.',
    bestFor: '3x2 in thermal labels · Zebra ZD421 · TSC TE210',
    tags: ['label', 'product', '3x2', 'inch', 'thermal', 'north america'],
    defaultSizeId: 'roll-thermal-3x2in',
    suitedSizes: ['roll', 'custom'],
    minSizeMm: { widthMm: 60, heightMm: 38 },
    themes: [LBL_WHITE, LBL_BLACK, LBL_GREEN],
    seedProduct: true,
    defaults: defaults('en-US', 'USD', {
      name: 'Chunky Salsa 16 oz',
      price: 499,
      oldPrice: 649,
      sku: 'SALSA-16OZ',
      barcode: '0012345678905',
      category: 'Condiments',
    }),
    build(size, t) {
      return {
        background: {
          fill: t.paper,
          borderColor: '#d7dce3',
          borderWidthMm: 0.25,
        },
        elements: [
          box('top-bar', rel(size, 0, 0, 1, 0.16), t.accent),
          text('cat', rel(size, 0.04, 0.02, 0.5, 0.12), '{category}', {
            color: t.accentInk,
            weight: 700,
            align: 'left',
            sizePt: pt(size.heightMm * 0.1),
          }),
          text('name', rel(size, 0.04, 0.2, 0.62, 0.26), '{name}', {
            color: t.ink,
            weight: 700,
            align: 'left',
            valign: 'top',
          }),
          price('price', rel(size, 0.66, 0.18, 0.32, 0.28), 'price', {
            color: t.accent,
            align: 'right',
          }),
          price('was', rel(size, 0.66, 0.48, 0.32, 0.1), 'oldPrice', {
            ...wasStyle(t, { align: 'right' }),
          }),
          barcode('barcode', rel(size, 0.04, 0.52, 0.58, 0.4)),
          text('sku', rel(size, 0.62, 0.82, 0.36, 0.1), '{sku}', {
            color: t.muted,
            align: 'right',
            sizePt: pt(size.heightMm * 0.09),
          }),
        ],
      };
    },
  },
  {
    id: 'lbl-thermal-4x2-shelf',
    name: 'Shelf Label 4x2 in',
    category: 'labels',
    description: '4 x 2 inch shelf label. Long name left, price right, barcode across the bottom.',
    bestFor: '4x2 in thermal labels · 4-inch thermal printers',
    tags: ['label', 'shelf', '4x2', 'inch', 'thermal'],
    defaultSizeId: 'roll-thermal-4x2in',
    suitedSizes: ['roll', 'custom'],
    minSizeMm: { widthMm: 80, heightMm: 40 },
    themes: [LBL_WHITE, LBL_NAVY, LBL_BLACK],
    seedProduct: true,
    defaults: defaults('en-US', 'USD', {
      name: 'Almond Milk Unsweetened 1 qt',
      price: 499,
      sku: 'ALM-1QT',
      barcode: '0052603065399',
      category: 'Plant Milk',
    }),
    build(size, t) {
      return {
        background: {
          fill: t.paper,
          borderColor: '#d7dce3',
          borderWidthMm: 0.25,
        },
        elements: [
          box('accent-edge', rel(size, 0, 0, 0.008, 1), t.accent),
          text('cat', rel(size, 0.03, 0.06, 0.52, 0.2), '{category}', {
            color: t.muted,
            align: 'left',
            sizePt: pt(size.heightMm * 0.16),
          }),
          text('name', rel(size, 0.03, 0.24, 0.6, 0.32), '{name}', {
            color: t.ink,
            weight: 700,
            align: 'left',
            valign: 'top',
          }),
          price('price', rel(size, 0.62, 0.06, 0.36, 0.5), 'price', {
            color: t.accent,
            align: 'right',
          }),
          barcode('barcode', rel(size, 0.03, 0.6, 0.56, 0.36)),
          text('sku', rel(size, 0.62, 0.72, 0.36, 0.18), '{sku}', {
            color: t.muted,
            align: 'right',
            sizePt: pt(size.heightMm * 0.14),
          }),
        ],
      };
    },
  },
  {
    id: 'lbl-thermal-4x3-carton',
    name: 'Carton Label 4x3 in',
    category: 'labels',
    description:
      '4 x 3 inch carton label with large product name, quantity, lot number and barcode.',
    bestFor: '4x3 in thermal labels · Warehouse · Fulfilment',
    tags: ['label', 'carton', '4x3', 'inch', 'thermal', 'warehouse'],
    defaultSizeId: 'roll-thermal-4x3in',
    suitedSizes: ['roll', 'custom'],
    minSizeMm: { widthMm: 80, heightMm: 60 },
    themes: [LBL_BLACK, LBL_NAVY, LBL_ORANGE],
    seedProduct: true,
    defaults: defaults('en-US', 'USD', {
      name: 'Premium Basmati Rice 25 kg',
      price: 0,
      brand: 'Al-Noor Foods',
      category: 'FOOD GRADE',
      sku: 'RICE-BAS-25KG',
      barcode: '6281234500014',
      note: 'Lot: 2025-A04  Best before: 2027-04',
    }),
    build(size, t) {
      return {
        background: {
          fill: t.paper,
          borderColor: '#d7dce3',
          borderWidthMm: 0.3,
        },
        elements: [
          box('header', rel(size, 0, 0, 1, 0.18), t.accent),
          text('category', rel(size, 0.04, 0.02, 0.6, 0.14), '{category}', {
            color: t.accentInk,
            weight: 700,
            align: 'left',
            letterSpacing: 80,
          }),
          text('brand-right', rel(size, 0.62, 0.02, 0.36, 0.14), '{brand}', {
            color: t.accentInk,
            align: 'right',
            sizePt: pt(size.heightMm * 0.09),
          }),
          text('name', rel(size, 0.04, 0.22, 0.92, 0.3), '{name}', {
            color: t.ink,
            weight: 700,
            align: 'left',
            valign: 'top',
          }),
          text('note', rel(size, 0.04, 0.54, 0.92, 0.12), '{note}', {
            color: t.muted,
            align: 'left',
            sizePt: pt(size.heightMm * 0.09),
          }),
          barcode('barcode', rel(size, 0.04, 0.68, 0.65, 0.28)),
          text('sku', rel(size, 0.7, 0.78, 0.28, 0.14), '{sku}', {
            color: t.muted,
            align: 'right',
            sizePt: pt(size.heightMm * 0.08),
          }),
        ],
      };
    },
  },
];
