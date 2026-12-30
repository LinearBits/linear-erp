import { useMemo, useState } from 'react';
import { HistoryIcon } from 'lucide-react';
import { chromeText, cn, EmptyState, INPUT_CLS } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { formatMoney, formatPercent } from '@erp/kit/format';
import { marginPercent, num, str } from '@erp/kit/supplyStock';
import { listEntities } from '@erp-platform/api/client';
import { useFieldShown } from '@erp/hooks/useRoleView';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { ErpPanel } from '@erp/components/ErpPage';
import { ErpGrid, ErpSection } from '@erp/components/PageKit';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { PriceScenario } from './PriceScenario';
import {
  formatMargin,
  marginTone,
  pricingModeOf,
  variantPrice,
  type MarginTone,
} from '../lib/product';
import { isTaxExempt } from '../lib/taxCategories';
import {
  DetailRow,
  EntryMeta,
  latestShown,
  PanelError,
  PanelSkeleton,
  Timeline,
  useProductVariants,
  type TimelineEntry,
} from './ProductDetailParts';

const HISTORY_FIELDS = [
  'id',
  'variant_id',
  'old_price',
  'new_price',
  'reason',
  'changed_by',
  'effective_at',
  'created_at',
];

const MARGIN_TEXT: Readonly<Record<MarginTone, string>> = {
  bad: 'text-bad',
  warn: 'text-warn',
  good: 'text-good',
};

/** Money or a dash when the amount is not set. */
const moneyOrDash = (amount: number, currency: string | undefined) =>
  amount > 0 ? formatMoney(amount, currency) : '—';

function PricesPanel({
  product,
  currency,
}: {
  readonly product: ErpRecord;
  readonly currency: string | undefined;
}) {
  const price = num(product['price']);
  const cost = num(product['cost_price']);
  const margin = marginPercent(price, cost);
  const shown = useFieldShown();
  const taxCategory = str(product['tax_category']);
  const taxRate = product['tax_rate'];
  return (
    <ErpPanel title="Prices">
      <dl className="m-0 divide-y divide-edge px-3 py-1 tabular-nums">
        <DetailRow label="Selling price">{formatMoney(price, currency)}</DetailRow>
        {shown('product', 'cost_price') && (
          <>
            <DetailRow label="Cost">{moneyOrDash(cost, currency)}</DetailRow>
            <DetailRow label="Margin">
              {margin === null ? (
                '—'
              ) : (
                <span className={MARGIN_TEXT[marginTone(margin)]}>{formatMargin(margin)}</span>
              )}
            </DetailRow>
          </>
        )}
        <DetailRow label="List price (MSRP)">
          {moneyOrDash(num(product['msrp']), currency)}
        </DetailRow>
        <DetailRow label="Lowest allowed price">
          {moneyOrDash(num(product['min_price']), currency)}
        </DetailRow>
        <DetailRow label="Tax category">
          {isTaxExempt(taxCategory) ? 'Exempt (no tax)' : taxCategory || '—'}
        </DetailRow>
        {!isTaxExempt(taxCategory) && (
          <DetailRow label="Tax rate">
            {taxRate === null || taxRate === undefined || taxRate === ''
              ? 'The company’s tax rates'
              : formatPercent(num(taxRate), 2)}
          </DetailRow>
        )}
      </dl>
    </ErpPanel>
  );
}

function VariantPricesPanel({
  product,
  currency,
}: {
  readonly product: ErpRecord;
  readonly currency: string | undefined;
}) {
  const variants = useProductVariants(String(product.id));
  const shown = useFieldShown();
  const showCosts = shown('product', 'cost_price') && shown('productvariant', 'cost_price');
  const cost = num(product['cost_price']);
  const rows = useMemo(
    () => (variants.data?.items ?? []).filter((v) => pricingModeOf(v) !== 'same'),
    [variants.data],
  );
  return (
    <ErpSection
      title="Variants priced their own way"
      count={variants.data ? rows.length : undefined}
    >
      {variants.error ? (
        <PanelError what="variants" error={variants.error} onRetry={variants.reload} />
      ) : !variants.data ? (
        <PanelSkeleton />
      ) : rows.length === 0 ? (
        <EmptyState
          title="Every variant sells at the product's price"
          hint="A variant can add an extra or have its own price."
        />
      ) : (
        <ul className="divide-y divide-edge" aria-label="Variant prices">
          {rows.map((v) => {
            const vp = variantPrice(product, v);
            const vm = showCosts ? marginPercent(vp, num(v['cost_price']) || cost) : null;
            return (
              <li key={String(v.id)} className="flex items-center gap-2 px-3 py-1.5">
                <span className="min-w-0 flex-1">
                  <span className={cn(chromeText.sm, 'block truncate text-ink')}>
                    {str(v['name']) || 'Variant'}
                  </span>
                  <span className={cn(chromeText.xs, 'block text-ink3')}>
                    {pricingModeOf(v) === 'extra'
                      ? num(v['price_extra']) < 0
                        ? `${formatMoney(-num(v['price_extra']), currency)} under the product`
                        : `+${formatMoney(num(v['price_extra']), currency)} over the product`
                      : num(v['price']) > 0
                        ? 'Own price'
                        : "No own price set, so the product's price"}
                    {vm !== null && ` · ${formatPercent(vm, 0)} margin`}
                  </span>
                </span>
                <span className={cn(chromeText.sm, 'erp-num font-semibold text-ink')}>
                  {formatMoney(vp, currency)}
                </span>
              </li>
            );
          })}
        </ul>
      )}
    </ErpSection>
  );
}

function PriceChangesPanel({
  productId,
  currency,
}: {
  readonly productId: string;
  readonly currency: string | undefined;
}) {
  const variants = useProductVariants(productId);
  const shown = useFieldShown();
  const showCosts =
    shown('product', 'cost_price') &&
    shown('pricehistory', 'old_cost_price') &&
    shown('pricehistory', 'new_cost_price');
  const [scope, setScope] = useState('');
  const variantNames = useMemo(
    () => new Map((variants.data?.items ?? []).map((v) => [String(v.id), str(v['name'])])),
    [variants.data],
  );
  const history = useErpResource(
    `entity:PriceHistory:product:${productId}:${showCosts ? 'full' : 'prices'}`,
    (signal) =>
      listEntities('PriceHistory', {
        size: 25,
        sort: '-created_at',
        filter: { product_id: productId },
        fields: showCosts
          ? [...HISTORY_FIELDS, 'old_cost_price', 'new_cost_price']
          : HISTORY_FIELDS,
        signal,
      }),
  );
  const records = (history.data?.items ?? []).filter(
    (h) => showCosts || num(h['old_price']) !== num(h['new_price']),
  );
  const rows = records.filter(
    (h) => !scope || (scope === 'product' ? !str(h['variant_id']) : str(h['variant_id']) === scope),
  );
  const labelOf = (id: string) => (id ? variantNames.get(id) || 'A variant' : 'Product');
  const entries: TimelineEntry[] = rows.map((h) => {
    const oldPrice = num(h['old_price']);
    const newPrice = num(h['new_price']);
    const costMoved = showCosts && num(h['old_cost_price']) !== num(h['new_cost_price']);
    const variantId = str(h['variant_id']);
    return {
      id: String(h.id),
      title: (
        <>
          {variantId && <span className="text-ink3">{`${labelOf(variantId)}: `}</span>}
          {oldPrice !== newPrice
            ? `${formatMoney(oldPrice, currency)} → ${formatMoney(newPrice, currency)}`
            : 'Price unchanged'}
          {costMoved && (
            <span className="text-ink3">
              {` · cost ${formatMoney(num(h['old_cost_price']), currency)} → ${formatMoney(num(h['new_cost_price']), currency)}`}
            </span>
          )}
        </>
      ),
      meta: (
        <EntryMeta
          at={str(h['effective_at']) || str(h['created_at'])}
          show="datetime"
          details={[str(h['changed_by']), str(h['reason'])]}
        />
      ),
    };
  });
  const variantIds = [...new Set(records.map((h) => str(h['variant_id'])).filter(Boolean))];
  return (
    <ErpPanel
      title="Price changes"
      count={history.data ? rows.length : undefined}
      actions={
        history.data &&
        !history.error && (
          <ReportCsvButton
            title="Price changes"
            label="Download changes"
            csvOnly
            disabled={!rows.length || history.loading}
            header={[
              'Date',
              'Item',
              'Old price',
              'New price',
              ...(showCosts ? ['Old cost', 'New cost'] : []),
              'Changed by',
              'Reason',
            ]}
            rows={() =>
              rows.map((h) => [
                str(h['effective_at']) || str(h['created_at']),
                labelOf(str(h['variant_id'])),
                num(h['old_price']),
                num(h['new_price']),
                ...(showCosts ? [num(h['old_cost_price']), num(h['new_cost_price'])] : []),
                str(h['changed_by']),
                str(h['reason']),
              ])
            }
          />
        )
      }
      description={
        history.data && history.data.total > history.data.items.length
          ? latestShown(history.data.items.length)
          : undefined
      }
    >
      {history.data && !history.error && (variantIds.length > 0 || scope) && (
        <div className="px-3 py-2">
          <select
            className={INPUT_CLS}
            aria-label="Price history item"
            value={scope}
            onChange={(e) => setScope(e.target.value)}
          >
            <option value="">Product and variants</option>
            <option value="product">Product only</option>
            {variantIds.map((id) => (
              <option key={id} value={id}>
                {labelOf(id)}
              </option>
            ))}
          </select>
        </div>
      )}
      {history.error && history.errorStatus === 403 ? (
        <EmptyState title="Price changes are not visible" hint={history.error} />
      ) : history.error ? (
        <PanelError what="price changes" error={history.error} onRetry={history.reload} />
      ) : !history.data ? (
        <PanelSkeleton />
      ) : entries.length === 0 ? (
        <EmptyState
          icon={<HistoryIcon />}
          title={scope ? 'No changes for this item' : 'No price changes yet'}
          hint={
            scope
              ? 'Choose product and variants to see all changes.'
              : 'Saved price changes appear here.'
          }
        />
      ) : (
        <Timeline
          label="Price changes, newest first"
          entries={entries}
          titleClassName="tabular-nums"
        />
      )}
    </ErpPanel>
  );
}

export function ProductPricingTab({
  product,
  currency,
}: {
  readonly product: ErpRecord;
  readonly currency: string | undefined;
}) {
  return (
    <ErpGrid min="20rem" align="start">
      <PricesPanel product={product} currency={currency} />
      <PriceScenario key={String(product.id)} product={product} currency={currency} />
      <VariantPricesPanel product={product} currency={currency} />
      <PriceChangesPanel
        key={String(product.id)}
        productId={String(product.id)}
        currency={currency}
      />
    </ErpGrid>
  );
}
