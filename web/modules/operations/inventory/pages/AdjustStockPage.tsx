import { useEffect, useRef, useState, type FormEvent } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import { SlidersHorizontalIcon } from 'lucide-react';
import { Btn, chromeText, cn, Field, INPUT_CLS, TextInput, useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { pickRecordLabel } from '@erp/kit/entity';
import { formatCount } from '@erp/kit/format';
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
  const toast = useToast();
  const navigate = useNavigate();
  const [productId, setProductId] = useState('');
  const [variantId, setVariantId] = useState('');
  const [warehouseId, setWarehouseId] = useState('');
  const [initialWarehouseId, setInitialWarehouseId] = useState('');
  const warehouseInteracted = useRef(false);
  const autoVariantFor = useRef('');
  const [params] = useSearchParams();
  const initialType =
    params.get('type') === 'opening' ? 'opening' : (ADJUSTMENT_TYPES[0]?.value ?? 'add');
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
  const attempt = useRef(newId());
  const formRef = useRef<HTMLElement>(null);
  const dirty = Boolean(
    productId ||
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
  const variantRows = variants.data?.items ?? [];
  useEffect(() => {
    if (!productId || variantId || autoVariantFor.current === productId) return;
    const active = variantRows.filter((r) => r['is_active'] !== false && !r['archived']);
    if (active.length === 1 && typeof active[0]?.id === 'string') {
      autoVariantFor.current = productId;
      setVariantId(active[0].id);
    }
  }, [productId, variantId, variantRows]);
  const { of: tracking, failed: trackingFailed } = useTracking([productId], [variantId]);
  const tracked = productId && tracking ? tracking(productId, variantId) : null;
  const direction = ADJUSTMENT_TYPES.find((t) => t.value === type);
  const incoming = direction?.incoming ?? true;
  const serials = tracked?.serial ? (incoming ? parseSerials(serialsIn) : serialsOut) : [];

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
    if (!variants.data)
      return {
        message: variants.error
          ? 'The variants did not load, so the stock could land on the wrong one. Load them again first.'
          : 'Still loading the variants of this product.',
      };
    if (variantRows.length && !variantId)
      return { message: 'Choose the product variant.', field: 'variant' };
    if (!tracking)
      return {
        message: trackingFailed
          ? TRACKING_UNKNOWN
          : 'Still checking whether this product tracks serial numbers or batches.',
      };
    const qty = tracked?.serial ? serials.length : Number(quantity);
    if (!Number.isFinite(qty) || qty <= 0) {
      return tracked?.serial
        ? { message: 'Name the serial number of each unit.', field: 'serials' }
        : { message: 'Enter a quantity above zero.', field: 'quantity' };
    }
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
    if (saving) return;
    const problem = validate();
    if (problem || !direction) {
      // Ticked serials leaving stock have no single field to carry the message.
      const onField = problem?.field && !(problem.field === 'serials' && !incoming);
      setInvalid(onField ? problem : null);
      setError(onField ? null : (problem?.message ?? null));
      if (onField) setFailedTries((n) => n + 1);
      return;
    }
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
        quantity: tracked?.serial ? serials.length : Number(quantity),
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
      <ErpStack as="form" ref={formRef} onSubmit={(e) => void submit(e)} className="max-w-3xl">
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
          {variants.error && !variants.data && (
            <LoadFailed
              className="mt-3"
              what="the variants"
              error={variants.error}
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
                  step="any"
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
              <Btn variant="primary" type="submit" loading={saving}>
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
