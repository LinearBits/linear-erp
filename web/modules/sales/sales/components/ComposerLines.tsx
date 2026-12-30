import { CopyIcon, PlusIcon, Trash2Icon, Undo2Icon } from 'lucide-react';
import { Btn, chromeText, cn, Field, INPUT_CLS, TextInput } from '@linearbits/sdk/ui';
import { formatQuantity } from '@erp/kit/format';
import { packLabel } from '@erp/kit/itemUnits';
import { ErpSection } from '@erp/components/PageKit';
import { RefPicker } from '@erp/components/RefPicker';
import { UnitSelect, UnitsNote } from '@erp/components/UnitSelect';
import { lineAmount, type LineDraft } from '../lib/orderComposer';
import { ComposerVariantSelect } from './ComposerVariantSelect';
import { NumberBox } from '@erp/components/NumberBox';
import type { ComposerLinesModel } from './useComposerLines';

/** The document's lines to write; `locked` lines (an order's invoice) are only shown. */
export function ComposerLines({
  model,
  requiresProduct,
  locked,
  money,
}: {
  readonly model: ComposerLinesModel;
  readonly requiresProduct: boolean;
  readonly locked: boolean;
  readonly money: (value: number) => string;
}) {
  const { lines } = model;
  return (
    <ErpSection
      title="Line items"
      count={lines.length}
      actions={
        locked ? undefined : (
          <>
            {model.removed && (
              <Btn
                type="button"
                size="xs"
                variant="quiet"
                icon={<Undo2Icon className="size-3" />}
                onClick={model.restore}
              >
                Undo remove
              </Btn>
            )}
            <Btn
              type="button"
              size="xs"
              variant="ghost"
              icon={<PlusIcon className="size-3" />}
              onClick={model.add}
            >
              Add line
            </Btn>
          </>
        )
      }
      bodyClassName="divide-y divide-edge"
      landmark
    >
      {locked && (
        <p className={cn(chromeText.xs, 'p-[var(--erp-panel-pad,0.75rem)] text-ink2')}>
          These lines and prices come from the sales order. To bill something else, cancel this
          draft and invoice the order again.
        </p>
      )}
      {lines.map((line, index) =>
        locked ? (
          <LockedLine key={line.id} line={line} money={money} />
        ) : (
          <EditableLine
            key={line.id}
            line={line}
            index={index}
            model={model}
            requiresProduct={requiresProduct}
            money={money}
          />
        ),
      )}
    </ErpSection>
  );
}

function LockedLine({
  line,
  money,
}: {
  readonly line: LineDraft;
  readonly money: (value: number) => string;
}) {
  return (
    <div
      className={cn(
        chromeText.sm,
        'flex items-baseline justify-between gap-3 p-[var(--erp-panel-pad,0.75rem)]',
      )}
    >
      <span className="min-w-0 truncate font-medium text-ink">
        {line.description || line.productName}
      </span>
      <span className="shrink-0 text-ink2 tabular-nums">
        {`${formatQuantity(line.quantity)}${line.unit ? ` ${packLabel(line.unit)}` : ''} × ${money(line.unitPrice)} = ${money(lineAmount(line))}`}
      </span>
    </div>
  );
}

function EditableLine({
  line,
  index,
  model,
  requiresProduct,
  money,
}: {
  readonly line: LineDraft;
  readonly index: number;
  readonly model: ComposerLinesModel;
  readonly requiresProduct: boolean;
  readonly money: (value: number) => string;
}) {
  const own = model.units.ownUnitOf(line.productId, line.variantId);
  return (
    <div
      role="group"
      aria-label={`Line ${index + 1}`}
      className="grid items-end gap-2 p-[var(--erp-panel-pad,0.75rem)] sm:grid-cols-[1.1fr_1fr_7rem_6rem_8.5rem_6rem_auto]"
    >
      <div className="flex min-w-0 flex-col gap-2">
        <Field
          label="Product"
          dense
          required={requiresProduct}
          hint={requiresProduct ? undefined : 'Leave empty for a custom item.'}
        >
          <RefPicker
            entity="Product"
            name={`product-${line.id}`}
            label="Product"
            required={requiresProduct}
            placeholder="Search products"
            value={line.productId}
            inputRef={model.productInput(line.id)}
            onChange={(productId) =>
              model.change(line, {
                productId,
                variantId: '',
                unit: null,
                productName: '',
                manualPrice: false,
                variantPending: Boolean(productId),
                ...(productId ? { description: '' } : {}),
              })
            }
          />
        </Field>
        {line.productId && (
          <ComposerVariantSelect
            key={line.productId}
            productId={line.productId}
            value={line.variantId}
            onPending={(variantPending) => model.update(line.id, { variantPending })}
            onChange={(variantId) =>
              model.change(line, {
                variantId,
                variantPending: false,
                ...(line.unit ? { unit: null, manualPrice: false } : {}),
              })
            }
          />
        )}
      </div>
      <Field label="Description" dense required={!requiresProduct && !line.productId}>
        <TextInput
          value={line.description}
          onChange={(e) => model.update(line.id, { description: e.target.value })}
          placeholder={requiresProduct ? 'As in the catalog' : 'On-site installation'}
          required={!requiresProduct && !line.productId}
        />
      </Field>
      <Field label="Qty" dense required>
        <NumberBox
          min="0"
          required
          className="text-end tabular-nums"
          value={line.quantity}
          onValue={(quantity) => model.change(line, { quantity })}
        />
        <UnitSelect
          className="mt-1"
          label={`Unit of line ${index + 1}`}
          value={line.unit?.name ?? ''}
          units={model.units.unitsOf(line.productId, line.variantId)}
          own={own}
          onChange={(name) =>
            model.change(line, {
              unit: model.units.unitOf(line.productId, line.variantId, name),
              manualPrice: false,
            })
          }
        />
        <UnitsNote count={line.quantity} unit={line.unit} own={own} />
      </Field>
      <div className="min-w-0">
        <Field label={line.unit ? `Price of one ${line.unit.name}` : 'Unit price'} dense>
          <NumberBox
            min="0"
            className="text-end tabular-nums"
            value={line.unitPrice}
            onValue={(unitPrice) => model.update(line.id, { unitPrice, manualPrice: true })}
          />
        </Field>
        {line.productId &&
          model.listPrices &&
          (line.manualPrice || line.pricing === 'unavailable') && (
            <Btn
              type="button"
              size="xs"
              variant="quiet"
              onClick={() => model.change(line, { manualPrice: false })}
            >
              {line.manualPrice ? 'Use list price' : 'Retry price'}
            </Btn>
          )}
      </div>
      <div className="grid grid-cols-[minmax(0,1fr)_3.75rem] items-end gap-1">
        <Field label="Discount" dense>
          <NumberBox
            min="0"
            className="text-end tabular-nums"
            value={line.discount}
            onValue={(discount) => model.update(line.id, { discount })}
          />
        </Field>
        <select
          className={cn(INPUT_CLS, 'erp-select')}
          aria-label={`Discount on line ${index + 1} is`}
          value={line.discountPercent ? 'percent' : 'amount'}
          onChange={(e) => model.update(line.id, { discountPercent: e.target.value === 'percent' })}
        >
          <option value="percent">%</option>
          <option value="amount">Off</option>
        </select>
      </div>
      <div className="flex flex-col gap-0.5">
        <label htmlFor={`${line.id}-amount`} className={cn(chromeText.xs, 'text-ink3 sm:text-end')}>
          Amount
        </label>
        <output
          id={`${line.id}-amount`}
          className={cn(chromeText.sm, 'erp-num py-1.5 font-medium text-ink')}
        >
          {money(lineAmount(line))}
        </output>
      </div>
      <div className="flex flex-wrap gap-1">
        <Btn
          type="button"
          size="xs"
          variant="quiet"
          icon={<CopyIcon className="size-3.5" />}
          onClick={() => model.duplicate(index)}
          aria-label={`Duplicate line ${index + 1}`}
          title="Duplicate line"
        />
        <Btn
          type="button"
          size="xs"
          variant="quiet"
          disabled={model.lines.length <= 1}
          icon={<Trash2Icon className="size-3.5" />}
          onClick={() => model.remove(index)}
          aria-label={`Remove line ${index + 1}`}
          title="Remove line"
        />
      </div>
    </div>
  );
}
