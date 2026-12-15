/**
 * Promo pack: one module per template at ./promo/<template-id>.ts exporting a
 * single LabelTemplate constant; shared artboard, type and geometry helpers
 * live in ./promo/kit.ts.
 */
import type { LabelTemplate } from './types.js';
import { PROMO_BROKEN_PRICES } from './promo/promo-broken-prices.js';
import { PROMO_DISCOUNT_LEADERBOARD } from './promo/promo-discount-leaderboard.js';
import { PROMO_DISCOUNT_MESSAGE } from './promo/promo-discount-message.js';
import { PROMO_DISCOUNT_SMILE } from './promo/promo-discount-smile.js';
import { PROMO_DISCOUNT_TOWER } from './promo/promo-discount-tower.js';
import { PROMO_GIANT_DISCOUNT } from './promo/promo-giant-discount.js';
import { PROMO_SLANTED_PERCENT } from './promo/promo-slanted-percent.js';
import { PROMO_SPICE_SPLIT } from './promo/promo-spice-split.js';
import { PROMO_STAR_EXPLOSION } from './promo/promo-star-explosion.js';
import { PROMO_WHOLESALE_GOLD } from './promo/promo-wholesale-gold.js';
import { SALE_BAND_BANNER } from './promo/sale-band-banner.js';

export const PROMO_TEMPLATES: readonly LabelTemplate[] = [
  PROMO_SLANTED_PERCENT,
  PROMO_DISCOUNT_MESSAGE,
  PROMO_BROKEN_PRICES,
  PROMO_WHOLESALE_GOLD,
  PROMO_GIANT_DISCOUNT,
  PROMO_DISCOUNT_SMILE,
  PROMO_DISCOUNT_LEADERBOARD,
  PROMO_DISCOUNT_TOWER,
  SALE_BAND_BANNER,
  PROMO_SPICE_SPLIT,
  PROMO_STAR_EXPLOSION,
];
