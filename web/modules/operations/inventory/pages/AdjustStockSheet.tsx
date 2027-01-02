import { useEffect, useId, useRef, useState, type FormEvent } from 'react';
import { SlidersHorizontalIcon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  Field,
  INPUT_CLS,
  Sheet,
  SheetCancel,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { pickRecordLabel } from '@erp/kit/entity';
import { formatCount, formatMoney, formatQuantity } from '@erp/kit/format';
import { num, str } from '@erp/kit/supplyStock';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { BarcodeScanButton } from '@erp/components/BarcodeScanDialog';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { RecordAutomationBar } from '@erp/components/RecordAutomationBar';
import { RefPicker } from '@erp/components/RefPicker';
import { useTracking } from '@erp/components/productTracking';
import { useDefaultCost } from '../lib/useDefaultCost';
import { useVariantsOf } from '../lib/useVariantsOf';
import { ADJUSTMENT_TYPES, refreshStock } from '../lib/fields';
import { lookupStockBarcode } from '../lib/stockBarcode';
import { stockLevelsOf } from '../lib/stockReads';
import { ADJUST_STOCK_RAIL_ITEMS, AdjustStockTemplateRail } from './adjustStockPresets';
import { BatchInput, parseSerials, SerialEntry, SerialSelect } from './tracking';
import { validateAdjustment, type AdjustmentProblem as Problem } from './adjustStockValidation';

function newId(): string {
  return crypto.randomUUID();
}

export interface AdjustStockSheetProps {
  readonly open: boolean;
  readonly onClose: () => void;
  readonly onSaved?: (() => void) | undefined;
  readonly initialProduct?: string | undefined;
  readonly initialVariant?: string | undefined;
  readonly initialWarehouse?: string | undefined;
  readonly initialType?: string | undefined;
}

/**
 * Slide-over sheet for posting one stock adjustment through `adjustStock`.
 * Reusable from Inventory/Product pages and mounted by `/erp/inventory/adjust`.
 */
export function AdjustStockSheet({
  open,
  onClose,
  onSaved,
  initialProduct = '',
  initialVariant = '',
  initialWarehouse = '',
  initialType,
}: AdjustStockSheetProps) {
  if (!open) return null;
  const key = `${initialProduct}|${initialVariant}|${initialWarehouse}|${initialType ?? ''}`;
  return (
    <AdjustmentForm
      key={key}
      initialProduct={initialProduct}
      initialVariant={initialVariant}
      initialWarehouse={initialWarehouse}
      initialTypeParam={initialType ?? ''}
      onClose={onClose}
      onSaved={onSaved}
    />
  );
}

function AdjustmentForm({
  initialProduct,
  initialVariant,
  initialWarehouse,
  initialTypeParam,
  onClose,
  onSaved,
}: {
  readonly initialProduct: string;
  readonly initialVariant: string;
  readonly initialWarehouse: string;
  readonly initialTypeParam: string;
  readonly onClose: () => void;
  readonly onSaved?: (() => void) | undefined;
}) {
  const toast = useToast();
  const can = useErpCan();
  const currency = useErpCurrency();
  const formId = useId();
  const [productId, setProductId] = useState(initialProduct);
  const [variantId, setVariantId] = useState(initialVariant);
  const [warehouseId, setWarehouseId] = useState(initialWarehouse);
  const [initialWarehouseId, setInitialWarehouseId] = useState(initialWarehouse);
  const warehouseInteracted = useRef(false);
  const autoVariantFor = useRef('');
  const initialType =
    ADJUSTMENT_TYPES.find((entry) => entry.value === initialTypeParam)?.value ?? 'add';
  const [type, setType] = useState(initialType);
  const [unitCost, setUnitCost] = useState('');
  const opening = type === 'opening';
  const defaultCost = useDefaultCost(opening ? productId : '', variantId);
  const openingCost = unitCost.trim() ? Number(unitCost) : defaultCost;
  const [quantity, setQuantity] = useState('');
  const [serialsOut, setSerialsOut] = useState<readonly string[]>([]);
  const [serialsIn, setSerialsIn] = useState('');
  const [batch, setBatch] = useState('');
  const [expiry, setExpiry] = useState('');
  const [note, setNote] = useState('');
  const [presetId, setPresetId] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [invalid, setInvalid] = useState<Problem | null>(null);
  const [failedTries, setFailedTries] = useState(0);
  const [saving, setSaving] = useState(false);
  const submitting = useRef(false);
  const attempt = useRef(newId());
  const formRef = useRef<HTMLFormElement>(null);
  const dirty = Boolean(
    productId !== initialProduct ||
    variantId !== initialVariant ||
    warehouseId !== initialWarehouseId ||
    type !== initialType ||
    unitCost.trim() ||
    quantity.trim() ||
    serialsOut.length ||
    serialsIn.trim() ||
    batch.trim() ||
    expiry ||
    note.trim(),
  );

  useEffect(() => {
    if (failedTries > 0) focusFirstInvalid(formRef.current);
  }, [failedTries]);

  const variants = useVariantsOf(productId);
  const variantRows =
    variants.data?.items.filter((row) => row['is_active'] !== false && !row['archived']) ?? [];
  const variantsError = variants.lastError ?? variants.error;
  const variantReady = Boolean(
    variants.data && !variants.loading && !variantsError && !variants.data.truncated,
  );
  useEffect(() => {
    if (!productId || variantId || autoVariantFor.current === productId) return;
    if (variantReady && variantRows.length === 1 && typeof variantRows[0]?.id === 'string') {
      autoVariantFor.current = productId;
      setVariantId(variantRows[0].id);
    }
  }, [productId, variantId, variantRows, variantReady]);
  const { of: tracking, failed: trackingFailed } = useTracking([productId], [variantId]);
  const tracked = productId && tracking ? tracking(productId, variantId) : null;
  const direction = ADJUSTMENT_TYPES.find((t) => t.value === type);
  const incoming = direction?.incoming ?? true;
  const serials = tracked?.serial ? (incoming ? parseSerials(serialsIn) : serialsOut) : [];
  const qty = tracked?.serial ? serials.length : Number(quantity);
  const stock = useReviewResource(
    productId && warehouseId && can('stocklevel:view')
      ? `entity:StockLevel:adjustment:${productId}`
      : null,
    (signal) => stockLevelsOf([productId], signal),
  );
  const stockError = stock.lastError ?? stock.error;
  const available =
    stock.data?.covered.has(productId) &&
    !stock.loading &&
    !stockError &&
    variantReady &&
    (!variantRows.length || variantId)
      ? stock.data.items
          .filter(
            (row) =>
              str(row['warehouse_id']) === warehouseId &&
              str(row['product_variant_id']) === variantId,
          )
          .reduce((sum, row) => sum + num(row['quantity_on_hand']), 0)
      : null;

  const resetTracking = () => {
    setSerialsOut([]);
    setSerialsIn('');
    setBatch('');
    setExpiry('');
    setInvalid(null);
  };
  const fieldError = (field: NonNullable<Problem['field']>) =>
    invalid?.field === field ? invalid.message : undefined;

  const validate = (): Problem | null =>
    validateAdjustment({
      productId,
      warehouseId,
      hasDirection: Boolean(direction),
      variantReady,
      variantError: variantsError,
      variantTruncated: Boolean(variants.data?.truncated),
      hasVariants: variantRows.length > 0,
      variantId,
      variantIds: variantRows.map((row) => row.id),
      trackingKnown: Boolean(tracking),
      trackingFailed,
      serialTracked: Boolean(tracked?.serial),
      batchTracked: Boolean(tracked?.batch),
      qty,
      opening,
      openingCost,
      serials,
      batch,
    });

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (saving || submitting.current || !can('stocklevel:edit')) return;
    const problem = validate();
    if (problem || !direction) {
      // Ticked serials leaving stock have no single field to carry the message.
      const onField = problem?.field && !(problem.field === 'serials' && !incoming);
      setInvalid(onField ? problem : null);
      setError(onField ? null : (problem?.message ?? null));
      if (onField) setFailedTries((n) => n + 1);
      return;
    }
    submitting.current = true;
    setSaving(true);
    setError(null);
    setInvalid(null);
    try {
      const result = await callErpFunction<{
        readonly status?: string;
        readonly approval_note?: string;
      } | null>('adjustStock', {
        id: attempt.current,
        product_id: productId,
        ...(variantId ? { variant_id: variantId } : {}),
        warehouse_id: warehouseId,
        adjustment_type: direction.value,
        quantity: qty,
        ...(opening ? { unit_cost: openingCost } : {}),
        reason: note.trim() ? `${direction.label} – ${note.trim()}` : direction.label,
        ...(tracked?.serial ? { serial_numbers: serials } : {}),
        ...(tracked?.batch ? { batch_number: batch.trim() } : {}),
        ...(tracked?.batch && incoming && expiry ? { expiry_date: expiry } : {}),
      });
      attempt.current = newId();
      refreshStock();
      if (result?.status === 'pending_approval') {
        toast.push(
          result.approval_note
            ? `The adjustment waits in Approvals. ${result.approval_note}`
            : 'Above your limit: the adjustment waits in Approvals',
          'info',
        );
      } else {
        if (opening) {
          invalidateErpResources('entity:Product:');
          invalidateErpResources('entity:ProductVariant:');
        }
        toast.push('Stock adjusted', 'success');
      }
      if (onSaved) onSaved();
      else onClose();
    } catch (err) {
      setError(
        err instanceof Error && err.message ? err.message : 'The adjustment was not posted.',
      );
    } finally {
      submitting.current = false;
      setSaving(false);
    }
  };

  return (
    <Sheet
      open
      size="lg"
      title="Adjust stock"
      subtitle="Add stock or write it off by hand. Physical recounts go through stock counts instead."
      leading={
        <span aria-hidden="true" className="erp-chip size-8 text-accent">
          <SlidersHorizontalIcon className="size-4" strokeWidth={1.6} />
        </span>
      }
      headerActions={<RecordAutomationBar entity="StockAdjustment" />}
      defaultSideRailOpen sideRailCount={ADJUST_STOCK_RAIL_ITEMS.length}
      sideRail={<AdjustStockTemplateRail activeId={presetId} onPick={(p) => { if (saving) return; setPresetId(p.id); setType(p.type); setUnitCost(''); resetTracking(); if (!note.trim()) setNote(p.defaultNote); }} />}
      dirty={dirty}
      busy={saving}
      discardBody="The stock adjustment details you entered will be lost."
      onClose={onClose}
      footer={
        <>
          <SheetCancel />
          <Btn
            variant="primary"
            type="submit"
            form={formId}
            loading={saving}
            disabled={saving || !can('stocklevel:edit')}
          >
            {saving ? 'Posting…' : 'Post adjustment'}
          </Btn>
        </>
      }
    >
      <form id={formId} ref={formRef} noValidate onSubmit={(e) => void submit(e)} className="flex flex-col gap-5">
        {error && <ErpFormError>{error}</ErpFormError>}
        <fieldset disabled={saving} className="m-0 flex min-w-0 flex-col gap-5 border-0 p-0">
        <section className="flex flex-col gap-3">
          <h3 className={cn(chromeText.xs, 'font-semibold uppercase tracking-wide text-ink3')}>
            What and where
          </h3>
          <div className="grid grid-cols-1 gap-x-5 gap-y-4 sm:grid-cols-2">
            <Field label="Product" required>
              <div className="flex items-center gap-1.5">
                <div className="min-w-0 flex-1">
                  <RefPicker
                    entity="Product" label="Product" name="product_id" required value={productId}
                    onChange={(id) => {
                      setProductId(id); autoVariantFor.current = '';
                      setQuantity(''); setUnitCost(''); setVariantId(''); resetTracking();
                    }}
                  />
                </div>
                <BarcodeScanButton
                  size="sm" label="Scan" title="Scan product or variant barcode"
                  onScanned={(code) => {
                    if (saving) return;
                    void lookupStockBarcode(code).then((hit) => {
                      if (!hit || saving) { if (!hit) toast.push(`No product matched barcode “${code}”.`, 'warn'); return; }
                      setProductId(hit.productId); setVariantId(hit.variantId);
                      setQuantity(''); setUnitCost('');
                      autoVariantFor.current = hit.variantId ? hit.productId : '';
                      resetTracking(); toast.push(`Selected ${hit.label}`, 'success');
                    }).catch(() => toast.push('Could not look up barcode.', 'error'));
                  }}
                />
              </div>
            </Field>
            <Field label="Variant" required={variantRows.length > 0} error={fieldError('variant')}>
              <select
                className={cn(INPUT_CLS, 'erp-select')}
                value={variantId}
                required={variantRows.length > 0}
                disabled={variantRows.length === 0}
                onChange={(e) => { setVariantId(e.target.value); setQuantity(''); setUnitCost(''); resetTracking(); }}
              >
                <option value="">
                  {variantRows.length
                    ? 'Choose a variant…'
                    : !productId
                      ? 'Choose the product first'
                      : variants.data
                        ? 'No variants'
                        : variants.error
                          ? 'Not loaded'
                          : 'Loading variants…'}
                </option>
                {variantRows.map((row) => (
                  <option key={String(row.id)} value={String(row.id)}>
                    {pickRecordLabel(row)}
                  </option>
                ))}
              </select>
            </Field>
            <div
              onPointerDownCapture={() => {
                warehouseInteracted.current = true;
              }}
              onChangeCapture={() => {
                warehouseInteracted.current = true;
              }}
            >
              <Field label="Warehouse" required>
                <RefPicker
                  entity="Warehouse"
                  label="Warehouse"
                  name="warehouse_id"
                  autoSelect="default"
                  required
                  value={warehouseId}
                  onChange={(id) => {
                    if (!warehouseInteracted.current && warehouseId === '' && id !== '')
                      setInitialWarehouseId(id);
                    setWarehouseId(id);
                    setSerialsOut([]);
                    setBatch('');
                    setExpiry('');
                  }}
                />
              </Field>
            </div>
            <Field label="Reason" required>
              <select
                className={cn(INPUT_CLS, 'erp-select')}
                value={type}
                required
                onChange={(e) => {
                  setType(e.target.value);
                  setUnitCost('');
                  resetTracking();
                }}
              >
                <option value="">Choose…</option>
                <optgroup label="Adds stock">
                  {ADJUSTMENT_TYPES.filter((t) => t.incoming).map((t) => (
                    <option key={t.value} value={t.value}>
                      {t.label}
                    </option>
                  ))}
                </optgroup>
                <optgroup label="Removes stock">
                  {ADJUSTMENT_TYPES.filter((t) => !t.incoming).map((t) => (
                    <option key={t.value} value={t.value}>
                      {t.label}
                    </option>
                  ))}
                </optgroup>
              </select>
            </Field>
          </div>
          {variantsError && (
            <LoadFailed
              className="mt-1"
              what="the variants"
              error={variantsError}
              onRetry={variants.reload}
            />
          )}
        </section>

        <section className="flex flex-col gap-3 border-t border-edge pt-4">
          <div className="flex items-center justify-between gap-2">
            <h3 className={cn(chromeText.xs, 'font-semibold uppercase tracking-wide text-ink3')}>
              How much
            </h3>
            {direction ? (
              <span
                className={cn(
                  chromeText.xs,
                  'rounded-full border border-edge bg-surface-75 px-2 py-0.5 font-medium',
                  incoming ? 'text-good' : 'text-warn',
                )}
              >
                {incoming ? 'Adds stock' : 'Removes stock'}
              </span>
            ) : null}
          </div>
          {trackingFailed}
          {stockError && (
            <LoadFailed what="the current stock" error={stockError} onRetry={stock.reload} />
          )}
          {available !== null && (
            <p
              className={cn(
                chromeText.sm,
                'rounded-md border border-edge bg-surface-75 px-3 py-2 text-ink2',
              )}
              role="status"
            >
              On hand {formatQuantity(available)}
              {direction && Number.isFinite(qty) && qty > 0 && (
                <> · After posting {formatQuantity(available + (incoming ? qty : -qty))}</>
              )}
            </p>
          )}
          {tracked?.serial && incoming && (
            <SerialEntry
              value={serialsIn}
              error={fieldError('serials')}
              onChange={(value) => {
                setSerialsIn(value);
                setInvalid(null);
              }}
            />
          )}
          {tracked?.serial &&
            !incoming &&
            (warehouseId ? (
              <SerialSelect
                productId={productId}
                variantId={variantId}
                warehouseId={warehouseId}
                selected={serialsOut}
                onChange={setSerialsOut}
              />
            ) : (
              <p className={cn(chromeText.xs, 'text-ink3')}>
                Pick the warehouse to see its serial numbers.
              </p>
            ))}
          <div className="grid grid-cols-1 gap-x-5 gap-y-4 sm:grid-cols-2">
            {!tracked?.serial && (
              <Field
                label="Quantity"
                required
                hint="Always positive: the reason says whether stock goes up or down."
                error={fieldError('quantity')}
              >
                <TextInput
                  type="number"
                  min={0}
                  step="0.0001"
                  inputMode="decimal"
                  required
                  value={quantity}
                  onChange={(e) => {
                    setQuantity(e.target.value);
                    setInvalid(null);
                  }}
                />
              </Field>
            )}
            {opening && (
              <Field
                label="Opening unit cost"
                required={defaultCost === null}
                error={fieldError('unitCost')}
                hint={
                  defaultCost === null
                    ? 'Enter the value per unit in company currency. Enter 0 for free stock.'
                    : `Leave blank to use the current unit cost of ${defaultCost} in company currency.`
                }
              >
                <TextInput
                  type="number"
                  min={0}
                  max="9999999999.9999"
                  step="0.0001"
                  inputMode="decimal"
                  required={defaultCost === null}
                  value={unitCost}
                  placeholder={defaultCost === null ? '' : String(defaultCost)}
                  onChange={(e) => {
                    setUnitCost(e.target.value);
                    setInvalid(null);
                  }}
                />
              </Field>
            )}
          </div>
          {tracked?.serial && (
            <p
              className={cn(chromeText.xs, 'text-ink3')}
            >{`This product is serial-tracked: the quantity is the number of serials (${formatCount(serials.length)}).`}</p>
          )}
          {opening && tracked?.batch && (
            <p className={cn(chromeText.xs, 'text-ink3')}>
              Post each opening batch separately before the first receipt or issue in this
              warehouse.
            </p>
          )}
          {tracked?.batch && productId && (
            <BatchInput
              productId={productId}
              incoming={incoming}
              value={batch}
              expiry={expiry}
              error={fieldError('batch')}
              onChange={(value) => {
                setBatch(value);
                setInvalid(null);
              }}
              onExpiryChange={setExpiry}
            />
          )}
          {opening &&
            openingCost !== null &&
            Number.isFinite(openingCost) &&
            openingCost >= 0 &&
            Number.isFinite(qty) &&
            qty > 0 && (
              <p className={cn(chromeText.sm, 'text-ink2')}>
                Opening value {formatMoney(qty * openingCost, currency)}
              </p>
            )}
          <Field label="Note">
            <TextInput value={note} onChange={(e) => setNote(e.target.value)} placeholder="What happened" />
          </Field>
        </section>
        </fieldset>
      </form>
    </Sheet>
  );
}
