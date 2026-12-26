import type { Mm } from '../lib/types';
import { formatMm } from '../lib/units';

type LabelStockKind = 'die-cut' | 'round' | 'continuous';

export interface PrintMargins {
  top: Mm;
  right: Mm;
  bottom: Mm;
  left: Mm;
}

/**
 * One roll of labels, measured the way the printer feeds it: width runs across
 * the roll and length along it. The PDF page for a label has the same layout.
 */
export interface LabelStock {
  id: string;
  /** Maker's part number; empty for generic stock. */
  code: string;
  name: string;
  kind: LabelStockKind;
  widthMm: Mm;
  /** Null for continuous tape, which is cut to each design's length. */
  lengthMm: Mm | null;
  /** The strips along each edge that the print head cannot reach. */
  marginsMm: PrintMargins;
  /** Designed taller than wide, like a shipping label. */
  upright?: boolean | undefined;
  /**
   * The die is not a plain rectangle, so `widthMm` × `lengthMm` is the pitch
   * the printer feeds rather than an area artwork can fill. Such a roll still
   * prints from the label printer export, but is not offered as a design size.
   */
  shapedDie?: boolean | undefined;
  note?: string | undefined;
}

export interface LabelStockLine {
  id: string;
  name: string;
  stock: readonly LabelStock[];
}

export interface LabelPrinter {
  id: string;
  name: string;
  description: string;
  /** Widest roll the printer takes. */
  maxWidthMm: Mm;
  lineIds: readonly string[];
}

export const OTHER_PRINTER_ID = 'other';

export function uniformMargins(mm: Mm): PrintMargins {
  return { top: mm, right: mm, bottom: mm, left: mm };
}

function sideAndEndMargins(sideMm: Mm, endMm: Mm): PrintMargins {
  return { top: endMm, right: sideMm, bottom: endMm, left: sideMm };
}

const roundMm = (mm: number): Mm => Math.round(mm * 100) / 100;
const inch = (value: number): Mm => roundMm(value * 25.4);
const point = (value: number): Mm => roundMm((value * 25.4) / 72);

type StockExtras = Pick<LabelStock, 'upright' | 'shapedDie' | 'note'>;

/** Brother prints 300 dpi rolls 1.5 mm in from the sides and 3 mm from each end. */
const DK_MARGINS = sideAndEndMargins(1.5, 3);

function brother(
  code: string,
  name: string,
  kind: LabelStockKind,
  size: readonly [widthMm: Mm, lengthMm: Mm | null],
  marginsMm: PrintMargins = DK_MARGINS,
  extras: StockExtras = {},
): LabelStock {
  return {
    id: code.toLowerCase(),
    code,
    name,
    kind,
    widthMm: size[0],
    lengthMm: size[1],
    marginsMm,
    ...extras,
  };
}

/**
 * A DYMO driver page size and its ImageableArea (lower-left x and y, upper-right
 * x and y), both in points, exactly as the LabelWriter PPD lists them.
 */
function dymo(
  code: string,
  name: string,
  page: readonly [widthPt: number, heightPt: number],
  area: readonly [llx: number, lly: number, urx: number, ury: number],
  extras: StockExtras = {},
): LabelStock {
  const [widthPt, heightPt] = page;
  const [llx, lly, urx, ury] = area;
  return {
    id: `dymo-${code.split(' ')[0]}`,
    code,
    name,
    kind: 'die-cut',
    widthMm: point(widthPt),
    lengthMm: point(heightPt),
    marginsMm: {
      top: point(heightPt - ury),
      right: point(widthPt - urx),
      bottom: point(lly),
      left: point(llx),
    },
    ...extras,
  };
}

function thermal(
  size: string,
  name: string,
  widthMm: Mm,
  lengthMm: Mm,
  extras: StockExtras = {},
): LabelStock {
  return {
    id: `thermal-${size}`,
    code: '',
    name,
    kind: 'die-cut',
    widthMm,
    lengthMm,
    marginsMm: uniformMargins(1),
    ...extras,
  };
}

export const LABEL_STOCK_LINES: readonly LabelStockLine[] = [
  {
    id: 'brother-dk',
    name: 'Brother DK rolls',
    stock: [
      brother('DK-11204', 'Multi-purpose labels', 'die-cut', [17, 54]),
      brother('DK-11203', 'File folder labels', 'die-cut', [17, 87]),
      brother('DK-11209', 'Small address labels', 'die-cut', [62, 29]),
      brother('DK-11201', 'Standard address labels', 'die-cut', [29, 90]),
      brother('DK-11208', 'Large address labels', 'die-cut', [38, 90]),
      brother('DK-11221', 'Square labels', 'die-cut', [23, 23], uniformMargins(3)),
      brother('DK-11218', 'Round labels', 'round', [24, 24], uniformMargins(2)),
      brother('DK-11219', 'Small round labels', 'round', [12, 12], uniformMargins(2)),
      brother('DK-11234', 'Name badge labels', 'die-cut', [60, 86], DK_MARGINS, {
        upright: true,
      }),
      brother('DK-11202', 'Shipping labels', 'die-cut', [62, 100], DK_MARGINS, {
        upright: true,
      }),
      brother('DK-11240', 'Large multi-purpose labels', 'die-cut', [102, 51]),
      brother(
        'DK-11241',
        'Large shipping labels',
        'die-cut',
        [102, 152],
        sideAndEndMargins(1.5, 6),
        { upright: true },
      ),
      brother('DK-11247', 'Large shipping labels', 'die-cut', [103, 164], sideAndEndMargins(1, 5), {
        upright: true,
        note: 'Fits the QL-1100 and QL-1110NWB, but not the older QL-1050 or QL-1060N.',
      }),
      brother('DK-22214', 'Continuous paper tape', 'continuous', [12, null]),
      brother('DK-22210', 'Continuous paper tape', 'continuous', [29, null]),
      brother('DK-22225', 'Continuous paper tape', 'continuous', [38, null]),
      brother('DK-22223', 'Continuous paper tape', 'continuous', [50, null]),
      brother('DK-22205', 'Continuous paper tape', 'continuous', [62, null]),
      brother('DK-22251', 'Black and red continuous tape', 'continuous', [62, null], DK_MARGINS, {
        note: 'Needs a QL-800, QL-810W or QL-820NWB, which print its red as well as black.',
      }),
      brother('DK-22243', 'Wide continuous tape', 'continuous', [102, null]),
      brother(
        'DK-22246',
        'Wide continuous tape',
        'continuous',
        [103.6, null],
        sideAndEndMargins(1, 3),
      ),
    ],
  },
  {
    id: 'dymo-labelwriter',
    name: 'DYMO LabelWriter labels',
    stock: [
      dymo('30336 / 11352', 'Small multi-purpose labels', [72, 154], [4.08, 4.32, 69.12, 146.64]),
      dymo('30330 / 11355', 'Return address labels', [54, 144], [4.08, 4.32, 51.12, 127.68]),
      dymo('30332', 'Square labels', [72, 72], [4.08, 4.32, 69.12, 64.8]),
      dymo('30347', 'Book spine labels', [72, 108], [4.08, 4.32, 69.12, 91.68]),
      /**
       * A dumbbell that wraps a ring or a chain: two 18 × 10 mm pads joined by
       * a 5 mm strap, 54 mm across the roll and 11 mm along it. The LabelWriter
       * PPD hands it the same 54.33 × 22.58 mm page as the two-up 30299 — two
       * label pitches rather than the die — so this one is measured from the
       * label, not from the driver.
       */
      {
        id: 'dymo-11351',
        code: '11351',
        name: 'Jewellery labels',
        kind: 'die-cut',
        widthMm: 54,
        lengthMm: 11,
        marginsMm: sideAndEndMargins(1.2, 1.5),
        shapedDie: true,
        note: 'A dumbbell label: two 18 × 10 mm ends joined by a 5 mm strap that wraps the item. Keep text and codes on the ends — the strap between them is only 5 mm tall.',
      },
      dymo('30334 / 11354', 'Multi-purpose labels', [162, 90], [2.88, 4.32, 159.12, 85.68]),
      dymo('30252 / 99010', 'Address labels', [79, 252], [4.32, 4.32, 76.08, 235.44]),
      dymo('30321 / 99012', 'Large address labels', [102, 252], [4.32, 4.32, 98.4, 234.96]),
      dymo('30323 / 99014', 'Shipping labels', [154, 286], [4.32, 4.32, 150.24, 270.48], {
        upright: true,
      }),
      dymo('30256', 'Large shipping labels', [167, 288], [4.08, 4.32, 163.68, 271.2], {
        upright: true,
      }),
    ],
  },
  {
    id: 'thermal',
    name: 'Thermal label rolls',
    stock: [
      thermal('30x20mm', 'Price stickers', 30, 20),
      thermal('40x30mm', 'Price stickers', 40, 30),
      thermal('50x25mm', 'Barcode stickers', 50, 25),
      thermal('50x30mm', 'Product stickers', 50, 30),
      thermal('60x40mm', 'Product labels', 60, 40),
      thermal('100x150mm', 'Shipping labels', 100, 150, { upright: true }),
      thermal('1.5x1in', '1.5 × 1 in barcode labels', inch(1.5), inch(1)),
      thermal('2x1in', '2 × 1 in barcode labels', inch(2), inch(1)),
      thermal('2.25x1.25in', '2.25 × 1.25 in barcode labels', inch(2.25), inch(1.25)),
      thermal('3x2in', '3 × 2 in product labels', inch(3), inch(2)),
      thermal('4x2in', '4 × 2 in shelf labels', inch(4), inch(2)),
      thermal('4x3in', '4 × 3 in carton labels', inch(4), inch(3)),
      thermal('4x6in', '4 × 6 in shipping labels', inch(4), inch(6), {
        upright: true,
      }),
    ],
  },
];

export const LABEL_PRINTERS: readonly LabelPrinter[] = [
  {
    id: 'brother-ql',
    name: 'Brother QL',
    description:
      'QL-570, QL-700, QL-800, QL-810W, QL-820NWB and the other QL models for 62 mm DK rolls.',
    maxWidthMm: 62,
    lineIds: ['brother-dk'],
  },
  {
    id: 'brother-ql-wide',
    name: 'Brother QL wide',
    description:
      'QL-1050, QL-1060N, QL-1100 and QL-1110NWB, which take the 102 mm rolls as well as every 62 mm one.',
    maxWidthMm: 104,
    lineIds: ['brother-dk'],
  },
  {
    id: 'dymo-labelwriter',
    name: 'DYMO LabelWriter',
    description: 'LabelWriter 450, 450 Turbo, 550 and 550 Turbo.',
    maxWidthMm: 62,
    lineIds: ['dymo-labelwriter'],
  },
  {
    id: 'thermal-2in',
    name: '2-inch thermal printer',
    description: 'Zebra ZD410, ZD411 and other direct thermal printers for rolls up to 60 mm wide.',
    maxWidthMm: 60,
    lineIds: ['thermal'],
  },
  {
    id: 'thermal-3in',
    name: '3-inch thermal printer',
    description:
      'Xprinter XP-365B, Phomemo M220 and other barcode printers for rolls up to 80 mm wide.',
    maxWidthMm: 82,
    lineIds: ['thermal'],
  },
  {
    id: 'thermal-4in',
    name: '4-inch thermal printer',
    description:
      'Zebra GK420d and ZD421, TSC TE210, Rollo, MUNBYN and other 4-inch label printers.',
    maxWidthMm: 108,
    lineIds: ['thermal'],
  },
  {
    id: OTHER_PRINTER_ID,
    name: 'Other label printer',
    description:
      'Any roll printer with a desktop driver. Enter the label size printed on the roll.',
    maxWidthMm: 120,
    lineIds: [],
  },
];

const WIDTH_EPSILON_MM = 1e-6;

export function getLabelPrinter(id: string): LabelPrinter | null {
  return LABEL_PRINTERS.find((printer) => printer.id === id) ?? null;
}

export function stockForPrinter(printer: LabelPrinter): LabelStock[] {
  return LABEL_STOCK_LINES.filter((line) => printer.lineIds.includes(line.id)).flatMap((line) =>
    line.stock.filter((stock) => stock.widthMm <= printer.maxWidthMm + WIDTH_EPSILON_MM),
  );
}

export function findLabelStock(id: string): LabelStock | null {
  for (const line of LABEL_STOCK_LINES) {
    const stock = line.stock.find((entry) => entry.id === id);
    if (stock) return stock;
  }
  return null;
}

export function printersForStock(stock: LabelStock): LabelPrinter[] {
  return LABEL_PRINTERS.filter((printer) =>
    stockForPrinter(printer).some((entry) => entry.id === stock.id),
  );
}

/** The design size for a cut label: long side across, unless the stock is upright. */
export function stockDesignSize(stock: LabelStock): { widthMm: Mm; heightMm: Mm } | null {
  if (stock.lengthMm === null) return null;
  const long = Math.max(stock.widthMm, stock.lengthMm);
  const short = Math.min(stock.widthMm, stock.lengthMm);
  return stock.upright ? { widthMm: short, heightMm: long } : { widthMm: long, heightMm: short };
}

/** The roll's size as its box gives it: "62 × 29 mm", "Ø 24 mm" or "62 mm wide". */
export function formatStockSize(stock: LabelStock): string {
  if (stock.lengthMm === null) return `${formatMm(stock.widthMm)} mm wide`;
  if (stock.kind === 'round') return `Ø ${formatMm(stock.widthMm)} mm`;
  return `${formatMm(stock.widthMm)} × ${formatMm(stock.lengthMm)} mm`;
}

export function describeStock(stock: LabelStock): string {
  return [stock.code, stock.name, formatStockSize(stock)].filter((part) => part !== '').join(' · ');
}
