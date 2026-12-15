/**
 * PriceTag Studio's stock sizes (LABEL_SIZES in Linear Pad's
 * web/src/modules/sales/price-tags/catalog/sizes.ts) as id, size category,
 * width and height in millimetres, so the tests can lay every template out on
 * each stock its gallery offers. Copy any stock the app adds.
 */
const STOCK = [
  ['shelf-38x25', 'grocery', 38, 25],
  ['shelf-60x30', 'grocery', 60, 30],
  ['shelf-70x38', 'grocery', 70, 38],
  ['shelf-talker-100x75', 'grocery', 100, 75],
  ['shelf-strip-210x26', 'grocery', 210, 26],
  ['shelf-strip-210x39', 'grocery', 210, 39],
  ['price-cube-74x52', 'grocery', 74, 52],
  ['shelf-105x74', 'grocery', 105, 74],
  ['promo-burst-90x90', 'grocery', 90, 90],
  ['hangtag-50x90', 'clothing', 50, 90],
  ['hangtag-40x90', 'clothing', 40, 90],
  ['hangtag-70x70', 'clothing', 70, 70],
  ['hangtag-45x80', 'clothing', 45, 80],
  ['jewelry-45x10', 'clothing', 45, 10],
  ['size-sticker-30x20', 'clothing', 30, 20],
  ['care-label-40x60', 'clothing', 40, 60],
  ['sticker-63x38', 'sheet', 63.5, 38.1],
  ['sticker-63x34', 'sheet', 63.5, 33.9],
  ['sticker-99x38', 'sheet', 99.1, 38.1],
  ['sticker-99x68', 'sheet', 99.1, 67.7],
  ['sticker-38x21', 'sheet', 38.1, 21.2],
  ['sticker-66x25', 'sheet', 66.7, 25.4],
  ['sticker-45x25', 'sheet', 45.7, 25.4],
  ['sign-a6', 'sign', 105, 148],
  ['sign-a5', 'sign', 148, 210],
  ['sign-a4', 'sign', 210, 297],
  ['sign-3x4', 'sign', 210, 280],
  ['sign-a4-land', 'sign', 297, 210],
  ['sign-letter', 'sign', 215.9, 279.4],
  ['sign-a3', 'sign', 297, 420],
  ['social-1x1', 'social', 210, 210],
  ['social-4x5', 'social', 216, 270],
  ['story-9x16', 'social', 180, 320],
  ['banner-3x1', 'social', 300, 100],
  ['banner-5x2', 'social', 300, 120],
  ['leaderboard-5x1', 'social', 400, 80],
  ['skyscraper-1x5', 'social', 80, 400],
  ['roll-dk-11204', 'roll', 54, 17],
  ['roll-dk-11203', 'roll', 87, 17],
  ['roll-dk-11209', 'roll', 62, 29],
  ['roll-dk-11201', 'roll', 90, 29],
  ['roll-dk-11208', 'roll', 90, 38],
  ['roll-dk-11218', 'roll', 24, 24],
  ['roll-dk-11234', 'roll', 60, 86],
  ['roll-dk-11202', 'roll', 62, 100],
  ['roll-dk-11240', 'roll', 102, 51],
  ['roll-dk-11241', 'roll', 102, 152],
  ['roll-dk-11247', 'roll', 103, 164],
  ['roll-dymo-30336', 'roll', 54.33, 25.4],
  ['roll-dymo-30330', 'roll', 50.8, 19.05],
  ['roll-dymo-30332', 'roll', 25.4, 25.4],
  ['roll-dymo-30347', 'roll', 38.1, 25.4],
  ['roll-dymo-30334', 'roll', 57.15, 31.75],
  ['roll-dymo-30252', 'roll', 88.9, 27.87],
  ['roll-dymo-30321', 'roll', 88.9, 35.98],
  ['roll-dymo-30323', 'roll', 54.33, 100.89],
  ['roll-dymo-30256', 'roll', 58.91, 101.6],
  ['roll-thermal-30x20mm', 'roll', 30, 20],
  ['roll-thermal-40x30mm', 'roll', 40, 30],
  ['roll-thermal-50x25mm', 'roll', 50, 25],
  ['roll-thermal-50x30mm', 'roll', 50, 30],
  ['roll-thermal-60x40mm', 'roll', 60, 40],
  ['roll-thermal-100x150mm', 'roll', 100, 150],
  ['roll-thermal-1.5x1in', 'roll', 38.1, 25.4],
  ['roll-thermal-2x1in', 'roll', 50.8, 25.4],
  ['roll-thermal-2.25x1.25in', 'roll', 57.15, 31.75],
  ['roll-thermal-3x2in', 'roll', 76.2, 50.8],
  ['roll-thermal-4x2in', 'roll', 101.6, 50.8],
  ['roll-thermal-4x3in', 'roll', 101.6, 76.2],
  ['roll-thermal-4x6in', 'roll', 101.6, 152.4],
];

export const GALLERY_STOCK = STOCK.map(([id, category, widthMm, heightMm]) => ({
  id,
  category,
  widthMm,
  heightMm,
}));

/**
 * The stock the gallery offers a template on, as templateSizeOptions in
 * gallery/galleryState.ts picks it: its default stock, and every stock in a
 * size category it suits that is no smaller than its minimum.
 */
export function galleryStock(template) {
  const min = template.minSizeMm;
  return GALLERY_STOCK.filter(
    (size) =>
      size.id === template.defaultSizeId ||
      (template.suitedSizes.includes(size.category) &&
        (!min || (size.widthMm >= min.widthMm && size.heightMm >= min.heightMm))),
  );
}

/** A custom size raised to the template's minimum, as the gallery raises one. */
export function customSize(template, widthMm, heightMm) {
  const min = template.minSizeMm;
  return min
    ? { widthMm: Math.max(widthMm, min.widthMm), heightMm: Math.max(heightMm, min.heightMm) }
    : { widthMm, heightMm };
}
