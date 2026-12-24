import { useState } from 'react';
import { MinusIcon, PlusIcon } from 'lucide-react';
import { Btn, chromeText, cn, Field, TextInput } from '@linearbits/sdk/ui';
import { formatMoney } from '@erp/kit/format';
import { ErpFormError } from '@erp/components/ErpFormError';
import { Sheet } from '@erp/components/Sheet';
import type { MenuGroup, MenuItem, OrderPage, QuoteLine } from './orderApi';
import { choiceProblem, groupsOf, MAX_QUANTITY, toggleOption, unitPrice } from './orderBasket';

export function QuantityStepper({
  name,
  value,
  min = 1,
  onChange,
}: {
  readonly name: string;
  readonly value: number;
  readonly min?: number | undefined;
  readonly onChange: (next: number) => void;
}) {
  return (
    <div role="group" aria-label={`How many of ${name}`} className="flex items-center gap-1">
      <Btn
        variant="ghost"
        className="min-h-9 min-w-9 pointer-coarse:min-h-11 pointer-coarse:min-w-11"
        aria-label={value > 1 || min > 0 ? `One less of ${name}` : `Take off ${name}`}
        disabled={value <= min}
        icon={<MinusIcon aria-hidden="true" className="size-4" />}
        onClick={() => onChange(value - 1)}
      />
      <span className="min-w-8 text-center text-sm font-medium tabular-nums text-ink">{value}</span>
      <Btn
        variant="ghost"
        className="min-h-9 min-w-9 pointer-coarse:min-h-11 pointer-coarse:min-w-11"
        aria-label={`One more of ${name}`}
        disabled={value >= MAX_QUANTITY}
        icon={<PlusIcon aria-hidden="true" className="size-4" />}
        onClick={() => onChange(value + 1)}
      />
    </div>
  );
}

function groupRule({ min, max }: MenuGroup): string {
  if (min > 0 && min === max) return `Choose ${min}`;
  if (min > 0) return max > 0 ? `Choose ${min} to ${max}` : `Choose at least ${min}`;
  return max > 0 ? `Up to ${max}` : 'If you like';
}

function Choices({
  legend,
  rule,
  single,
  options,
  full = false,
  chosen,
  onToggle,
}: {
  readonly legend: string;
  readonly rule: string;
  /** Exactly one of them. */
  readonly single: boolean;
  readonly options: readonly {
    readonly id: string;
    readonly name: string;
    readonly price: string;
  }[];
  /** No more of them can be chosen. */
  readonly full?: boolean | undefined;
  readonly chosen: readonly string[];
  readonly onToggle: (id: string) => void;
}) {
  return (
    <fieldset className="m-0 flex min-w-0 flex-col gap-1 border-0 p-0">
      <legend className="mb-1 p-0 text-sm font-semibold text-ink">
        {legend} <span className="font-normal text-ink3">{rule}</span>
      </legend>
      {options.map((option) => {
        const checked = chosen.includes(option.id);
        return (
          <label
            key={option.id}
            className="flex min-h-9 items-center gap-2.5 text-sm text-ink pointer-coarse:min-h-11"
          >
            <input
              type={single ? 'radio' : 'checkbox'}
              name={legend}
              checked={checked}
              disabled={full && !checked}
              onChange={() => {
                if (!single || !checked) onToggle(option.id);
              }}
            />
            <span dir="auto" className="min-w-0 flex-1 break-words">
              {option.name}
            </span>
            <span className="shrink-0 text-ink2 tabular-nums">{option.price}</span>
          </label>
        );
      })}
    </fieldset>
  );
}

/** One product of the menu: which one, what with it, how many. */
export function OrderItemSheet({
  page,
  item,
  onAdd,
  onClose,
}: {
  readonly page: OrderPage;
  readonly item: MenuItem;
  readonly onAdd: (line: QuoteLine) => void;
  readonly onClose: () => void;
}) {
  const [variant, setVariant] = useState(
    item.variants?.length === 1 ? (item.variants[0]?.id ?? '') : '',
  );
  const [options, setOptions] = useState<readonly string[]>([]);
  const [quantity, setQuantity] = useState(1);
  const [note, setNote] = useState('');
  const [error, setError] = useState('');
  const money = (n: number) => formatMoney(n, page.currency);
  const choice = { variant_id: variant, option_ids: options };
  const undecided = !!item.variants?.length && !variant;

  const add = () => {
    const problem = choiceProblem(page, item, choice);
    if (problem) {
      setError(problem);
      return;
    }
    onAdd({ product_id: item.id, ...choice, quantity, note: note.trim() });
  };

  return (
    <Sheet
      open
      onClose={onClose}
      dirty={options.length > 0 || note.trim() !== ''}
      discardBody="What you picked for this item is lost."
      title={item.name}
      subtitle={item.description}
      footer={
        <>
          <QuantityStepper name={item.name} value={quantity} onChange={setQuantity} />
          <Btn variant="primary" className="min-h-9 pointer-coarse:min-h-11" onClick={add}>
            {undecided
              ? 'Add to the basket'
              : `Add to the basket · ${money(unitPrice(page, item, choice) * quantity)}`}
          </Btn>
        </>
      }
    >
      <div className="flex flex-col gap-4">
        {error && <ErpFormError>{error}</ErpFormError>}
        {!!item.variants?.length && (
          <Choices
            legend="Which one?"
            rule="Choose 1"
            single
            options={item.variants.map((v) => ({ id: v.id, name: v.name, price: money(v.price) }))}
            chosen={[variant]}
            onToggle={(id) => {
              setVariant(id);
              setError('');
            }}
          />
        )}
        {groupsOf(page, item).map((group) => (
          <Choices
            key={group.id}
            legend={group.name}
            rule={groupRule(group)}
            single={group.min === 1 && group.max === 1}
            options={group.options.map((o) => ({
              id: o.id,
              name: o.name,
              price: o.price > 0 ? `+${money(o.price)}` : o.price < 0 ? `−${money(-o.price)}` : '',
            }))}
            full={
              group.max > 1 &&
              options.filter((id) => group.options.some((o) => o.id === id)).length >= group.max
            }
            chosen={options}
            onToggle={(id) => {
              setOptions((current) => toggleOption(current, group, id));
              setError('');
            }}
          />
        ))}
        <Field label="Note for the kitchen">
          <TextInput
            value={note}
            maxLength={140}
            placeholder="e.g. No onions"
            onChange={(e) => setNote(e.target.value)}
          />
        </Field>
        {!page.prices_include_tax && (
          <p className={cn(chromeText.xs, 'm-0 text-ink3')}>Prices are without tax.</p>
        )}
      </div>
    </Sheet>
  );
}
