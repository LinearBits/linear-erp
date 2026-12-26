import type { Mm, SizeCategory, SizeDef } from '../lib/types';
import { formatMm } from '../lib/units';
import { LABEL_STOCK_LINES, printersForStock, stockDesignSize } from './labelPrinters';

const PRINT_SIZES = [
  {
    id: 'shelf-38x25',
    name: 'Shelf label 38 x 25 mm',
    category: 'grocery',
    widthMm: 38,
    heightMm: 25,
    description: 'Small ticket for jars, tins and packets. Fits narrow supermarket shelf rails.',
  },
  {
    id: 'shelf-60x30',
    name: 'Shelf label 60 x 30 mm',
    category: 'grocery',
    widthMm: 60,
    heightMm: 30,
    description: 'The everyday price ticket. Fits standard supermarket shelf rails.',
  },
  {
    id: 'shelf-70x38',
    name: 'Shelf label 70 x 38 mm',
    category: 'grocery',
    widthMm: 70,
    heightMm: 38,
    description: 'Roomier rail ticket with space for a product name, a price and a barcode.',
  },
  {
    id: 'shelf-talker-100x75',
    name: 'Shelf talker 100 x 75 mm',
    category: 'grocery',
    widthMm: 100,
    heightMm: 75,
    description: 'Card that sticks out from the shelf so shoppers notice the offer from the aisle.',
  },
  {
    id: 'shelf-strip-210x26',
    name: 'Shelf strip 210 x 26 mm',
    category: 'grocery',
    widthMm: 210,
    heightMm: 26,
    description: 'Long thin strip that runs across a whole shelf edge. Good for multi-buy deals.',
  },
  {
    id: 'shelf-strip-210x39',
    name: 'Shelf strip 210 x 39 mm',
    category: 'grocery',
    widthMm: 210,
    heightMm: 39,
    description: 'Taller shelf-edge strip with room for a big price and a short message.',
  },
  {
    id: 'price-cube-74x52',
    name: 'Price cube 74 x 52 mm',
    category: 'grocery',
    widthMm: 74,
    heightMm: 52,
    description: 'Chunky card for produce crates and market stalls. Stands up in a clip holder.',
  },
  {
    id: 'shelf-105x74',
    name: 'Offer card 105 x 74 mm',
    category: 'grocery',
    widthMm: 105,
    heightMm: 74,
    description: 'Postcard-size offer card for freezer tops, counters and stacked pallets.',
  },
  {
    id: 'promo-burst-90x90',
    name: 'Promo burst 90 x 90 mm',
    category: 'grocery',
    widthMm: 90,
    heightMm: 90,
    description: 'Square flash for a discount star or a sale burst. Cuts out neatly by hand.',
  },
  {
    id: 'hangtag-50x90',
    name: 'Hang tag 50 x 90 mm',
    category: 'clothing',
    widthMm: 50,
    heightMm: 90,
    description: 'Classic garment tag. Punch the hole at the top and loop it through the string.',
    punchHole: { diameterMm: 5, offsetMm: 7, align: 'center' },
  },
  {
    id: 'hangtag-40x90',
    name: 'Hang tag 40 x 90 mm',
    category: 'clothing',
    widthMm: 40,
    heightMm: 90,
    description: 'Slim garment tag for shirts and knitwear. Hangs neatly from the button loop.',
    punchHole: { diameterMm: 5, offsetMm: 7, align: 'center' },
  },
  {
    id: 'hangtag-70x70',
    name: 'Hang tag 70 x 70 mm',
    category: 'clothing',
    widthMm: 70,
    heightMm: 70,
    description: 'Square tag with room for a logo above the price. Good for bags and shoes.',
    punchHole: { diameterMm: 5, offsetMm: 7, align: 'center' },
  },
  {
    id: 'hangtag-45x80',
    name: 'Hang tag 45 x 80 mm',
    category: 'clothing',
    widthMm: 45,
    heightMm: 80,
    description: 'Everyday clothing tag with a size run down one side and the price below.',
    punchHole: { diameterMm: 5, offsetMm: 7, align: 'center' },
  },
  {
    id: 'jewelry-45x10',
    name: 'Jewellery tag 45 x 10 mm',
    category: 'clothing',
    widthMm: 45,
    heightMm: 10,
    description: 'Narrow butterfly tag that folds around a ring or chain. Price on both halves.',
    foldLine: true,
  },
  {
    id: 'size-sticker-30x20',
    name: 'Size sticker 30 x 20 mm',
    category: 'clothing',
    widthMm: 30,
    heightMm: 20,
    description: 'Small sticker for the size letter on a folded garment or a poly bag.',
  },
  {
    id: 'care-label-40x60',
    name: 'Care label 40 x 60 mm',
    category: 'clothing',
    widthMm: 40,
    heightMm: 60,
    description: 'Tall tag for wash symbols, fabric details and country of origin.',
  },
  {
    id: 'sticker-63x38',
    name: 'Sticker 63.5 x 38.1 mm (21 per A4)',
    category: 'sheet',
    widthMm: 63.5,
    heightMm: 38.1,
    description: 'Fits the most common A4 label sheet, 21 stickers per page.',
    sheetPresetId: 'a4-3x7-63x38',
  },
  {
    id: 'sticker-63x34',
    name: 'Sticker 63.5 x 33.9 mm (24 per A4)',
    category: 'sheet',
    widthMm: 63.5,
    heightMm: 33.9,
    description: 'Fits the 24-per-page A4 label sheet. Handy for a big batch of small tickets.',
    sheetPresetId: 'a4-3x8-63x33',
  },
  {
    id: 'sticker-99x38',
    name: 'Sticker 99.1 x 38.1 mm (14 per A4)',
    category: 'sheet',
    widthMm: 99.1,
    heightMm: 38.1,
    description: 'Fits the wide 14-per-page A4 sheet. Room for a long name next to the price.',
    sheetPresetId: 'a4-2x7-99x38',
  },
  {
    id: 'sticker-99x68',
    name: 'Sticker 99.1 x 67.7 mm (8 per A4)',
    category: 'sheet',
    widthMm: 99.1,
    heightMm: 67.7,
    description: 'Fits the 8-per-page A4 sheet. Big enough for a headline offer.',
    sheetPresetId: 'a4-2x4-99x67',
  },
  {
    id: 'sticker-38x21',
    name: 'Sticker 38.1 x 21.2 mm (65 per A4)',
    category: 'sheet',
    widthMm: 38.1,
    heightMm: 21.2,
    description: 'Fits the 65-per-page A4 sheet. The cheapest way to price a lot of stock.',
    sheetPresetId: 'a4-5x13-38x21',
  },
  {
    id: 'sticker-66x25',
    name: 'Sticker 66.7 x 25.4 mm (30 per Letter)',
    category: 'sheet',
    widthMm: 66.7,
    heightMm: 25.4,
    description: 'Fits the 30-per-page US Letter sheet sold in North America.',
    sheetPresetId: 'letter-3x10-66x25',
  },
  {
    id: 'sticker-45x25',
    name: 'Sticker 45.7 x 25.4 mm (40 per A4)',
    category: 'sheet',
    widthMm: 45.7,
    heightMm: 25.4,
    description: 'Fits the 40-per-page A4 sheet. A tidy size for shelf and basket stickers.',
    sheetPresetId: 'a4-4x10-45x25',
  },
  {
    id: 'sign-a6',
    name: 'Sign A6 (105 x 148 mm)',
    category: 'sign',
    widthMm: 105,
    heightMm: 148,
    description: 'Postcard-size sign for counters and small displays. Four fit on one A4 page.',
  },
  {
    id: 'sign-a5',
    name: 'Sign A5 (148 x 210 mm)',
    category: 'sign',
    widthMm: 148,
    heightMm: 210,
    description: 'Half-page sign for end caps and stacked offers. Reads from a few metres away.',
  },
  {
    id: 'sign-a4',
    name: 'Sign A4 (210 x 297 mm)',
    category: 'sign',
    widthMm: 210,
    heightMm: 297,
    description: 'Full-page upright poster for aisles, windows and fridge doors.',
  },
  {
    id: 'sign-3x4',
    name: 'Poster 3:4 (210 x 280 mm)',
    category: 'sign',
    widthMm: 210,
    heightMm: 280,
    description: 'Social-post proportions (1200 x 1600 px) that still print on A4 paper.',
  },
  {
    id: 'sign-a4-land',
    name: 'Sign A4 landscape (297 x 210 mm)',
    category: 'sign',
    widthMm: 297,
    heightMm: 210,
    description: 'Full page turned sideways. Suits wide shelves and long product names.',
  },
  {
    id: 'sign-letter',
    name: 'Sign Letter (215.9 x 279.4 mm)',
    category: 'sign',
    widthMm: 215.9,
    heightMm: 279.4,
    description: 'US Letter poster for shops printing on North American paper.',
  },
  {
    id: 'sign-a3',
    name: 'Sign A3 (297 x 420 mm)',
    category: 'sign',
    widthMm: 297,
    heightMm: 420,
    description: 'Big window poster for a sale. Print at a copy shop and tape it up.',
  },
  {
    id: 'social-1x1',
    name: 'Social post 1:1',
    category: 'social',
    widthMm: 210,
    heightMm: 210,
    description:
      'Square feed post for Instagram, Facebook and WhatsApp, the shape of a 1080 x 1080 px image.',
  },
  {
    id: 'social-4x5',
    name: 'Social post 4:5',
    category: 'social',
    widthMm: 216,
    heightMm: 270,
    description:
      'Portrait feed post that fills more of a phone screen, the shape of a 1080 x 1350 px image.',
  },
  {
    id: 'story-9x16',
    name: 'Story 9:16',
    category: 'social',
    widthMm: 180,
    heightMm: 320,
    description:
      'Full-screen vertical story, reel cover or WhatsApp status, the shape of a 1080 x 1920 px image.',
  },
  {
    id: 'banner-3x1',
    name: 'Web banner 3:1',
    category: 'social',
    widthMm: 300,
    heightMm: 100,
    description: 'Wide hero strip for a shop website, an online store header or a Facebook cover.',
  },
  {
    id: 'banner-5x2',
    name: 'Banner 5:2',
    category: 'social',
    widthMm: 300,
    heightMm: 120,
    description: 'Wide promo banner for marketplace store pages, email headers and app carousels.',
  },
  {
    id: 'leaderboard-5x1',
    name: 'Leaderboard 5:1',
    category: 'social',
    widthMm: 400,
    heightMm: 80,
    description:
      'Long thin ad strip that runs across the top of a web page or a delivery-app promo slot.',
  },
  {
    id: 'skyscraper-1x5',
    name: 'Skyscraper 1:5',
    category: 'social',
    widthMm: 80,
    heightMm: 400,
    description: 'Tall narrow ad for a website sidebar, or a strip for a shop door or pillar.',
  },
] as const satisfies readonly SizeDef[];

function joinNames(names: readonly string[]): string {
  return names.length < 2
    ? (names[0] ?? '')
    : `${names.slice(0, -1).join(', ')} and ${names[names.length - 1]}`;
}

const MIN_ROLL_DESIGN_MM = 24;

/** Every cut label on a printer roll, so a design can match its roll exactly. */
const ROLL_SIZES: SizeDef[] = LABEL_STOCK_LINES.flatMap((line) =>
  line.stock.flatMap((stock) => {
    const size = stockDesignSize(stock);
    if (!size || stock.shapedDie || Math.max(size.widthMm, size.heightMm) < MIN_ROLL_DESIGN_MM)
      return [];
    // Every thermal printer is already named "… printer".
    const printers = joinNames(
      printersForStock(stock).map((printer) => printer.name.replace(/ printer$/, '')),
    );
    return [
      {
        id: `roll-${stock.id}`,
        name: [stock.code, stock.name, `${formatMm(size.widthMm)} × ${formatMm(size.heightMm)} mm`]
          .filter((part) => part !== '')
          .join(' · '),
        category: 'roll',
        group: line.name,
        widthMm: size.widthMm,
        heightMm: size.heightMm,
        description: `Die-cut labels for ${printers} printers. Print them from Export with “Label printer”, one label per page.`,
        labelStockId: stock.id,
      },
    ];
  }),
);

export const LABEL_SIZES: readonly SizeDef[] = [...PRINT_SIZES, ...ROLL_SIZES];

export const DEFAULT_SIZE_ID = 'shelf-60x30';

export const CUSTOM_SIZE_LIMITS = { minMm: 10, maxMm: 450 };

export const SIZE_CATEGORIES: ReadonlyArray<{
  id: SizeCategory;
  name: string;
  description: string;
}> = [
  {
    id: 'grocery',
    name: 'Grocery',
    description: 'Shelf tickets, strips and offer cards for food shops and supermarkets.',
  },
  {
    id: 'clothing',
    name: 'Clothing',
    description: 'Hang tags, size stickers and care labels for garments and accessories.',
  },
  {
    id: 'sheet',
    name: 'Sticker sheets',
    description: 'Sizes that line up with off-the-shelf A4 and Letter label sheets.',
  },
  {
    id: 'roll',
    name: 'Label printers',
    description: 'Die-cut rolls for Brother QL, DYMO LabelWriter and thermal label printers.',
  },
  {
    id: 'sign',
    name: 'Signs',
    description: 'Full-page posters and counter signs printed on plain paper.',
  },
  {
    id: 'social',
    name: 'Social & web',
    description: 'Feed posts, stories and web banners in the proportions of their pixel slots.',
  },
  {
    id: 'custom',
    name: 'Custom',
    description: 'Any size you type in, from 10 mm up to 450 mm on each side.',
  },
];

export function getLabelSize(id: string | null): SizeDef | null {
  if (!id) return null;
  return LABEL_SIZES.find((size) => size.id === id) ?? null;
}

export function sizesByCategory(category: SizeCategory): SizeDef[] {
  return LABEL_SIZES.filter((size) => size.category === category);
}

export interface SizeGroup {
  id: string;
  name: string;
  sizes: SizeDef[];
}

/** Picker sections in category order, split where a category has sub-groups. */
export function groupSizes(sizes: readonly SizeDef[]): SizeGroup[] {
  return SIZE_CATEGORIES.flatMap((category) => {
    const groups = new Map<string, SizeGroup>();
    for (const size of sizes) {
      if (size.category !== category.id) continue;
      const key = size.group ?? '';
      const group: SizeGroup = groups.get(key) ?? {
        id: key ? `${category.id}:${key}` : category.id,
        name: key ? `${category.name} · ${key}` : category.name,
        sizes: [],
      };
      group.sizes.push(size);
      groups.set(key, group);
    }
    return [...groups.values()];
  });
}

function clampMm(value: Mm, fallback: Mm): Mm {
  if (!Number.isFinite(value)) return fallback;
  return Math.min(CUSTOM_SIZE_LIMITS.maxMm, Math.max(CUSTOM_SIZE_LIMITS.minMm, value));
}

export function makeLabelSize(
  sizeId: string | null,
  widthMm?: Mm,
  heightMm?: Mm,
): { widthMm: Mm; heightMm: Mm; sizeId: string | null } {
  const def = getLabelSize(sizeId);
  if (def) {
    return { widthMm: def.widthMm, heightMm: def.heightMm, sizeId: def.id };
  }
  const fallback = getLabelSize(DEFAULT_SIZE_ID);
  const fallbackWidth = fallback ? fallback.widthMm : 60;
  const fallbackHeight = fallback ? fallback.heightMm : 30;
  return {
    widthMm: clampMm(widthMm ?? fallbackWidth, fallbackWidth),
    heightMm: clampMm(heightMm ?? fallbackHeight, fallbackHeight),
    sizeId: null,
  };
}
