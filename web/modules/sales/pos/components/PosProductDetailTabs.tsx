import type { FormEvent } from 'react';
import {
  CheckCircle2Icon,
  CopyIcon,
  LockIcon,
  MapPinIcon,
  PlusIcon,
  PrinterIcon,
  WarehouseIcon,
} from 'lucide-react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  Field,
  INPUT_CLS,
  Skeleton,
  TextArea,
  TextInput,
} from '@linearbits/sdk/ui';
import { code128SvgMarkup } from '@erp/kit/code128';
import { pickRecordLabel, type ErpRecord } from '@erp/kit/entity';
import { formatCount, formatMoney, formatQuantity } from '@erp/kit/format';
import { monogram } from '@erp/kit/supplyStock';
import { Barcode } from '@erp/components/Barcode';
import { ErpFormError } from '@erp/components/ErpFormError';
import type { PickedItem } from './usePosCatalog';

export interface WarehouseStockRow {
  readonly warehouseId: string;
  readonly warehouseName: string;
  readonly code: string;
  readonly onHand: number;
  readonly reserved: number;
  readonly isCurrent: boolean;
}

function str(v: unknown): string {
  return typeof v === 'string' ? v.trim() : '';
}

function escapeHtml(raw: string): string {
  return raw
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;');
}

export function buildPosProductCardHtml(input: {
  readonly name: string;
  readonly sku: string;
  readonly barcode: string;
  readonly priceLabel: string;
  readonly unit: string;
  readonly description: string;
}): string {
  const code = input.barcode || input.sku;
  const barcodeSvg = code ? code128SvgMarkup(code, { height: 48, maxWidth: '280px' }) : '';
  return `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8" />
<title>${escapeHtml(input.name)} · Product card</title>
<style>
  body { font-family: ui-sans-serif, system-ui, -apple-system, sans-serif; margin: 0; padding: 20px; background: #fff; color: #111; }
  .card { max-width: 340px; margin: 0 auto; border: 1px solid #d4d4d8; border-radius: 10px; padding: 18px; }
  h1 { margin: 0 0 4px; font-size: 17px; }
  .sku { margin: 0 0 12px; font-family: ui-monospace, monospace; font-size: 12px; color: #52525b; }
  .price { font-size: 24px; font-weight: 700; color: #059669; margin: 10px 0; font-variant-numeric: tabular-nums; }
  .desc { font-size: 12px; color: #52525b; margin: 0 0 14px; line-height: 1.45; }
  .code { border-top: 1px dashed #d4d4d8; padding-top: 12px; text-align: center; }
  .code-text { font-family: ui-monospace, monospace; font-size: 11px; letter-spacing: 0.08em; margin-top: 4px; color: #27272a; }
  @media print { body { padding: 0; } .card { border: 1px solid #ccc; } }
</style>
</head>
<body>
  <div class="card">
    <h1>${escapeHtml(input.name)}</h1>
    ${input.sku ? `<p class="sku">SKU: ${escapeHtml(input.sku)}</p>` : ''}
    <div class="price">${escapeHtml(input.priceLabel)}${input.unit ? `<span style="font-size:13px;font-weight:500;color:#71717a">/${escapeHtml(input.unit)}</span>` : ''}</div>
    ${input.description ? `<p class="desc">${escapeHtml(input.description)}</p>` : ''}
    ${barcodeSvg ? `<div class="code">${barcodeSvg}<div class="code-text">${escapeHtml(code)}</div></div>` : ''}
  </div>
</body>
</html>`;
}

export function ProductOverviewTab({
  product,
  displayName,
  displaySku,
  displayUnit,
  priceLabel,
  scanCode,
  tracked,
  totalOnHand,
  warehouses,
  stockLoading,
  variants,
  currency,
  onCopyCode,
  onOpenLabel,
  onAddVariant,
}: {
  readonly product: ErpRecord;
  readonly displayName: string;
  readonly displaySku: string;
  readonly displayUnit: string;
  readonly priceLabel: string;
  readonly scanCode: string;
  readonly tracked: boolean;
  readonly totalOnHand: number;
  readonly warehouses: readonly WarehouseStockRow[];
  readonly stockLoading: boolean;
  readonly variants: readonly ErpRecord[];
  readonly currency: string;
  readonly onCopyCode: (code: string) => void;
  readonly onOpenLabel: () => void;
  readonly onAddVariant: (item: PickedItem) => void;
}) {
  return (
    <div className="flex flex-col gap-3.5">
      <div className="pos-elev-1 flex flex-wrap items-center justify-between gap-3 rounded-[var(--radius)] border border-edge bg-panel p-3.5">
        <div className="flex min-w-0 flex-1 items-center gap-3">
          <div className="grid size-14 shrink-0 place-items-center overflow-hidden rounded-[var(--radius)] border border-edge bg-panel2">
            {str(product['image_url']) ? (
              <img src={str(product['image_url'])} alt="" className="size-full object-cover" />
            ) : (
              <span className="text-lg font-semibold text-[var(--eh-ink)]">
                {monogram(displayName)}
              </span>
            )}
          </div>
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-1.5">
              <span className={cn(chromeText.sm, 'font-semibold text-ink')}>
                <bdi dir="auto">{displayName}</bdi>
              </span>
              <Chip
                tone={!tracked ? 'accent' : totalOnHand <= 0 ? 'bad' : totalOnHand <= 5 ? 'warn' : 'good'}
                icon={null}
              >
                {!tracked
                  ? 'Available (Service)'
                  : totalOnHand <= 0
                    ? 'Out of stock'
                    : `${formatQuantity(totalOnHand)}${displayUnit ? ` ${displayUnit}` : ''} in stock`}
              </Chip>
            </div>
            <p className={cn(chromeText.xs, 'm-0 mt-0.5 text-ink3')}>
              {[
                displaySku ? `SKU ${displaySku}` : '',
                displayUnit ? `Unit: ${displayUnit}` : '',
                product['tax_rate'] !== undefined && product['tax_rate'] !== null
                  ? `Tax ${Number(product['tax_rate'])}%`
                  : '',
              ]
                .filter(Boolean)
                .join(' · ') || 'Standard POS catalog item'}
            </p>
            {str(product['description']) && (
              <p className={cn(chromeText.xs, 'm-0 mt-1 text-ink2')}>
                {str(product['description'])}
              </p>
            )}
          </div>
        </div>
        <div className="shrink-0 text-end">
          <p className="pos-money--price erp-num m-0 text-2xl font-bold tracking-tight">
            {priceLabel}
          </p>
          {displayUnit && <p className={cn(chromeText.xs, 'm-0 text-ink3')}>per {displayUnit}</p>}
        </div>
      </div>

      {scanCode && (
        <div className="pos-elev-1 flex flex-wrap items-center justify-between gap-3 rounded-[var(--radius)] border border-edge bg-panel2/40 p-3">
          <div className="min-w-0">
            <p className={cn(chromeText.xs, 'm-0 font-semibold text-ink')}>Scannable barcode</p>
            <p className={cn(chromeText.xs, 'm-0 mt-0.5 font-mono text-ink3')}>{scanCode}</p>
            <div className="mt-2 flex flex-wrap gap-1.5">
              <Btn size="xs" variant="ghost" icon={<CopyIcon className="size-3" />} onClick={() => onCopyCode(scanCode)}>
                Copy code
              </Btn>
              <Btn size="xs" variant="ghost" icon={<PrinterIcon className="size-3" />} onClick={onOpenLabel}>
                Preview card
              </Btn>
            </div>
          </div>
          <Barcode value={scanCode} showText height={42} className="h-10 max-w-52" />
        </div>
      )}

      <div className="flex flex-col gap-1.5">
        <div className="flex items-center justify-between gap-2">
          <span className={cn(chromeText.xs, 'inline-flex items-center gap-1.5 font-semibold text-ink')}>
            <WarehouseIcon className="size-3.5 text-ink3" aria-hidden="true" />
            Warehouse stock
          </span>
          <span className={cn(chromeText.xs, 'tabular-nums text-ink3')}>
            {tracked ? `${formatCount(totalOnHand)} total on hand` : 'Inventory not tracked'}
          </span>
        </div>
        {stockLoading ? (
          <Skeleton className="h-16 w-full" ariaLabel="Loading warehouse stock" />
        ) : warehouses.length === 0 ? (
          <p className={cn(chromeText.xs, 'm-0 rounded-[var(--radius)] border border-edge bg-panel2/40 px-3 py-2 text-ink3')}>
            No active warehouses found.
          </p>
        ) : (
          <ul className="m-0 flex list-none flex-col gap-1.5 p-0">
            {warehouses.map((row) => (
              <li
                key={row.warehouseId}
                className={cn(
                  'pos-elev-1 flex items-center justify-between gap-2 rounded-[var(--radius)] border px-3 py-2',
                  row.isCurrent ? 'border-[var(--eh-line)] bg-[var(--eh-soft)]/50' : 'border-edge bg-panel',
                )}
              >
                <span className={cn(chromeText.xs, 'inline-flex items-center gap-1.5 font-medium text-ink')}>
                  {row.isCurrent && <MapPinIcon className="size-3 text-[var(--eh-ink)]" aria-hidden="true" />}
                  {row.warehouseName}
                  {row.isCurrent && (
                    <span className="rounded bg-[var(--eh-soft-2)] px-1.5 py-0.5 text-[var(--eh-ink)]">
                      This register
                    </span>
                  )}
                </span>
                <span
                  className={cn(
                    chromeText.xs,
                    'inline-flex items-center gap-1 rounded-full border px-2 py-0.5 font-semibold tabular-nums',
                    row.onHand <= 0
                      ? 'border-bad/30 bg-badbg/80 text-bad'
                      : row.onHand <= 5
                        ? 'border-warn/30 bg-warnbg/80 text-warn'
                        : 'border-good/30 bg-goodbg/80 text-good',
                  )}
                >
                  {row.onHand <= 0 ? 'Out of stock' : `${formatQuantity(row.onHand)} in stock`}
                  {row.reserved > 0 ? ` · ${formatQuantity(row.reserved)} rsv` : ''}
                </span>
              </li>
            ))}
          </ul>
        )}
      </div>

      {variants.length > 0 && (
        <div className="flex flex-col gap-1.5">
          <p className={cn(chromeText.xs, 'm-0 font-semibold text-ink')}>Variants ({variants.length})</p>
          <ul className="pos-scroll m-0 flex max-h-40 list-none flex-col gap-1 overflow-y-auto p-0">
            {variants.map((v) => {
              const vPrice = Number(v['price'] ?? product['price']);
              return (
                <li
                  key={String(v.id)}
                  className="flex items-center justify-between gap-2 rounded-[var(--radius)] border border-edge bg-panel px-3 py-1.5"
                >
                  <div className="min-w-0">
                    <span className={cn(chromeText.xs, 'block truncate font-medium text-ink')}>
                      {pickRecordLabel(v)}
                    </span>
                    <span className={cn(chromeText.xs, 'block truncate font-mono text-ink3')}>
                      {[str(v['sku']), str(v['barcode'])].filter(Boolean).join(' · ') || 'No code'}
                    </span>
                  </div>
                  <div className="flex shrink-0 items-center gap-2">
                    <span className={cn(chromeText.xs, 'pos-money--price font-semibold tabular-nums')}>
                      {Number.isFinite(vPrice) ? formatMoney(vPrice, currency || undefined) : '—'}
                    </span>
                    <Btn
                      size="xs"
                      variant="ghost"
                      icon={<PlusIcon className="size-3" />}
                      onClick={() => onAddVariant({ product, variant: v })}
                    >
                      Add
                    </Btn>
                  </div>
                </li>
              );
            })}
          </ul>
        </div>
      )}
    </div>
  );
}

export function ProductQuickEditTab({
  formId,
  canEdit,
  roleLabel,
  currency,
  error,
  name,
  price,
  sku,
  barcode,
  taxRate,
  unitOfMeasure,
  description,
  availableInPos,
  trackInventory,
  onName,
  onPrice,
  onSku,
  onBarcode,
  onTaxRate,
  onUnit,
  onDescription,
  onAvailableInPos,
  onTrackInventory,
  onSubmit,
}: {
  readonly formId: string;
  readonly canEdit: boolean;
  readonly roleLabel: string;
  readonly currency: string;
  readonly error: string | null;
  readonly name: string;
  readonly price: string;
  readonly sku: string;
  readonly barcode: string;
  readonly taxRate: string;
  readonly unitOfMeasure: string;
  readonly description: string;
  readonly availableInPos: boolean;
  readonly trackInventory: boolean;
  readonly onName: (v: string) => void;
  readonly onPrice: (v: string) => void;
  readonly onSku: (v: string) => void;
  readonly onBarcode: (v: string) => void;
  readonly onTaxRate: (v: string) => void;
  readonly onUnit: (v: string) => void;
  readonly onDescription: (v: string) => void;
  readonly onAvailableInPos: (v: boolean) => void;
  readonly onTrackInventory: (v: boolean) => void;
  readonly onSubmit: (e: FormEvent) => void;
}) {
  if (!canEdit) {
    return (
      <div className="flex flex-col items-center gap-2 rounded-[var(--radius)] border border-dashed border-edge bg-panel2/40 p-6 text-center">
        <LockIcon className="size-6 text-ink3" aria-hidden="true" />
        <p className={cn(chromeText.sm, 'm-0 font-medium text-ink')}>
          Quick edit requires product edit permission
        </p>
        <p className={cn(chromeText.xs, 'm-0 max-w-sm text-ink3')}>
          Your current role (<strong>{roleLabel}</strong>) can view product details at the till, but
          cannot modify catalog prices or barcodes.
        </p>
      </div>
    );
  }
  return (
    <form id={formId} onSubmit={onSubmit} className="grid grid-cols-1 gap-3 sm:grid-cols-2">
      {error && (
        <div className="sm:col-span-2">
          <ErpFormError>{error}</ErpFormError>
        </div>
      )}
      <Field label="Product name" required className="sm:col-span-2">
        <TextInput name="pos_edit_name" value={name} onChange={(e) => onName(e.target.value)} required />
      </Field>
      <Field label={`Selling price (${currency || 'default'})`} required>
        <TextInput
          name="pos_edit_price"
          type="number"
          inputMode="decimal"
          min="0"
          step="any"
          value={price}
          onChange={(e) => onPrice(e.target.value)}
          className="pos-money--price font-semibold tabular-nums"
          required
        />
      </Field>
      <Field label="Tax rate (%)">
        <TextInput
          name="pos_edit_tax_rate"
          type="number"
          inputMode="decimal"
          min="0"
          max="100"
          step="any"
          value={taxRate}
          placeholder="Default tax"
          onChange={(e) => onTaxRate(e.target.value)}
        />
      </Field>
      <Field label="SKU">
        <TextInput name="pos_edit_sku" value={sku} onChange={(e) => onSku(e.target.value)} className="font-mono" />
      </Field>
      <Field label="Barcode">
        <TextInput name="pos_edit_barcode" value={barcode} onChange={(e) => onBarcode(e.target.value)} className="font-mono" />
      </Field>
      <Field label="Unit of measure">
        <TextInput name="pos_edit_uom" value={unitOfMeasure} placeholder="unit, kg, box…" onChange={(e) => onUnit(e.target.value)} />
      </Field>
      <div className="flex flex-col justify-center gap-2 pt-2">
        <label className="flex cursor-pointer items-center gap-2 text-xs text-ink">
          <input
            type="checkbox"
            checked={availableInPos}
            onChange={(e) => onAvailableInPos(e.target.checked)}
            className="size-4 accent-[var(--accent)]"
          />
          Available in POS
        </label>
        <label className="flex cursor-pointer items-center gap-2 text-xs text-ink">
          <input
            type="checkbox"
            checked={trackInventory}
            onChange={(e) => onTrackInventory(e.target.checked)}
            className="size-4 accent-[var(--accent)]"
          />
          Track inventory stock
        </label>
      </div>
      <Field label="Description" className="sm:col-span-2">
        <TextArea name="pos_edit_description" rows={2} value={description} onChange={(e) => onDescription(e.target.value)} />
      </Field>
    </form>
  );
}

export function ProductStockAdjustTab({
  formId,
  canAdjust,
  roleLabel,
  error,
  warehouses,
  variants,
  warehouseId,
  variantId,
  adjType,
  qty,
  note,
  onWarehouse,
  onVariant,
  onAdjType,
  onQty,
  onNote,
  onSubmit,
}: {
  readonly formId: string;
  readonly canAdjust: boolean;
  readonly roleLabel: string;
  readonly error: string | null;
  readonly warehouses: readonly WarehouseStockRow[];
  readonly variants: readonly ErpRecord[];
  readonly warehouseId: string;
  readonly variantId: string;
  readonly adjType: 'add' | 'remove' | 'opening';
  readonly qty: string;
  readonly note: string;
  readonly onWarehouse: (v: string) => void;
  readonly onVariant: (v: string) => void;
  readonly onAdjType: (v: 'add' | 'remove' | 'opening') => void;
  readonly onQty: (v: string) => void;
  readonly onNote: (v: string) => void;
  readonly onSubmit: (e: FormEvent) => void;
}) {
  if (!canAdjust) {
    return (
      <div className="flex flex-col items-center gap-2 rounded-[var(--radius)] border border-dashed border-edge bg-panel2/40 p-6 text-center">
        <LockIcon className="size-6 text-ink3" aria-hidden="true" />
        <p className={cn(chromeText.sm, 'm-0 font-medium text-ink')}>
          Stock adjustment requires inventory permission
        </p>
        <p className={cn(chromeText.xs, 'm-0 max-w-sm text-ink3')}>
          Your current role (<strong>{roleLabel}</strong>) cannot post stock adjustments from the
          POS till.
        </p>
      </div>
    );
  }
  return (
    <form id={formId} onSubmit={onSubmit} className="grid grid-cols-1 gap-3 sm:grid-cols-2">
      {error && (
        <div className="sm:col-span-2">
          <ErpFormError>{error}</ErpFormError>
        </div>
      )}
      <Field label="Warehouse" required>
        <select
          name="pos_stock_warehouse"
          value={warehouseId}
          onChange={(e) => onWarehouse(e.target.value)}
          className={cn(INPUT_CLS, 'erp-select')}
          required
        >
          {warehouses.map((w) => (
            <option key={w.warehouseId} value={w.warehouseId}>
              {w.warehouseName} ({formatQuantity(w.onHand)} on hand)
            </option>
          ))}
        </select>
      </Field>
      <Field label="Adjustment" required>
        <select
          name="pos_stock_type"
          value={adjType}
          onChange={(e) => onAdjType(e.target.value as 'add' | 'remove' | 'opening')}
          className={cn(INPUT_CLS, 'erp-select')}
        >
          <option value="add">Add stock (+)</option>
          <option value="remove">Remove stock (−)</option>
          <option value="opening">Opening stock (+)</option>
        </select>
      </Field>
      {variants.length > 0 && (
        <Field label="Variant (optional)" className="sm:col-span-2">
          <select
            name="pos_stock_variant"
            value={variantId}
            onChange={(e) => onVariant(e.target.value)}
            className={cn(INPUT_CLS, 'erp-select')}
          >
            <option value="">Base product</option>
            {variants.map((v) => (
              <option key={String(v.id)} value={String(v.id)}>
                {pickRecordLabel(v)}
              </option>
            ))}
          </select>
        </Field>
      )}
      <Field label="Quantity" required>
        <TextInput
          name="pos_stock_qty"
          type="number"
          inputMode="decimal"
          min="0.001"
          step="any"
          placeholder="e.g. 25"
          value={qty}
          onChange={(e) => onQty(e.target.value)}
          required
        />
      </Field>
      <Field label="Reason / Note">
        <TextInput
          name="pos_stock_note"
          placeholder="Counted on shelf at register"
          value={note}
          onChange={(e) => onNote(e.target.value)}
        />
      </Field>
      <div className="sm:col-span-2 flex items-center gap-1.5 rounded-[var(--radius)] border border-good/30 bg-goodbg/50 px-3 py-2 text-xs text-good">
        <CheckCircle2Icon className="size-3.5 shrink-0" aria-hidden="true" />
        Updates warehouse stock immediately and refreshes POS product card badges.
      </div>
    </form>
  );
}
