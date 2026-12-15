import type { BarcodeElement, Product, Symbology } from '../types';
import { encodeBarcode, isValidBarcode, type BarcodeResult } from './barcode';

export function codeSourceValue(
  source: 'barcode' | 'sku' | 'literal',
  literal: string | undefined,
  product: Product | null,
): string {
  if (source === 'literal') return literal ?? '';
  if (!product) return '';
  return (source === 'barcode' ? product.barcode : product.sku) ?? '';
}

/** The whole GTIN one digit shorter than each symbology's own, and the symbology that checks it. */
const SHORTER_GTIN: Partial<Record<Symbology, { length: number; checkedAs: Symbology }>> = {
  EAN13: { length: 12, checkedAs: 'UPC' },
  ITF14: { length: 13, checkedAs: 'EAN13' },
};

/**
 * Encodes what a barcode element prints. A product's code is a whole code: a
 * 12-digit one under EAN-13 whose own check digit holds is a UPC-A, written
 * with a leading zero (the very bars of the UPC-A symbol), and an EAN-13 sits
 * in an ITF-14 the same way. Read as data digits instead, either gained a
 * check digit of its own and scanned as another product. A typed literal keeps
 * the shorthand of entering the data digits alone.
 */
export function encodeElementBarcode(
  element: Pick<BarcodeElement, 'source' | 'symbology'>,
  value: string,
): BarcodeResult {
  const shorter = SHORTER_GTIN[element.symbology];
  const digits = value.replace(/[\s-]/g, '');
  if (
    element.source !== 'literal' &&
    shorter !== undefined &&
    digits.length === shorter.length &&
    isValidBarcode(digits, shorter.checkedAs)
  ) {
    return encodeBarcode(`0${digits}`, element.symbology);
  }
  return encodeBarcode(value, element.symbology);
}
