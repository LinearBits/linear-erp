import { buildProducts, type ColumnMapping, type ImportResult, type ParsedCsv } from './csvImport';
import type { CurrencyCode } from '../types';

/** Builds the products of a parsed file, reading its real number cells as the numbers they are. */
export function buildParsedProducts(
  parsed: ParsedCsv,
  mapping: ColumnMapping,
  currency: CurrencyCode,
  makeId: () => string,
  locale?: string,
): ImportResult {
  const { rows, rowNumbers, numeric } = parsed;
  return buildProducts(rows, mapping, currency, makeId, locale, rowNumbers, numeric);
}
