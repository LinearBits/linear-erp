import { useMemo } from 'react';
import { Link } from 'react-router-dom';
import { BadgeDollarSignIcon } from 'lucide-react';
import { Chip, chromeText, cn, EmptyState, focusRing, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { dayMediumLabel, localIsoDay } from '@erp/kit/days';
import { labelFields, pickRecordLabel } from '@erp/kit/entity';
import { FILTER_PARAM_PREFIX } from '@erp/kit/entityViews';
import { countOf, formatMoney, formatQuantity } from '@erp/kit/format';
import { currentPrices, PRICE_FIELDS, type ListedPrice } from '@erp/kit/supplierPrices';
import { isBackendOn } from '@erp/kit/supplyStock';
import { useErpBootstrap, useErpCan } from '@erp/hooks/useErpSession';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSection } from '@erp/components/PageKit';
import { fetchEntitiesById, listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';

const SHOWN = 12;
const LINK = cn(
  chromeText.xs,
  focusRing,
  'font-medium text-[var(--eh-ink,var(--accent))] hover:underline',
);

function detail(price: ListedPrice, today: string, variant: string): string {
  return [
    variant,
    price.pack ? `each ${price.pack}` : '',
    price.from > 0 ? `for ${formatQuantity(price.from)} or more` : '',
    price.leadDays > 0 ? `${countOf(price.leadDays, 'day')} to deliver` : '',
    price.code ? `their code ${price.code}` : '',
    price.starts > today ? '' : price.ends ? `until ${dayMediumLabel(price.ends)}` : '',
  ]
    .filter(Boolean)
    .join(' · ');
}

/**
 * The supplier price list, from one side: what a supplier charges for each
 * product, or what each supplier charges for a product, cheapest first.
 * Shown to people who see purchase orders.
 */
export function SupplierPriceList({
  side,
  id,
  className,
}: {
  readonly side: 'supplier' | 'product';
  readonly id: string;
  readonly className?: string | undefined;
}) {
  const can = useErpCan();
  const enabled = useErpBootstrap().data?.enabledModules;
  const visible = can('purchaseorder:view') && isBackendOn(enabled, 'purchasing');
  const today = localIsoDay();
  const field = side === 'supplier' ? 'vendor_id' : 'product_id';
  const read = useErpResource(
    visible && id ? `entity:VendorItem:${side}:${id}` : null,
    async (signal) => {
      const page = await listEntities('VendorItem', {
        size: 200,
        sort: '-created_at',
        filter: { [field]: id },
        fields: PRICE_FIELDS,
        signal,
      });
      const prices = currentPrices(page.items, today);
      const other = side === 'supplier' ? 'Product' : 'Vendor';
      const labels = async (entity: string, ids: readonly string[]) => {
        const wanted = [...new Set(ids.filter(Boolean))];
        return wanted.length ? fetchEntitiesById(entity, wanted, signal, labelFields(entity)) : [];
      };
      const [others, variants] = await Promise.all([
        labels(
          other,
          prices.map((p) => (side === 'supplier' ? p.productId : p.supplierId)),
        ),
        labels(
          'ProductVariant',
          prices.map((p) => p.variantId),
        ),
      ]);
      return {
        prices,
        names: new Map([...others, ...variants].map((r) => [String(r.id), pickRecordLabel(r)])),
      };
    },
  );
  const prices = useMemo(() => read.data?.prices ?? [], [read.data]);
  if (!visible) return null;

  const list = erpModulePath('purchasing', 'supplier-prices');
  const canOpen = can(side === 'supplier' ? 'product:view' : 'vendor:view');
  return (
    <ErpSection
      title={side === 'supplier' ? 'Price list' : 'Supplier prices'}
      icon={BadgeDollarSignIcon}
      count={read.data ? prices.length : undefined}
      description={
        side === 'supplier'
          ? 'What they charge. New orders take the price from here.'
          : 'What each supplier charges for this product, cheapest first'
      }
      className={className}
      actions={
        <>
          {prices.length > 0 && (
            <Link
              to={`${list}?${FILTER_PARAM_PREFIX}${field}=${encodeURIComponent(id)}`}
              className={LINK}
            >
              All prices
            </Link>
          )}
          {can('purchaseorder:create') && (
            <Link to={`${list}?new=1`} className={LINK}>
              Add a price
            </Link>
          )}
        </>
      }
    >
      {read.error && !read.data ? (
        <LoadFailed
          bare
          title="Could not load the prices."
          error={read.error}
          onRetry={read.reload}
        />
      ) : !read.data ? (
        <div className="p-[var(--erp-panel-pad,0.75rem)]">
          <Skeleton className="h-24" ariaLabel="Loading the prices" />
        </div>
      ) : prices.length === 0 ? (
        <EmptyState
          icon={<BadgeDollarSignIcon />}
          title="No prices yet"
          hint={
            side === 'supplier'
              ? 'Add what they charge, and purchase orders fill in the price.'
              : 'Add what suppliers charge to compare them and fill in purchase orders.'
          }
        />
      ) : (
        <ul className="m-0 list-none divide-y divide-edge p-0">
          {prices.slice(0, SHOWN).map((price) => {
            const otherId = side === 'supplier' ? price.productId : price.supplierId;
            const name =
              read.data?.names.get(otherId) ?? (side === 'supplier' ? 'Product' : 'Supplier');
            const about = detail(price, today, read.data?.names.get(price.variantId) ?? '');
            return (
              <li
                key={price.id}
                className="flex items-center gap-2 px-[var(--erp-panel-pad,0.75rem)] py-2"
              >
                <span className="min-w-0 flex-1">
                  {canOpen ? (
                    <Link
                      to={
                        side === 'supplier'
                          ? erpModulePath('catalog', `products/${otherId}`)
                          : erpModulePath('purchasing', `suppliers/${otherId}`)
                      }
                      className={cn(
                        chromeText.sm,
                        focusRing,
                        'block truncate font-medium text-ink hover:underline',
                      )}
                    >
                      {name}
                    </Link>
                  ) : (
                    <span className={cn(chromeText.sm, 'block truncate font-medium text-ink')}>
                      {name}
                    </span>
                  )}
                  {about && <span className={cn(chromeText.xs, 'block text-ink3')}>{about}</span>}
                </span>
                {price.starts > today && (
                  <Chip tone="accent" icon={null}>
                    From {dayMediumLabel(price.starts)}
                  </Chip>
                )}
                <Link
                  to={`${list}?record=${encodeURIComponent(price.id)}`}
                  aria-label={[name, price.pack, formatMoney(price.price, price.currency)]
                    .filter(Boolean)
                    .join(', ')}
                  className={cn(
                    chromeText.sm,
                    focusRing,
                    'erp-num font-medium text-ink hover:underline',
                  )}
                >
                  {formatMoney(price.price, price.currency)}
                </Link>
              </li>
            );
          })}
          {prices.length > SHOWN && (
            <li className={cn(chromeText.xs, 'px-[var(--erp-panel-pad,0.75rem)] py-2 text-ink3')}>
              {`${countOf(prices.length - SHOWN, 'more price')} under All prices`}
            </li>
          )}
        </ul>
      )}
    </ErpSection>
  );
}
