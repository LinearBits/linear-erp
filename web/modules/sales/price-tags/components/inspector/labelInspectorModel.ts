import type { LabelSize } from '../../lib/types';
import { getLabelSize, makeLabelSize } from '../../catalog/sizes';
import { readJson, STORAGE_PREFIX, writeJson } from '../../lib/storage';

export const CUSTOM_SIZE_CHOICE = 'custom';

export interface SizeChoice {
  /** The size picker's value: a catalog id, or "custom". */
  value: string;
  isCustom: boolean;
  name: string;
}

/**
 * How the size picker reads a design's size. A stock id the catalog no longer
 * has (an old project or saved template) reads as the custom size it is.
 */
export function sizeChoice(size: LabelSize): SizeChoice {
  const stock = getLabelSize(size.sizeId);
  return stock
    ? { value: stock.id, isCustom: false, name: stock.name }
    : { value: CUSTOM_SIZE_CHOICE, isCustom: true, name: 'Custom size' };
}

/** The size a "Duplicate at size" pick makes: a stock size, or today's W × H as custom. */
export function duplicateSize(choice: string, current: LabelSize): LabelSize {
  return choice === CUSTOM_SIZE_CHOICE
    ? makeLabelSize(null, current.widthMm, current.heightMm)
    : makeLabelSize(choice);
}

export const REFIT_ON_RESIZE_KEY = `${STORAGE_PREFIX}.refit-on-resize:v1`;

/** "Scale contents to fit" stays on until someone turns it off. */
export function readRefitOnResize(): boolean {
  return readJson(REFIT_ON_RESIZE_KEY, (raw) => raw !== false);
}

export function writeRefitOnResize(refit: boolean): void {
  writeJson(REFIT_ON_RESIZE_KEY, refit);
}
