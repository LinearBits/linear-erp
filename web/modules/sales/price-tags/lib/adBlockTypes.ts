import type { LabelBackground, LabelElement, Mm } from '../types';
import type { BrandPalette } from './brandKit';

export type AdBlockKind =
  | 'headline'
  | 'price-lockup'
  | 'discount-badge'
  | 'cta-ribbon'
  | 'fine-print';

/** Wording of blocks and badges: English, Arabic, or Arabic over English. */
export type BlockLanguage = 'en' | 'ar' | 'bilingual';

export const AD_BLOCK_MIME = 'application/x-pricetag-ad-block';

export interface AdBlockDefinition {
  id: AdBlockKind;
  name: string;
  description: string;
}

export const AD_BLOCKS: readonly AdBlockDefinition[] = [
  {
    id: 'headline',
    name: 'Campaign headline',
    description: 'Bold, editable promotion copy',
  },
  {
    id: 'price-lockup',
    name: 'Price lockup',
    description: 'Was price, new price and colour panel',
  },
  {
    id: 'discount-badge',
    name: 'Discount badge',
    description: 'Ready-made percentage starburst',
  },
  {
    id: 'cta-ribbon',
    name: 'Call to action',
    description: 'A polished shop-now ribbon',
  },
  {
    id: 'fine-print',
    name: 'Offer details',
    description: 'Small-print terms and end date',
  },
];

export interface BlockContext {
  widthMm: Mm;
  heightMm: Mm;
  at?: { xMm: Mm; yMm: Mm } | undefined;
  /**
   * What the label already carries. Without a drop point the block looks for
   * the clearest spot among these instead of burying them at the centre.
   */
  existing?: readonly LabelElement[] | undefined;
  /** Wording of the blocks that carry copy; English when unset. */
  language?: BlockLanguage | undefined;
  /** Project brand kit; only a customised kit recolours the block. */
  brandColors?: BrandPalette | undefined;
  /** The design's own backdrop, which copy landing on bare paper reads on. */
  background?: LabelBackground | undefined;
  /** Whether empty photo slots show the bound product's photo. */
  productPhoto?: boolean | undefined;
}

export function isAdBlockKind(value: string): value is AdBlockKind {
  return AD_BLOCKS.some((block) => block.id === value);
}
