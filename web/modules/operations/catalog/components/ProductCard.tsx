import { useId, useState, type ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { Chip, chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import type { ErpRecord } from '@erp/kit/entity';
import { formatMoney, formatQuantity } from '@erp/kit/format';
import { HEALTH_LABEL, num, str } from '@erp/kit/supplyStock';
import { CopyButton } from '@erp/components/CopyButton';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import {
  listedHealth,
  lowItem,
  lowItemLine,
  type LowItem,
  type LowStockList,
} from '../lib/lowStock';
import { healthChipTone, holdsStock, productTypeLabel } from '../lib/product';
import { ProductThumb } from './ProductThumb';

interface ProductView {
  readonly id: string;
  readonly name: string;
  readonly sku: string;
  readonly image: string;
  readonly active: boolean;
  /** The type's label when it is not a standard product. */
  readonly typeLabel: string;
  readonly categoryName: string;
  readonly price: number;
  readonly unit: string;
  readonly stocked: boolean;
  readonly reorderLevel: number;
  /** Its lowest item on the low stock list; `undefined` when that is not known. */
  readonly low: LowItem | null | undefined;
}

function ProductActiveSwitch({
  view,
  onToggleActive,
}: {
  readonly view: ProductView;
  readonly onToggleActive: (view: ProductView, next: boolean) => Promise<void> | void;
}) {
  const [pending, setPending] = useState(false);
  const [optimistic, setOptimistic] = useState<{
    readonly id: string;
    readonly base: boolean;
    readonly value: boolean;
  } | null>(null);
  const checked =
    optimistic !== null && optimistic.id === view.id && optimistic.base === view.active
      ? optimistic.value
      : view.active;

  const handleToggle = async () => {
    if (pending) return;
    const next = !checked;
    setPending(true);
    setOptimistic({ id: view.id, base: view.active, value: next });
    try {
      await onToggleActive(view, next);
    } catch {
      setOptimistic(null);
    } finally {
      setPending(false);
    }
  };

  return (
    <button
      tabIndex={0}
      type="button"
      role="switch"
      aria-checked={checked}
      aria-busy={pending || undefined}
      disabled={pending}
      aria-label={`Toggle Active for ${view.name}`}
      title={checked ? 'Active — click to deactivate' : 'Inactive — click to activate'}
      onClick={(e) => {
        e.stopPropagation();
        void handleToggle();
      }}
      className={cn(
        focusRing,
        'inline-flex cursor-pointer items-center rounded-full py-0.5 disabled:opacity-60',
      )}
    >
      <span
        aria-hidden="true"
        className={cn(
          'relative inline-flex h-5 w-9 shrink-0 items-center rounded-full border transition-colors duration-150 motion-reduce:transition-none',
          checked
            ? 'border-[var(--eh-line,var(--accent))] bg-[var(--eh,var(--accent))]'
            : 'border-edge2 bg-panel2',
        )}
      >
        <span
          className={cn(
            'pointer-events-none block size-3.5 rounded-full bg-white shadow-xs transition-transform duration-150 motion-reduce:transition-none',
            checked ? 'translate-x-[1.125rem]' : 'translate-x-0.5',
          )}
        />
      </span>
    </button>
  );
}

/** The fields a catalog card or row shows, read once from the record. */
export function productView(
  product: ErpRecord,
  categoryName: string | undefined,
  lowStock?: LowStockList,
): ProductView {
  const type = str(product['product_type']);
  const id = String(product.id);
  return {
    id,
    name: str(product['name']) || 'Unnamed product',
    sku: str(product['sku']),
    image: str(product['image_url']),
    active: product['is_active'] !== false,
    typeLabel: type && type !== 'standard' ? productTypeLabel(type) : '',
    categoryName: categoryName ?? '',
    price: num(product['price']),
    unit: str(product['unit_of_measure']),
    stocked: holdsStock(product),
    reorderLevel: num(product['reorder_level']),
    low: lowItem(lowStock, (item) => item.product_id === id),
  };
}

const productPath = (id: string) => erpModulePath('catalog', `products/${id}`);

/**
 * On-hand as a health chip, "No stock kept", a dash when it is not known (too
 * many stock rows to add up here), or nothing while stock is hidden or loading.
 */
function StockBadge({
  view,
  onHand,
  showStock,
}: {
  readonly view: ProductView;
  /** `null`: not known; `undefined`: still loading. */
  readonly onHand: number | null | undefined;
  readonly showStock: boolean;
}) {
  if (!showStock) return null;
  if (!view.stocked) return <span className={cn(chromeText.xs, 'text-ink3')}>No stock kept</span>;
  if (onHand === undefined) return null;
  if (onHand === null) {
    return (
      <span
        className={cn(chromeText.xs, 'text-ink3')}
        title="Too many stock rows to add up here. Open the product to see its stock."
      >
        <span aria-hidden="true">—</span>
        <span className="sr-only">Stock not counted here</span>
      </span>
    );
  }
  const health = listedHealth(onHand, view.reorderLevel, view.low);
  return (
    <span title={view.low ? lowItemLine(view.low) : undefined}>
      <Chip tone={healthChipTone(health)} icon={null} mono>
        {health === 'out'
          ? HEALTH_LABEL.out
          : `${formatQuantity(onHand)}${view.unit ? ` ${view.unit}` : ''}`}
      </Chip>
    </span>
  );
}

function Badges({ view }: { readonly view: ProductView }) {
  if (view.active && !view.typeLabel) return null;
  return (
    <>
      {!view.active && (
        <Chip tone="default" icon={null}>
          Inactive
        </Chip>
      )}
      {view.typeLabel && (
        <Chip tone="accent" icon={null}>
          {view.typeLabel}
        </Chip>
      )}
    </>
  );
}

/** A catalog card: picture (optional), name, SKU and category, price, stock. */
export function ProductCard({
  view,
  onHand,
  showStock,
  showPicture,
  currency,
}: {
  readonly view: ProductView;
  readonly onHand: number | null | undefined;
  readonly showStock: boolean;
  readonly showPicture: boolean;
  readonly currency: string | undefined;
}) {
  const badges = <Badges view={view} />;
  const detailId = useId();
  return (
    <li className="min-w-0">
      <Link
        to={productPath(view.id)}
        aria-label={`${view.name}${view.active ? '' : ' (inactive)'}`}
        aria-describedby={detailId}
        className={cn(
          focusRing,
          'erp-card group flex h-full min-w-0 flex-col overflow-hidden rounded-[var(--radius)] border',
          !view.active && 'opacity-70',
        )}
      >
        {showPicture && (
          <span className="relative block aspect-[16/9] overflow-hidden bg-[var(--eh-soft,var(--surface-2))]">
            <ProductThumb
              name={view.name}
              image={view.image}
              monogramClassName="text-2xl"
              zoomOnHover
            />
            <span className="absolute start-1.5 top-1.5 flex gap-1">{badges}</span>
          </span>
        )}
        <span className="flex min-w-0 flex-1 flex-col gap-1 p-2.5">
          {!showPicture && <span className="flex flex-wrap gap-1 empty:hidden">{badges}</span>}
          <span className={cn(chromeText.sm, 'line-clamp-2 font-semibold text-ink')}>
            {view.name}
          </span>
          <span className={cn(chromeText.xs, 'truncate text-ink3')}>
            {[view.sku, view.categoryName].filter(Boolean).join(' · ') || '—'}
          </span>
          <span id={detailId} className="mt-auto flex items-center justify-between gap-2 pt-1">
            <span
              className={cn(
                chromeText.sm,
                'font-semibold tabular-nums text-[var(--eh-ink,var(--text))]',
              )}
            >
              {formatMoney(view.price, currency)}
            </span>
            <StockBadge view={view} onHand={onHand} showStock={showStock} />
          </span>
        </span>
      </Link>
    </li>
  );
}

/** The same products as a compact table, one row each. */
export function ProductTable({
  views,
  onHand,
  showStock,
  currency,
  loading,
  failed,
  empty,
  activeKey,
  onOpen,
  onToggleActive,
}: {
  readonly views: readonly ProductView[];
  /** On-hand per product id (`null` when not known); undefined while stock is loading. */
  readonly onHand: ReadonlyMap<string, number | null> | undefined;
  readonly showStock: boolean;
  readonly currency: string | undefined;
  readonly loading: boolean;
  readonly failed: boolean;
  readonly empty: {
    readonly icon?: ReactNode;
    readonly title: string;
    readonly hint?: string;
    readonly action?: ReactNode;
  };
  /** The row under the keyboard cursor. */
  readonly activeKey: string | null;
  readonly onOpen: (view: ProductView) => void;
  readonly onToggleActive?: ((view: ProductView, next: boolean) => Promise<void>) | undefined;
}) {
  const columns: DataTableColumn<ProductView>[] = [
    {
      key: 'name',
      header: 'Product',
      render: (view) => (
        <span className="flex min-w-0 items-center gap-2.5">
          <span className="size-8 shrink-0 overflow-hidden rounded-[var(--radius)] bg-[var(--eh-soft,var(--surface-2))]">
            <ProductThumb name={view.name} image={view.image} monogramClassName="text-xs" />
          </span>
          <span className="flex min-w-0 flex-col">
            <Link
              to={productPath(view.id)}
              className={cn(focusRing, 'truncate font-medium text-ink hover:underline')}
            >
              {view.name}
            </Link>
            {view.sku && (
              <span className="inline-flex min-w-0 items-center gap-1">
                <span className="truncate font-mono text-ink3">{view.sku}</span>
                <CopyButton value={view.sku} label={`Copy SKU ${view.sku}`} revealOnHover />
              </span>
            )}
          </span>
        </span>
      ),
    },
    { key: 'category', header: 'Category', render: (view) => view.categoryName || '—' },
    {
      key: 'type',
      header: 'Type',
      render: (view) => view.typeLabel || productTypeLabel('standard'),
    },
    {
      key: 'price',
      header: 'Price',
      align: 'right',
      render: (view) => <span className="erp-num">{formatMoney(view.price, currency)}</span>,
    },
    ...(showStock
      ? [
          {
            key: 'on_hand',
            header: 'On hand',
            align: 'right' as const,
            render: (view: ProductView) => (
              <StockBadge
                view={view}
                onHand={onHand ? (onHand.get(view.id) ?? null) : undefined}
                showStock
              />
            ),
          },
        ]
      : []),
    {
      key: 'status',
      header: 'Active',
      sticky: 'right',
      render: (view) =>
        onToggleActive ? (
          <ProductActiveSwitch view={view} onToggleActive={onToggleActive} />
        ) : view.active ? (
          <Chip tone="good" icon={null}>
            Active
          </Chip>
        ) : (
          <Chip tone="default" icon={null}>
            Inactive
          </Chip>
        ),
    },
  ];
  return (
    <DataTable
      label="Products"
      columns={columns}
      rows={views}
      rowKey={(view) => view.id}
      loading={loading}
      failed={failed}
      empty={empty}
      activeKey={activeKey}
      onRowActivate={onOpen}
    />
  );
}
