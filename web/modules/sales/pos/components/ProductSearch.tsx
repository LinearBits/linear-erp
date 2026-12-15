import { useEffect, useRef, useState, type Ref } from 'react';
import { ArrowLeft, LayoutGrid, List, PackageSearch, ScanBarcode } from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, focusRing, Pager, Skeleton } from '@linearbits/sdk/ui';
import { pickRecordLabel, type ErpRecord } from '@erp/kit/entity';
import { formatMoney } from '@erp/kit/format';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCurrency } from '@erp/hooks/useErpSession';
import { LoadFailed, NoMatches, SearchField } from '@erp/components/HubParts';
import { RefPicker } from '@erp/components/RefPicker';
import { ErpGrid, ErpToolbar, ViewToggle, type ViewToggleOption } from '@erp/components/PageKit';
import { useViewMode } from '@erp/hooks/useScreenPref';
import { errorText } from '../lib/errors';
import { ProductTile, ResultButton } from './ProductItems';

const PRODUCT_FIELDS = [
  'id',
  'name',
  'sku',
  'barcode',
  'price',
  'tax_rate',
  'tax_category',
  'category_id',
  'available_in_pos',
];
const VARIANT_FIELDS = [
  'id',
  'product_id',
  'name',
  'sku',
  'price',
  'tax_rate',
  'tax_category',
  'is_active',
];
const RESULT_COUNT = 24;
/** Alt+1 … Alt+9 add the first nine products while browsing. */
const QUICK_KEYS = 9;

type Browse = 'tiles' | 'list';
const BROWSE_MODES: readonly Browse[] = ['tiles', 'list'];
const BROWSE_OPTIONS: readonly ViewToggleOption<Browse>[] = [
  { value: 'tiles', label: 'Quick-key tiles', icon: LayoutGrid },
  { value: 'list', label: 'Compact list', icon: List },
];

export interface PickedItem {
  readonly product: ErpRecord;
  readonly variant: ErpRecord | null;
}

const INLINE_CATEGORIES = 8;
function useCategories() {
  return useErpResource('entity:Category:pos-filter', (signal) =>
    listEntities('Category', {
      filter: { is_active: true },
      sort: 'name',
      size: INLINE_CATEGORIES + 1,
      fields: ['id', 'name', 'parent_id'],
      signal,
    }),
  );
}

/** Loads a product's active variants; none means the product sells as itself. */
export async function variantsOf(productId: string): Promise<readonly ErpRecord[]> {
  const page = await listEntities('ProductVariant', {
    filter: { product_id: productId, is_active: true },
    size: 50,
    fields: VARIANT_FIELDS,
  });
  return page.items.filter((v) => v['is_active'] !== false);
}

/** Stock map accepted by ProductSearch (`Map` in unit tests or plain object from `useTillPricing`). */
export type StockLookup = ReadonlyMap<string, number> | Readonly<Record<string, number>>;

function lookupStock(source: StockLookup | undefined, id: string): number | undefined {
  if (!source || !id) return undefined;
  if (typeof (source as ReadonlyMap<string, number>).get === 'function') {
    return (source as ReadonlyMap<string, number>).get(id);
  }
  const value = (source as Readonly<Record<string, number>>)[id];
  return typeof value === 'number' ? value : undefined;
}

/**
 * The till's catalog: search by name, SKU, or barcode; filter by category;
 * tap a tile (or Alt+1…9) to add it. A product with variants asks for one:
 * checkout keeps the stock of such a product per variant.
 */
export function ProductSearch({
  onPick,
  category,
  onCategory,
  inputRef,
  clearKey,
  scannerReady,
  stockByProduct,
  stockByVariant,
  onEnterCode,
}: {
  readonly onPick: (item: PickedItem) => void;
  readonly category: string;
  readonly onCategory: (id: string) => void;
  readonly inputRef?: Ref<HTMLInputElement> | undefined;
  /** Changes after a scan, so a code a scanner typed into the box is cleared. */
  readonly clearKey: number;
  readonly scannerReady: boolean;
  readonly stockByProduct?: StockLookup | undefined;
  readonly stockByVariant?: StockLookup | undefined;
  /**
   * Looks up a code entered before its search results arrived, so the next
   * code typed into the emptied box is not appended to it. A miss (nothing
   * has the code, or it needs a variant) stays quiet while `quiet()` holds and
   * resolves false: the code goes back in the box and is searched for.
   */
  readonly onEnterCode?: ((code: string, quiet: () => boolean) => Promise<boolean>) | undefined;
}) {
  const currency = useErpCurrency();
  const [text, setText] = useState('');
  // What the box holds now, for a lookup that finishes after the next keystrokes.
  const textNow = useRef(text);
  textNow.current = text;
  const [query, setQuery] = useState('');
  const [cursor, setCursor] = useState<{ key: string; page: number } | null>(null);
  const pageKey = JSON.stringify([category, query, clearKey]);
  const page = cursor?.key === pageKey ? cursor.page : 0;
  const [choosing, setChoosing] = useState<{
    readonly product: ErpRecord;
    readonly variants: readonly ErpRecord[];
  } | null>(null);
  const [busyId, setBusyId] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const categories = useCategories();
  const [browse, setBrowse] = useViewMode(BROWSE_MODES, 'tiles', 'products-view');

  useEffect(() => {
    const timer = window.setTimeout(() => setQuery(text.trim()), 200);
    return () => window.clearTimeout(timer);
  }, [text]);
  useEffect(() => {
    if (clearKey > 0) setText('');
  }, [clearKey]);

  const results = useErpResource(
    `entity:Product:pos-search:${JSON.stringify([category, query, page])}`,
    (signal) =>
      listEntities('Product', {
        ...(query ? { q: query, searchFields: ['name', 'sku', 'barcode'] } : {}),
        filter: {
          is_active: true,
          available_in_pos: true,
          ...(category ? { category_id: category } : {}),
        },
        sort: 'name',
        page: page + 1,
        size: RESULT_COUNT,
        fields: PRODUCT_FIELDS,
        signal,
      }),
  );
  const products = (results.data?.items ?? []).filter((p) => p['available_in_pos'] !== false);
  const total = results.data?.total ?? products.length;
  const pageCount = Math.ceil(total / RESULT_COUNT);
  const uniqueMatch = page === 0 && total === 1 && products.length === 1;
  useEffect(() => {
    if (results.data && !results.loading && !results.error && page > 0 && page >= pageCount) {
      setCursor({ key: pageKey, page: Math.max(0, pageCount - 1) });
    }
  }, [page, pageCount, pageKey, results.data, results.loading, results.error]);
  /** The list on screen answers what is typed: not an earlier search still being replaced. */
  const settled = query === text.trim() && !results.loading;
  /** Enter pressed before its results arrived: what was typed, picked once they do. */
  const enterFor = useRef<string | null>(null);
  const price = (row: ErpRecord) => {
    const value = row['price'];
    if (value == null || String(value).trim() === '') return 'Price unavailable';
    const n = Number(value);
    return Number.isFinite(n) ? formatMoney(n, currency) : 'Price unavailable';
  };

  const pick = async (product: ErpRecord) => {
    const id = String(product.id ?? '');
    setBusyId(id);
    setError(null);
    try {
      const variants = await variantsOf(id);
      if (variants.length === 0) {
        onPick({ product, variant: null });
        setText('');
      } else {
        setChoosing({ product, variants: variants.filter((v) => v['is_active'] !== false) });
      }
    } catch (err) {
      setError(errorText(err, 'Could not load the variants.'));
    } finally {
      setBusyId(null);
    }
  };

  useEffect(() => {
    if (!settled || enterFor.current === null) return;
    const wanted = enterFor.current;
    enterFor.current = null;
    const only = uniqueMatch && !results.error ? products[0] : undefined;
    if (wanted && wanted === query && only && !busyId) void pick(only);
  });

  const browsing = !query;
  const tiles = browsing && browse === 'tiles';
  useEffect(() => {
    if (!browsing || !settled || results.error || choosing || !scannerReady) return undefined;
    const onKey = (event: KeyboardEvent) => {
      if (!event.altKey || event.ctrlKey || event.metaKey) return;
      const digit = /^Digit([1-9])$/.exec(event.code)?.[1];
      const product = digit ? products[Number(digit) - 1] : undefined;
      if (!product || busyId) return;
      event.preventDefault();
      void pick(product);
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  });

  if (choosing) {
    return (
      <div className="flex flex-col gap-2">
        <div className="flex items-center gap-2">
          <Btn
            size="xs"
            variant="quiet"
            icon={<ArrowLeft className="size-3 rtl:-scale-x-100" />}
            onClick={() => setChoosing(null)}
          >
            Back
          </Btn>
          <p className={cn(chromeText.sm, 'truncate font-medium text-ink')}>
            {pickRecordLabel(choosing.product)}: choose a variant
          </p>
        </div>
        {choosing.variants.length === 0 ? (
          <p className={cn(chromeText.sm, 'px-3 text-warn')}>
            Every variant of this product is inactive, so it cannot be sold.
          </p>
        ) : (
          <ul
            aria-label={`Variants of ${pickRecordLabel(choosing.product)}`}
            className="flex flex-col"
          >
            {choosing.variants.map((variant) => (
              <ResultButton
                key={String(variant.id)}
                title={pickRecordLabel(variant)}
                detail={typeof variant['sku'] === 'string' ? variant['sku'] : ''}
                price={price(variant) || price(choosing.product)}
                stock={lookupStock(stockByVariant, String(variant.id ?? ''))}
                onClick={() => {
                  onPick({ product: choosing.product, variant });
                  setChoosing(null);
                  setText('');
                }}
              />
            ))}
          </ul>
        )}
      </div>
    );
  }

  const chips = categories.data?.items ?? [];
  const picker =
    !!categories.error ||
    (categories.data?.total ?? chips.length) > INLINE_CATEGORIES ||
    chips.some((row) => row['parent_id']) ||
    (!!category && !chips.some((row) => row.id === category));
  const chooseCategory = (id: string) => {
    enterFor.current = null;
    setCursor(null);
    onCategory(id);
  };
  return (
    <div className="flex flex-col gap-2">
      <ErpToolbar
        label="Product search"
        sticky
        start={
          <SearchField
            id="pos-product-search"
            name="pos-product-search"
            inputRef={inputRef}
            label="Search products"
            placeholder="Search by name, SKU, or barcode"
            value={text}
            onChange={(value) => {
              setCursor(null);
              setText(value);
            }}
            slashFocus
            autoFocus
            autoComplete="off"
            data-pos-scan=""
            className="flex-1"
            onKeyDown={(e) => {
              const first = products[0];
              if (e.defaultPrevented || e.key !== 'Enter') return;
              const typed = text.trim();
              if (!settled && onEnterCode && typed) {
                e.preventDefault();
                enterFor.current = null;
                setText('');
                // Quiet only while the box is still empty to take the code back.
                const boxEmpty = () => textNow.current === '';
                void onEnterCode(typed, boxEmpty).then((found) => {
                  if (found) return;
                  setText((current) => (current === '' ? typed : current));
                  // A name typed fast: its one search result is added, as Enter on it would.
                  enterFor.current = typed;
                });
              } else if (!settled && typed) {
                e.preventDefault();
                enterFor.current = typed;
              } else if (first && uniqueMatch && !results.error) {
                e.preventDefault();
                void pick(first);
              }
            }}
          />
        }
        end={
          <>
            <span
              title={
                scannerReady
                  ? 'A barcode scanner adds the product it reads.'
                  : 'The scanner is paused while a panel is open.'
              }
              className={cn(
                chromeText.xs,
                'inline-flex shrink-0 items-center gap-1 rounded-full border px-2 py-0.5',
                scannerReady
                  ? 'border-[var(--eh-line)] bg-[var(--eh-soft)] text-[var(--eh-ink)]'
                  : 'border-edge text-ink3',
              )}
            >
              <ScanBarcode aria-hidden="true" className="size-3" />
              {scannerReady ? 'Scanner on' : 'Scanner paused'}
            </span>
            <ViewToggle
              label="Show products as"
              options={BROWSE_OPTIONS}
              value={browse}
              onChange={setBrowse}
            />
          </>
        }
      />
      {picker ? (
        <div className="min-w-0 max-w-sm">
          <RefPicker
            entity="Category"
            label="Product category"
            name="category_id"
            value={category}
            onChange={chooseCategory}
            placeholder="All categories"
            filter={{ is_active: true }}
          />
        </div>
      ) : (
        chips.length > 0 && (
          <div role="group" aria-label="Categories" className="flex flex-wrap gap-1">
            {[{ id: '', name: 'All' } as ErpRecord, ...chips].map((c) => {
              const id = String(c.id ?? '');
              const active = id === category;
              return (
                <button
                  key={id || 'all'}
                  type="button"
                  aria-pressed={active}
                  onClick={() => chooseCategory(id)}
                  className={cn(
                    chromeText.xs,
                    focusRing,
                    'min-h-8 max-w-full rounded-md border px-3 py-1 font-medium [overflow-wrap:anywhere] pointer-coarse:min-h-11 transition-colors motion-reduce:transition-none',
                    active
                      ? 'border-[var(--eh-line)] bg-[var(--eh-soft)] text-[var(--eh-ink)]'
                      : 'border-edge text-ink3 hover:bg-panel2 hover:text-ink',
                  )}
                >
                  {pickRecordLabel(c)}
                </button>
              );
            })}
          </div>
        )
      )}
      {pageCount > 1 && !results.error && (
        <div className="flex min-w-0 flex-wrap items-center justify-between gap-2">
          <span className={cn(chromeText.xs, 'tabular-nums text-ink3')}>
            {page * RESULT_COUNT + 1}–{Math.min(total, (page + 1) * RESULT_COUNT)} of {total}{' '}
            products
          </span>
          <Pager
            label="Product pages"
            page={Math.min(page, pageCount - 1)}
            pageCount={pageCount}
            onPageChange={(next) => {
              enterFor.current = null;
              setCursor({ key: pageKey, page: next });
            }}
          />
        </div>
      )}
      {error && (
        <p role="alert" className={cn(chromeText.sm, 'px-1 text-bad')}>
          {error}
        </p>
      )}
      {results.error && (
        <LoadFailed
          bare
          title="Could not load the products."
          error={results.error}
          onRetry={results.reload}
        />
      )}
      {results.error && products.length === 0 ? null : results.loading && products.length === 0 ? (
        <ErpGrid min="7.5rem" aria-busy="true">
          {Array.from({ length: 8 }, (_, i) => (
            <Skeleton
              key={i}
              className="h-24 w-full"
              {...(i === 0 ? { ariaLabel: 'Searching products' } : {})}
            />
          ))}
        </ErpGrid>
      ) : products.length === 0 && (query || category) ? (
        <NoMatches
          bare
          query={query}
          {...(query
            ? { hint: 'Try the SKU or barcode, or scan the item.' }
            : {
                title: 'No product in this category',
                hint: 'Add products in the catalog, then sell them here.',
              })}
          clearLabel={
            query && category ? 'Clear filters' : query ? 'Clear the search' : 'Show every category'
          }
          onClear={() => {
            setText('');
            if (category) onCategory('');
          }}
        />
      ) : products.length === 0 ? (
        <EmptyState
          className="py-8"
          icon={<PackageSearch />}
          title="No active products yet"
          hint="Add products in the catalog, then sell them here."
        />
      ) : tiles ? (
        <ErpGrid
          as="ul"
          min="7.5rem"
          label="Quick keys"
          aria-busy={results.loading || undefined}
          className={cn(results.loading && 'opacity-60')}
        >
          {products.map((product, i) => (
            <ProductTile
              key={String(product.id)}
              product={product}
              price={price(product)}
              stock={lookupStock(stockByProduct, String(product.id ?? ''))}
              quickKey={i < QUICK_KEYS ? i + 1 : null}
              busy={busyId === product.id}
              disabled={busyId !== null || !settled}
              onClick={() => void pick(product)}
            />
          ))}
        </ErpGrid>
      ) : (
        <ul
          aria-label="Products"
          aria-busy={results.loading || undefined}
          className={cn('flex flex-col', results.loading && 'opacity-60')}
        >
          {products.map((product, i) => (
            <ResultButton
              key={String(product.id)}
              title={pickRecordLabel(product)}
              quickKey={browsing && i < QUICK_KEYS ? i + 1 : null}
              detail={[product['sku'], product['barcode']]
                .filter((v): v is string => typeof v === 'string' && v !== '')
                .join(' · ')}
              price={busyId === product.id ? 'Loading…' : price(product)}
              stock={lookupStock(stockByProduct, String(product.id ?? ''))}
              disabled={busyId !== null || !settled}
              onClick={() => void pick(product)}
            />
          ))}
        </ul>
      )}
    </div>
  );
}
