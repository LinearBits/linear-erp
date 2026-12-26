import type { Product } from '../../lib/types';
import { matchPhotosToProducts, type PhotoMatchMethod } from '../../lib/photoMatch';
import { photoFileProblem } from '../design/designPanelModel';
import { formatBytes, plural } from './importFlow';

export type PhotoRowMethod = PhotoMatchMethod | 'manual';

export interface PhotoFileLike {
  name: string;
  type: string;
  size: number;
  lastModified?: number | undefined;
}

export interface PhotoRow {
  /** Position of the file in the dialog's file list; stable for the row's life. */
  fileIndex: number;
  fileName: string;
  /** Why the file can't be imported at all, e.g. it isn't a PNG, JPG or WebP. */
  problem: string | null;
  productId: string | null;
  method: PhotoRowMethod | null;
  autoProductId: string | null;
  autoMethod: PhotoMatchMethod | null;
  note: string | null;
}

export const PHOTO_METHOD_LABELS: Readonly<Record<PhotoRowMethod, string>> = {
  barcode: 'Barcode',
  sku: 'SKU',
  name: 'Name',
  manual: 'Chosen',
};

const METHOD_WORDS: Readonly<Record<PhotoMatchMethod, string>> = {
  barcode: 'barcode',
  sku: 'SKU',
  name: 'name',
};

function productTitle(product: Product | undefined): string {
  return `“${product?.name || 'Untitled product'}”`;
}

function fileIdentity(file: PhotoFileLike): string {
  return JSON.stringify([file.name, file.size, file.lastModified ?? 0]);
}

/** Drops files already in the list (same name, size and date) and repeats. */
export function newPhotoFiles<T extends PhotoFileLike>(
  existing: readonly T[],
  added: readonly T[],
): T[] {
  const seen = new Set(existing.map(fileIdentity));
  return added.filter((file) => {
    const identity = fileIdentity(file);
    if (seen.has(identity)) return false;
    seen.add(identity);
    return true;
  });
}

/**
 * Appends one row per file, matching the usable ones against the products.
 * Products already chosen by an existing row stay with that row. The new rows
 * come matched first, then unmatched, then unusable, each in file order.
 */
export function appendPhotoRows(
  rows: readonly PhotoRow[],
  files: readonly PhotoFileLike[],
  products: readonly Product[],
): PhotoRow[] {
  const offset = rows.length;
  const byId = new Map(products.map((product) => [product.id, product]));
  const claimedBy = new Map<string, string>();
  for (const row of rows) {
    if (row.productId !== null) claimedBy.set(row.productId, row.fileName);
  }

  const checked = files.map((file, index) => ({
    file,
    fileIndex: offset + index,
    problem: photoFileProblem(file),
  }));
  const usable = checked.filter((entry) => entry.problem === null);
  const result = matchPhotosToProducts(
    usable.map((entry) => entry.file),
    products,
    { claimed: new Set(claimedBy.keys()) },
  );

  const notes = new Map<number, string>();
  for (const warning of result.warnings) {
    if (warning.kind === 'duplicate') {
      const keptName =
        warning.keptFileIndex === null
          ? claimedBy.get(warning.productId)
          : usable[warning.keptFileIndex]?.file.name;
      notes.set(
        warning.fileIndex,
        `Also fits ${productTitle(byId.get(warning.productId))} by ${METHOD_WORDS[warning.method]}, which stays with ${keptName ?? 'an earlier photo'}.`,
      );
    } else if (!notes.has(warning.fileIndex)) {
      notes.set(
        warning.fileIndex,
        `This ${METHOD_WORDS[warning.method]} fits ${plural(warning.productIds.length, 'product')}; the first is picked, so check it.`,
      );
    }
  }

  const matched: PhotoRow[] = [];
  const unmatched: PhotoRow[] = [];
  const unusable: PhotoRow[] = [];
  let usableIndex = 0;
  for (const entry of checked) {
    const base = {
      fileIndex: entry.fileIndex,
      fileName: entry.file.name,
      problem: entry.problem,
    };
    if (entry.problem !== null) {
      unusable.push({
        ...base,
        productId: null,
        method: null,
        autoProductId: null,
        autoMethod: null,
        note: null,
      });
      continue;
    }
    const match = result.matches[usableIndex];
    const note = notes.get(usableIndex) ?? null;
    usableIndex += 1;
    const row: PhotoRow = {
      ...base,
      productId: match!.productId,
      method: match!.method,
      autoProductId: match!.productId,
      autoMethod: match!.method,
      note,
    };
    (match!.productId === null ? unmatched : matched).push(row);
  }
  return [...rows, ...matched, ...unmatched, ...unusable];
}

/** Points a row at a product, or at none. A product lives on one row only, so
 * choosing one another row holds moves it. */
export function assignPhotoRow(
  rows: readonly PhotoRow[],
  fileIndex: number,
  productId: string | null,
): PhotoRow[] {
  const target = rows.find((row) => row.fileIndex === fileIndex);
  if (!target || target.problem !== null || target.productId === productId) {
    return [...rows];
  }
  return rows.map((row) => {
    if (row.fileIndex === fileIndex) {
      const method =
        productId === null ? null : productId === row.autoProductId ? row.autoMethod : 'manual';
      return { ...row, productId, method, note: null };
    }
    if (productId !== null && row.productId === productId) {
      return {
        ...row,
        productId: null,
        method: null,
        note: `Its product moved to ${target.fileName}.`,
      };
    }
    return row;
  });
}

export function importablePhotoRows(
  rows: readonly PhotoRow[],
  products: Readonly<Record<string, Product>>,
): Array<PhotoRow & { productId: string }> {
  return rows.filter(
    (row): row is PhotoRow & { productId: string } =>
      row.problem === null && row.productId !== null && Object.hasOwn(products, row.productId),
  );
}

export interface PhotoRowsSummary {
  toImport: number;
  unmatched: string[];
  unusable: number;
  replacing: number;
}

export function summarizePhotoRows(
  rows: readonly PhotoRow[],
  products: Readonly<Record<string, Product>>,
): PhotoRowsSummary {
  const importable = importablePhotoRows(rows, products);
  return {
    toImport: importable.length,
    unmatched: rows
      .filter(
        (row) =>
          row.problem === null &&
          (row.productId === null || !Object.hasOwn(products, row.productId)),
      )
      .map((row) => row.fileName),
    unusable: rows.filter((row) => row.problem !== null).length,
    replacing: importable.filter((row) => Boolean(products[row.productId]!.imageSrc)).length,
  };
}

export function productOptionLabel(product: Product): string {
  const name = product.name || 'Untitled product';
  const code = product.sku || product.barcode;
  return code ? `${name} · ${code}` : name;
}

/** Storage use after the photos land, in estimateUsageBytes units: two bytes
 * per character, less the photos they replace. */
export function projectedStorageBytes(
  currentBytes: number,
  entries: ReadonlyArray<{ imageSrc: string; previousSrc?: string | undefined }>,
): number {
  const delta = entries.reduce(
    (total, entry) => total + entry.imageSrc.length - (entry.previousSrc?.length ?? 0),
    0,
  );
  return Math.max(0, currentBytes + delta * 2);
}

export function photoStorageProblem(projectedBytes: number, budgetBytes: number): string | null {
  if (projectedBytes <= budgetBytes) return null;
  return `These photos need about ${formatBytes(projectedBytes - budgetBytes)} more than the storage this browser keeps for projects. Add fewer photos, or delete old projects in the Project panel, then try again.`;
}

export function photoImportNotice(applied: number, failedNames: readonly string[]): string {
  const added =
    applied === 0 ? 'No photos were added' : `Added ${plural(applied, 'product photo')}`;
  if (failedNames.length === 0) return `${added}.`;
  const shown = failedNames.slice(0, 2).join(', ');
  const more = failedNames.length > 2 ? `, +${failedNames.length - 2} more` : '';
  return `${added} · ${failedNames.length} couldn’t be read (${shown}${more}).`;
}

export function photoProgressLabel(done: number, total: number): string {
  return `Optimising photo ${Math.min(done + 1, total)} of ${total}…`;
}
