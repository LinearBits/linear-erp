import type { ErpRecord } from '@erp/kit/entity';
import { str } from '@erp/kit/supplyStock';
import {
  callErpFunction,
  fetchEntitiesById,
  listEntities,
  type EntityPage,
} from '@erp-platform/api/client';
import {
  CATALOG_IMPORT_CAP,
  CATALOG_PRODUCT_FIELDS,
  CATALOG_SEARCH_FIELDS,
  CATALOG_TILL_FILTER,
  CATALOG_VARIANT_FIELDS,
  catalogProductId,
  catalogRowName,
  catalogRows,
  hasVariants,
  type CatalogEntry,
  type CatalogNames,
} from './catalogProducts';

const BATCH_SIZE = 100;
const VARIANT_ID_CHUNK = 100;
/** Ids per by-id read: the server returns at most 500 rows a request. */
const NAME_ID_CHUNK = 100;
/** A safety stop for one chunk of products' variants; hitting it fails the import. */
const VARIANT_CHUNK_CAP = 20_000;
/** Rows priced per resolveBulkPrices call. */
const TILL_PRICE_CHUNK = 100;

/** What the import dialog says when a Catalog read fails. */
export function catalogErrorText(error: unknown): string {
  return error instanceof Error && error.message
    ? error.message
    : 'The Catalog could not be read. Try again.';
}

/** Reads page after page until the list ends or `cap` records are in. */
export async function readAll(
  load: (page: number) => Promise<EntityPage>,
  cap: number = CATALOG_IMPORT_CAP,
): Promise<{ records: ErpRecord[]; truncated: boolean }> {
  const out: ErpRecord[] = [];
  for (let page = 1; ; page += 1) {
    const result = await load(page);
    out.push(...result.items);
    if (!result.hasMore || result.items.length === 0) {
      return { records: out.slice(0, cap), truncated: out.length > cap };
    }
    if (out.length >= cap) return { records: out.slice(0, cap), truncated: true };
  }
}

/** Every Catalog product the till sells that matches the search, up to the import cap. */
export async function readMatchingProducts(
  query: string,
  signal: AbortSignal,
): Promise<ErpRecord[]> {
  const { records } = await readAll((page) =>
    listEntities('Product', {
      page,
      size: BATCH_SIZE,
      sort: 'name',
      q: query || undefined,
      searchFields: query ? CATALOG_SEARCH_FIELDS : undefined,
      filter: CATALOG_TILL_FILTER,
      fields: CATALOG_PRODUCT_FIELDS,
      signal,
    }),
  );
  return records;
}

async function readVariants(productIds: readonly string[], signal: AbortSignal) {
  const variants: ErpRecord[] = [];
  for (let start = 0; start < productIds.length; start += VARIANT_ID_CHUNK) {
    const chunk = productIds.slice(start, start + VARIANT_ID_CHUNK);
    const { records, truncated } = await readAll(
      (page) =>
        listEntities('ProductVariant', {
          page,
          size: BATCH_SIZE,
          sort: 'name',
          filter: { product_id: { $in: chunk } },
          fields: CATALOG_VARIANT_FIELDS,
          signal,
        }),
      VARIANT_CHUNK_CAP,
    );
    if (truncated) {
      throw new Error('The Catalog has too many variants to import at once. Pick fewer products.');
    }
    variants.push(...records);
  }
  return variants;
}

/** Every record of the ids, read a chunk at a time so none is cut off by the page cap. */
async function readByIds(
  entity: string,
  ids: readonly string[],
  signal: AbortSignal,
): Promise<ErpRecord[]> {
  const records: ErpRecord[] = [];
  for (let start = 0; start < ids.length; start += NAME_ID_CHUNK) {
    records.push(
      ...(await fetchEntitiesById(entity, ids.slice(start, start + NAME_ID_CHUNK), signal)),
    );
  }
  return records;
}

/** Variants of the products that have them, and the names their ids point at. */
export async function withVariantsAndNames(
  products: readonly ErpRecord[],
  signal: AbortSignal,
): Promise<{ entries: CatalogEntry[]; names: CatalogNames }> {
  const styled = products.filter(hasVariants).map((product) => String(product.id));
  const variants = await readVariants(styled, signal);
  const variantsByProduct = new Map<string, ErpRecord[]>();
  for (const variant of variants) {
    const owner = str(variant['product_id']);
    const list = variantsByProduct.get(owner);
    if (list) list.push(variant);
    else variantsByProduct.set(owner, [variant]);
  }
  const ids = (key: string) => [
    ...new Set(products.map((product) => str(product[key])).filter(Boolean)),
  ];
  const [categories, brands] = await Promise.all([
    readByIds('Category', ids('category_id'), signal),
    readByIds('Brand', ids('brand_id'), signal),
  ]);
  const byId = (records: readonly ErpRecord[]) =>
    new Map(records.map((record) => [String(record.id), str(record['name'])]));
  return {
    entries: products.map((product) => ({
      product,
      variants: variantsByProduct.get(String(product.id)) ?? [],
    })),
    names: { categories: byId(categories), brands: byId(brands) },
  };
}

interface TillPriceRow {
  readonly final_price?: unknown;
  readonly error?: string | undefined;
}

/**
 * What the till charges a walk-in customer for one of each row the entries
 * print as, by tag product id: the Catalog price after the price lists the
 * till applies, read as the POS reads it. A row the server cannot price fails
 * the import rather than printing a price the till would not charge.
 */
export async function readTillPrices(
  entries: readonly CatalogEntry[],
  signal: AbortSignal,
): Promise<Map<string, number>> {
  const rows = catalogRows(entries);
  const prices = new Map<string, number>();
  for (let start = 0; start < rows.length; start += TILL_PRICE_CHUNK) {
    const chunk = rows.slice(start, start + TILL_PRICE_CHUNK);
    const result = await callErpFunction<{ items?: readonly TillPriceRow[] } | null>(
      'resolveBulkPrices',
      {
        channel: 'pos',
        items: chunk.map(({ product, variant }) => ({
          product_id: String(product.id),
          variant_id: variant ? String(variant.id) : '',
          quantity: 1,
        })),
      },
      signal,
    );
    const items = result?.items ?? [];
    if (items.length !== chunk.length) {
      throw new Error('The till prices could not be read. Try again.');
    }
    chunk.forEach((row, index) => {
      const item = items[index];
      const raw = item?.final_price;
      const price =
        typeof raw === 'number' || (typeof raw === 'string' && raw.trim() !== '')
          ? Number(raw)
          : Number.NaN;
      if (item?.error || !Number.isFinite(price) || price < 0) {
        throw new Error(
          `The till price of “${catalogRowName(row)}” could not be read: ${item?.error || 'no price'}.`,
        );
      }
      prices.set(catalogProductId(row.product, row.variant), price);
    });
  }
  return prices;
}
