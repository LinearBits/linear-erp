import { useEffect, useState, type ReactNode } from 'react';
import { Trash2Icon } from 'lucide-react';
import { Btn, chromeText, cn, INPUT_CLS } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { formatMoney, formatQuantity } from '@erp/kit/format';
import { packLabel, packsOfLine, unitsIn } from '@erp/kit/itemUnits';
import { num, str } from '@erp/kit/supplyStock';
import { draftOf, isChanged, lineValues, parseDraft, type LineDraft } from '../lib/lineDraft';

const CELL = 'px-[var(--erp-cell-x,0.625rem)] py-[var(--erp-cell-y,0.4rem)]';

export function remainingUnits(line: ErpRecord): number {
  return Math.max(0, num(line.quantity) - num(line.received_quantity));
}

export function OrderLineRow({
  line,
  hidden,
  names,
  currency,
  editable,
  busy,
  saving,
  onSave,
  onRemove,
  onDirtyChange,
}: {
  readonly line: ErpRecord;
  readonly hidden: boolean;
  readonly names: ReadonlyMap<string, string> | undefined;
  readonly currency: string | undefined;
  readonly editable: boolean;
  readonly busy: boolean;
  readonly saving: boolean;
  readonly onSave: (values: Record<string, unknown>) => void;
  /** Absent on an order's only line: an order keeps at least one. */
  readonly onRemove: ((label: string) => void) | undefined;
  readonly onDirtyChange: (lineId: string, dirty: boolean) => void;
}) {
  const lineId = String(line.id);
  const [draft, setDraft] = useState<LineDraft | null>(null);
  const [seen, setSeen] = useState(line);
  if (seen !== line) {
    // A fresh read of the line ends an edit it now matches (a saved one).
    setSeen(line);
    if (draft && !isChanged(line, draft)) setDraft(null);
  }
  if (!editable && draft !== null) {
    setDraft(null);
  }
  const description = str(line['description']);
  const name = names?.get(str(line['product_id'])) || description || 'Product';
  const variantId = str(line['product_variant_id']);
  const variant = variantId ? (names?.get(variantId) ?? '') : '';
  const label = variant ? `${name} · ${variant}` : name;
  const d = draft ?? draftOf(line);
  const changed = editable && draft !== null && isChanged(line, draft);
  useEffect(() => {
    onDirtyChange(lineId, changed);
  }, [lineId, changed, onDirtyChange]);
  useEffect(() => () => onDirtyChange(lineId, false), [lineId, onDirtyChange]);

  const next = parseDraft(d);
  const lineTotal =
    changed && next
      ? Math.max(next.quantity * next.price - next.discount_amount, 0)
      : num(line['line_total']);
  const packs = packsOfLine(line);
  /** Under a figure in packs, what it comes to in the product's own unit. */
  const inUnits = (units: number) =>
    packs && (
      <span className={cn(chromeText.xs, 'block text-ink3')}>{`= ${formatQuantity(units)}`}</span>
    );
  const figure = (value: string, note?: ReactNode) => (
    <td className={cn(chromeText.sm, CELL, 'erp-num text-ink')}>
      {value}
      {note}
    </td>
  );
  const amount = (key: keyof LineDraft, what: string, note?: ReactNode) => (
    <td className="px-[var(--erp-cell-x,0.625rem)] py-1 text-end">
      <input
        type="number"
        min={0}
        step="any"
        inputMode="decimal"
        aria-label={`${what} ${label}`}
        className={cn(INPUT_CLS, 'w-24 text-end tabular-nums')}
        value={d[key]}
        disabled={busy}
        onChange={(e) => setDraft({ ...d, [key]: e.target.value })}
      />
      {note}
    </td>
  );
  return (
    <tr hidden={hidden} className="border-b border-edge last:border-b-0">
      <th scope="row" className={cn(CELL, 'text-start font-normal')}>
        <span className={cn(chromeText.sm, 'block text-ink')}>{name}</span>
        {variant && <span className={cn(chromeText.xs, 'block text-ink3')}>{variant}</span>}
        {packs && (
          <span className={cn(chromeText.xs, 'block text-ink3')}>
            {`Ordered by the ${packLabel(packs.unit)}`}
          </span>
        )}
      </th>
      <td className={cn(chromeText.sm, CELL, 'text-ink2')}>
        {description && description !== name ? description : '—'}
      </td>
      {editable
        ? amount(
            'quantity',
            'Quantity of',
            packs && next && inUnits(unitsIn(next.quantity, packs.unit.units)),
          )
        : figure(
            formatQuantity(packs?.count ?? num(line['quantity'])),
            inUnits(num(line['quantity'])),
          )}
      {packs
        ? figure(
            formatQuantity(num(line['received_quantity']) / packs.unit.units),
            inUnits(num(line['received_quantity'])),
          )
        : figure(formatQuantity(num(line['received_quantity'])))}
      {figure(
        formatQuantity(remainingUnits(line) / (packs?.unit.units ?? 1)),
        inUnits(remainingUnits(line)),
      )}
      {editable
        ? amount('price', packs ? `Price of a ${packs.unit.name} of` : 'Unit price of')
        : figure(formatMoney(packs?.price ?? num(line['unit_price']), currency))}
      {editable
        ? amount('discount', 'Discount on')
        : figure(formatMoney(num(line['discount_amount']), currency))}
      {figure(formatMoney(lineTotal, currency))}
      {editable && (
        <td className={cn(CELL, 'whitespace-nowrap text-end')}>
          <span className="inline-flex items-center gap-1">
            {changed && (
              <Btn
                type="button"
                size="xs"
                variant="primary"
                disabled={busy || !next}
                onClick={() => next && onSave(lineValues(line, next))}
              >
                {saving ? 'Saving…' : 'Save'}
              </Btn>
            )}
            {onRemove && (
              <Btn
                type="button"
                size="xs"
                variant="quiet"
                aria-label={`Remove ${label}`}
                disabled={busy}
                onClick={() => onRemove(label)}
                icon={<Trash2Icon className="size-4" />}
              />
            )}
          </span>
        </td>
      )}
    </tr>
  );
}
