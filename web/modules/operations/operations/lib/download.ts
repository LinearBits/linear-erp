import { downloadBlob } from '@/lib/utils/downloadBlob';
import { csvFileName, toCsv } from '@erp/kit/csv';
import type { ImportTarget } from './importCatalog';
import { templateRows } from './importPlan';

/** Saves `text` as a file named `name` through a temporary link. */
export function downloadText(name: string, text: string, type = 'text/csv;charset=utf-8'): void {
  downloadBlob(name, new Blob([text], { type }));
}

/** Saves a dated CSV named after `title` ("Customers template" → `customers-template-<date>.csv`). */
export function downloadCsv(
  title: string,
  header: readonly string[],
  rows: readonly (readonly (string | number | null | undefined)[])[],
): void {
  downloadText(csvFileName(title), toCsv(header, rows));
}

/** The import template for a target: its column labels over one example row. */
export function downloadImportTemplate(target: ImportTarget): void {
  const [header = [], ...rows] = templateRows(target.fields);
  downloadCsv(`${target.label} template`, header, rows);
}
