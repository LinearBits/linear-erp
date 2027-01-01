import { useEffect, useRef, useState, type Ref } from 'react';
import {
  ArrowLeftIcon,
  LayoutGridIcon,
  ListIcon,
  PackageSearchIcon,
  ScanBarcodeIcon,
} from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, Pager, Skeleton } from '@linearbits/sdk/ui';
import { pickRecordLabel, type ErpRecord } from '@erp/kit/entity';
import { countOf, formatMoney } from '@erp/kit/format';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCurrency } from '@erp/hooks/useErpSession';
import { LoadFailed, NoMatches, SearchField } from '@erp/components/HubParts';
import { RefPicker } from '@erp/components/RefPicker';
import { ErpGrid, ViewToggle, type ViewToggleOption } from '@erp/components/PageKit';
import { useViewMode } from '@erp/hooks/useScreenPref';
import { errorText } from '../lib/errors';
import { measuredUnit } from '../lib/measured';
import {
  loadPageVariants,
  loadPosCategories,
  loadPosProducts,
  loadProductVariants,
} from '../lib/posCatalogReads';
import { CategoryRail, OFTEN_SOLD, railItems } from './CategoryRail';
import { ProductTile, ResultButton } from './ProductItems';

const RESULT_COUNT = 48;
/** Alt+1 … Alt+9 add the first nine products while browsing. */
const QUICK_KEYS = 9;

type Browse = 'tiles' | 'list';
const BROWSE_MODES: readonly Browse[] = ['tiles', 'list'];
const BROWSE_OPTIONS: readonly ViewToggleOption<Browse>[] = [
  { value: 'tiles', label: 'Photo tiles', icon: LayoutGridIcon },
  { value: 'list', label: 'Compact list', icon: ListIcon },
];

export interface PickedItem {
  readonly product: ErpRecord;
  readonly variant: ErpRecord | null;
}

/** Above this many, the categories are searched instead of listed. */
const INLINE_CATEGORIES = 60;
function useCategories() {
  return useErpResource('entity:Category:pos-filter', (signal) =>
    loadPosCategories(INLINE_CATEGORIES + 1, signal),
  );
}

/** Loads a product's active variants; none means the product sells as itself. */
export const variantsOf = loadProductVariants;

const PAGE_VARIANTS = 200;

/**
 * The active variants of every product on screen, read once per page so a tap
 * adds at once instead of asking the server first. Undefined for a product the
 * page could not answer for: its tap asks then.
 */
function usePageVariants(products: readonly ErpRecord[]) {
  const ids = products.map((p) => String(p.id ?? '')).filter(Boolean);
  const page = useErpResource(
    ids.length > 0 ? `entity:ProductVariant:pos-page:${ids.join(',')}` : null,
    (signal) => loadPageVariants(ids, PAGE_VARIANTS, signal),
  );
  const items = page.data?.items;
  const complete = !!items && !page.loading && (page.data?.total ?? items.length) <= items.length;
  const seenIds = new Set(
    (items ?? [])
      .filter((v) => v['is_active'] !== false)
      .map((v) => String(v['product_id'] ?? '')),
  );
  return {
    exact: (productId: string): readonly ErpRecord[] | undefined =>
      complete
        ? items.filter((v) => v['product_id'] === productId && v['is_active'] !== false)
        : undefined,
    hasAny: (productId: string): boolean => seenIds.has(productId),
  };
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
 * The till's catalog: every category a tap away, search by name, SKU, or
 * barcode, and a photo tile for each product; tap one (or Alt+1…9) to add it.
 * A product with variants asks for one: checkout keeps the stock of such a
 * product per variant.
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
  inCart,
  oftenSold = [],
  autoFocus = true,
  onEnterCode,
  onShown,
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
  /** How much of each product the order holds, as its line says it. */
  readonly inCart?: ReadonlyMap<string, string> | undefined;
  /** The products this register sells most, most first. */
  readonly oftenSold?: readonly string[] | undefined;
  /** False on a touch screen, where focus would raise the on-screen keyboard. */
  readonly autoFocus?: boolean | undefined;
  /**
   * Looks up a code entered before its search results arrived, so the next
   * code typed into the emptied box is not appended to it. A miss (nothing
   * has the code, or it needs a variant) stays quiet while `quiet()` holds and
   * resolves false: the code goes back in the box and is searched for.
   */
  readonly onEnterCode?: ((code: string, quiet: () => boolean) => Promise<boolean>) | undefined;
  /** The ids of the products on screen, each time they change. */
  readonly onShown?: ((productIds: readonly string[]) => void) | undefined;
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

  /** Results picked since the last keystroke. They stay put a moment after each, so a second
   * tap adds the same product and not the one that takes its place. */
  const [picks, setPicks] = useState(0);
  const holding = picks > 0 && text === '' && query !== '';
  useEffect(() => {
    const timer = window.setTimeout(
      () => setQuery(text.trim()),
      picks > 0 && text === '' ? 1200 : 200,
    );
    return () => window.clearTimeout(timer);
  }, [text, picks]);
  useEffect(() => {
    if (clearKey > 0) setText('');
  }, [clearKey]);

  const often = category === OFTEN_SOLD && !query;
  const results = useErpResource(
    `entity:Product:pos-search:${JSON.stringify([category, query, page, often ? oftenSold : []])}`,
    (signal) =>
      loadPosProducts({
        query,
        category,
        often,
        oftenSold,
        page,
        pageSize: RESULT_COUNT,
        signal,
      }),
  );
  const found = (results.data?.items ?? []).filter((p) => p['available_in_pos'] !== false);
  const products = often
    ? found.toSorted(
        (a, b) => oftenSold.indexOf(String(a.id ?? '')) - oftenSold.indexOf(String(b.id ?? '')),
      )
    : found;
  const pageVariants = usePageVariants(products);
  const shownKey = products.map((p) => String(p.id ?? '')).join(',');
  useEffect(() => {
    if (shownKey) onShown?.(shownKey.split(','));
  }, [shownKey, onShown]);
  const total = results.data?.total ?? products.length;
  const pageCount = Math.ceil(total / RESULT_COUNT);
  const uniqueMatch = page === 0 && total === 1 && products.length === 1;
  useEffect(() => {
    if (results.data && !results.loading && !results.error && page > 0 && page >= pageCount) {
      setCursor({ key: pageKey, page: Math.max(0, pageCount - 1) });
    }
  }, [page, pageCount, pageKey, results.data, results.loading, results.error]);
  /** The list on screen answers what is typed: not an earlier search still being replaced. */
  const settled = (holding || query === text.trim()) && !results.loading;
  /** Enter pressed before its results arrived: what was typed, picked once they do. */
  const enterFor = useRef<string | null>(null);
  const scroller = useRef<HTMLDivElement>(null);
  useEffect(() => {
    scroller.current?.scrollTo?.({ top: 0 });
  }, [pageKey, page]);
  const price = (row: ErpRecord) => {
    const value = row['price'];
    if (value == null || String(value).trim() === '') return 'Price unavailable';
    const n = Number(value);
    return Number.isFinite(n) ? formatMoney(n, currency) : 'Price unavailable';
  };

  const take = (product: ErpRecord, variants: readonly ErpRecord[]) => {
    if (variants.length > 0) return setChoosing({ product, variants });
    onPick({ product, variant: null });
    setText('');
    if (query) setPicks((n) => n + 1);
  };
  const pick = async (product: ErpRecord) => {
    const id = String(product.id ?? '');
    setError(null);
    const known = pageVariants.exact(id);
    if (known) return take(product, known);
    setBusyId(id);
    try {
      take(product, await variantsOf(id));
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
  const tiles = browse === 'tiles';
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

  const unitOf = (product: ErpRecord) => measuredUnit(product['unit_of_measure'])?.id;
  const chips = categories.data?.items ?? [];
  const picker =
    !!categories.error ||
    (categories.data?.total ?? chips.length) > INLINE_CATEGORIES ||
    (!!categories.data &&
      !!category &&
      category !== OFTEN_SOLD &&
      !chips.some((row) => row.id === category));
  const chooseCategory = (id: string) => {
    enterFor.current = null;
    setCursor(null);
    setChoosing(null);
    onCategory(id);
  };
  return (
    <div className="pos-catalog">
      {picker ? (
        <div className="pos-rail pos-rail--picker">
          <RefPicker
            entity="Category"
            label="Product category"
            name="category_id"
            value={category === OFTEN_SOLD ? '' : category}
            onChange={chooseCategory}
            placeholder="All categories"
            filter={{ is_active: true }}
          />
        </div>
      ) : (
        <CategoryRail
          items={railItems(chips)}
          value={browsing ? category : ''}
          oftenSold={oftenSold.length > 0}
          onChange={chooseCategory}
        />
      )}
      <div className="flex min-h-0 min-w-0 flex-1 flex-col">
        <div
          role="search"
          aria-label="Product search"
          className="flex shrink-0 items-center gap-2 border-b border-edge bg-panel/40 px-3 py-2.5"
        >
          <SearchField
            id="pos-product-search"
            name="pos-product-search"
            inputRef={inputRef}
            label="Search products"
            placeholder="Search by name, SKU, or barcode"
            value={text}
            onChange={(value) => {
              setCursor(null);
              setPicks(0);
              setChoosing(null);
              setText(value);
            }}
            slashFocus
            autoFocus={autoFocus}
            autoComplete="off"
            data-pos-scan=""
            size="lg"
            onClear={() => {
              setPicks(0);
              setChoosing(null);
              setText('');
            }}
            className="min-w-0 flex-1"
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
          <span
            title={
              scannerReady
                ? 'A barcode scanner adds the product it reads.'
                : 'The scanner is paused while a panel is open.'
            }
            className={cn(
              chromeText.xs,
              'hidden shrink-0 items-center gap-1.5 rounded-full border border-edge bg-panel px-2.5 py-1.5 font-medium lg:inline-flex',
              scannerReady ? 'text-ink2' : 'text-ink3',
            )}
          >
            <span
              aria-hidden="true"
              className={cn('size-1.5 rounded-full', scannerReady ? 'bg-accent' : 'bg-ink3/50')}
            />
            <ScanBarcodeIcon aria-hidden="true" className="size-3.5 text-ink3" />
            {scannerReady ? 'Scanner on' : 'Scanner paused'}
          </span>
          <ViewToggle
            label="Show products as"
            options={BROWSE_OPTIONS}
            value={browse}
            onChange={setBrowse}
          />
        </div>
        {choosing ? (
          <div className="pos-scroll flex min-h-0 flex-1 flex-col gap-3 overflow-y-auto overscroll-contain p-3">
            <div className="flex flex-wrap items-center gap-2 border-b border-edge pb-2.5">
              <Btn
                variant="ghost"
                className="min-h-10 border border-edge bg-panel pointer-coarse:min-h-11"
                icon={<ArrowLeftIcon className="size-4 rtl:-scale-x-100" />}
                onClick={() => setChoosing(null)}
              >
                Back
              </Btn>
              <p className={cn(chromeText.title, 'm-0 min-w-0 flex-1 truncate text-ink')}>
                Choose a variant for <bdi dir="auto">{pickRecordLabel(choosing.product)}</bdi>
              </p>
              <span
                className={cn(
                  chromeText.xs,
                  'shrink-0 rounded-full bg-panel2 px-2 py-0.5 font-medium tabular-nums text-ink2',
                )}
              >
                {countOf(choosing.variants.length, 'option')}
              </span>
            </div>
            <ul
              aria-label={`Variants of ${pickRecordLabel(choosing.product)}`}
              className="m-0 grid list-none grid-cols-[repeat(auto-fill,minmax(min(100%,17rem),1fr))] gap-2 p-0"
            >
              {choosing.variants.map((variant) => (
                <ResultButton
                  key={String(variant.id)}
                  title={pickRecordLabel(variant)}
                  detail={typeof variant['sku'] === 'string' ? variant['sku'] : ''}
                  price={
                    variant['price'] == null || variant['price'] === ''
                      ? price(choosing.product)
                      : price(variant)
                  }
                  unit={unitOf(choosing.product)}
                  stock={lookupStock(stockByVariant, String(variant.id ?? ''))}
                  framed
                  onClick={() => {
                    onPick({ product: choosing.product, variant });
                    setChoosing(null);
                    setText('');
                  }}
                />
              ))}
            </ul>
          </div>
        ) : (
          <>
            <div
              ref={scroller}
              className="pos-scroll min-h-0 flex-1 overflow-y-auto overscroll-contain p-3"
            >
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
              {results.error && products.length === 0 ? null : results.loading &&
                products.length === 0 ? (
                <ErpGrid min="8.5rem" aria-busy="true">
                  {Array.from({ length: 8 }, (_, i) => (
                    <Skeleton
                      key={i}
                      className="aspect-[4/5] w-full"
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
                  clearLabel={query ? 'Clear the search' : 'Show every category'}
                  onClear={() => (query ? setText('') : onCategory(''))}
                />
              ) : products.length === 0 ? (
                <EmptyState
                  className="py-8"
                  icon={<PackageSearchIcon />}
                  title="No active products yet"
                  hint="Add products in the catalog, then sell them here."
                />
              ) : tiles ? (
                <ErpGrid
                  as="ul"
                  min="8.5rem"
                  label="Quick keys"
                  aria-busy={results.loading || undefined}
                  className={cn(results.loading && 'opacity-60')}
                >
                  {products.map((product, i) => {
                    const id = String(product.id ?? '');
                    return (
                      <ProductTile
                        key={id}
                        product={product}
                        price={price(product)}
                        unit={unitOf(product)}
                        inCart={inCart?.get(id)}
                        variantCount={pageVariants.exact(id)?.length}
                        hasVariants={pageVariants.hasAny(id)}
                        stock={lookupStock(stockByProduct, id)}
                        quickKey={browsing && i < QUICK_KEYS ? i + 1 : null}
                        busy={busyId === product.id}
                        disabled={busyId !== null || !settled}
                        onClick={() => void pick(product)}
                      />
                    );
                  })}
                </ErpGrid>
              ) : (
                <ul
                  aria-label="Products"
                  aria-busy={results.loading || undefined}
                  className={cn(
                    'm-0 flex list-none flex-col divide-y divide-edge/50 p-0',
                    results.loading && 'opacity-60',
                  )}
                >
                  {products.map((product, i) => {
                    const id = String(product.id ?? '');
                    return (
                      <ResultButton
                        key={id}
                        title={pickRecordLabel(product)}
                        inCart={inCart?.get(id)}
                        variantCount={pageVariants.exact(id)?.length}
                        hasVariants={pageVariants.hasAny(id)}
                        quickKey={browsing && i < QUICK_KEYS ? i + 1 : null}
                        reserveQuickKey={browsing}
                        detail={[product['sku'], product['barcode']]
                          .filter((v): v is string => typeof v === 'string' && v !== '')
                          .join(' · ')}
                        price={busyId === product.id ? 'Loading…' : price(product)}
                        unit={unitOf(product)}
                        stock={lookupStock(stockByProduct, id)}
                        disabled={busyId !== null || !settled}
                        onClick={() => void pick(product)}
                      />
                    );
                  })}
                </ul>
              )}
            </div>
            {pageCount > 1 && !results.error && (
              <div className="flex min-w-0 shrink-0 flex-wrap items-center justify-between gap-2 border-t border-edge bg-panel/60 px-3 py-2">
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
          </>
        )}
      </div>
    </div>
  );
}
