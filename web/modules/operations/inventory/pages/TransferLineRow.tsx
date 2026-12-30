import { Trash2Icon } from 'lucide-react';
import { Btn, chromeText, cn, Field, INPUT_CLS, TextInput } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { formatQuantity } from '@erp/kit/format';
import type { Tracked } from '../lib/receive';
import { availableQuantity } from '../lib/stockInsights';
import { BinNote } from '@erp/components/BinNote';
import { BatchInput, SerialSelect, text } from './tracking';

export interface TransferLine {
  readonly key: number;
  readonly stockId: string;
  readonly quantity: string;
  readonly serials: readonly string[];
  readonly batch: string;
}

/** Why the transfer cannot be sent; `line` and `field` point at the control to fix. */
export interface TransferProblem {
  readonly message: string;
  readonly line?: number | undefined;
  readonly field?: 'to' | 'item' | 'quantity' | 'batch' | undefined;
}

/** One transfer line: an item the source warehouse holds, how much moves, its serials or batch. */
export function TransferLineRow({
  line,
  index,
  idBase,
  warehouseId,
  row,
  bin,
  tracked,
  stockRows,
  otherQuantity,
  stockLabel,
  problem,
  canRemove,
  onChange,
  onRemove,
}: {
  readonly line: TransferLine;
  readonly index: number;
  readonly idBase: string;
  readonly warehouseId: string;
  readonly row: ErpRecord | undefined;
  /** Where the source warehouse keeps the item. */
  readonly bin: string;
  readonly tracked: Tracked | null;
  readonly stockRows: readonly ErpRecord[];
  readonly otherQuantity: number;
  readonly stockLabel: (row: ErpRecord) => string;
  readonly problem: TransferProblem | null;
  readonly canRemove: boolean;
  readonly onChange: (patch: Partial<Omit<TransferLine, 'key'>>) => void;
  readonly onRemove: () => void;
}) {
  const limit = row ? availableQuantity(row) : undefined;
  const remaining = Math.max(0, Math.round(((limit ?? 0) - otherQuantity) * 10_000) / 10_000);
  const moving = tracked?.serial ? line.serials.length : Number(line.quantity);
  const over = limit !== undefined && moving > limit;
  const overId = `${idBase}-line-${line.key}-over`;
  const problemId = `${idBase}-line-${line.key}-problem`;
  const shownProblem =
    problem && problem.field !== 'batch' && !(problem.field === 'quantity' && over)
      ? problem
      : null;
  const describedBy = (field: 'item' | 'quantity') =>
    [field === 'quantity' && over ? overId : '', shownProblem?.field === field ? problemId : '']
      .filter(Boolean)
      .join(' ') || undefined;
  return (
    <div className="flex flex-col gap-1">
      <div className="flex items-end gap-2">
        <Field label={`Item ${index + 1}`} className="min-w-0 flex-1">
          <select
            data-line-item=""
            className={INPUT_CLS}
            aria-invalid={shownProblem?.field === 'item' || undefined}
            aria-describedby={describedBy('item')}
            value={line.stockId}
            onChange={(e) =>
              onChange({ stockId: e.target.value, quantity: '', serials: [], batch: '' })
            }
          >
            <option value="">Choose…</option>
            {row && !stockRows.includes(row) && (
              <option value={line.stockId}>{stockLabel(row)}</option>
            )}
            {stockRows.map((stockRow) => (
              <option key={String(stockRow.id)} value={String(stockRow.id)}>
                {stockLabel(stockRow)}
              </option>
            ))}
          </select>
        </Field>
        <Field label="Quantity" className="w-28">
          <TextInput
            type="number"
            min={0}
            max={limit}
            step="any"
            value={tracked?.serial ? String(line.serials.length) : line.quantity}
            inputMode="decimal"
            readOnly={tracked?.serial === true}
            aria-invalid={over || shownProblem?.field === 'quantity' || undefined}
            aria-describedby={describedBy('quantity')}
            onChange={(e) => onChange({ quantity: e.target.value })}
          />
        </Field>
        <Btn
          variant="quiet"
          aria-label={`Remove item ${index + 1}`}
          disabled={!canRemove}
          icon={<Trash2Icon className="size-3.5" />}
          onClick={onRemove}
        />
      </div>
      <BinNote bin={bin} />
      {row && tracked && !tracked.serial && !tracked.batch && (
        <div className="flex items-center justify-end gap-2">
          {otherQuantity > 0 && (
            <span className={cn(chromeText.xs, 'text-ink3')}>
              {formatQuantity(remaining)} available after other lines
            </span>
          )}
          <Btn
            variant="quiet"
            aria-label={`Use available quantity for item ${index + 1}`}
            disabled={remaining === 0 || remaining === moving}
            onClick={() => onChange({ quantity: String(remaining) })}
          >
            Use available
          </Btn>
        </div>
      )}
      {row && tracked?.serial && (
        <SerialSelect
          productId={text(row, 'product_id')}
          variantId={text(row, 'product_variant_id')}
          warehouseId={warehouseId}
          selected={line.serials}
          onChange={(serials) => onChange({ serials })}
        />
      )}
      {row && tracked?.batch && (
        <BatchInput
          productId={text(row, 'product_id')}
          incoming={false}
          value={line.batch}
          error={problem?.field === 'batch' ? problem.message : undefined}
          onChange={(batch) => onChange({ batch })}
        />
      )}
      {shownProblem && (
        <p id={problemId} role="alert" className={cn(chromeText.xs, 'text-bad')}>
          {shownProblem.message}
        </p>
      )}
      {over && (
        <p id={overId} role="alert" className={cn(chromeText.xs, 'text-bad')}>
          {`Only ${formatQuantity(limit)} of this item ${limit === 1 ? 'is' : 'are'} available in the source warehouse.`}
        </p>
      )}
    </div>
  );
}
