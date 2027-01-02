import { useEffect, useId, useMemo, useState, type FormEvent } from 'react';
import {
  LockIcon,
  PackageIcon,
  PencilIcon,
  PlusIcon,
  PrinterIcon,
  ShieldCheckIcon,
  SlidersHorizontalIcon,
} from 'lucide-react';
import { Btn, Chip, chromeText, cn, DialogStepTabs, useToast } from '@linearbits/sdk/ui';
import { humanize, pickRecordLabel, type ErpRecord } from '@erp/kit/entity';
import { formatMoney, formatQuantity } from '@erp/kit/format';
import { callErpFunction, getEntity, listEntities, updateEntity } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpRole } from '@erp/hooks/useErpSession';
import { ErpDialog, ErpDialogCancel } from '@erp/components/ErpDialog';
import { PrintHtmlPreview } from '@erp/components/PrintHtmlPreview';
import { errorText } from '../lib/errors';
import { POS_VARIANT_FIELDS } from '../lib/posCatalogReads';
import { refreshRegisterStock } from '../lib/useRegisterStock';
import {
  buildPosProductCardHtml,
  ProductOverviewTab,
  ProductQuickEditTab,
  ProductStockAdjustTab,
  type WarehouseStockRow,
} from './PosProductDetailTabs';
import type { PickedItem } from './usePosCatalog';

type DetailTab = 'overview' | 'edit' | 'stock' | 'label';

function str(v: unknown): string {
  return typeof v === 'string' ? v.trim() : '';
}

/**
 * POS Product Detail, Role-Aware Quick Edit & Stock Adjustment Dialog:
 * launched from the details button on any POS product card.
 */
export function PosProductDetailDialog({
  open,
  product: initialProduct,
  currency,
  currentWarehouseId,
  onAddToCart,
  onUpdated,
  onClose,
}: {
  readonly open: boolean;
  readonly product: ErpRecord;
  readonly currency: string;
  readonly currentWarehouseId: string;
  readonly onAddToCart: (item: PickedItem) => void;
  readonly onUpdated?: (() => void) | undefined;
  readonly onClose: () => void;
}) {
  const can = useErpCan();
  const role = useErpRole();
  const toast = useToast();
  const editFormId = useId();
  const stockFormId = useId();
  const productId = String(initialProduct.id ?? '');

  const canEditProduct = can('products:edit') || can('products:update');
  const canAdjustStock =
    can('stock_adjustments:create') || can('inventory:edit') || can('stock_levels:edit');

  const [tab, setTab] = useState<DetailTab>('overview');

  const fullProduct = useErpResource(
    open && productId ? `pos:product-detail:${productId}` : null,
    (signal) => getEntity('Product', productId, signal),
  );
  const product = fullProduct.data ?? initialProduct;

  const variantsRes = useErpResource(
    open && productId ? `pos:product-detail-variants:${productId}` : null,
    (signal) =>
      listEntities('ProductVariant', {
        filter: { product_id: productId, is_active: true },
        size: 50,
        fields: POS_VARIANT_FIELDS,
        signal,
      }),
  );

  const stockRes = useErpResource(
    open && productId ? `pos:product-detail-stock:${productId}` : null,
    async (signal): Promise<readonly WarehouseStockRow[]> => {
      const [levels, warehouses] = await Promise.all([
        listEntities('StockLevel', {
          filter: { product_id: productId },
          size: 100,
          fields: [
            'id',
            'warehouse_id',
            'product_variant_id',
            'quantity_on_hand',
            'quantity',
            'available_quantity',
            'reserved_quantity',
          ],
          signal,
        }),
        listEntities('Warehouse', {
          filter: { is_active: true },
          size: 50,
          fields: ['id', 'name', 'code'],
          signal,
        }),
      ]);
      const byWh = new Map<string, { onHand: number; reserved: number }>();
      for (const row of levels.items) {
        const wid = str(row['warehouse_id']);
        const onHand = Number(
          row['quantity_on_hand'] ?? row['available_quantity'] ?? row['quantity'] ?? 0,
        );
        const reserved = Number(row['reserved_quantity'] ?? 0);
        const cur = byWh.get(wid) ?? { onHand: 0, reserved: 0 };
        byWh.set(wid, {
          onHand: cur.onHand + (Number.isFinite(onHand) ? onHand : 0),
          reserved: cur.reserved + (Number.isFinite(reserved) ? reserved : 0),
        });
      }
      return warehouses.items
        .map((w) => {
          const wid = String(w.id ?? '');
          const totals = byWh.get(wid) ?? { onHand: 0, reserved: 0 };
          return {
            warehouseId: wid,
            warehouseName: str(w['name']) || str(w['code']) || wid,
            code: str(w['code']),
            onHand: totals.onHand,
            reserved: totals.reserved,
            isCurrent: wid !== '' && wid === currentWarehouseId,
          };
        })
        .toSorted((a, b) => Number(b.isCurrent) - Number(a.isCurrent));
    },
  );

  const [name, setName] = useState('');
  const [price, setPrice] = useState('');
  const [sku, setSku] = useState('');
  const [barcode, setBarcode] = useState('');
  const [taxRate, setTaxRate] = useState('');
  const [unitOfMeasure, setUnitOfMeasure] = useState('');
  const [description, setDescription] = useState('');
  const [availableInPos, setAvailableInPos] = useState(true);
  const [trackInventory, setTrackInventory] = useState(true);
  const [seededSig, setSeededSig] = useState('');
  const [savingEdit, setSavingEdit] = useState(false);
  const [editError, setEditError] = useState<string | null>(null);

  const productSig = `${productId}:${String(product['updated_at'] ?? '')}:${String(product['price'] ?? '')}`;
  useEffect(() => {
    if (!open || productSig === seededSig) return;
    setName(str(product['name']));
    setPrice(
      product['price'] !== undefined && product['price'] !== null ? String(product['price']) : '',
    );
    setSku(str(product['sku']));
    setBarcode(str(product['barcode']));
    setTaxRate(
      product['tax_rate'] !== undefined && product['tax_rate'] !== null
        ? String(product['tax_rate'])
        : '',
    );
    setUnitOfMeasure(str(product['unit_of_measure']));
    setDescription(str(product['description']));
    setAvailableInPos(product['available_in_pos'] !== false);
    setTrackInventory(product['track_inventory'] !== false);
    setSeededSig(productSig);
    setEditError(null);
  }, [open, product, productSig, seededSig]);

  const warehouses = useMemo(() => stockRes.data ?? [], [stockRes.data]);
  const [adjWarehouseId, setAdjWarehouseId] = useState(currentWarehouseId);
  const [adjVariantId, setAdjVariantId] = useState('');
  const [adjType, setAdjType] = useState<'add' | 'remove' | 'opening'>('add');
  const [adjQty, setAdjQty] = useState('');
  const [adjNote, setAdjNote] = useState('');
  const [savingStock, setSavingStock] = useState(false);
  const [stockError, setStockError] = useState<string | null>(null);

  useEffect(() => {
    if (!adjWarehouseId && warehouses.length > 0) {
      setAdjWarehouseId(warehouses[0]?.warehouseId ?? '');
    }
  }, [adjWarehouseId, warehouses]);

  const displayName = pickRecordLabel(product);
  const displayPrice = Number(product['price']);
  const priceLabel = Number.isFinite(displayPrice)
    ? formatMoney(displayPrice, currency || undefined)
    : 'Price unavailable';
  const displayUnit = str(product['unit_of_measure']);
  const displaySku = str(product['sku']);
  const displayBarcode = str(product['barcode']);
  const scanCode = displayBarcode || displaySku;
  const totalOnHand = warehouses.reduce((sum, w) => sum + w.onHand, 0);
  const tracked = product['track_inventory'] !== false;
  const variants = variantsRes.data?.items ?? [];
  const roleLabel = role ? humanize(role) : 'Member';

  const cardPreviewHtml = useMemo(
    () =>
      buildPosProductCardHtml({
        name: displayName,
        sku: displaySku,
        barcode: displayBarcode,
        priceLabel,
        unit: displayUnit,
        description: str(product['description']),
      }),
    [displayName, displaySku, displayBarcode, priceLabel, displayUnit, product],
  );

  const saveEdit = async (e: FormEvent) => {
    e.preventDefault();
    if (!canEditProduct || savingEdit) return;
    if (!name.trim()) return setEditError('Product name is required.');
    const parsedPrice = Number(price);
    if (price.trim() === '' || !Number.isFinite(parsedPrice) || parsedPrice < 0) {
      return setEditError('Enter a valid non-negative selling price.');
    }
    const parsedTax = taxRate.trim() === '' ? null : Number(taxRate);
    if (parsedTax !== null && (!Number.isFinite(parsedTax) || parsedTax < 0 || parsedTax > 100)) {
      return setEditError('Tax rate must be between 0 and 100.');
    }
    setSavingEdit(true);
    setEditError(null);
    try {
      const updatedAt =
        typeof product['updated_at'] === 'string' ? product['updated_at'] : undefined;
      await updateEntity(
        'Product',
        productId,
        {
          name: name.trim(),
          price: parsedPrice,
          sku: sku.trim(),
          barcode: barcode.trim(),
          unit_of_measure: unitOfMeasure.trim() || 'unit',
          description: description.trim(),
          available_in_pos: availableInPos,
          track_inventory: trackInventory,
          ...(parsedTax !== null ? { tax_rate: parsedTax } : {}),
        },
        updatedAt,
      );
      invalidateErpResources('entity:Product:');
      invalidateErpResources('pos:product-detail:');
      invalidateErpResources('pos:prices:');
      fullProduct.reload();
      onUpdated?.();
      toast.push(`Updated ${name.trim()}`, 'success');
      setTab('overview');
    } catch (err) {
      setEditError(errorText(err, 'Could not update product from POS.'));
    } finally {
      setSavingEdit(false);
    }
  };

  const saveStockAdjustment = async (e: FormEvent) => {
    e.preventDefault();
    if (!canAdjustStock || savingStock) return;
    const qty = Number(adjQty);
    if (!adjWarehouseId) return setStockError('Select a warehouse.');
    if (!Number.isFinite(qty) || qty <= 0)
      return setStockError('Enter a quantity greater than zero.');
    setSavingStock(true);
    setStockError(null);
    try {
      await callErpFunction('adjustStock', {
        id: crypto.randomUUID(),
        product_id: productId,
        ...(adjVariantId ? { variant_id: adjVariantId } : {}),
        warehouse_id: adjWarehouseId,
        adjustment_type: adjType,
        quantity: qty,
        reason: adjNote.trim() ? `POS adjustment – ${adjNote.trim()}` : 'POS stock adjustment',
      });
      invalidateErpResources('entity:StockLevel:');
      invalidateErpResources('pos:product-detail-stock:');
      refreshRegisterStock([productId]);
      stockRes.reload();
      onUpdated?.();
      setAdjQty('');
      setAdjNote('');
      toast.push(
        `Stock updated (${adjType === 'remove' ? '−' : '+'}${formatQuantity(qty)})`,
        'success',
      );
      setTab('overview');
    } catch (err) {
      setStockError(errorText(err, 'Could not adjust stock.'));
    } finally {
      setSavingStock(false);
    }
  };

  const printLabel = () => {
    const iframe = document.createElement('iframe');
    iframe.setAttribute('aria-hidden', 'true');
    iframe.style.cssText = 'position:fixed;right:0;bottom:0;width:0;height:0;border:0';
    document.body.appendChild(iframe);
    iframe.onload = () => {
      try {
        iframe.contentWindow?.focus();
        iframe.contentWindow?.print();
      } finally {
        window.setTimeout(() => iframe.remove(), 1000);
      }
    };
    iframe.srcdoc = cardPreviewHtml;
  };

  return (
    <ErpDialog
      open={open}
      onClose={onClose}
      size="large"
      hue="emerald"
      title={displayName}
      subtitle={
        [displaySku, displayBarcode].filter(Boolean).join(' · ') ||
        'Product details & POS quick actions'
      }
      leading={
        <span className="grid size-8 place-items-center rounded-[var(--radius)] bg-[var(--eh-soft)] text-[var(--eh-ink)]">
          <PackageIcon className="size-4" aria-hidden="true" />
        </span>
      }
      footer={
        <>
          <ErpDialogCancel>Close</ErpDialogCancel>
          {tab === 'edit' && canEditProduct ? (
            <Btn
              size="sm"
              variant="primary"
              type="submit"
              form={editFormId}
              loading={savingEdit}
              icon={<PencilIcon className="size-3.5" />}
            >
              {savingEdit ? 'Saving…' : 'Save product'}
            </Btn>
          ) : tab === 'stock' && canAdjustStock ? (
            <Btn
              size="sm"
              variant="primary"
              type="submit"
              form={stockFormId}
              loading={savingStock}
              icon={<SlidersHorizontalIcon className="size-3.5" />}
            >
              {savingStock ? 'Adjusting…' : 'Apply stock change'}
            </Btn>
          ) : tab === 'label' ? (
            <Btn
              size="sm"
              variant="primary"
              icon={<PrinterIcon className="size-3.5" />}
              onClick={printLabel}
            >
              Print card
            </Btn>
          ) : (
            <Btn
              size="sm"
              variant="primary"
              icon={<PlusIcon className="size-3.5" />}
              onClick={() => {
                onAddToCart({ product, variant: null });
                onClose();
              }}
            >
              Add to cart
            </Btn>
          )}
        </>
      }
    >
      <div className="flex flex-col gap-3.5">
        <div className="pos-elev-1 flex flex-wrap items-center justify-between gap-2 rounded-[var(--radius)] border border-edge bg-panel2/50 px-3 py-2">
          <span
            className={cn(chromeText.xs, 'inline-flex items-center gap-1.5 font-medium text-ink')}
          >
            {canEditProduct || canAdjustStock ? (
              <ShieldCheckIcon className="size-3.5 text-good" aria-hidden="true" />
            ) : (
              <LockIcon className="size-3.5 text-ink3" aria-hidden="true" />
            )}
            Role: <strong>{roleLabel}</strong>
          </span>
          <div className="flex flex-wrap items-center gap-1.5">
            <Chip tone={canEditProduct ? 'good' : 'default'} icon={null}>
              {canEditProduct ? 'Can edit product' : 'Product read-only'}
            </Chip>
            <Chip tone={canAdjustStock ? 'good' : 'default'} icon={null}>
              {canAdjustStock ? 'Can adjust stock' : 'Stock read-only'}
            </Chip>
          </div>
        </div>

        <DialogStepTabs
          aria-label="Product detail views"
          value={tab}
          onChange={(v) => setTab(v as DetailTab)}
          items={[
            { id: 'overview', label: 'Details & Stock' },
            { id: 'edit', label: canEditProduct ? 'Quick Edit' : 'Quick Edit (Locked)' },
            { id: 'stock', label: canAdjustStock ? 'Adjust Stock' : 'Stock (Locked)' },
            { id: 'label', label: 'Card & Barcode Preview' },
          ]}
        />

        {tab === 'overview' && (
          <ProductOverviewTab
            product={product}
            displayName={displayName}
            displaySku={displaySku}
            displayUnit={displayUnit}
            priceLabel={priceLabel}
            scanCode={scanCode}
            tracked={tracked}
            totalOnHand={totalOnHand}
            warehouses={warehouses}
            stockLoading={stockRes.loading}
            variants={variants}
            currency={currency}
            onCopyCode={(code) => {
              void navigator.clipboard
                ?.writeText(code)
                .then(() => toast.push(`Copied ${code}`, 'success'))
                .catch(() => undefined);
            }}
            onOpenLabel={() => setTab('label')}
            onAddVariant={(item) => {
              onAddToCart(item);
              onClose();
            }}
          />
        )}

        {tab === 'edit' && (
          <ProductQuickEditTab
            formId={editFormId}
            canEdit={canEditProduct}
            roleLabel={roleLabel}
            currency={currency}
            error={editError}
            name={name}
            price={price}
            sku={sku}
            barcode={barcode}
            taxRate={taxRate}
            unitOfMeasure={unitOfMeasure}
            description={description}
            availableInPos={availableInPos}
            trackInventory={trackInventory}
            onName={setName}
            onPrice={setPrice}
            onSku={setSku}
            onBarcode={setBarcode}
            onTaxRate={setTaxRate}
            onUnit={setUnitOfMeasure}
            onDescription={setDescription}
            onAvailableInPos={setAvailableInPos}
            onTrackInventory={setTrackInventory}
            onSubmit={(e) => void saveEdit(e)}
          />
        )}

        {tab === 'stock' && (
          <ProductStockAdjustTab
            formId={stockFormId}
            canAdjust={canAdjustStock}
            roleLabel={roleLabel}
            error={stockError}
            warehouses={warehouses}
            variants={variants}
            warehouseId={adjWarehouseId}
            variantId={adjVariantId}
            adjType={adjType}
            qty={adjQty}
            note={adjNote}
            onWarehouse={setAdjWarehouseId}
            onVariant={setAdjVariantId}
            onAdjType={setAdjType}
            onQty={setAdjQty}
            onNote={setAdjNote}
            onSubmit={(e) => void saveStockAdjustment(e)}
          />
        )}

        {tab === 'label' && (
          <PrintHtmlPreview
            title={`${displayName} product card preview`}
            badge="Product card · Barcode"
            html={cardPreviewHtml}
            maxWidth="24rem"
            hint="Print this card or scan its Code 128 barcode at any till."
          />
        )}
      </div>
    </ErpDialog>
  );
}
