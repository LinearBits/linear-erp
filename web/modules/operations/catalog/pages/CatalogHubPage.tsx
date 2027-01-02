import { useEffect, useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  LayersIcon,
  MoreHorizontalIcon,
  PackageIcon,
  PackageSearchIcon,
  Table2Icon,
  TagIcon,
  TagsIcon,
  UploadIcon,
} from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  EmptyStatePresentational,
  Pager,
  Skeleton,
  useToast,
} from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { formatCount, showingOf } from '@erp/kit/format';
import { isBackendOn, str } from '@erp/kit/supplyStock';
import { listEntities, updateEntity } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { collectPages } from '@erp/kit/collectPages';
import { useErpBootstrap, useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { useScreenPref, useViewMode } from '@erp/hooks/useScreenPref';
import { FirstVisitOrArchived } from '@erp/components/ArchivedOnlyEmpty';
import { ButtonLink } from '@erp/components/ButtonLink';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { ErpMenu } from '@erp/components/ErpMenu';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed, NoMatches } from '@erp/components/HubParts';
import { NewButton } from '@erp/components/NewButton';
import { useListCursor } from '@erp/components/pageKeys';
import { ErpGrid, ErpStack } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { readLowStock } from '../lib/lowStock';
import { catalogStatus, isCatalogSort, type CatalogSort } from '../lib/product';
import { onHandOfRead, stockLevelsOf } from '../lib/stockReads';
import { ProductCard, ProductTable, productView } from '../components/ProductCard';
import { CatalogBulkEditSheet } from './CatalogBulkEditSheet';
import {
  CATALOG_VIEWS,
  CatalogSummary,
  CatalogToolbar,
  type CatalogFilter,
} from './CatalogHubParts';

const PAGE_SIZE = 24;
const PRODUCT_FIELDS = [
  'id',
  'name',
  'sku',
  'price',
  'image_url',
  'is_active',
  'product_type',
  'track_inventory',
  'reorder_level',
  'unit_of_measure',
  'category_id',
];
const CARD_MIN = '10rem';
const NEW_PRODUCT = `${erpModulePath('catalog', 'products')}?new=1`;

function count(entity: string, filter: Record<string, unknown> = {}) {
  return (signal: AbortSignal) =>
    listEntities(entity, { size: 1, filter, fields: ['id'], signal }).then((p) => p.total);
}

/**
 * `/erp/catalog`: the product catalog as cards or a list with search,
 * category, status and type filters (linear-erp `CatalogHubContent` and the
 * products gallery view). Each product opens its own page.
 */
export default function CatalogHubPage() {
  const navigate = useNavigate();
  const toast = useToast();
  const can = useErpCan();
  const currency = useErpCurrency();
  const enabled = useErpBootstrap().data?.enabledModules;
  const showStock = can('stocklevel:view') && isBackendOn(enabled, 'inventory');
  const [text, setText, typed] = useQueryText('q');
  const query = typed.trim();
  const canSeeCategories = can('category:view');
  const [rawCategory, setCategory] = useQueryParam('category', '');
  const category = canSeeCategories ? rawCategory : '';
  const [rawAvailability, setAvailability] = useQueryParam('availability', '');
  const availability =
    rawAvailability === 'pos' || (showStock && rawAvailability === 'tracked')
      ? rawAvailability
      : '';
  const [rawStatus, setStatus] = useQueryParam('status', '');
  const status = catalogStatus(rawStatus);
  const [type, setType] = useQueryParam('type', '');
  const [rawSort, setSort] = useQueryParam('sort', '');
  const sort: CatalogSort = isCatalogSort(rawSort) ? rawSort : 'name';
  const [pageParam, setPage] = useQueryParam('page', '');
  const page = Math.max(1, Number.parseInt(pageParam || '1', 10) || 1);
  const [bulkScope, setBulkScope] = useState<string | null>(null);
  const [view, setView] = useViewMode(CATALOG_VIEWS, 'grid');
  const [showPictures, setShowPictures] = useScreenPref<boolean>('pictures', true);

  const filterSetters = {
    category: setCategory,
    status: setStatus,
    type: setType,
    sort: setSort,
    availability: setAvailability,
  };
  const setFilter = (filter: CatalogFilter, value: string) => {
    filterSetters[filter](value || null);
    setPage(null);
  };
  const typeSearch = (next: string) => {
    setText(next);
    if (pageParam) setPage(null);
  };
  const clearFilters = () => {
    setText('');
    setCategory(null);
    setStatus(null);
    setType(null);
    setAvailability(null);
    setPage(null);
  };

  const filter: Record<string, unknown> = {
    ...(category ? { category_id: category } : {}),
    ...(status ? { is_active: status === 'active' } : {}),
    ...(type ? { product_type: type } : {}),
    ...(availability === 'pos' ? { available_in_pos: true } : {}),
    ...(availability === 'tracked' ? { track_inventory: true } : {}),
  };
  const filterKey = JSON.stringify(filter);

  const totalProducts = useReviewResource('entity:Product:count:all', count('Product'));
  const activeProducts = useReviewResource(
    'entity:Product:count:active',
    count('Product', { is_active: true }),
  );
  const categoryCount = useReviewResource(
    canSeeCategories ? 'entity:Category:count' : null,
    count('Category'),
  );
  const low = useReviewResource(
    showStock ? 'entity:StockLevel:low-stock:catalog' : null,
    (signal) => readLowStock(null, signal),
  );
  const categories = useReviewResource(
    canSeeCategories ? 'entity:Category:catalog-filter' : null,
    (signal) =>
      collectPages((page, size) =>
        listEntities('Category', { page, size, sort: 'name', fields: ['id', 'name'], signal }),
      ),
  );
  const products = useReviewResource(
    `entity:Product:grid:${query}:${filterKey}:${sort}:${page}`,
    (signal) =>
      listEntities('Product', {
        q: query,
        searchFields: ['name', 'sku', 'barcode'],
        page,
        size: PAGE_SIZE,
        sort,
        filter,
        fields: PRODUCT_FIELDS,
        signal,
      }),
  );
  const items = useMemo(() => products.data?.items ?? [], [products.data]);
  const ids = useMemo(() => items.map((p) => String(p.id)), [items]);
  const levels = useReviewResource(
    showStock && ids.length ? `entity:StockLevel:grid:${ids.join(',')}` : null,
    (signal) => stockLevelsOf(ids, signal),
  );
  const stockError = levels.lastError || levels.error;
  const lowError = low.lastError || low.error;
  const productError = products.lastError || products.error;
  const categoryError = categories.lastError || categories.error;
  const onHand = useMemo(
    () =>
      levels.data && !stockError
        ? onHandOfRead(ids, levels.data)
        : stockError
          ? new Map<string, number | null>()
          : undefined,
    [ids, levels.data, stockError],
  );
  const categoryRows = useMemo(() => categories.data?.items ?? [], [categories.data]);
  const views = useMemo(() => {
    const names = new Map(categoryRows.map((c) => [String(c.id), str(c['name'])]));
    return items.map((p) =>
      productView(p, names.get(str(p['category_id'])), lowError ? undefined : low.data),
    );
  }, [items, categoryRows, low.data, lowError]);
  const total = products.data?.total ?? 0;
  const pages = Math.max(1, Math.ceil(total / PAGE_SIZE));
  // A bulk update or a removal can empty the last page: go back to the last one there is.
  const pastEnd = Boolean(products.data) && !productError && page > pages;
  useEffect(() => {
    if (pastEnd) setPage(pages > 1 ? String(pages) : null);
  }, [pastEnd, pages, setPage]);
  const filtered = Boolean(query || category || status || type || availability);
  const pending = !products.data && !productError;
  const noMatches = !productError && filtered && Boolean(products.data) && items.length === 0;
  const firstVisit = !productError && !filtered && products.data?.total === 0;
  const ready =
    !products.loading && !productError && !categoryError && text.trim() === query && !pastEnd;
  const currentScope = JSON.stringify([query, filterKey, sort, page, ids]);
  const [bulkRefreshing, setBulkRefreshing] = useState(false);
  useEffect(() => {
    if (bulkRefreshing && !products.loading) setBulkRefreshing(false);
  }, [bulkRefreshing, products.loading]);
  useEffect(() => {
    if (
      bulkScope &&
      ((!ready && !(bulkRefreshing && !productError && !categoryError && !pastEnd)) ||
        bulkScope !== currentScope ||
        !can('product:edit'))
    ) {
      setBulkScope(null);
    }
  }, [bulkScope, ready, bulkRefreshing, productError, categoryError, pastEnd, currentScope, can]);
  const canCreate = can('product:create');
  const openProduct = (product: { readonly id: string }) =>
    void navigate(erpModulePath('catalog', `products/${product.id}`));
  const { activeKey } = useListCursor(views, (product) => product.id, {
    onOpen: openProduct,
    enabled: view === 'list',
  });

  const reloadAll = () => {
    products.reload();
    levels.reload();
    totalProducts.reload();
    activeProducts.reload();
    categoryCount.reload();
    categories.reload();
    low.reload();
  };

  return (
    <ErpPage
      icon={PackageIcon}
      eyebrow="Catalog"
      title="Catalog"
      description="Everything you sell or stock, at a glance: price, what is on hand, and whether it is on sale."
      actions={
        <>
          {can('product:edit') && ids.length > 0 && (
            <Btn
              size="sm"
              variant="quiet"
              disabled={!ready}
              icon={<LayersIcon className="size-3.5" />}
              onClick={() => setBulkScope(currentScope)}
            >
              {`Bulk edit (${formatCount(ids.length)})`}
            </Btn>
          )}
          <ButtonLink
            to={erpModulePath('catalog', 'products')}
            icon={<Table2Icon aria-hidden="true" className="size-3.5" />}
          >
            Table view
          </ButtonLink>
          <ErpMenu
            label="More catalog actions"
            icon={<MoreHorizontalIcon aria-hidden="true" className="size-3.5" />}
            text="More"
          >
            {(close) => (
              <div className="flex min-w-44 flex-col p-1">
                <ButtonLink
                  variant="quiet"
                  size="sm"
                  className="justify-start"
                  to={`${erpModulePath('catalog', 'labels')}${ready && ids.length ? `?ids=${ids.slice(0, 50).join(',')}` : ''}`}
                  title="Print labels for the products on this page"
                  icon={<TagIcon aria-hidden="true" className="size-3.5" />}
                  onClick={close}
                >
                  Labels
                </ButtonLink>
                {can('products:view') && (
                  <ButtonLink
                    variant="quiet"
                    size="sm"
                    className="justify-start"
                    to={erpModulePath('price-tags', 'products')}
                    title="Design price tags, shelf signs, and retail promotions in PriceTag Studio"
                    icon={<TagsIcon aria-hidden="true" className="size-3.5" />}
                    onClick={close}
                  >
                    PriceTag Studio
                  </ButtonLink>
                )}
                {canCreate && (
                  <ButtonLink
                    variant="quiet"
                    size="sm"
                    className="justify-start"
                    to={erpModulePath('catalog', 'import')}
                    title="Bulk upload products from CSV or Excel"
                    icon={<UploadIcon aria-hidden="true" className="size-3.5" />}
                    onClick={close}
                  >
                    Import products
                  </ButtonLink>
                )}
              </div>
            )}
          </ErpMenu>
          <RefreshButton
            loading={products.loading}
            onClick={reloadAll}
            updatedAt={products.updatedAt}
          />
        </>
      }
    >
      <ErpStack>
        <CatalogSummary
          total={totalProducts}
          active={activeProducts}
          categories={categoryCount}
          low={low}
          showStock={showStock}
          status={status}
          onStatus={(value) => setFilter('status', value)}
          canSeeCategories={canSeeCategories}
        />

        <CatalogToolbar
          text={text}
          onText={typeSearch}
          status={status}
          category={category}
          type={type}
          sort={sort}
          categories={categoryRows}
          canSeeCategories={canSeeCategories}
          showStock={showStock}
          availability={availability}
          view={view}
          onView={setView}
          showPictures={showPictures}
          onShowPictures={setShowPictures}
          onFilter={setFilter}
          newButton={canCreate ? <NewButton noun="product" to={NEW_PRODUCT} /> : undefined}
        />

        {categoryError && (
          <RefreshFailed
            quiet
            what="categories"
            error={categoryError}
            onRetry={categories.reload}
          />
        )}
        {categories.data?.truncated && (
          <p className={cn(chromeText.xs, 'text-warn')}>
            Only the first {formatCount(categoryRows.length)} categories are available.
          </p>
        )}
        {stockError && (
          <RefreshFailed quiet what="stock quantities" error={stockError} onRetry={levels.reload} />
        )}
        {lowError && (
          <RefreshFailed quiet what="reorder alerts" error={lowError} onRetry={low.reload} />
        )}
        {productError &&
          (items.length > 0 ? (
            <RefreshFailed
              quiet
              what="the latest products"
              error={productError}
              onRetry={products.reload}
            />
          ) : (
            <LoadFailed
              title="Could not load products."
              error={productError}
              onRetry={products.reload}
            />
          ))}

        {productError && items.length === 0 ? null : noMatches ? (
          <NoMatches query={query} onClear={clearFilters} />
        ) : firstVisit ? (
          <FirstVisitOrArchived
            entity="Product"
            scope="catalog-hub"
            plural="products"
            icon={PackageSearchIcon}
            listPath={erpModulePath('catalog', 'products')}
            action={canCreate && <NewButton noun="product" to={NEW_PRODUCT} shortcut={false} />}
          >
            <EmptyStatePresentational
              icon={PackageSearchIcon}
              title={canCreate ? 'Add your first product' : 'No products yet'}
              description={
                showStock
                  ? 'Everything you sell or stock shows here with its price and what is on hand.'
                  : 'Everything you sell or stock shows here with its price.'
              }
            >
              {canCreate && <NewButton noun="product" to={NEW_PRODUCT} shortcut={false} />}
            </EmptyStatePresentational>
          </FirstVisitOrArchived>
        ) : view === 'list' ? (
          <ProductTable
            views={views}
            onHand={onHand}
            showStock={showStock}
            currency={currency}
            loading={products.loading}
            failed={Boolean(productError)}
            empty={{ icon: <PackageSearchIcon />, title: 'No products on this page' }}
            activeKey={activeKey}
            onOpen={openProduct}
            onToggleActive={
              can('product:edit')
                ? async (item, next) => {
                    try {
                      await updateEntity('Product', item.id, { is_active: next });
                      invalidateErpResources('entity:Product:');
                      toast.push(`${item.name}: ${next ? 'Active' : 'Inactive'}`, 'success');
                    } catch (err) {
                      toast.push(
                        err instanceof Error ? err.message : 'Could not update product status.',
                        'error',
                      );
                      throw err;
                    }
                  }
                : undefined
            }
          />
        ) : pending ? (
          <ErpGrid as="ul" min={CARD_MIN} label="Loading products" aria-busy>
            {Array.from({ length: 12 }, (_, i) => (
              <li key={i}>
                <Skeleton className={cn('w-full', showPictures ? 'aspect-[4/3]' : 'h-24')} />
              </li>
            ))}
          </ErpGrid>
        ) : (
          <ErpGrid
            as="ul"
            min={CARD_MIN}
            label="Products"
            aria-busy={products.loading}
            className={cn(
              'transition-opacity motion-reduce:transition-none',
              products.loading && 'opacity-60',
            )}
          >
            {views.map((product) => (
              <ProductCard
                key={product.id}
                view={product}
                onHand={showStock && onHand ? (onHand.get(product.id) ?? null) : undefined}
                showStock={showStock}
                showPicture={showPictures}
                currency={currency}
              />
            ))}
          </ErpGrid>
        )}

        {items.length > 0 && (
          <div className="flex flex-wrap items-center justify-end gap-2">
            <span className={cn(chromeText.xs, 'text-ink3 tabular-nums')}>
              {showingOf(items.length, total, 'product')}
            </span>
            {pages > 1 && (
              <Pager
                page={Math.min(page, pages) - 1}
                pageCount={pages}
                onPageChange={(next) => setPage(next > 0 ? String(next + 1) : null, { push: true })}
                data-print="hide"
              />
            )}
          </div>
        )}
      </ErpStack>

      {bulkScope && (ready || bulkRefreshing) && can('product:edit') && (
        <CatalogBulkEditSheet
          products={items}
          categories={categoryRows}
          onClose={() => {
            setBulkRefreshing(false);
            setBulkScope(null);
          }}
          onUpdated={() => {
            setBulkRefreshing(true);
            reloadAll();
          }}
        />
      )}
    </ErpPage>
  );
}
