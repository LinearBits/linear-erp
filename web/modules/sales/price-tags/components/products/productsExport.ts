import { FileJsonIcon, FileSpreadsheetIcon, FileTextIcon, type LucideIcon } from 'lucide-react';
import { orderedProducts, useProjectStore } from '../../store/projectStore';
import type { CurrencyCode, Product } from '../../lib/types';
import { productsToCsv } from '../../lib/csvImport';
import { downloadBlob, downloadText, slugify, timestampSuffix } from '../../lib/download';
import { productsToJson } from '../../lib/productsJson';
import { productsToXlsx, XLSX_MIME } from '../../lib/xlsxExport';

export type ProductsExportFormat = 'csv' | 'xlsx' | 'json';

export const PRODUCTS_EXPORT_FORMATS: ReadonlyArray<{
  id: ProductsExportFormat;
  label: string;
  detail: string;
  icon: LucideIcon;
}> = [
  {
    id: 'csv',
    label: 'CSV',
    detail: 'Opens anywhere · one row per product',
    icon: FileTextIcon,
  },
  {
    id: 'xlsx',
    label: 'Excel workbook',
    detail: 'Prices as numbers, codes kept as text',
    icon: FileSpreadsheetIcon,
  },
  {
    id: 'json',
    label: 'JSON',
    detail: 'For scripts and other systems',
    icon: FileJsonIcon,
  },
];

const EXTENSIONS: Record<ProductsExportFormat, string> = {
  csv: 'csv',
  xlsx: 'xlsx',
  json: 'json',
};

export function productsFileName(
  projectName: string,
  format: ProductsExportFormat,
  stamp: string = timestampSuffix(),
): string {
  return `${slugify(projectName, 'pricetag')}-products-${stamp}.${EXTENSIONS[format]}`;
}

/** Excel opens an Arabic project's sheet right to left, as Excel itself would. */
export function isArabicLocale(locale: string): boolean {
  return /^ar([-_]|$)/i.test(locale.trim());
}

export interface ProductsExportSource {
  products: readonly Product[];
  currency: CurrencyCode;
  locale: string;
  projectName: string;
}

/**
 * The CSV text, byte order mark and all: without one Excel reads the file in
 * the Windows code page and garbles Arabic names.
 */
export function productsCsvText(source: ProductsExportSource): string {
  return `\uFEFF${productsToCsv([...source.products], source.currency)}`;
}

/** Saves every product, in list order, in the chosen format. */
export async function downloadProductsFile(
  source: ProductsExportSource,
  format: ProductsExportFormat,
): Promise<void> {
  const name = productsFileName(source.projectName, format);
  if (format === 'csv') {
    downloadText(productsCsvText(source), name, 'text/csv');
    return;
  }
  if (format === 'json') {
    downloadText(productsToJson(source.products, source.currency), name, 'application/json');
    return;
  }
  const bytes = await productsToXlsx(source.products, source.currency, {
    rightToLeft: isArabicLocale(source.locale),
    sheetName: 'Products',
  });
  downloadBlob(new Blob([bytes as BlobPart], { type: XLSX_MIME }), name);
}

/**
 * Downloads every product, in list order, as a CSV named after the project.
 * The file starts with a byte order mark: without one, Excel reads it in the
 * Windows code page and garbles Arabic names.
 */
export function downloadProductsCsv(): void {
  const { products, productOrder, settings, meta } = useProjectStore.getState();
  void downloadProductsFile(
    {
      products: orderedProducts({ products, productOrder }),
      currency: settings.currency,
      locale: settings.locale,
      projectName: meta.name,
    },
    'csv',
  );
}
