import { useLayoutEffect, useRef, useState } from 'react';
import { CopyIcon, PlusIcon, Trash2Icon } from 'lucide-react';
import { Btn, cn, Field, INPUT_CLS, TextInput } from '@linearbits/sdk/ui';
import { ErpSection } from '@erp/components/PageKit';
import { RefPicker } from '@erp/components/RefPicker';
import { UnitSelect, UnitsNote } from '@erp/components/UnitSelect';
import { formatMoney } from '@erp/kit/format';
import { packLabel, priceIn, type ItemUnit } from '@erp/kit/itemUnits';
import { ListPriceNote } from './ListPriceNote';
import { validDraftQuantity } from '../lib/lineDraft';
import type { DraftLinesState } from './useDraftLines';
import './purchaseDraft.css';

/** "Unit price (USD)", or "Price of a Case of 12 (USD)". */
export function priceLabel(pack: ItemUnit | null, currency: string | undefined): string {
  const what = pack ? `Price of a ${packLabel(pack)}` : 'Unit price';
  return currency ? `${what} (${currency})` : what;
}

export function DraftLines({ draft, currency }: { draft: DraftLinesState; currency?: string }) {
  const { kind, lines, variants: lookup, byProduct, removed } = draft;
  const root = useRef<HTMLDivElement>(null);
  const [focusKey, setFocusKey] = useState('');
  const overrides =
    kind === 'purchase' ? lines.filter((line) => line.typed !== null && line.listed) : [];
  const lookupError =
    lookup.error ??
    lookup.lastError ??
    (lookup.data?.truncated ? 'The variant list is incomplete. Check it again.' : null);
  useLayoutEffect(() => {
    if (!focusKey) return;
    root.current
      ?.querySelector<HTMLElement>(
        `[data-line="${focusKey}"] :is(input:not([type="hidden"]),button[aria-haspopup])`,
      )
      ?.focus();
    setFocusKey('');
  }, [focusKey]);
  return (
    <ErpSection
      title={kind === 'purchase' ? 'Order lines' : 'Lines'}
      count={lines.length}
      actions={
        <div className="flex flex-wrap items-center gap-1">
          {overrides.length > 0 && (
            <Btn
              type="button"
              size="sm"
              variant="quiet"
              onClick={() => overrides.forEach((line) => draft.update(line.key, { typed: null }))}
            >
              Use all supplier prices
            </Btn>
          )}
          <Btn
            type="button"
            size="sm"
            icon={<PlusIcon className="size-4" />}
            onClick={() => setFocusKey(draft.add())}
          >
            Add line
          </Btn>
        </div>
      }
    >
      <div ref={root} className="erp-draft-lines">
        {lines.map((line, index) => {
          const variants = byProduct(line.product);
          const activeVariants = variants.filter((v) => v['is_active'] !== false && !v['archived']);
          const update = (patch: Partial<typeof line>) => draft.update(line.key, patch);
          const amount = Number(line.price) * Number(line.quantity);
          const missingVariant =
            variants.length > 0 && !activeVariants.some((v) => v.id === line.variant);
          return (
            <div
              data-line={line.key}
              key={line.key}
              role="group"
              aria-label={`Line ${index + 1}`}
              className="erp-draft-row"
            >
              <div className="erp-draft-row-heading">
                <span>Line {index + 1}</span>
                {kind === 'purchase' &&
                  currency &&
                  line.price.trim() &&
                  Number(line.quantity) > 0 &&
                  Number.isFinite(amount) &&
                  amount >= 0 && (
                    <span translate="no" className="erp-num ms-auto font-medium text-ink">
                      {formatMoney(amount, currency)}
                    </span>
                  )}
                {kind === 'purchase' && (
                  <Btn
                    type="button"
                    size="xs"
                    variant="ghost"
                    aria-label={`Duplicate line ${index + 1}`}
                    disabled={!line.product}
                    onClick={() => {
                      const key = draft.add();
                      const { product, variant, quantity, unit, typed } = line;
                      draft.update(key, { product, variant, quantity, unit, typed });
                      setFocusKey(key);
                    }}
                    icon={<CopyIcon className="size-3.5" />}
                  />
                )}
                <Btn
                  type="button"
                  size="xs"
                  variant="ghost"
                  aria-label="Remove line"
                  disabled={lines.length === 1}
                  onClick={() => {
                    const next = lines[index + 1] ?? lines[index - 1];
                    if (next) setFocusKey(next.key);
                    draft.remove(index);
                  }}
                  icon={<Trash2Icon className="size-3.5" />}
                />
              </div>
              <div className="erp-draft-row-fields" data-kind={kind}>
                <div className="grid gap-2">
                  <Field
                    label="Product"
                    required
                    className={
                      !line.product ||
                      (line.variant && !variants.length) ||
                      (line.unit && !line.pack)
                        ? 'erp-draft-missing'
                        : undefined
                    }
                  >
                    <RefPicker
                      name="product"
                      label="Product"
                      entity="Product"
                      required
                      value={line.product}
                      onChange={(product) =>
                        update({ product, variant: '', unit: '', typed: null })
                      }
                    />
                  </Field>
                  {variants.length > 0 && (
                    <Field label="Variant" required>
                      <select
                        className={cn(INPUT_CLS, 'erp-select')}
                        required
                        value={line.variant}
                        onChange={(e) =>
                          update({
                            variant: e.target.value,
                            unit: '',
                            ...(kind === 'purchase' && line.variant ? { typed: null } : {}),
                          })
                        }
                        data-incomplete={kind === 'purchase' && missingVariant ? true : undefined}
                      >
                        <option value="" disabled>
                          {activeVariants.length ? 'Choose a variant' : 'No active variants'}
                        </option>
                        {activeVariants.map((v) => (
                          <option key={v.id} value={v.id}>
                            {String(v['name'] || v['sku'] || v.id)}
                          </option>
                        ))}
                      </select>
                    </Field>
                  )}
                </div>
                <div className="grid min-w-0 content-start gap-1">
                  <Field label="Quantity" required>
                    <TextInput
                      type="number"
                      inputMode="decimal"
                      required
                      min="0.0001"
                      step="0.0001"
                      value={line.quantity}
                      data-incomplete={
                        kind === 'purchase' && !validDraftQuantity(line.quantity) ? true : undefined
                      }
                      onChange={(e) => update({ quantity: e.target.value })}
                    />
                  </Field>
                  <UnitSelect
                    label={`Unit of line ${index + 1}`}
                    value={line.unit}
                    units={line.units}
                    own={line.own}
                    onChange={(name) => {
                      const next = line.units.find((unit) => unit.name === name) ?? null;
                      update({
                        unit: name,
                        typed: line.typed === null ? null : priceIn(line.typed, line.pack, next),
                      });
                    }}
                  />
                  <UnitsNote count={Number(line.quantity)} unit={line.pack} own={line.own} />
                </div>

                {kind === 'purchase' && (
                  <div>
                    <Field label={priceLabel(line.pack, currency)} required>
                      <TextInput
                        type="number"
                        inputMode="decimal"
                        required
                        min="0"
                        step="0.0001"
                        value={line.price}
                        data-incomplete={
                          !line.price.trim() ||
                          !Number.isFinite(Number(line.price)) ||
                          Number(line.price) < 0 ||
                          undefined
                        }
                        onChange={(e) => update({ typed: e.target.value })}
                      />
                    </Field>
                    <ListPriceNote
                      listed={line.listed}
                      unit={line.pack}
                      typed={line.typed}
                      onUse={() => update({ typed: null })}
                    />
                  </div>
                )}
              </div>
              {variants.length > 0 && !activeVariants.length && (
                <p role="status" className="mt-2 text-xs text-warn">
                  No active variants. Choose another product.
                </p>
              )}
            </div>
          );
        })}
      </div>
      {removed && (
        <div
          role="status"
          className="flex flex-wrap items-center justify-between gap-2 border-t border-edge px-3 py-2 text-xs text-ink2"
        >
          Line {removed.index + 1} removed
          <Btn
            type="button"
            size="xs"
            variant="quiet"
            onClick={() => {
              setFocusKey(removed.line.key);
              draft.restore();
            }}
          >
            Undo
          </Btn>
        </div>
      )}
      {draft.priceError && (
        <p role="status" className="m-0 border-t border-edge p-3 text-sm text-warn">
          The supplier’s price list could not be read. Enter the prices by hand.
        </p>
      )}
      {draft.productIds.length > 0 &&
        (lookupError ? (
          <div
            role="alert"
            className="flex flex-wrap items-center justify-between gap-2 border-t border-edge p-3 text-sm text-bad"
          >
            {lookupError}
            <Btn type="button" size="sm" onClick={lookup.reload}>
              Retry variants
            </Btn>
          </div>
        ) : (
          !lookup.data && (
            <p role="status" className="p-3 text-sm text-ink2">
              Checking product variants…
            </p>
          )
        ))}
    </ErpSection>
  );
}
