import { CopyIcon, PlusIcon, Trash2Icon } from 'lucide-react';
import { Btn, chromeText, cn, Field, INPUT_CLS, TextInput } from '@linearbits/sdk/ui';
import {
  GENERAL_EXPENSE,
  suggestedBooking,
  type BookingGroup,
  type LastBooking,
} from '../lib/billBooking';
import { EMPTY_LINE, lineAmount, type DraftLine } from '../lib/billReader';
import type { CostCenterRef } from '../lib/costCenterOptions';
import { CostCenterSelect } from './CostCenterSelect';

/** A bill's lines: what was bought, at what price and tax rate, and where each one is booked. */
export function BillLines({
  lines,
  last,
  groups,
  note,
  costCenters,
  taxed,
  money,
  onChange,
}: {
  readonly lines: readonly DraftLine[];
  readonly last: LastBooking;
  readonly groups: readonly BookingGroup[];
  readonly note: string;
  /** Empty for a company without cost centers. */
  readonly costCenters: readonly CostCenterRef[];
  /** False when the supplier charges no tax: a line then has no rate to give. */
  readonly taxed: boolean;
  readonly money: (value: number) => string;
  readonly onChange: (lines: readonly DraftLine[]) => void;
}) {
  const change = (index: number, patch: Partial<DraftLine>) =>
    onChange(lines.map((line, i) => (i === index ? { ...line, ...patch } : line)));
  const amounts = lines.map(lineAmount);
  const subtotal = amounts.reduce<number>((sum, value) => sum + (value ?? 0), 0);
  return (
    <div className="flex flex-col gap-3">
      <ul aria-label="Lines" className="m-0 flex list-none flex-col gap-3 p-0">
        {lines.map((line, index) => {
          const name = `Line ${index + 1}`;
          const amount = amounts[index];
          return (
            <li
              key={index}
              className="flex flex-col gap-2 border-t border-edge pt-3 first:border-t-0 first:pt-0"
            >
              <div className="flex items-end gap-2">
                <Field label="Description" className="flex-1">
                  <TextInput
                    aria-label={`${name} description`}
                    value={line.description}
                    onChange={(event) => change(index, { description: event.target.value })}
                  />
                </Field>
                <Btn
                  aria-label={`Duplicate line ${index + 1}`}
                  icon={<CopyIcon />}
                  onClick={() =>
                    onChange([...lines.slice(0, index + 1), { ...line }, ...lines.slice(index + 1)])
                  }
                />
                <Btn
                  aria-label={`Remove line ${index + 1}`}
                  icon={<Trash2Icon />}
                  onClick={() => onChange(lines.filter((_, i) => i !== index))}
                />
              </div>
              <div className="grid grid-cols-[repeat(auto-fit,minmax(6.5rem,1fr))] items-start gap-2">
                <Field label="Quantity">
                  <TextInput
                    aria-label={`${name} quantity`}
                    inputMode="decimal"
                    value={line.quantity}
                    onChange={(event) => change(index, { quantity: event.target.value })}
                  />
                </Field>
                <Field label="Unit price">
                  <TextInput
                    aria-label={`${name} unit price`}
                    inputMode="decimal"
                    value={line.unitPrice}
                    onChange={(event) => change(index, { unitPrice: event.target.value })}
                  />
                </Field>
                <Field label="Discount">
                  <TextInput
                    aria-label={`${name} discount`}
                    inputMode="decimal"
                    value={line.discount}
                    onChange={(event) => change(index, { discount: event.target.value })}
                  />
                </Field>
                {taxed && (
                  <Field label="Tax %">
                    <TextInput
                      aria-label={`${name} tax rate`}
                      inputMode="decimal"
                      placeholder="Usual"
                      value={line.taxRate}
                      onChange={(event) => change(index, { taxRate: event.target.value })}
                    />
                  </Field>
                )}
                <Field label="Booked to" className="col-span-2">
                  <select
                    aria-label={`${name} booked to`}
                    className={cn(INPUT_CLS, 'erp-select')}
                    value={line.booking ?? suggestedBooking(last, line.description)}
                    onChange={(event) => change(index, { booking: event.target.value })}
                  >
                    <option value={GENERAL_EXPENSE}>General expenses</option>
                    {groups.map((group) => (
                      <optgroup key={group.label} label={group.label}>
                        {group.options.map((option) => (
                          <option key={option.value} value={option.value}>
                            {option.label}
                          </option>
                        ))}
                      </optgroup>
                    ))}
                  </select>
                </Field>
                {(costCenters.length > 0 || line.costCenterId) && (
                  <Field label="Cost center" className="col-span-2">
                    <CostCenterSelect
                      aria-label={`${name} cost center`}
                      centers={costCenters}
                      value={line.costCenterId}
                      onChange={(costCenterId) => change(index, { costCenterId })}
                    />
                  </Field>
                )}
              </div>
              {amount != null && (
                <p className={cn(chromeText.sm, 'm-0 text-end text-ink2')}>
                  {name} after discount {money(amount)}
                </p>
              )}
            </li>
          );
        })}
      </ul>
      {lines.length > 0 && (
        <p role="status" className={cn(chromeText.sm, 'm-0 text-end font-medium text-ink')}>
          {amounts.includes(null)
            ? 'Complete quantities, prices and discounts to see the total.'
            : `Lines after discounts ${money(subtotal)}`}
        </p>
      )}
      <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
        {taxed ? 'Leave Tax % empty for the company’s usual tax, or 0 where none is charged. ' : ''}
        Lines start booked as the supplier’s last bill was. A fixed asset is put on the register
        when the bill is issued; a landed cost clears freight or duty already added to stock costs.
        {note && ` ${note}`}
      </p>
      <div>
        <Btn icon={<PlusIcon />} onClick={() => onChange([...lines, EMPTY_LINE])}>
          Add a line
        </Btn>
      </div>
    </div>
  );
}
