import type { Ref } from 'react';
import { Trash2Icon } from 'lucide-react';
import { Btn, chromeText, cn, Field, INPUT_CLS, TextInput } from '@linearbits/sdk/ui';
import { pickRecordLabel, type ErpRecord } from '@erp/kit/entity';
import { formatMoney } from '@erp/kit/format';
import { RefPicker } from '@erp/components/RefPicker';
import type { PartDraft, PartProblem, ProductPart } from '../lib/productParts';

const STOCKED = { track_inventory: true };

/** One part of a product being edited: the item, its size when it comes in sizes, and how much one takes. */
export function ProductPartRow({
  part,
  index,
  sizes,
  saved,
  currency,
  problem,
  disabled,
  itemRef,
  onChange,
  onRemove,
}: {
  readonly part: PartDraft;
  readonly index: number;
  /** The sizes or colours the item comes in; undefined until they are read. */
  readonly sizes: readonly ErpRecord[] | undefined;
  /** The part as it is saved, for its unit and cost. */
  readonly saved: ProductPart | undefined;
  readonly currency: string | undefined;
  readonly problem: PartProblem | null;
  readonly disabled: boolean;
  readonly itemRef?: Ref<HTMLInputElement> | undefined;
  readonly onChange: (patch: Partial<PartDraft>) => void;
  /** Left out for someone who may only look. */
  readonly onRemove?: (() => void) | undefined;
}) {
  const label = `Part ${index + 1}`;
  const cost = saved?.unit_cost;
  const quantity = Number(part.quantity);
  const readOnly = !onRemove;
  return (
    <li className="flex flex-col gap-1 py-[var(--erp-gap,0.5rem)]">
      <div className="grid gap-[var(--erp-gap,0.5rem)] sm:grid-cols-[minmax(0,2fr)_minmax(0,1.2fr)_7rem_auto] sm:items-end">
        <Field
          label={`${label}: item`}
          required
          dense
          error={problem?.field === 'item' ? problem.message : undefined}
          className={sizes?.length ? undefined : 'sm:col-span-2'}
        >
          {readOnly ? (
            <p className={cn(chromeText.sm, 'px-2 py-1.5 text-ink')}>{saved?.name}</p>
          ) : (
            <RefPicker
              inputRef={itemRef}
              entity="Product"
              filter={STOCKED}
              allowCreate={false}
              name={part.key}
              label={`${label} item`}
              value={part.productId}
              onChange={(productId: string) => onChange({ productId, variantId: '' })}
            />
          )}
        </Field>
        {sizes && sizes.length > 0 && (
          <Field label="Size or colour" required dense>
            <select
              className={cn(INPUT_CLS, 'erp-select')}
              value={part.variantId}
              disabled={disabled}
              onChange={(event) => onChange({ variantId: event.target.value })}
            >
              <option value="">Choose one</option>
              {sizes.map((size) => (
                <option key={String(size.id)} value={String(size.id)}>
                  {pickRecordLabel(size)}
                </option>
              ))}
            </select>
          </Field>
        )}
        <Field
          label={saved?.unit_of_measure ? `Each takes (${saved.unit_of_measure})` : 'Each takes'}
          required
          dense
          error={problem?.field === 'quantity' ? problem.message : undefined}
        >
          <TextInput
            type="number"
            min={0}
            step="any"
            inputMode="decimal"
            value={part.quantity}
            disabled={disabled}
            onChange={(event) => onChange({ quantity: event.target.value })}
          />
        </Field>
        {onRemove && (
          <Btn
            type="button"
            variant="quiet"
            aria-label={`Remove ${label.toLowerCase()}`}
            disabled={disabled}
            icon={<Trash2Icon className="size-3.5" />}
            onClick={onRemove}
          />
        )}
      </div>
      {saved?.problem ? (
        <p className={cn(chromeText.xs, 'text-bad')}>{`${saved.name} ${saved.problem}.`}</p>
      ) : (
        cost !== undefined &&
        quantity > 0 && (
          <p className={cn(chromeText.xs, 'erp-num text-ink3')}>
            {`Costs ${formatMoney(cost * quantity, currency)}`}
          </p>
        )
      )}
    </li>
  );
}
