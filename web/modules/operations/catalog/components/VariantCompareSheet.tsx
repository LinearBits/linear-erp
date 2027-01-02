import { useMemo, useState } from 'react';
import { ArrowRightLeftIcon, CheckIcon, XIcon } from 'lucide-react';
import { Chip, chromeText, cn } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { formatMoney, formatPercent, formatQuantity } from '@erp/kit/format';
import { num, str } from '@erp/kit/supplyStock';
import { useFieldShown } from '@erp/hooks/useRoleView';
import { ErpSwitch } from '@erp/components/PageKit';
import { Sheet } from '@erp/components/Sheet';
import { variantPrice } from '../lib/product';

export interface VariantCompareRow {
  readonly key: string;
  readonly label: string;
  readonly values: readonly string[];
  readonly differs: boolean;
}

function variantCost(product: ErpRecord, variant: ErpRecord): number {
  const vc = num(variant['cost_price']);
  return vc > 0 ? vc : num(product['cost_price']);
}

function attributeKeys(variants: readonly ErpRecord[]): readonly string[] {
  const keys = new Set<string>();
  for (const variant of variants) {
    const attrs = variant['attributes'];
    if (attrs && typeof attrs === 'object' && !Array.isArray(attrs)) {
      for (const k of Object.keys(attrs as Record<string, unknown>)) keys.add(k);
    }
  }
  return [...keys].sort((a, b) => a.localeCompare(b));
}

/** Builds structured comparison rows across 2+ variants, flagging differences. */
export function buildVariantCompareRows({
  product,
  variants,
  onHand,
  currency,
  showStock,
  showCost = true,
}: {
  readonly product: ErpRecord;
  readonly variants: readonly ErpRecord[];
  readonly onHand: ReadonlyMap<string, number>;
  readonly currency: string | undefined;
  readonly showStock: boolean;
  /** Whether the viewer's roles show what a product costs. */
  readonly showCost?: boolean;
}): readonly VariantCompareRow[] {
  const makeRow = (key: string, label: string, values: string[]): VariantCompareRow => ({
    key,
    label,
    values,
    differs: new Set(values).size > 1,
  });

  const rows: VariantCompareRow[] = [
    makeRow(
      'sku',
      'SKU',
      variants.map((v) => str(v['sku']) || '—'),
    ),
    makeRow(
      'barcode',
      'Barcode',
      variants.map((v) => str(v['barcode']) || '—'),
    ),
    makeRow(
      'price',
      'Selling price',
      variants.map((v) => formatMoney(variantPrice(product, v), currency)),
    ),
    ...(showCost
      ? [
          makeRow(
            'cost',
            'Cost price',
            variants.map((v) => {
              const c = variantCost(product, v);
              return c > 0 ? formatMoney(c, currency) : '—';
            }),
          ),
          makeRow(
            'margin',
            'Gross margin',
            variants.map((v) => {
              const p = variantPrice(product, v);
              const c = variantCost(product, v);
              if (p <= 0 || c <= 0) return '—';
              return formatPercent(((p - c) / p) * 100);
            }),
          ),
        ]
      : []),
    ...(showStock
      ? [
          makeRow(
            'on_hand',
            'On hand',
            variants.map((v) => formatQuantity(onHand.get(String(v.id)) ?? 0)),
          ),
        ]
      : []),
    makeRow(
      'active',
      'Status',
      variants.map((v) => (v['is_active'] === false ? 'Inactive' : 'Active')),
    ),
  ];

  for (const attrKey of attributeKeys(variants)) {
    rows.push(
      makeRow(
        `attr:${attrKey}`,
        attrKey.replace(/[_-]+/g, ' ').replace(/\b\w/g, (c) => c.toUpperCase()),
        variants.map((v) => {
          const attrs = v['attributes'] as Record<string, unknown> | undefined;
          const val = attrs?.[attrKey];
          return val === undefined || val === null || val === '' ? '—' : String(val);
        }),
      ),
    );
  }

  return rows;
}

/**
 * Side-by-side matrix comparing 2+ selected product variants on SKU, barcode,
 * pricing, margin, stock, status, and attributes (ported from archived
 * linear-erp `VariantCompareDialog`).
 */
export function VariantCompareSheet({
  open,
  onClose,
  product,
  variants,
  onHand,
  currency,
  showStock,
}: {
  readonly open: boolean;
  readonly onClose: () => void;
  readonly product: ErpRecord;
  readonly variants: readonly ErpRecord[];
  readonly onHand: ReadonlyMap<string, number>;
  readonly currency: string | undefined;
  readonly showStock: boolean;
}) {
  const showCost = useFieldShown()('product', 'cost_price');
  const [onlyDiffs, setOnlyDiffs] = useState(false);

  const allRows = useMemo(
    () => buildVariantCompareRows({ product, variants, onHand, currency, showStock, showCost }),
    [product, variants, onHand, currency, showStock, showCost],
  );
  const diffCount = allRows.filter((r) => r.differs).length;
  const visibleRows = onlyDiffs ? allRows.filter((r) => r.differs) : allRows;

  return (
    <Sheet
      open={open}
      size="xl"
      onClose={onClose}
      title={`Compare ${variants.length} variants`}
      subtitle={str(product['name']) || 'Product variants'}
    >
      <div className="flex flex-col gap-3">
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-[var(--radius)] border border-edge bg-panel2/50 px-3 py-2">
          <span className={cn(chromeText.xs, 'inline-flex items-center gap-1.5 text-ink2')}>
            <ArrowRightLeftIcon aria-hidden="true" className="size-3.5 text-[var(--eh-ink)]" />
            <span>
              {diffCount} of {allRows.length} properties differ
            </span>
          </span>
          <ErpSwitch label="Show differences only" checked={onlyDiffs} onChange={setOnlyDiffs} />
        </div>

        <div className="overflow-x-auto rounded-[var(--radius)] border border-edge">
          <table className="w-full border-collapse text-start">
            <thead>
              <tr className="border-b border-edge bg-panel2/70">
                <th
                  scope="col"
                  className={cn(
                    chromeText.xs,
                    'sticky start-0 bg-panel2/95 px-3 py-2 text-start font-semibold tracking-wide text-ink3 uppercase',
                  )}
                >
                  Attribute
                </th>
                {variants.map((variant) => (
                  <th
                    key={String(variant.id)}
                    scope="col"
                    className={cn(
                      chromeText.xs,
                      'min-w-32 px-3 py-2 text-start font-semibold text-ink',
                    )}
                  >
                    {str(variant['name']) || str(variant['sku']) || 'Variant'}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {visibleRows.map((row) => (
                <tr
                  key={row.key}
                  className={cn('border-b border-edge/60', row.differs && 'bg-[var(--eh-soft)]')}
                >
                  <th
                    scope="row"
                    className={cn(
                      chromeText.xs,
                      'sticky start-0 bg-panel px-3 py-2 text-start font-medium text-ink2',
                      row.differs && 'bg-[var(--eh-soft)] text-[var(--eh-ink)]',
                    )}
                  >
                    {row.label}
                  </th>
                  {row.values.map((val, idx) => (
                    <td
                      key={`${row.key}-${idx}`}
                      className={cn(chromeText.sm, 'px-3 py-2 text-ink tabular-nums')}
                    >
                      {row.key === 'active' ? (
                        <Chip tone={val === 'Active' ? 'good' : 'default'} icon={null}>
                          <span className="inline-flex items-center gap-1">
                            {val === 'Active' ? (
                              <CheckIcon aria-hidden="true" className="size-3" />
                            ) : (
                              <XIcon aria-hidden="true" className="size-3" />
                            )}
                            {val}
                          </span>
                        </Chip>
                      ) : (
                        val
                      )}
                    </td>
                  ))}
                </tr>
              ))}
              {visibleRows.length === 0 && (
                <tr>
                  <td
                    colSpan={variants.length + 1}
                    className={cn(chromeText.sm, 'px-3 py-6 text-center text-ink3')}
                  >
                    All compared variants match on every tracked attribute.
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
      </div>
    </Sheet>
  );
}
