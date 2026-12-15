import type { Product, Symbology } from '../types';
import { foldArabic } from './arabicText';
import { encodeBarcode } from './barcode';
import { toWesternDigits } from './pricing';

export type PhotoMatchMethod = 'barcode' | 'sku' | 'name';

const PHOTO_MATCH_METHODS: readonly PhotoMatchMethod[] = ['barcode', 'sku', 'name'];

interface PhotoMatch {
  fileIndex: number;
  productId: string | null;
  method: PhotoMatchMethod | null;
}

type PhotoMatchWarning =
  | {
      kind: 'duplicate';
      fileIndex: number;
      productId: string;
      method: PhotoMatchMethod;
      /** The file that keeps the product; null when it was claimed before this batch. */
      keptFileIndex: number | null;
    }
  | {
      kind: 'ambiguous';
      fileIndex: number;
      productIds: string[];
      method: PhotoMatchMethod;
    };

export interface PhotoMatchResult {
  /** One entry per file, in file order. */
  matches: PhotoMatch[];
  unmatched: number[];
  warnings: PhotoMatchWarning[];
}

/** Folds Arabic spellings (see foldArabic) and Arabic-Indic digits, so a file
 * name and a product name compare equal however either was typed. */
export function normalizeArabicLetters(value: string): string {
  return toWesternDigits(foldArabic(value));
}

const EXTENSION = /\.(?:jpe?g|jfif|png|webp|gif|heic|heif|avif|tiff?|bmp)$/iu;
const VARIANT_SUFFIXES: readonly RegExp[] = [
  /\s*\(\d{1,3}\)$/u,
  /[\s_-]*\bcopy(?:[\s_-]*\d{1,3})?$/iu,
  /@\d(?:\.\d)?x$/iu,
  /[\s_-]+(?:front|back|side|main|alt|top|detail|thumb|small|large|web|hires|hi-res)$/iu,
  /[\s_-]+\d{1,2}$/u,
];

/** The file stem, then each shorter stem left after peeling a copy or
 * variant suffix (" (2)", " copy", "@2x", "_front", "-1") off the end. */
export function photoStems(fileName: string): string[] {
  const base = fileName.split(/[\\/]/u).pop() ?? '';
  let stem = base.replace(EXTENSION, '').trim();
  const stems: string[] = [];
  while (stem !== '' && !stems.includes(stem)) {
    stems.push(stem);
    const suffix = VARIANT_SUFFIXES.find((pattern) => pattern.test(stem));
    if (!suffix) break;
    stem = stem.replace(suffix, '').trim();
  }
  return stems;
}

function withoutLeadingZeros(digits: string): string | null {
  const trimmed = digits.replace(/^0+/u, '');
  return trimmed === '' ? null : trimmed;
}

/** Barcode digits with separators removed and leading zeros dropped, so a
 * UPC-A, its EAN-13 form and a spreadsheet-mangled copy compare equal. */
export function barcodeDigitsKey(value: string): string | null {
  const cleaned = normalizeArabicLetters(value).replace(/[\s._-]/gu, '');
  if (!/^\d+$/u.test(cleaned)) return null;
  return withoutLeadingZeros(cleaned);
}

/** Case- and separator-insensitive code: "TS-1042", "ts_1042", "TS 1042". */
export function codeKey(value: string): string | null {
  const key = normalizeArabicLetters(value)
    .toLowerCase()
    .replace(/[^\p{L}\p{N}]/gu, '');
  return key === '' ? null : key;
}

export function nameSlug(value: string): string | null {
  const slug = normalizeArabicLetters(value)
    .toLowerCase()
    .replace(/['\u2019`]/gu, '')
    .replace(/[^\p{L}\p{N}]+/gu, '-')
    .replace(/^-+|-+$/gu, '');
  return slug === '' ? null : slug;
}

const CHECK_DIGIT_SYMBOLOGY: Readonly<Record<number, Symbology>> = {
  7: 'EAN8',
  11: 'UPC',
  12: 'EAN13',
  13: 'ITF14',
};

/** Digit keys a file stem can stand for: the whole stem when it is only
 * digits, otherwise its single run of six or more digits. The GTIN with a
 * computed check digit is a fallback for files named without one. */
function stemBarcodeKeys(stem: string): string[] {
  const normalized = normalizeArabicLetters(stem);
  const compact = normalized.replace(/[\s._-]/gu, '');
  let digits: string | null = null;
  if (/^\d+$/u.test(compact)) {
    digits = compact;
  } else {
    const runs = normalized.match(/\d{6,}/gu) ?? [];
    if (runs.length === 1) digits = runs[0];
  }
  if (digits === null) return [];
  const keys: string[] = [];
  const exact = withoutLeadingZeros(digits);
  if (exact !== null) keys.push(exact);
  const symbology = CHECK_DIGIT_SYMBOLOGY[digits.length];
  if (symbology) {
    const completed = withoutLeadingZeros(encodeBarcode(digits, symbology).pattern?.text ?? digits);
    if (completed !== null && !keys.includes(completed)) keys.push(completed);
  }
  return keys;
}

type ProductIndex = Record<PhotoMatchMethod, Map<string, string[]>>;

function addKey(map: Map<string, string[]>, key: string | null, id: string) {
  if (key === null) return;
  const ids = map.get(key);
  if (!ids) map.set(key, [id]);
  else if (!ids.includes(id)) ids.push(id);
}

function indexProducts(products: readonly Product[]): ProductIndex {
  const index: ProductIndex = {
    barcode: new Map(),
    sku: new Map(),
    name: new Map(),
  };
  for (const product of products) {
    if (product.barcode) {
      const digits = barcodeDigitsKey(product.barcode);
      addKey(index.barcode, digits ?? `code:${codeKey(product.barcode) ?? ''}`, product.id);
    }
    if (product.sku) addKey(index.sku, codeKey(product.sku), product.id);
    addKey(index.name, nameSlug(product.name), product.id);
    if (product.nameAr) addKey(index.name, nameSlug(product.nameAr), product.id);
  }
  index.barcode.delete('code:');
  return index;
}

function lookup(index: ProductIndex, method: PhotoMatchMethod, stem: string): string[] {
  if (method === 'barcode') {
    for (const key of stemBarcodeKeys(stem)) {
      const ids = index.barcode.get(key);
      if (ids) return ids;
    }
    const code = codeKey(stem);
    return code === null ? [] : (index.barcode.get(`code:${code}`) ?? []);
  }
  const key = method === 'sku' ? codeKey(stem) : nameSlug(stem);
  return key === null ? [] : (index[method].get(key) ?? []);
}

interface FoundProducts {
  method: PhotoMatchMethod;
  ids: string[];
  /** How many copy or variant suffixes were peeled off before the stem matched. */
  depth: number;
}

function findProducts(index: ProductIndex, fileName: string): FoundProducts | null {
  const stems = photoStems(fileName);
  for (let depth = 0; depth < stems.length; depth += 1) {
    for (const method of PHOTO_MATCH_METHODS) {
      const ids = lookup(index, method, stems[depth]!);
      if (ids.length > 0) return { method, ids, depth };
    }
  }
  return null;
}

/**
 * Matches each file to a product by its name: barcode digits first, then SKU,
 * then the English or Arabic product name, trying the full stem before any
 * stem with a copy or variant suffix removed. When several files land on one
 * product the file that matched with the fewest suffixes peeled keeps it, so
 * "TS-1042.jpg" wins over an earlier "TS-1042 (2).jpg"; between equal matches
 * the first file keeps it. The rest are reported as duplicates.
 */
export function matchPhotosToProducts(
  files: ReadonlyArray<{ name: string }>,
  products: readonly Product[],
  options: { claimed?: ReadonlySet<string> | undefined } = {},
): PhotoMatchResult {
  const index = indexProducts(products);
  const found = files.map((file) => findProducts(index, file.name));
  const keptBy = new Map<string, number | null>();
  for (const id of options.claimed ?? []) keptBy.set(id, null);

  const claimOrder = found
    .map((entry, fileIndex) => ({ entry, fileIndex }))
    .filter((claim): claim is { entry: FoundProducts; fileIndex: number } => claim.entry !== null)
    .sort((a, b) => a.entry.depth - b.entry.depth || a.fileIndex - b.fileIndex);
  for (const { entry, fileIndex } of claimOrder) {
    if (!keptBy.has(entry.ids[0]!)) keptBy.set(entry.ids[0]!, fileIndex);
  }

  const matches: PhotoMatch[] = [];
  const unmatched: number[] = [];
  const warnings: PhotoMatchWarning[] = [];
  found.forEach((entry, fileIndex) => {
    if (!entry) {
      matches.push({ fileIndex, productId: null, method: null });
      unmatched.push(fileIndex);
      return;
    }
    const [productId] = entry.ids;
    if (entry.ids.length > 1) {
      warnings.push({
        kind: 'ambiguous',
        fileIndex,
        productIds: [...entry.ids],
        method: entry.method,
      });
    }
    const keeper = keptBy.get(productId!) ?? null;
    if (keeper !== fileIndex) {
      warnings.push({
        kind: 'duplicate',
        fileIndex,
        productId: productId!,
        method: entry.method,
        keptFileIndex: keeper,
      });
      matches.push({ fileIndex, productId: null, method: null });
      unmatched.push(fileIndex);
      return;
    }
    matches.push({ fileIndex, productId: productId!, method: entry.method });
  });

  return { matches, unmatched, warnings };
}
