import { useState } from 'react';
import { ChevronLeftIcon, ChevronRightIcon, PrinterIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { countOf, formatCount, formatMoney, formatQuantity } from '@erp/kit/format';
import { HEALTH_LABEL, num, str, type StockHealth } from '@erp/kit/supplyStock';
import type { ErpResource } from '@erp-platform/api/useErpResource';
import { StatTile } from '@erp/components/charts/StatParts';
import { KpiStripSkeleton, LoadFailed } from '@erp/components/CommerceBlocks';
import { KpiRow } from '@erp/components/HubParts';
import { formatMargin, healthChipTone, marginTone, productTypeLabel } from '../lib/product';
import { PrintProductCardSheet } from '../components/PrintProductCardSheet';
import { ProductThumb } from '../components/ProductThumb';

export interface QuickStats {
  readonly unit?: string;
  readonly stockQty?: number;
  readonly total_reserved?: number;
  readonly forecastedQty?: number;
  readonly inCount?: number;
  readonly outCount?: number;
  readonly soldQty?: number;
  readonly soldOrderCount?: number;
  readonly purchaseOrderCount?: number;
  readonly serialCount?: number;
  /** The figures are those of the viewer's own locations; company-wide ones are left out. */
  readonly branches_only?: boolean;
}

export interface Navigation {
  readonly previous_id?: string;
  readonly next_id?: string;
  readonly position?: number;
  readonly total?: number;
}

const HEALTH_TILE = { ok: 'neutral', low: 'warn', out: 'bad' } as const;
const FIGURE_TILES = 6;

/** Previous and next product in catalog order, with the position between them. */
export function ProductPager({
  nav,
  onGo,
}: {
  readonly nav: Navigation;
  readonly onGo: (target: string | undefined) => void;
}) {
  return (
    <span role="group" aria-label="Browse products" className="flex items-center gap-1">
      <Btn
        variant="quiet"
        size="xs"
        aria-label="Previous product"
        disabled={!nav.previous_id}
        icon={<ChevronLeftIcon className="size-3.5 rtl:-scale-x-100" />}
        onClick={() => onGo(nav.previous_id)}
      />
      <span className={cn(chromeText.xs, 'tabular-nums text-ink3')}>
        {`${formatCount(num(nav.position))} / ${formatCount(num(nav.total))}`}
      </span>
      <Btn
        variant="quiet"
        size="xs"
        aria-label="Next product"
        disabled={!nav.next_id}
        icon={<ChevronRightIcon className="size-3.5 rtl:-scale-x-100" />}
        onClick={() => onGo(nav.next_id)}
      />
    </span>
  );
}

/** The hued band under the header: picture, SKU, type and category, price, and status chips. */
export function ProductSummary({
  product,
  categoryName,
  unit,
  currency,
  health,
}: {
  readonly product: ErpRecord;
  readonly categoryName: string | undefined;
  readonly unit: string;
  readonly currency: string | undefined;
  /** The stock health chip, once the figures are in; none for a product without stock. */
  readonly health: StockHealth | null;
}) {
  const [cardOpen, setCardOpen] = useState(false);
  const name = str(product['name']) || 'Unnamed product';
  const sku = str(product['sku']);
  const inactive = product['is_active'] === false;
  return (
    <>
      <section
        aria-label="Summary"
        className="erp-band flex flex-wrap items-center gap-[var(--erp-gap,0.75rem)] rounded-[var(--radius)] border p-[var(--erp-panel-pad,0.75rem)]"
      >
        <span className="size-16 shrink-0 overflow-hidden rounded-[var(--radius)] bg-[var(--eh-soft,var(--surface-2))]">
          <ProductThumb name={name} image={str(product['image_url'])} monogramClassName="text-xl" />
        </span>
        <div className="min-w-0 flex-1">
          <p className={cn(chromeText.xs, 'flex flex-wrap items-center gap-1.5 text-ink3')}>
            {sku && <span className="font-mono">{sku}</span>}
            <span>{productTypeLabel(product['product_type'])}</span>
            {categoryName && <span>{`· ${categoryName}`}</span>}
          </p>
          <p className="mt-0.5 text-[length:var(--fs-xl)] leading-tight font-semibold tabular-nums text-ink">
            {formatMoney(num(product['price']), currency)}
            {unit && (
              <span className={cn(chromeText.sm, 'font-normal text-ink3')}>{` / ${unit}`}</span>
            )}
          </p>
        </div>
        <span className="flex flex-wrap items-center gap-1.5">
          <Chip tone={inactive ? 'default' : 'good'} icon={null}>
            {inactive ? 'Inactive' : 'Active'}
          </Chip>
          {health && (
            <Chip tone={healthChipTone(health)} icon={null}>
              {HEALTH_LABEL[health]}
            </Chip>
          )}
          {product['available_in_pos'] !== false && (
            <Chip tone="accent" icon={null}>
              At the till
            </Chip>
          )}
          {product['requires_age_verification'] === true && (
            <Chip tone="warn" icon={null}>
              {`Buyer ${num(product['min_age']) || 18} or older`}
            </Chip>
          )}
          <Btn
            size="xs"
            variant="ghost"
            icon={<PrinterIcon className="size-3.5" />}
            onClick={() => setCardOpen(true)}
          >
            Print card
          </Btn>
        </span>
      </section>
      <PrintProductCardSheet
        open={cardOpen}
        onClose={() => setCardOpen(false)}
        product={product}
        categoryName={categoryName}
        unit={unit}
        currency={currency}
      />
    </>
  );
}

/** The product's figures (`getProductQuickStats`): on hand, available, sold, orders, flow, margin. */
export function ProductFigures({
  stats,
  stocked,
  health,
  unit,
  margin,
  cost,
  currency,
}: {
  readonly stats: ErpResource<QuickStats>;
  readonly stocked: boolean;
  readonly health: StockHealth;
  readonly unit: string;
  readonly margin: number | null;
  readonly cost: number;
  readonly currency: string | undefined;
}) {
  const s = stats.data;
  const failed = stats.error ? (
    <LoadFailed
      quiet={s !== undefined}
      what="the product's figures"
      error={stats.error}
      onRetry={stats.reload}
    />
  ) : null;
  if (!s) return failed ?? <KpiStripSkeleton count={FIGURE_TILES} />;
  const onHand = num(s.stockQty);
  return (
    <>
      {failed}
      <KpiRow label="Product figures" busy={stats.loading}>
        <StatTile
          label="On hand"
          value={`${formatQuantity(onHand)}${unit ? ` ${unit}` : ''}`}
          hint={
            stocked ? (s.branches_only ? 'In your locations' : 'Every warehouse') : 'Not stocked'
          }
          tone={stocked ? HEALTH_TILE[health] : 'neutral'}
        />
        <StatTile
          label="Available"
          value={formatQuantity(num(s.forecastedQty))}
          hint={`${formatQuantity(num(s.total_reserved))} reserved`}
        />
        {!s.branches_only && (
          <>
            <StatTile
              label="Sold"
              value={formatQuantity(num(s.soldQty))}
              hint={`${countOf(num(s.soldOrderCount), 'sale')}, net of returns`}
            />
            <StatTile
              label="Purchase orders"
              value={formatCount(num(s.purchaseOrderCount))}
              hint="Include this product"
            />
          </>
        )}
        <StatTile
          label="Movements"
          value={formatCount(num(s.inCount) + num(s.outCount))}
          hint={`${formatCount(num(s.inCount))} in · ${formatCount(num(s.outCount))} out`}
        />
        {margin !== null ? (
          <StatTile
            label="Margin"
            value={formatMargin(margin)}
            hint={`Cost ${formatMoney(cost, currency)}`}
            tone={marginTone(margin)}
          />
        ) : (
          <StatTile
            label="Serial numbers"
            value={formatCount(num(s.serialCount))}
            hint="Units tracked"
          />
        )}
      </KpiRow>
    </>
  );
}
