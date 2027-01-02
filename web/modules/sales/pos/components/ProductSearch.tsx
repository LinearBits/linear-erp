import { useEffect, useRef, useState, type Ref } from 'react';
import { Grid3X3Icon, LayoutGridIcon, ListIcon, PackageSearchIcon } from 'lucide-react';
import { chromeText, cn, EmptyState, focusRing, Pager, Skeleton } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { formatMoney } from '@erp/kit/format';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCurrency } from '@erp/hooks/useErpSession';
import { BarcodeScanButton } from '@erp/components/BarcodeScanDialog';
import { LoadFailed, NoMatches, SearchField } from '@erp/components/HubParts';
import { RefPicker } from '@erp/components/RefPicker';
import { ErpGrid, ViewToggle, type ViewToggleOption } from '@erp/components/PageKit';
import { useViewMode } from '@erp/hooks/useScreenPref';
import { errorText } from '../lib/errors';
import { measuredUnit } from '../lib/measured';
import { loadPosProducts, loadProductVariants } from '../lib/posCatalogReads';
import type { CatalogDensity } from '../lib/usePosTerminalPrefs';
import { CategoryRail, OFTEN_SOLD, PINNED_FAVORITES, railItems } from './CategoryRail';
import { PosProductDetailDialog } from './PosProductDetailDialog';
import { ProductTile, ResultButton } from './ProductItems';
import {
  INLINE_CATEGORIES,
  lookupStock,
  usePageVariants,
  usePosCategories,
  type PickedItem,
  type StockLookup,
} from './usePosCatalog';
import { VariantPickerDialog } from './VariantPickerDialog';

export type { PickedItem, StockLookup } from './usePosCatalog';

const RESULT_COUNT = 48;
/** Alt+1 … Alt+9 add the first nine products while browsing. */
const QUICK_KEYS = 9;

const DENSITY_MODES: readonly CatalogDensity[] = ['ultra', 'standard', 'list'];
const DENSITY_OPTIONS: readonly ViewToggleOption<CatalogDensity>[] = [
  { value: 'ultra', label: 'Compact grid', icon: Grid3X3Icon },
  { value: 'standard', label: 'Photo tiles', icon: LayoutGridIcon },
  { value: 'list', label: 'Compact list', icon: ListIcon },
];

/** Loads a product's active variants; none means the product sells as itself. */
export const variantsOf = loadProductVariants;

/**
 * The till's catalog: compact category rail (with Pinned favorites & Often sold),
 * instant scan/search bar, quick in-stock/variants filters, 3 density modes,
 * and centered `VariantPickerDialog` when tapping multi-variant products.
 */
export function ProductSearch({
  onPick,
  category,
  onCategory,
  inputRef,
  clearKey,
  scannerReady,
  warehouseId = '',
  stockByProduct,
  stockByVariant,
  stockCheckedIds,
  inCart,
  oftenSold = [],
  favoriteProducts = [],
  onToggleFavorite,
  density: controlledDensity,
  onDensityChange,
  autoFocus = true,
  onEnterCode,
  onShown,
}: {
  readonly onPick: (item: PickedItem) => void;
  readonly category: string;
  readonly onCategory: (id: string) => void;
  readonly inputRef?: Ref<HTMLInputElement> | undefined;
  readonly clearKey: number;
  readonly scannerReady: boolean;
  readonly warehouseId?: string | undefined;
  readonly stockByProduct?: StockLookup | undefined;
  readonly stockByVariant?: StockLookup | undefined;
  readonly stockCheckedIds?: ReadonlySet<string> | undefined;
  readonly inCart?: ReadonlyMap<string, string> | undefined;
  readonly oftenSold?: readonly string[] | undefined;
  readonly favoriteProducts?: readonly string[] | undefined;
  readonly onToggleFavorite?: ((productId: string) => void) | undefined;
  readonly density?: CatalogDensity | undefined;
  readonly onDensityChange?: ((next: CatalogDensity) => void) | undefined;
  readonly autoFocus?: boolean | undefined;
  readonly onEnterCode?: ((code: string, quiet: () => boolean) => Promise<boolean>) | undefined;
  readonly onShown?: ((productIds: readonly string[]) => void) | undefined;
}) {
  const currency = useErpCurrency();
  const [text, setText] = useState('');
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
  const [inspecting, setInspecting] = useState<ErpRecord | null>(null);
  const [busyId, setBusyId] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [inStockOnly, setInStockOnly] = useState(false);
  const [variantsOnly, setVariantsOnly] = useState(false);
  const categories = usePosCategories();
  const [localDensity, setLocalDensity] = useViewMode(DENSITY_MODES, 'ultra', 'products-density');
  const density = controlledDensity ?? localDensity;
  const setDensity = (next: CatalogDensity) => {
    setLocalDensity(next);
    onDensityChange?.(next);
  };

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
  const pinnedTab = category === PINNED_FAVORITES && !query;
  const results = useErpResource(
    `entity:Product:pos-search:${JSON.stringify([
      category,
      query,
      page,
      often ? oftenSold : [],
      pinnedTab ? favoriteProducts : [],
    ])}`,
    (signal) =>
      loadPosProducts({
        query,
        category,
        often,
        oftenSold,
        pinned: pinnedTab,
        pinnedIds: favoriteProducts,
        page,
        pageSize: RESULT_COUNT,
        signal,
      }),
  );
  const found = (results.data?.items ?? []).filter((p) => p['available_in_pos'] !== false);
  const ordered = often
    ? found.toSorted(
        (a, b) => oftenSold.indexOf(String(a.id ?? '')) - oftenSold.indexOf(String(b.id ?? '')),
      )
    : pinnedTab
      ? found.toSorted(
          (a, b) =>
            favoriteProducts.indexOf(String(a.id ?? '')) -
            favoriteProducts.indexOf(String(b.id ?? '')),
        )
      : found;
  const pageVariants = usePageVariants(ordered);
  const products = ordered.filter((p) => {
    const id = String(p.id ?? '');
    if (inStockOnly) {
      if (p['track_inventory'] !== false) {
        const s = lookupStock(stockByProduct, id);
        if (s !== undefined ? s <= 0 : stockCheckedIds?.has(id) === true) return false;
      }
    }
    if (variantsOnly) {
      const count = pageVariants.exact(id)?.length;
      if (!((count !== undefined && count > 0) || pageVariants.hasAny(id))) return false;
    }
    return true;
  });

  const shownKey = ordered.map((p) => String(p.id ?? '')).join(',');
  useEffect(() => {
    if (shownKey) onShown?.(shownKey.split(','));
  }, [shownKey, onShown]);
  const total = results.data?.total ?? ordered.length;
  const pageCount = Math.ceil(total / RESULT_COUNT);
  const uniqueMatch = page === 0 && total === 1 && products.length === 1;
  useEffect(() => {
    if (results.data && !results.loading && !results.error && page > 0 && page >= pageCount) {
      setCursor({ key: pageKey, page: Math.max(0, pageCount - 1) });
    }
  }, [page, pageCount, pageKey, results.data, results.loading, results.error]);
  const settled = (holding || query === text.trim()) && !results.loading;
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
      category !== PINNED_FAVORITES &&
      !chips.some((row) => row.id === category));
  const chooseCategory = (id: string) => {
    enterFor.current = null;
    setCursor(null);
    setChoosing(null);
    onCategory(id);
  };
  const pinnedSet = new Set(favoriteProducts);
  const filterChip = (active: boolean) =>
    cn(
      chromeText.xs,
      focusRing,
      'inline-flex h-7 shrink-0 items-center rounded-full border px-2 font-medium transition-colors',
      active
        ? 'border-[var(--eh-line)] bg-[var(--eh-soft)] text-[var(--eh-ink)]'
        : 'border-edge bg-panel text-ink3 hover:border-[var(--eh-line)] hover:text-ink',
    );

  return (
    <div className="pos-catalog">
      {picker ? (
        <div className="pos-rail pos-rail--picker">
          <RefPicker
            entity="Category"
            label="Product category"
            name="category_id"
            value={category === OFTEN_SOLD || category === PINNED_FAVORITES ? '' : category}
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
          pinnedCount={favoriteProducts.length}
          onChange={chooseCategory}
        />
      )}
      <div className="flex min-h-0 min-w-0 flex-1 flex-col">
        <div
          role="search"
          aria-label="Product search"
          className="flex shrink-0 flex-wrap items-center gap-1.5 border-b border-edge bg-panel/40 px-2.5 py-1.5"
        >
          <SearchField
            id="pos-product-search"
            name="pos-product-search"
            inputRef={inputRef}
            label="Search products"
            placeholder="Search by name, SKU, or scan barcode (/)"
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
            onClear={() => {
              setPicks(0);
              setChoosing(null);
              setText('');
            }}
            className="min-w-44 flex-1"
            onKeyDown={(e) => {
              const first = products[0];
              if (e.defaultPrevented || e.key !== 'Enter') return;
              const typed = text.trim();
              if (!settled && onEnterCode && typed) {
                e.preventDefault();
                enterFor.current = null;
                setText('');
                const boxEmpty = () => textNow.current === '';
                void onEnterCode(typed, boxEmpty).then((found) => {
                  if (found) return;
                  setText((current) => (current === '' ? typed : current));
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
          <button
            tabIndex={0}
            type="button"
            aria-pressed={inStockOnly}
            onClick={() => setInStockOnly((v) => !v)}
            className={filterChip(inStockOnly)}
          >
            In stock
          </button>
          <button
            tabIndex={0}
            type="button"
            aria-pressed={variantsOnly}
            onClick={() => setVariantsOnly((v) => !v)}
            className={filterChip(variantsOnly)}
          >
            Variants
          </button>
          <BarcodeScanButton
            label="Scan"
            title={
              scannerReady
                ? 'Scan a barcode with camera, handheld scanner, or manual entry'
                : 'Scan a barcode'
            }
            placeholder="Scan product, customer, coupon, or receipt barcode…"
            className="pos-elev-1 h-7 rounded-full border border-edge bg-panel px-2.5 hover:border-[var(--eh-line)]"
            onScanned={(scannedCode) => {
              if (!onEnterCode) return setText(scannedCode);
              void onEnterCode(scannedCode, () => false).then((matched) => {
                if (!matched) setText(scannedCode);
              });
            }}
          />
          <ViewToggle
            label="Show products as"
            options={DENSITY_OPTIONS}
            value={density}
            onChange={setDensity}
          />
        </div>

        <div
          ref={scroller}
          className="pos-scroll min-h-0 flex-1 overflow-y-auto overscroll-contain p-2.5"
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
            <ErpGrid min={density === 'ultra' ? '7.25rem' : '8.5rem'} aria-busy="true">
              {Array.from({ length: 12 }, (_, i) => (
                <Skeleton
                  key={i}
                  className={density === 'ultra' ? 'aspect-[5/4] w-full' : 'aspect-[4/5] w-full'}
                  {...(i === 0 ? { ariaLabel: 'Searching products' } : {})}
                />
              ))}
            </ErpGrid>
          ) : products.length === 0 && (query || category || inStockOnly || variantsOnly) ? (
            <NoMatches
              bare
              query={query}
              {...(query
                ? { hint: 'Try the SKU or barcode, or scan the item.' }
                : inStockOnly || variantsOnly
                  ? {
                      title: 'No products match the quick filters',
                      hint: 'Clear In stock or Variants to see every item here.',
                    }
                  : {
                      title:
                        category === PINNED_FAVORITES
                          ? 'No pinned favorites yet'
                          : 'No product in this category',
                      hint:
                        category === PINNED_FAVORITES
                          ? 'Click the star on any product tile to pin it for one-tap access.'
                          : 'Add products in the catalog, then sell them here.',
                    })}
              clearLabel={
                query
                  ? 'Clear the search'
                  : inStockOnly || variantsOnly
                    ? 'Clear filters'
                    : 'Show every category'
              }
              onClear={() => {
                if (query) setText('');
                else if (inStockOnly || variantsOnly) {
                  setInStockOnly(false);
                  setVariantsOnly(false);
                } else onCategory('');
              }}
            />
          ) : products.length === 0 ? (
            <EmptyState
              className="py-8"
              icon={<PackageSearchIcon />}
              title="No active products yet"
              hint="Add products in the catalog, then sell them here."
            />
          ) : density === 'list' ? (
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
                    title={String(product['name'] ?? product['sku'] ?? 'Product')}
                    inCart={inCart?.get(id)}
                    variantCount={pageVariants.exact(id)?.length}
                    hasVariants={pageVariants.hasAny(id)}
                    pinned={pinnedSet.has(id)}
                    onTogglePin={onToggleFavorite ? () => onToggleFavorite(id) : undefined}
                    onInspect={() => setInspecting(product)}
                    quickKey={browsing && i < QUICK_KEYS ? i + 1 : null}
                    reserveQuickKey={browsing}
                    detail={[product['sku'], product['barcode']]
                      .filter((v): v is string => typeof v === 'string' && v !== '')
                      .join(' · ')}
                    price={busyId === product.id ? 'Loading…' : price(product)}
                    unit={unitOf(product)}
                    stock={lookupStock(stockByProduct, id)}
                    trackInventory={product['track_inventory'] !== false}
                    stockChecked={stockCheckedIds?.has(id) === true}
                    disabled={busyId !== null || !settled}
                    onClick={() => void pick(product)}
                  />
                );
              })}
            </ul>
          ) : (
            <ErpGrid
              as="ul"
              min={density === 'ultra' ? '7.25rem' : '8.75rem'}
              label="Quick keys"
              aria-busy={results.loading || undefined}
              className={cn(density === 'ultra' && 'gap-2', results.loading && 'opacity-60')}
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
                    pinned={pinnedSet.has(id)}
                    onTogglePin={onToggleFavorite ? () => onToggleFavorite(id) : undefined}
                    onInspect={() => setInspecting(product)}
                    compact={density === 'ultra'}
                    stock={lookupStock(stockByProduct, id)}
                    stockChecked={stockCheckedIds?.has(id) === true}
                    quickKey={browsing && i < QUICK_KEYS ? i + 1 : null}
                    busy={busyId === product.id}
                    disabled={busyId !== null || !settled}
                    onClick={() => void pick(product)}
                  />
                );
              })}
            </ErpGrid>
          )}
        </div>
        {pageCount > 1 && !results.error && (
          <div className="flex min-w-0 shrink-0 flex-wrap items-center justify-between gap-2 border-t border-edge bg-panel/60 px-2.5 py-1.5">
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
      </div>

      {choosing && (
        <VariantPickerDialog
          open
          product={choosing.product}
          variants={choosing.variants}
          currency={currency}
          stockByVariant={stockByVariant}
          onPick={(variant, qty, keepOpen) => {
            const isWeighed = Boolean(unitOf(choosing.product));
            onPick({
              product: choosing.product,
              variant,
              ...(isWeighed ? {} : { quantity: qty }),
            });
            if (!keepOpen) {
              setChoosing(null);
              setText('');
            }
          }}
          onClose={() => setChoosing(null)}
        />
      )}
      {inspecting && (
        <PosProductDetailDialog
          open
          product={inspecting}
          currency={currency ?? ''}
          currentWarehouseId={warehouseId}
          onAddToCart={(item) => {
            onPick(item);
            setInspecting(null);
          }}
          onUpdated={() => results.reload()}
          onClose={() => setInspecting(null)}
        />
      )}
    </div>
  );
}
