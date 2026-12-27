import { useMemo } from 'react';
import { HistoryIcon } from 'lucide-react';
import { chromeText, cn, EmptyState } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { formatMoney, formatPercent } from '@erp/kit/format';
import { marginPercent, num, str } from '@erp/kit/supplyStock';
import { listEntities } from '@erp-platform/api/client';
import { useFieldShown } from '@erp/hooks/useRoleView';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { ErpPanel } from '@erp/components/ErpPage';
import { ErpGrid, ErpSection } from '@erp/components/PageKit';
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
  'old_cost_price',
  'new_cost_price',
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
            const vm = marginPercent(vp, num(v['cost_price']) || cost);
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
  const variantNames = useMemo(
    () => new Map((variants.data?.items ?? []).map((v) => [String(v.id), str(v['name'])])),
    [variants.data],
  );
  const history = useErpResource(`entity:PriceHistory:product:${productId}`, (signal) =>
    listEntities('PriceHistory', {
      size: 25,
      sort: '-created_at',
      filter: { product_id: productId },
      fields: HISTORY_FIELDS,
      signal,
    }),
  );
  const entries = useMemo<TimelineEntry[]>(
    () =>
      (history.data?.items ?? []).map((h) => {
        const oldPrice = num(h['old_price']);
        const newPrice = num(h['new_price']);
        const costMoved = num(h['old_cost_price']) !== num(h['new_cost_price']);
        const variantId = str(h['variant_id']);
        return {
          id: String(h.id),
          title: (
            <>
              {variantId && (
                <span className="text-ink3">{`${variantNames.get(variantId) || 'A variant'}: `}</span>
              )}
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
      }),
    [history.data, currency, variantNames],
  );
  return (
    <ErpPanel
      title="Price changes"
      count={history.data ? history.data.total : undefined}
      description={
        history.data && history.data.total > entries.length
          ? latestShown(entries.length)
          : undefined
      }
    >
      {history.error && history.errorStatus === 403 ? (
        <EmptyState title="Price changes are not visible" hint={history.error} />
      ) : history.error ? (
        <PanelError what="price changes" error={history.error} onRetry={history.reload} />
      ) : !history.data ? (
        <PanelSkeleton />
      ) : entries.length === 0 ? (
        <EmptyState
          icon={<HistoryIcon />}
          title="No price changes yet"
          hint="Each saved change of price or cost, of the product or one of its variants, is recorded here."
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
      <VariantPricesPanel product={product} currency={currency} />
      <PriceChangesPanel productId={String(product.id)} currency={currency} />
    </ErpGrid>
  );
}
