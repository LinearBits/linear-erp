import type { CurrencyCode, Product } from '../types';
import { PRODUCT_FIELDS } from './csvImport';
import { productCellText } from './xlsxExport';
import { CURRENCIES } from './pricing';

/**
 * Amounts are written as decimal strings with exactly the currency's places —
 * "1250.500" for a dinar — so a three-decimal price survives a round trip
 * through any locale, and no reader turns it into a binary float first.
 */
export function productsToJson(products: readonly Product[], currency: CurrencyCode): string {
  const minorUnits = CURRENCIES[currency].minorUnits;
  const rows = products.map((product) => {
    const row: Record<string, string> = {};
    for (const field of PRODUCT_FIELDS) {
      const text = productCellText(product, field.id, minorUnits);
      if (text !== '') row[field.id] = text;
    }
    return row;
  });
  return `${JSON.stringify(
    {
      app: 'pricetag-studio',
      kind: 'products',
      version: 1,
      currency,
      products: rows,
    },
    null,
    2,
  )}\n`;
}
