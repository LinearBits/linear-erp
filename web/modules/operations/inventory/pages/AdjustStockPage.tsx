import { useEffect, useRef, useState, type FormEvent } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import { SlidersHorizontalIcon } from 'lucide-react';
import { Btn, chromeText, cn, Field, INPUT_CLS, TextInput, useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { pickRecordLabel } from '@erp/kit/entity';
import { formatCount, formatMoney, formatQuantity } from '@erp/kit/format';
import { num, str } from '@erp/kit/supplyStock';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { ErpGrid, ErpSection, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { RecordAutomationBar } from '@erp/components/RecordAutomationBar';
import { RefPicker } from '@erp/components/RefPicker';
import { TRACKING_UNKNOWN, useTracking } from '@erp/components/productTracking';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { useDefaultCost } from '../lib/useDefaultCost';
import { useVariantsOf } from '../lib/useVariantsOf';
import { ADJUSTMENT_TYPES, refreshStock } from '../lib/fields';
import { stockLevelsOf } from '../lib/stockReads';
import { BatchInput, parseSerials, SerialEntry, SerialSelect } from './tracking';

function newId(): string {
  return crypto.randomUUID();
}

/** Why the adjustment cannot be posted, and the field to fix when there is one. */
interface Problem {
  readonly message: string;
  readonly field?: 'quantity' | 'serials' | 'batch' | 'unitCost' | 'variant' | undefined;
}

/**
 * One stock adjustment through `adjustStock` (linear-erp `StockAdjustDialog`).
 * A tracked product names what moves: the serial of each unit, or its batch.
 * Above the user's limit the server keeps it pending in Approvals.
 */
export default function AdjustStockPage() {
  const [params] = useSearchParams();
  return <AdjustmentForm key={params.toString()} params={params} />;
}

function AdjustmentForm({ params }: { readonly params: URLSearchParams }) {
  const toast = useToast();
  const navigate = useNavigate();
  const can = useErpCan();
  const currency = useErpCurrency();
  const initialProduct = params.get('product') ?? '';
  const initialVariant = params.get('variant') ?? '';
  const [productId, setProductId] = useState(initialProduct);
  const [variantId, setVariantId] = useState(initialVariant);
  const [warehouseId, setWarehouseId] = useState(params.get('warehouse') ?? '');
  const [initialWarehouseId, setInitialWarehouseId] = useState(warehouseId);
  const warehouseInteracted = useRef(false);
  const autoVariantFor = useRef('');
  const initialType =
    ADJUSTMENT_TYPES.find((entry) => entry.value === params.get('type'))?.value ?? 'add';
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
  const [error, setError] = useState<string | null>(null);
  const [invalid, setInvalid] = useState<Problem | null>(null);
  const [failedTries, setFailedTries] = useState(0);
  const [saving, setSaving] = useState(false);
  const submitting = useRef(false);
  const attempt = useRef(newId());
  const formRef = useRef<HTMLElement>(null);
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
  const { guard, prompt } = useUnsavedChanges(dirty);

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

  const validate = (): Problem | null => {
    if (!productId || !warehouseId || !direction)
      return { message: 'Pick the product, the warehouse, and the reason.' };
    if (!variantReady)
      return {
        message:
          variantsError || variants.data?.truncated
            ? 'The variants did not load, so the stock could land on the wrong one. Load them again first.'
            : 'Still loading the variants of this product.',
      };
    if (
      (variantRows.length && !variantId) ||
      (variantId && !variantRows.some((row) => row.id === variantId))
    )
      return { message: 'Choose the product variant.', field: 'variant' };
    if (!tracking)
      return {
        message: trackingFailed
          ? TRACKING_UNKNOWN
          : 'Still checking whether this product tracks serial numbers or batches.',
      };
    if (!Number.isFinite(qty) || qty <= 0) {
      return tracked?.serial
        ? { message: 'Name the serial number of each unit.', field: 'serials' }
        : { message: 'Enter a quantity above zero.', field: 'quantity' };
    }
    if (qty >= 1e10 || Number(qty.toFixed(4)) !== qty)
      return {
        message: 'Enter a quantity with up to four decimal places within the stock ledger range.',
        field: 'quantity',
      };
    if (
      opening &&
      (openingCost === null ||
        !Number.isFinite(openingCost) ||
        openingCost < 0 ||
        openingCost >= 1e10 ||
        Number(openingCost.toFixed(4)) !== openingCost)
    )
      return {
        message: 'Enter a non-negative unit cost with up to four decimal places.',
        field: 'unitCost',
      };
    if (tracked?.serial && new Set(serials).size !== serials.length)
      return { message: 'A serial number is listed twice.', field: 'serials' };
    if (tracked?.batch && !batch.trim())
      return { message: 'Name the batch the quantity moves in or out of.', field: 'batch' };
    return null;
  };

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
      void navigate(erpModulePath('inventory', 'adjustments'));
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
    <ErpPage
      size="default"
      icon={SlidersHorizontalIcon}
      eyebrow="Inventory"
      title="Adjust stock"
      description="Add stock or write it off by hand. Physical recounts go through stock counts instead."
      actions={<RecordAutomationBar entity="StockAdjustment" />}
    >
      <ErpStack
        as="form"
        ref={formRef}
        noValidate
        onSubmit={(e) => void submit(e)}
        className="max-w-3xl"
      >
        {error && <ErpFormError>{error}</ErpFormError>}
        <ErpSection title="What and where" padded collapsible={false}>
          <ErpGrid min="18rem">
            <Field label="Product" required>
              <RefPicker
                entity="Product"
                label="Product"
                name="product_id"
                required
                value={productId}
                onChange={(id) => {
                  setProductId(id);
                  autoVariantFor.current = '';
                  setQuantity('');
                  setUnitCost('');
                  setVariantId('');
                  resetTracking();
                }}
              />
            </Field>
            <Field label="Variant" required={variantRows.length > 0} error={fieldError('variant')}>
              <select
                className={INPUT_CLS}
                value={variantId}
                required={variantRows.length > 0}
                disabled={variantRows.length === 0}
                onChange={(e) => {
                  setVariantId(e.target.value);
                  setQuantity('');
                  setUnitCost('');
                  resetTracking();
                }}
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
                    if (!warehouseInteracted.current && warehouseId === '' && id !== '') {
                      setInitialWarehouseId(id);
                    }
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
                className={INPUT_CLS}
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
          </ErpGrid>
          {variantsError && (
            <LoadFailed
              className="mt-3"
              what="the variants"
              error={variantsError}
              onRetry={variants.reload}
            />
          )}
        </ErpSection>

        <ErpSection
          title="How much"
          description={direction ? (incoming ? 'Adds stock' : 'Removes stock') : undefined}
          padded
          collapsible={false}
        >
          <ErpStack tight>
            {trackingFailed}
            {stockError && (
              <LoadFailed what="the current stock" error={stockError} onRetry={stock.reload} />
            )}
            {available !== null && (
              <p className={cn(chromeText.sm, 'text-ink2')} role="status">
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
                  className="max-w-40"
                  value={quantity}
                  onChange={(e) => {
                    setQuantity(e.target.value);
                    setInvalid(null);
                  }}
                />
              </Field>
            )}
            {tracked?.serial && (
              <p className={cn(chromeText.xs, 'text-ink3')}>
                {`This product is serial-tracked: the quantity is the number of serials (${formatCount(serials.length)}).`}
              </p>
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
                  className="max-w-40"
                  value={unitCost}
                  placeholder={defaultCost === null ? '' : String(defaultCost)}
                  onChange={(e) => {
                    setUnitCost(e.target.value);
                    setInvalid(null);
                  }}
                />
              </Field>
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
              <TextInput
                value={note}
                onChange={(e) => setNote(e.target.value)}
                placeholder="What happened"
              />
            </Field>
          </ErpStack>
        </ErpSection>

        <ErpToolbar
          label="Adjustment actions"
          end={
            <>
              <Btn
                variant="quiet"
                disabled={saving}
                onClick={() =>
                  guard(() => void navigate(erpModulePath('inventory', 'adjustments')))
                }
              >
                Cancel
              </Btn>
              <Btn
                variant="primary"
                type="submit"
                loading={saving}
                disabled={saving || !can('stocklevel:edit')}
              >
                {saving ? 'Posting…' : 'Post adjustment'}
              </Btn>
            </>
          }
        />
      </ErpStack>
      {prompt}
    </ErpPage>
  );
}
