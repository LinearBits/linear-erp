import { useEffect, type Ref } from 'react';
import { Trash2Icon } from 'lucide-react';
import { Btn, chromeText, cn, Field, INPUT_CLS, TextInput } from '@linearbits/sdk/ui';
import { pickRecordLabel } from '@erp/kit/entity';
import { formatMoney, formatQuantity } from '@erp/kit/format';
import { priceIn, type ItemUnit } from '@erp/kit/itemUnits';
import { useDefaultCost } from '../lib/useDefaultCost';
import { useVariantsOf } from '../lib/useVariantsOf';
import { RefPicker } from '@erp/components/RefPicker';
import { UnitSelect } from '@erp/components/UnitSelect';
import {
  EMPTY_ENTRY,
  entryQuantity,
  quickAmount,
  type QuickLine,
  type ReceiveField,
  type Tracked,
} from '../lib/receive';
import { BatchInput, SerialEntry } from './tracking';

export function QuickLineRow({
  line,
  index,
  tracked,
  units,
  own,
  currency,
  canRemove,
  onChange,
  onRemove,
  onDuplicate,
  onDefaultCost,
  itemRef,
  problemAt,
}: {
  readonly line: QuickLine;
  readonly index: number;
  readonly tracked: Tracked;
  /** What the item can be counted in besides `own`, its own unit. */
  readonly units: readonly ItemUnit[];
  readonly own: string;
  readonly currency: string | undefined;
  readonly canRemove: boolean;
  readonly onChange: (patch: Partial<QuickLine>) => void;
  readonly onRemove: () => void;
  readonly onDuplicate: () => void;
  readonly onDefaultCost: (cost: number | null) => void;
  /** Takes the line's item finder, so a new line can be focused. */
  readonly itemRef?: Ref<HTMLInputElement> | undefined;
  /** What is wrong with one of the line's fields, if anything. */
  readonly problemAt: (field: ReceiveField) => string | undefined;
}) {
  const variants = useVariantsOf(line.productId);
  const defaultCost = useDefaultCost(line.productId, line.variantId);
  const variantRows = variants.data?.items ?? [];
  const label = `Line ${index + 1}`;
  const quantity = entryQuantity(line.entry, tracked);
  const pack = tracked.serial ? null : (line.entry.pack ?? null);
  const fallback = defaultCost === null ? '' : priceIn(String(defaultCost), null, pack);
  const unitCost = line.unitCost || fallback;
  const amount = quickAmount({ ...line, unitCost }, tracked);
  const setEntry = (patch: Partial<QuickLine['entry']>) =>
    onChange({ entry: { ...line.entry, ...patch } });

  // The page sends the default when the cost is left blank.
  useEffect(() => {
    onDefaultCost(defaultCost);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [defaultCost]);

  return (
    <li className="flex flex-col gap-[var(--erp-gap,0.5rem)] p-[var(--erp-panel-pad,0.75rem)]">
      <div className="grid gap-[var(--erp-gap,0.5rem)] sm:grid-cols-[minmax(0,2fr)_minmax(0,1.2fr)_6rem_7rem_auto] sm:items-end">
        <Field label={`${label}: item`} required dense error={problemAt('item')}>
          <RefPicker
            inputRef={itemRef}
            entity="Product"
            name={`product-${line.key}`}
            label={`${label} item`}
            value={line.productId}
            onChange={(productId) =>
              onChange({ productId, variantId: '', unitCost: '', entry: EMPTY_ENTRY })
            }
          />
        </Field>
        <Field
          label="Variant"
          dense
          error={variants.error ? 'Could not load variants.' : undefined}
        >
          <div className="flex items-center gap-1">
            <select
              className={INPUT_CLS}
              value={line.variantId}
              disabled={variants.loading || Boolean(variants.error) || variantRows.length === 0}
              onChange={(e) =>
                onChange({ variantId: e.target.value, entry: EMPTY_ENTRY, unitCost: '' })
              }
            >
              <option value="">
                {variants.loading
                  ? 'Loading variants…'
                  : variants.error
                    ? 'Unavailable'
                    : variantRows.length
                      ? 'The product itself'
                      : 'No variants'}
              </option>
              {variantRows.map((v) => (
                <option key={String(v.id)} value={String(v.id)}>
                  {pickRecordLabel(v)}
                </option>
              ))}
            </select>
            {variants.error && (
              <button
                type="button"
                tabIndex={0}
                onClick={() => variants.reload()}
                className={cn(
                  chromeText.xs,
                  'shrink-0 rounded underline text-ink2 hover:text-ink focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/70',
                )}
              >
                Retry
              </button>
            )}
          </div>
        </Field>
        <Field label="Quantity" dense error={tracked.serial ? undefined : problemAt('quantity')}>
          {tracked.serial ? (
            <span className={cn(chromeText.sm, 'erp-num block px-2 py-1.5 text-ink2')}>
              {formatQuantity(quantity)}
            </span>
          ) : (
            <TextInput
              type="number"
              min={0}
              step="any"
              inputMode="decimal"
              value={line.entry.quantity}
              onChange={(e) => setEntry({ quantity: e.target.value })}
            />
          )}
        </Field>
        <Field
          label={pack ? `Cost of one ${pack.name}` : 'Unit cost'}
          dense
          error={problemAt('cost')}
        >
          <TextInput
            type="number"
            min={0}
            step="any"
            inputMode="decimal"
            placeholder={fallback || '0.00'}
            value={line.unitCost}
            onChange={(e) => onChange({ unitCost: e.target.value })}
          />
        </Field>
        <Btn
          variant="quiet"
          aria-label={`Remove ${label.toLowerCase()}`}
          disabled={!canRemove}
          icon={<Trash2Icon className="size-3.5" />}
          onClick={onRemove}
        />
      </div>
      {line.productId && (
        <Btn
          type="button"
          size="xs"
          variant="quiet"
          className="self-start"
          aria-label={`Duplicate ${label.toLowerCase()}`}
          onClick={onDuplicate}
        >
          Duplicate item
        </Btn>
      )}
      {!tracked.serial && units.length > 0 && (
        <div className={cn(chromeText.xs, 'flex flex-wrap items-center gap-2 text-ink3')}>
          Counted in
          <UnitSelect
            label={`${label} unit`}
            className="w-auto max-w-48"
            value={pack?.name ?? ''}
            units={units}
            own={own}
            onChange={(name) => {
              const next = units.find((unit) => unit.name === name) ?? null;
              onChange({
                unitCost: priceIn(line.unitCost, pack, next),
                entry: { ...line.entry, pack: next },
              });
            }}
          />
        </div>
      )}
      {tracked.serial && (
        <SerialEntry
          value={line.entry.serials}
          error={problemAt('serials')}
          onChange={(serials) => setEntry({ serials })}
        />
      )}
      {tracked.batch && line.productId && (
        <BatchInput
          productId={line.productId}
          incoming
          value={line.entry.batch}
          expiry={line.entry.expiry}
          error={problemAt('batch')}
          onChange={(batch) => setEntry({ batch })}
          onExpiryChange={(expiry) => setEntry({ expiry })}
        />
      )}
      {line.productId && quantity > 0 && (
        <p className={cn(chromeText.xs, 'erp-num text-ink3')}>
          {pack
            ? `${formatQuantity(Number(line.entry.quantity))} ${pack.name} (${formatQuantity(quantity)} ${own || 'units'}) × ${formatMoney(Number(unitCost), currency)} = `
            : `${formatQuantity(quantity)} × ${formatMoney(Number(unitCost), currency)} = `}
          <span className="font-medium text-ink2">{formatMoney(amount, currency)}</span>
        </p>
      )}
    </li>
  );
}
