import { useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { ArrowRightLeftIcon, CopyIcon, TagIcon, Wand2Icon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import type { ErpRecord } from '@erp/kit/entity';
import { countOf, formatMoney, formatQuantity } from '@erp/kit/format';
import { sortRowsBy } from '@erp/kit/sort';
import { num, str } from '@erp/kit/supplyStock';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { ButtonLink } from '@erp/components/ButtonLink';
import { DataTable, type DataTableColumn, type SortValue } from '@erp/components/DataTable';
import { LoadFailed } from '@erp/components/HubParts';
import { useListCursor } from '@erp/components/pageKeys';
import { ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { listedHealth, lowItem } from '../lib/lowStock';
import { healthChipTone, onHandByVariant, variantPrice } from '../lib/product';
import { TextLink } from '../components/links';
import { VariantCompareSheet } from '../components/VariantCompareSheet';
import { useProductLevels, useProductLowStock, useProductVariants } from './ProductDetailParts';

const PRICING_LABEL: Readonly<Record<string, string>> = {
  same: "Product's price",
  extra: 'Price + extra',
  fixed: 'Own price',
};

export function ProductVariantsTab({
  product,
  currency,
  showStock,
}: {
  readonly product: ErpRecord;
  readonly currency: string | undefined;
  readonly showStock: boolean;
}) {
  const id = String(product.id);
  const can = useErpCan();
  const toast = useToast();
  const navigate = useNavigate();
  const canCreate = can('productvariant:create');
  const [duplicatingId, setDuplicatingId] = useState<string | null>(null);
  const [sort, setSort] = useState<SortValue>(undefined);
  const [selectedIds, setSelectedIds] = useState<ReadonlySet<string>>(() => new Set());
  const [compareOpen, setCompareOpen] = useState(false);
  const variants = useProductVariants(id);
  const levels = useProductLevels(id, showStock);
  const lowStock = useProductLowStock(id, showStock);
  const onHand = useMemo(() => onHandByVariant(levels.data?.items ?? []), [levels.data]);
  const rows = useMemo(
    () =>
      sortRowsBy(variants.data?.items ?? [], sort, {
        name: (v) => str(v['name']),
        price: (v) => variantPrice(product, v),
        on_hand: (v) => onHand.get(String(v.id)) ?? 0,
      }),
    [variants.data, sort, product, onHand],
  );
  const openVariant = (variant: ErpRecord) =>
    void navigate(
      `${erpModulePath('catalog', 'variants')}?record=${encodeURIComponent(String(variant.id))}`,
    );
  const { activeKey } = useListCursor(rows, (v) => String(v.id), { onOpen: openVariant });
  const selectedVariants = useMemo(
    () => rows.filter((v) => selectedIds.has(String(v.id))),
    [rows, selectedIds],
  );
  const compareTarget =
    selectedVariants.length >= 2 ? selectedVariants : rows.slice(0, Math.min(rows.length, 6));
  const toggleVariant = (key: string) => {
    setSelectedIds((prev) => {
      const next = new Set(prev);
      if (next.has(key)) next.delete(key);
      else next.add(key);
      return next;
    });
  };
  const toggleAllVariants = () => {
    setSelectedIds((prev) =>
      prev.size === rows.length ? new Set() : new Set(rows.map((v) => String(v.id))),
    );
  };

  const handleDuplicate = async (variantId: string) => {
    if (duplicatingId !== null) return;
    setDuplicatingId(variantId);
    try {
      await callErpFunction('duplicateVariant', { variant_id: variantId });
      invalidateErpResources('entity:ProductVariant:');
      variants.reload();
      toast.push('Variant duplicated.', 'success');
    } catch (err) {
      toast.push(err instanceof Error ? err.message : 'Could not duplicate variant.', 'error');
    } finally {
      setDuplicatingId(null);
    }
  };

  const columns: DataTableColumn<ErpRecord>[] = [
    {
      key: 'name',
      header: 'Variant',
      sortable: true,
      render: (v) => (
        <span className="flex min-w-0 flex-col">
          <span className="truncate font-medium text-ink">{str(v['name']) || 'Variant'}</span>
          {str(v['sku']) && <span className="font-mono text-ink3">{str(v['sku'])}</span>}
        </span>
      ),
    },
    { key: 'barcode', header: 'Barcode', render: (v) => str(v['barcode']) || '—' },
    {
      key: 'pricing_mode',
      header: 'Pricing',
      render: (v) => PRICING_LABEL[str(v['pricing_mode'])] ?? PRICING_LABEL['same'],
    },
    {
      key: 'price',
      header: 'Price',
      align: 'right',
      sortable: true,
      render: (v) => (
        <span className="erp-num">{formatMoney(variantPrice(product, v), currency)}</span>
      ),
    },
    ...(showStock
      ? [
          {
            key: 'on_hand',
            header: 'On hand',
            align: 'right' as const,
            sortable: true,
            render: (v: ErpRecord) => {
              if (levels.error) return '—';
              if (!levels.data) return '…';
              const q = onHand.get(String(v.id)) ?? 0;
              const health = listedHealth(
                q,
                num(v['reorder_level']) || num(product['reorder_level']),
                lowItem(lowStock, (item) => item.variant_id === String(v.id)),
              );
              return (
                <Chip tone={healthChipTone(health)} icon={null} mono>
                  {formatQuantity(q)}
                </Chip>
              );
            },
          },
        ]
      : []),
    {
      key: 'is_active',
      header: 'Status',
      render: (v) =>
        v['is_active'] === false ? (
          <Chip tone="default" icon={null}>
            Inactive
          </Chip>
        ) : (
          <Chip tone="good" icon={null}>
            Active
          </Chip>
        ),
    },
    ...(canCreate
      ? [
          {
            key: 'actions',
            header: 'Actions',
            headerHidden: true,
            align: 'right' as const,
            render: (v: ErpRecord) => {
              const vid = String(v.id);
              return (
                <Btn
                  size="xs"
                  variant="quiet"
                  disabled={duplicatingId !== null && duplicatingId !== vid}
                  aria-busy={duplicatingId === vid || undefined}
                  icon={<CopyIcon className="size-3" />}
                  onClick={() => void handleDuplicate(vid)}
                >
                  {duplicatingId === vid ? 'Cloning…' : 'Duplicate'}
                </Btn>
              );
            },
          },
        ]
      : []),
  ];
  return (
    <ErpStack tight>
      <ErpToolbar
        label="Variant actions"
        start={
          <p className={cn(chromeText.sm, 'text-ink2 tabular-nums')}>
            {variants.data
              ? countOf(variants.data.total, 'variant')
              : variants.error
                ? 'Variants'
                : 'Loading variants…'}
          </p>
        }
        end={
          <>
            {rows.length >= 2 && (
              <Btn
                size="sm"
                variant="ghost"
                icon={<ArrowRightLeftIcon className="size-3.5" />}
                onClick={() => setCompareOpen(true)}
              >
                {selectedVariants.length >= 2
                  ? `Compare (${selectedVariants.length})`
                  : 'Compare variants'}
              </Btn>
            )}
            {canCreate && (
              <ButtonLink
                to={`${erpModulePath('catalog', 'generate-variants')}?product=${encodeURIComponent(id)}`}
                icon={<Wand2Icon aria-hidden="true" className="size-3.5" />}
              >
                Generate variants
              </ButtonLink>
            )}
            {rows.length > 0 && (
              <ButtonLink
                to={`${erpModulePath('catalog', 'labels')}?ids=${encodeURIComponent(id)}`}
                icon={<TagIcon aria-hidden="true" className="size-3.5" />}
              >
                Print labels
              </ButtonLink>
            )}
            <TextLink to={erpModulePath('catalog', 'variants')}>All variants</TextLink>
          </>
        }
      />
      {variants.data && variants.lastError && (
        <RefreshFailed
          quiet
          what="the latest variants"
          error={variants.lastError}
          onRetry={variants.reload}
        />
      )}
      {variants.error && !variants.data ? (
        <LoadFailed
          title="Could not load the variants."
          error={variants.error}
          onRetry={variants.reload}
        />
      ) : (
        <DataTable
          label="Variants"
          columns={columns}
          rows={rows}
          rowKey={(v) => String(v.id)}
          loading={variants.loading && !variants.data}
          sort={sort}
          onSort={setSort}
          activeKey={activeKey}
          onRowActivate={openVariant}
          selection={
            rows.length >= 2
              ? {
                  selected: selectedIds,
                  onToggle: toggleVariant,
                  onToggleAll: toggleAllVariants,
                }
              : undefined
          }
          empty={{
            icon: <Wand2Icon />,
            title: 'No variants',
            hint: 'Sizes, colors and other versions each get their own SKU and stock. Generate them from attributes.',
          }}
        />
      )}
      <VariantCompareSheet
        open={compareOpen}
        onClose={() => setCompareOpen(false)}
        product={product}
        variants={compareTarget}
        onHand={onHand}
        currency={currency}
        showStock={showStock}
      />
    </ErpStack>
  );
}
