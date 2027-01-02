import { Link, useNavigate, useParams } from 'react-router-dom';
import {
  ArrowLeftIcon,
  PackageIcon,
  PencilIcon,
  SlidersHorizontalIcon,
  TagIcon,
} from 'lucide-react';
import { chromeText, cn, focusRing, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { labelFields, pickRecordLabel } from '@erp/kit/entity';
import { oldestRead } from '@erp/kit/format';
import { isBackendOn, marginPercent, num, str } from '@erp/kit/supplyStock';
import { callErpFunction, fetchEntitiesById, listEntities } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpBootstrap, useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { useFieldShown } from '@erp/hooks/useRoleView';
import { ArchivedRibbon } from '@erp/components/ArchivedRibbon';
import { ButtonLink } from '@erp/components/ButtonLink';
import { KpiStripSkeleton, LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { RecordAutomationBar } from '@erp/components/RecordAutomationBar';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed } from '@erp/components/HubParts';
import { usePageKeys } from '@erp/components/pageKeys';
import { ErpEmpty, ErpStack } from '@erp/components/PageKit';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { RefreshButton } from '@erp/components/RefreshButton';
import { RecordActions, RecordTab, useRecordTabs } from '@erp/components/RecordExtensions';
import { RecordTemplateButton } from '@erp/components/RecordTemplateButton';
import { Segments } from '@erp/components/Segments';
import { EntitySmartButtons } from '@erp/components/SmartButtonsBar';
import { listedHealth, lowItem } from '../lib/lowStock';
import { holdsStock, isBundle, productTab, PRODUCT_TABS } from '../lib/product';
import {
  ProductFigures,
  ProductPager,
  ProductSummary,
  type Navigation,
  type QuickStats,
} from './ProductDetailHeader';
import { useProductLowStock } from './ProductDetailParts';
import { ProductMovementsTab } from './ProductMovementsTab';
import { ProductOverviewTab } from './ProductOverviewTab';
import { ProductPartsTab } from './ProductPartsTab';
import { ProductPricingTab } from './ProductPricingTab';
import { ProductStockTab } from './ProductStockTab';
import { ProductSuppliersTab } from './ProductSuppliersTab';
import { ProductVariantsTab } from './ProductVariantsTab';

const PRODUCT_FIELDS = [
  'id',
  'custom_fields',
  'name',
  'sku',
  'barcode',
  'price',
  'cost_price',
  'msrp',
  'min_price',
  'tax_category',
  'tax_rate',
  'image_url',
  'description',
  'short_description',
  'is_active',
  'product_type',
  'track_inventory',
  'track_serial_numbers',
  'track_batches',
  'reorder_level',
  'reorder_quantity',
  'unit_of_measure',
  'category_id',
  'brand_id',
  'supplier_id',
  'available_in_pos',
  'requires_age_verification',
  'min_age',
  'lead_time_days',
  'archived',
  'archived_at',
  'archive_reason',
  'updated_at',
];

/** The reads behind the tab panels, by key prefix: Refresh re-reads the open one too. */
const panelReads = (id: string) => [
  `entity:Product:history:${id}`,
  `entity:Product:packs:${id}`,
  `entity:ProductWarehouseSetting:product:${id}`,
  `product-part`,
  `entity:StockLevel:product:${id}`,
  `entity:StockLevel:low-stock:product:${id}`,
  `entity:StockMovement:product:${id}:`,
  `entity:ProductVariant:of:${id}:`,
  `entity:PriceHistory:product:${id}`,
  `entity:PurchaseOrder:product-lines:${id}`,
  `entity:PurchaseOrder:product-orders:${id}:`,
];

/**
 * `/erp/catalog/products/:id`: one product in the round (linear-erp
 * `ProductDetailsContent` / `ProductSheetV2` tabs): its figures
 * (`getProductQuickStats`) over tabs held in `?tab=`: overview, variants,
 * stock by warehouse, movements, suppliers and pricing; previous and next in
 * catalog order (`getProductNavigation`).
 */
export default function ProductDetailPage() {
  const { id = '' } = useParams<{ id: string }>();
  const navigate = useNavigate();
  const [rawTab, setTabParam] = useQueryParam('tab', '');
  const addedTabs = useRecordTabs('Product');
  const tab = addedTabs.find((t) => t.value === rawTab)?.value ?? productTab(rawTab);
  const can = useErpCan();
  const shown = useFieldShown();
  const currency = useErpCurrency();
  const enabled = useErpBootstrap().data?.enabledModules;
  const showStock = can('stocklevel:view') && isBackendOn(enabled, 'inventory');

  const product = useErpResource(id ? `entity:Product:detail:${id}` : null, async (signal) => {
    const page = await listEntities('Product', {
      size: 1,
      filter: { id },
      fields: PRODUCT_FIELDS,
      signal,
    });
    return page.items[0] ?? null;
  });
  const stats = useErpResource(id ? `entity:Product:stats:${id}` : null, (signal) =>
    callErpFunction<QuickStats>('getProductQuickStats', { product_id: id }, signal),
  );
  const nav = useErpResource(id ? `entity:Product:nav:${id}` : null, (signal) =>
    callErpFunction<Navigation>('getProductNavigation', { product_id: id }, signal),
  );
  const variantCount = useErpResource(
    id ? `entity:ProductVariant:count:of:${id}` : null,
    (signal) =>
      listEntities('ProductVariant', {
        size: 1,
        filter: { product_id: id },
        fields: ['id'],
        signal,
      }).then((page) => page.total),
  );
  const lowStock = useProductLowStock(id, showStock && id !== '');
  const p = product.data;
  const refIds = p
    ? ([
        ['Category', str(p['category_id'])],
        ['Brand', str(p['brand_id'])],
        ['Vendor', str(p['supplier_id'])],
      ] as const)
    : [];
  const refs = useErpResource(
    p ? `refs:product:${refIds.map(([, v]) => v).join(',')}` : null,
    async (signal) => {
      const out = new Map<string, string>();
      await Promise.all(
        refIds
          .filter(([, value]) => value)
          .map(async ([entity, value]) => {
            const [row] = await fetchEntitiesById(entity, [value], signal, labelFields(entity));
            if (row) out.set(entity, pickRecordLabel(row));
          }),
      );
      return out;
    },
  );

  const reload = () => {
    product.reload();
    stats.reload();
    nav.reload();
    variantCount.reload();
    for (const prefix of panelReads(id)) invalidateErpResources(prefix);
  };
  usePageKeys(
    {
      r: { run: reload, label: 'Refresh product' },
      ...(can('product:edit')
        ? {
            e: {
              run: () =>
                void navigate(
                  `${erpModulePath('catalog', 'products')}?record=${encodeURIComponent(id)}`,
                ),
              label: 'Edit product',
            },
          }
        : {}),
    },
    Boolean(p),
  );
  const setTab = (next: string) => setTabParam(next, { push: true });

  if (product.error && !p) {
    return (
      <ErpPage size="default" icon={PackageIcon} eyebrow="Catalog" title="Product">
        <LoadFailed
          title="Could not load this product."
          error={product.error}
          onRetry={product.reload}
        />
      </ErpPage>
    );
  }
  if (product.data === null) {
    return (
      <ErpPage size="default" icon={PackageIcon} eyebrow="Catalog" title="Product not found">
        <ErpEmpty
          className="py-3"
          icon={<PackageIcon />}
          title="This product was not found"
          hint="It may have been deleted, or belong to another company."
          action={
            <ButtonLink
              to={erpModulePath('catalog')}
              icon={<ArrowLeftIcon aria-hidden="true" className="size-3.5 rtl:-scale-x-100" />}
            >
              Back to the catalog
            </ButtonLink>
          }
        />
      </ErpPage>
    );
  }
  if (!p) {
    return (
      <ErpPage size="default" icon={PackageIcon} eyebrow="Catalog" title="Product">
        <ErpStack>
          <Skeleton className="h-24" ariaLabel="Loading the product" />
          <KpiStripSkeleton count={6} />
          <Skeleton className="h-64" />
        </ErpStack>
      </ErpPage>
    );
  }

  const name = str(p['name']) || 'Unnamed product';
  const cost = shown('product', 'cost_price') ? num(p['cost_price']) : 0;
  const margin = marginPercent(num(p['price']), cost);
  const s = stats.data;
  const unit = str(s?.unit) || str(p['unit_of_measure']);
  const stocked = holdsStock(p);
  const health = listedHealth(
    num(s?.stockQty),
    num(p['reorder_level']),
    lowItem(lowStock, () => true),
  );
  const stockVisible = showStock && stocked;
  const movementsVisible = stockVisible && can('stockmovement:view');
  const go = (target: string | undefined) => {
    if (target)
      void navigate(`${erpModulePath('catalog', `products/${target}`)}${tab ? `?tab=${tab}` : ''}`);
  };
  const tabs: readonly { value: string; label: string; count?: number }[] = [
    ...PRODUCT_TABS.filter((t) =>
      t.value === 'stock'
        ? stockVisible
        : t.value === 'movements'
          ? movementsVisible
          : t.value !== 'parts' || stocked || isBundle(p),
    ).map((t) =>
      t.value === 'variants' && variantCount.data !== undefined
        ? { ...t, count: variantCount.data }
        : t,
    ),
    ...addedTabs,
  ];
  const activeTab = tabs.some((t) => t.value === tab) ? tab : '';
  const tabLabel = tabs.find((t) => t.value === activeTab)?.label ?? 'Overview';

  return (
    <ErpPage
      size="default"
      icon={PackageIcon}
      eyebrow="Catalog · Product"
      title={name}
      description={str(p['short_description']) || undefined}
      actions={
        <>
          {nav.data && (nav.data.total ?? 0) > 1 && <ProductPager nav={nav.data} onGo={go} />}
          {can('product:edit') && (
            <ButtonLink
              to={`${erpModulePath('catalog', 'products')}?record=${encodeURIComponent(id)}`}
              icon={<PencilIcon aria-hidden="true" className="size-3.5" />}
            >
              Edit
            </ButtonLink>
          )}
          <ButtonLink
            to={`${erpModulePath('catalog', 'labels')}?ids=${encodeURIComponent(id)}`}
            icon={<TagIcon aria-hidden="true" className="size-3.5" />}
          >
            Labels
          </ButtonLink>
          {stockVisible && can('stocklevel:edit') && (
            <ButtonLink
              to={`${erpModulePath('inventory', 'adjust')}?product=${encodeURIComponent(id)}`}
              icon={<SlidersHorizontalIcon aria-hidden="true" className="size-3.5" />}
            >
              Adjust stock
            </ButtonLink>
          )}
          <RecordActions entity="Product" record={p} onChanged={reload} />
          <RecordTemplateButton entity="Product" record={p} />
          <RefreshButton
            loading={product.loading || stats.loading}
            onClick={reload}
            updatedAt={oldestRead(product.updatedAt, stats.updatedAt) ?? product.updatedAt}
          />
        </>
      }
    >
      <ErpStack>
        <Link
          to={erpModulePath('catalog')}
          data-print="hide"
          className={cn(
            chromeText.xs,
            focusRing,
            'inline-flex w-fit items-center gap-1 text-ink3 hover:text-ink',
          )}
        >
          <ArrowLeftIcon aria-hidden="true" className="size-3.5 rtl:-scale-x-100" />
          Catalog
        </Link>

        {product.error && (
          <RefreshFailed
            quiet
            what="the latest product details"
            error={product.error}
            onRetry={product.reload}
          />
        )}

        <ArchivedRibbon record={p} />
        <RecordAutomationBar entity="Product" recordId={id} recordLabel={name} record={p} />
        <EntitySmartButtons entity="Product" id={id} />
        <ProductSummary
          product={p}
          categoryName={refs.data?.get('Category')}
          unit={unit}
          currency={currency}
          health={stocked && s ? health : null}
        />

        <ProductFigures
          stats={stats}
          stocked={stocked}
          health={health}
          unit={unit}
          margin={margin}
          cost={cost}
          currency={currency}
        />

        <Segments label="Product sections" options={tabs} value={activeTab} onChange={setTab} />

        <PanelBoundary what={`the ${tabLabel.toLowerCase()} tab`} resetKeys={[activeTab]}>
          {activeTab === '' && (
            <ProductOverviewTab
              product={p}
              refs={refs.data}
              stocked={stocked}
              stockVisible={stockVisible}
              movementsVisible={movementsVisible}
              currency={currency}
              onOpenTab={setTab}
            />
          )}
          {activeTab === 'variants' && (
            <ProductVariantsTab product={p} currency={currency} showStock={stockVisible} />
          )}
          {activeTab === 'parts' && (
            <ProductPartsTab key={id} product={p} currency={currency} showStock={showStock} />
          )}
          {activeTab === 'stock' && (
            <ProductStockTab product={p} hasVariants={(variantCount.data ?? 0) > 0} />
          )}
          {activeTab === 'movements' && <ProductMovementsTab product={p} />}
          {activeTab === 'suppliers' && <ProductSuppliersTab product={p} currency={currency} />}
          {activeTab === 'pricing' && <ProductPricingTab product={p} currency={currency} />}
          <RecordTab entity="Product" record={p} tab={activeTab} onChanged={reload} />
        </PanelBoundary>
      </ErpStack>
    </ErpPage>
  );
}
