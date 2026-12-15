import type { LabelTemplate, TemplateSizeContext } from './types.js';

/**
 * Width and height of the catalog stock every template previews at, keyed by
 * the size id its `defaultSizeId` names. The stock catalog itself belongs to
 * PriceTag Studio (Linear Pad), whose tests check this table against it.
 */
export const STOCK_SIZES: Readonly<Record<string, TemplateSizeContext>> = {
  'banner-3x1': { widthMm: 300, heightMm: 100 },
  'banner-5x2': { widthMm: 300, heightMm: 120 },
  'hangtag-40x90': { widthMm: 40, heightMm: 90 },
  'hangtag-50x90': { widthMm: 50, heightMm: 90 },
  'hangtag-70x70': { widthMm: 70, heightMm: 70 },
  'jewelry-45x10': { widthMm: 45, heightMm: 10 },
  'leaderboard-5x1': { widthMm: 400, heightMm: 80 },
  'price-cube-74x52': { widthMm: 74, heightMm: 52 },
  'promo-burst-90x90': { widthMm: 90, heightMm: 90 },
  'roll-dk-11201': { widthMm: 90, heightMm: 29 },
  'roll-dk-11202': { widthMm: 62, heightMm: 100 },
  'roll-dk-11203': { widthMm: 87, heightMm: 17 },
  'roll-dk-11204': { widthMm: 54, heightMm: 17 },
  'roll-dk-11208': { widthMm: 90, heightMm: 38 },
  'roll-dk-11209': { widthMm: 62, heightMm: 29 },
  'roll-dk-11218': { widthMm: 24, heightMm: 24 },
  'roll-dk-11234': { widthMm: 60, heightMm: 86 },
  'roll-dk-11240': { widthMm: 102, heightMm: 51 },
  'roll-dk-11241': { widthMm: 102, heightMm: 152 },
  'roll-dk-11247': { widthMm: 103, heightMm: 164 },
  'roll-thermal-1.5x1in': { widthMm: 38.1, heightMm: 25.4 },
  'roll-thermal-100x150mm': { widthMm: 100, heightMm: 150 },
  'roll-thermal-2.25x1.25in': { widthMm: 57.15, heightMm: 31.75 },
  'roll-thermal-2x1in': { widthMm: 50.8, heightMm: 25.4 },
  'roll-thermal-30x20mm': { widthMm: 30, heightMm: 20 },
  'roll-thermal-3x2in': { widthMm: 76.2, heightMm: 50.8 },
  'roll-thermal-40x30mm': { widthMm: 40, heightMm: 30 },
  'roll-thermal-4x2in': { widthMm: 101.6, heightMm: 50.8 },
  'roll-thermal-4x3in': { widthMm: 101.6, heightMm: 76.2 },
  'roll-thermal-4x6in': { widthMm: 101.6, heightMm: 152.4 },
  'roll-thermal-50x25mm': { widthMm: 50, heightMm: 25 },
  'roll-thermal-50x30mm': { widthMm: 50, heightMm: 30 },
  'roll-thermal-60x40mm': { widthMm: 60, heightMm: 40 },
  'shelf-60x30': { widthMm: 60, heightMm: 30 },
  'shelf-70x38': { widthMm: 70, heightMm: 38 },
  'shelf-strip-210x26': { widthMm: 210, heightMm: 26 },
  'shelf-talker-100x75': { widthMm: 100, heightMm: 75 },
  'sign-3x4': { widthMm: 210, heightMm: 280 },
  'sign-a3': { widthMm: 297, heightMm: 420 },
  'sign-a4': { widthMm: 210, heightMm: 297 },
  'sign-a4-land': { widthMm: 297, heightMm: 210 },
  'sign-a5': { widthMm: 148, heightMm: 210 },
  'sign-a6': { widthMm: 105, heightMm: 148 },
  'skyscraper-1x5': { widthMm: 80, heightMm: 400 },
  'social-1x1': { widthMm: 210, heightMm: 210 },
  'social-4x5': { widthMm: 216, heightMm: 270 },
  'story-9x16': { widthMm: 180, heightMm: 320 },
};

/** The size a template opens at: its default stock. */
export function defaultSize(
  template: Pick<LabelTemplate, 'id' | 'defaultSizeId'>,
): TemplateSizeContext {
  const size = STOCK_SIZES[template.defaultSizeId];
  if (!size) throw new Error(`${template.id} names unknown stock ${template.defaultSizeId}`);
  return size;
}
