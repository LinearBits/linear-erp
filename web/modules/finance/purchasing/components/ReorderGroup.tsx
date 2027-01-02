import { useRef } from 'react';
import { Link } from 'react-router-dom';
import { ClipboardPlusIcon, PackageCheckIcon, TruckIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, Field, focusRing, INPUT_CLS } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { humanize, type ErpRecord } from '@erp/kit/entity';
import { countOf, formatCount, formatMoney, formatQuantity } from '@erp/kit/format';
import { str } from '@erp/kit/supplyStock';
import { ErpFormError } from '@erp/components/ErpFormError';
import { useFocusRescue } from '@erp/components/focusRescue';
import { ErpSection } from '@erp/components/PageKit';
import { RefPicker } from '@erp/components/RefPicker';
import {
  draftLines,
  isCovered,
  isPicked,
  linesTotal,
  projectedStock,
  suggestionLabel,
  type ReorderEdits,
  type Suggestion,
  type SupplierGroup,
} from '../lib/reorder';
import { supplierProblem } from '../lib/supplierProblem';
import { PanelLink } from './parts';

/** A draft purchase order raised from one supplier group. */
export interface Drafted {
  readonly id: string;
  readonly number: string;
}

const CELL = 'px-[var(--erp-cell-x,0.625rem)] py-[var(--erp-cell-y,0.4rem)]';
const HEAD = cn(chromeText.xs, CELL, 'font-medium text-ink3');

/**
 * One supplier's low-stock items: tick, size and price each line, then draft
 * them as one purchase order for one warehouse. An item the supplier sells in
 * packs is counted and priced in those. `rows` are the lines shown; the draft always
 * takes the whole group's ticked lines. An item open orders already cover
 * cannot be ticked: nothing more of it is to be ordered.
 */
export function ReorderGroup({
  group,
  rows,
  vendor,
  warehouseName,
  currency,
  edits,
  chosen,
  drafted,
  error,
  busy,
  blocked,
  frozen,
  onChoose,
  onPick,
  onSelect,
  onQuantity,
  onCost,
  onDraft,
  canOpenProduct,
}: {
  readonly group: SupplierGroup;
  readonly rows: readonly Suggestion[];
  readonly vendor: ErpRecord | undefined;
  /** The warehouse the order is delivered to; blank when it names none. */
  readonly warehouseName: string;
  readonly currency: string | undefined;
  readonly edits: ReorderEdits;
  /** The supplier picked for items without a usual one. */
  readonly chosen: string;
  readonly drafted: readonly Drafted[] | undefined;
  /** Why drafting this group's order failed. */
  readonly error: string | null;
  /** This group's order is being drafted. */
  readonly busy: boolean;
  /** Another group's order is being drafted; one draft runs at a time. */
  readonly blocked: boolean;
  readonly frozen: boolean;
  readonly onChoose: (supplierId: string) => void;
  readonly onPick: (key: string, on: boolean) => void;
  readonly onSelect: (keys: readonly string[], on: boolean) => void;
  readonly onQuantity: (key: string, value: string) => void;
  readonly onCost: (key: string, value: string) => void;
  readonly onDraft: () => void;
  /** Item names link to their product only when the viewer may open it. */
  readonly canOpenProduct: boolean;
}) {
  const footerRef = useRef<HTMLDivElement>(null);
  const resultRef = useRef<HTMLParagraphElement>(null);
  useFocusRescue(footerRef, { fallback: resultRef });
  const supplierId = group.supplierId || chosen;
  const { lines, error: inputError } = draftLines(group.suggestions, edits, supplierId);
  const total = linesTotal(lines);
  const problem = supplierProblem(vendor);
  const supplierName = group.supplierId ? str(vendor?.['name']) || 'Supplier' : 'No usual supplier';
  const title = warehouseName ? `${supplierName}, for ${warehouseName}` : supplierName;
  const locked = Boolean(drafted) || frozen;
  const visible = rows.filter((s) => s.quantity > 0);
  const selected = visible.filter((s) => isPicked(s, edits)).length;
  const unknownCosts = lines.some(
    (line) => line.unit_price === undefined && line.pack_price === undefined,
  );

  return (
    <ErpSection
      id={`supplier-${group.key}`}
      remember={false}
      title={title}
      icon={TruckIcon}
      count={group.suggestions.length}
      description={
        rows.length < group.suggestions.length
          ? `${formatCount(group.suggestions.length - rows.length)} already on order and hidden`
          : undefined
      }
      actions={
        group.supplierId ? (
          <PanelLink to={erpModulePath('purchasing', `suppliers/${group.supplierId}`)}>
            Supplier
          </PanelLink>
        ) : undefined
      }
    >
      {!group.supplierId && !drafted && (
        <div
          data-print="hide"
          className="border-b border-edge px-[var(--erp-panel-pad,0.75rem)] py-2"
        >
          <fieldset disabled={locked} className="m-0 min-w-0 border-0 p-0">
            <Field
              label="Order these from"
              hint="Set a usual supplier on each product to group it next time."
              required
              dense
            >
              <RefPicker
                entity="Vendor"
                name="supplier_id"
                label="Supplier"
                filter={{ status: 'active' }}
                required
                value={chosen}
                onChange={onChoose}
              />
            </Field>
          </fieldset>
        </div>
      )}
      {!drafted && visible.length > 1 && (
        <div className="flex flex-wrap items-center gap-2 px-3 py-2">
          <Btn
            size="xs"
            variant="quiet"
            disabled={locked || selected === visible.length}
            onClick={() =>
              onSelect(
                visible.map((s) => s.key),
                true,
              )
            }
          >
            Select all
          </Btn>
          <Btn
            size="xs"
            variant="quiet"
            disabled={locked || !selected}
            onClick={() =>
              onSelect(
                visible.map((s) => s.key),
                false,
              )
            }
          >
            Clear selection
          </Btn>
        </div>
      )}
      <div className="overflow-x-auto">
        <table className="w-full border-collapse">
          <caption className="sr-only">{`Items to order from ${title}`}</caption>
          <thead>
            <tr className="border-b border-edge bg-panel2">
              <th scope="col" className={cn(CELL, 'w-8')}>
                <span className="sr-only">Order</span>
              </th>
              <th scope="col" className={cn(HEAD, 'text-start')}>
                Item
              </th>
              <th scope="col" className={cn(HEAD, 'erp-num')}>
                On hand
              </th>
              <th scope="col" className={cn(HEAD, 'erp-num')}>
                Incoming
              </th>
              <th scope="col" className={cn(HEAD, 'erp-num')}>
                Projected
              </th>
              <th scope="col" className={cn(HEAD, 'erp-num w-28')}>
                Order
              </th>
              <th scope="col" className={cn(HEAD, 'erp-num w-28')}>
                Cost each
              </th>
              <th scope="col" className={cn(HEAD, 'erp-num')}>
                Line
              </th>
            </tr>
          </thead>
          <tbody>
            {rows.map((s) => {
              const on = isPicked(s, edits);
              const qty = edits.quantities[s.key] ?? String(s.quantity);
              const cost = edits.costs[s.key] ?? String(s.unitCost ?? '');
              const label = suggestionLabel(s);
              const covered = isCovered(s);
              const projected = projectedStock(s, edits);
              return (
                <tr
                  key={s.key}
                  className={cn('border-b border-edge last:border-b-0', !on && 'opacity-60')}
                >
                  <td className={CELL}>
                    <input
                      type="checkbox"
                      aria-label={`Order ${label}`}
                      className="size-4 accent-[var(--accent)]"
                      checked={on}
                      disabled={locked || covered}
                      title={covered ? 'Open orders already cover this item' : undefined}
                      onChange={(e) => onPick(s.key, e.target.checked)}
                    />
                  </td>
                  <th scope="row" className={cn(CELL, 'text-start font-normal')}>
                    {canOpenProduct ? (
                      <Link
                        to={erpModulePath('catalog', `products/${s.productId}`)}
                        className={cn(
                          chromeText.sm,
                          focusRing,
                          'block truncate text-ink hover:underline',
                        )}
                      >
                        {label}
                      </Link>
                    ) : (
                      <span className={cn(chromeText.sm, 'block truncate text-ink')}>{label}</span>
                    )}
                    {s.sku && (
                      <span className={cn(chromeText.xs, 'block font-mono text-ink3')}>
                        {s.sku}
                      </span>
                    )}
                    {s.priority && s.priority !== 'normal' && (
                      <Chip tone={s.priority === 'urgent' ? 'bad' : 'muted'} icon={null}>
                        {humanize(s.priority)}
                      </Chip>
                    )}
                    {s.leadTimeDays && s.leadTimeDays > 0 ? (
                      <span className={cn(chromeText.xs, 'block text-ink3')}>
                        {countOf(s.leadTimeDays, 'day')} lead time
                      </span>
                    ) : null}
                  </th>
                  <td className={cn(CELL, 'erp-num')}>
                    <Chip tone={s.onHand <= 0 ? 'bad' : 'warn'} icon={null} mono>
                      {formatQuantity(s.onHand)}
                    </Chip>
                    <span className={cn(chromeText.xs, 'block text-ink3')}>
                      {`reorder at ${formatQuantity(s.threshold)}`}
                    </span>
                  </td>
                  <td
                    className={cn(
                      chromeText.sm,
                      CELL,
                      'erp-num',
                      s.onOrder > 0 ? 'text-ink' : 'text-ink3',
                    )}
                  >
                    {s.onOrder > 0 ? formatQuantity(s.onOrder) : '—'}
                    {covered && (
                      <span className={cn(chromeText.xs, 'block text-ink3')}>
                        covers the shortfall
                      </span>
                    )}
                  </td>
                  <td className={cn(chromeText.sm, CELL, 'erp-num text-ink')}>
                    {projected === null ? '—' : formatQuantity(projected)}
                    {projected !== null && projected <= s.threshold && (
                      <span className={cn(chromeText.xs, 'block text-warn')}>Still low</span>
                    )}
                  </td>
                  <td className="px-[var(--erp-cell-x,0.625rem)] py-1 text-end">
                    <input
                      type="number"
                      min={0}
                      step="any"
                      inputMode="decimal"
                      aria-label={`Quantity of ${label}`}
                      className={cn(INPUT_CLS, 'w-24 text-end tabular-nums')}
                      value={qty}
                      disabled={!on || locked}
                      onChange={(e) => onQuantity(s.key, e.target.value)}
                    />
                    {s.pack && (
                      <span className={cn(chromeText.xs, 'block text-ink3')}>
                        {`${s.pack.unit} of ${formatQuantity(s.pack.size)}`}
                      </span>
                    )}
                  </td>
                  <td className="px-[var(--erp-cell-x,0.625rem)] py-1 text-end">
                    <input
                      type="number"
                      min={0}
                      step="any"
                      inputMode="decimal"
                      aria-label={`Cost of ${label}`}
                      placeholder={s.unitCost === null ? 'Usual' : undefined}
                      className={cn(INPUT_CLS, 'w-24 text-end tabular-nums')}
                      value={cost}
                      disabled={!on || locked}
                      onChange={(e) => onCost(s.key, e.target.value)}
                    />
                    {s.listed && cost === String(s.unitCost ?? '') && (
                      <span className={cn(chromeText.xs, 'block text-ink3')}>Supplier’s price</span>
                    )}
                  </td>
                  <td className={cn(chromeText.sm, CELL, 'erp-num text-ink')}>
                    {on &&
                    qty.trim() !== '' &&
                    cost.trim() !== '' &&
                    Number.isFinite(Number(qty)) &&
                    Number.isFinite(Number(cost)) &&
                    Number(qty) >= 0 &&
                    Number(cost) >= 0
                      ? formatMoney(Number(qty) * Number(cost), currency)
                      : '—'}
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
      {(inputError || error) && (
        <div className="border-t border-edge px-[var(--erp-panel-pad,0.75rem)] py-2">
          <ErpFormError>{inputError || error}</ErpFormError>
        </div>
      )}
      <div
        ref={footerRef}
        className="flex flex-wrap items-center gap-2 border-t border-edge px-[var(--erp-panel-pad,0.75rem)] py-2"
      >
        {drafted ? (
          <p
            ref={resultRef}
            tabIndex={-1}
            className={cn(
              chromeText.sm,
              focusRing,
              'm-0 flex flex-wrap items-center gap-2 rounded-sm text-ink',
            )}
          >
            <PackageCheckIcon aria-hidden="true" className="size-4 text-good" />
            {drafted.map((order) => (
              <span key={order.id} className="flex items-center gap-2">
                {`Draft ${order.number || 'order'} created.`}
                <PanelLink
                  to={`${erpModulePath('purchasing', 'order')}?id=${encodeURIComponent(order.id)}`}
                >
                  Review and submit
                </PanelLink>
              </span>
            ))}
          </p>
        ) : (
          <>
            <span className={cn(chromeText.xs, 'me-auto text-ink3 tabular-nums')}>
              {problem ||
                `${countOf(lines.length, 'line')} · ${unknownCosts ? 'Cost incomplete' : formatMoney(total, currency)}`}
            </span>
            <Btn
              variant="primary"
              size="sm"
              className="min-h-8"
              data-print="hide"
              loading={busy}
              disabled={
                blocked || !currency || lines.length === 0 || !supplierId || Boolean(problem)
              }
              icon={<ClipboardPlusIcon className="size-3.5" />}
              onClick={onDraft}
            >
              Draft purchase order
            </Btn>
          </>
        )}
      </div>
    </ErpSection>
  );
}
