import { useEffect, useState } from 'react';
import { CheckIcon, PlusIcon, XIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, focusRing, INPUT_CLS } from '@linearbits/sdk/ui';
import {
  parseValueList,
  previewVariantName,
  previewVariantSku,
  type Combination,
  type OptionSet,
} from '../lib/variantMatrix';

export interface VariantOption {
  /** Saved attribute id, or `run:<n>` for an option typed for this run. */
  readonly key: string;
  readonly name: string;
  readonly values: readonly string[];
  readonly saved: boolean;
}

function ValueToggle({
  value,
  on,
  onToggle,
}: {
  readonly value: string;
  readonly on: boolean;
  readonly onToggle: () => void;
}) {
  return (
    <button
      tabIndex={0}
      type="button"
      aria-pressed={on}
      onClick={onToggle}
      className={cn(
        chromeText.xs,
        focusRing,
        'inline-flex min-h-7 items-center gap-1 rounded-full border px-2.5 py-0.5 font-medium transition-colors motion-reduce:transition-none',
        on
          ? 'border-[var(--eh-line,var(--accent))] bg-[var(--eh-soft,var(--surface-2))] text-[var(--eh-ink,var(--text))]'
          : 'border-edge text-ink3 hover:bg-panel2 hover:text-ink',
      )}
    >
      {on && <CheckIcon aria-hidden="true" className="size-3" />}
      {value}
    </button>
  );
}

/** One option's values as toggles, with all/none, a field for another value, and removal for a run option. */
export function OptionFieldset({
  option,
  picked,
  onToggleValue,
  onSetPicked,
  onAddValues,
  onRemove,
  onTyping,
}: {
  readonly option: VariantOption;
  readonly picked: readonly string[];
  readonly onToggleValue: (value: string) => void;
  readonly onSetPicked: (values: readonly string[]) => void;
  /** Values not yet in the option (compared without case). */
  readonly onAddValues: (values: readonly string[]) => void;
  readonly onRemove: () => void;
  /** Whether a value is typed but not yet added, so leaving can ask first. */
  readonly onTyping?: ((typed: boolean) => void) | undefined;
}) {
  const [draft, setDraft] = useState('');
  const typed = draft.trim() !== '';
  useEffect(() => {
    onTyping?.(typed);
  }, [typed, onTyping]);
  const everyPicked = picked.length === option.values.length;
  const addDraft = () => {
    const known = new Set(option.values.map((v) => v.toLowerCase()));
    const values = parseValueList(draft).filter((v) => !known.has(v.toLowerCase()));
    if (values.length === 0) return;
    onAddValues(values);
    setDraft('');
  };
  return (
    <fieldset className="flex flex-col gap-1.5 px-3 py-2.5">
      <legend className="sr-only">{option.name}</legend>
      <div className="flex items-center gap-2">
        <span className={cn(chromeText.sm, 'flex-1 font-semibold text-ink')}>
          {option.name}
          {!option.saved && <span className="font-normal text-ink3"> · this run only</span>}
        </span>
        <Btn
          variant="quiet"
          size="xs"
          onClick={() => onSetPicked(everyPicked ? [] : [...option.values])}
        >
          {everyPicked && picked.length > 0 ? 'None' : 'All'}
        </Btn>
        {!option.saved && (
          <Btn
            variant="quiet"
            size="xs"
            aria-label={`Remove ${option.name}`}
            icon={<XIcon className="size-3.5" />}
            onClick={onRemove}
          />
        )}
      </div>
      <div className="flex flex-wrap gap-1">
        {option.values.map((value) => (
          <ValueToggle
            key={value}
            value={value}
            on={picked.includes(value)}
            onToggle={() => onToggleValue(value)}
          />
        ))}
      </div>
      <form
        className="flex gap-1.5"
        onSubmit={(e) => {
          e.preventDefault();
          addDraft();
        }}
      >
        <label className="min-w-0 flex-1">
          <span className="sr-only">{`Another ${option.name} value`}</span>
          <input
            className={cn(INPUT_CLS, 'py-1')}
            placeholder="Another value"
            value={draft}
            onChange={(e) => setDraft(e.target.value)}
          />
        </label>
        <Btn
          variant="ghost"
          size="xs"
          type="submit"
          aria-label={`Add a ${option.name} value`}
          icon={<PlusIcon className="size-3.5" />}
        />
      </form>
    </fieldset>
  );
}

const cellCls = 'px-[var(--erp-cell-x,0.5rem)] py-[var(--erp-cell-y,0.375rem)]';

/** Two options: rows by the first, columns by the second; each cell one combination. */
export function MatrixGrid({
  rows,
  cols,
  combos,
  existing,
  excluded,
  onToggle,
}: {
  readonly rows: OptionSet;
  readonly cols: OptionSet;
  readonly combos: readonly Combination[];
  readonly existing: ReadonlySet<string>;
  readonly excluded: ReadonlySet<string>;
  readonly onToggle: (key: string) => void;
}) {
  const byCell = new Map(
    combos.map((c) => [`${c.attributes[rows.name]}\u0000${c.attributes[cols.name]}`, c]),
  );
  return (
    <div className="overflow-x-auto">
      <table className="w-full border-collapse">
        <caption className="sr-only">{`${rows.name} by ${cols.name}`}</caption>
        <thead>
          <tr>
            <th scope="col" className={cn(chromeText.xs, cellCls, 'text-start text-ink3')}>
              {`${rows.name} \\ ${cols.name}`}
            </th>
            {cols.values.map((c) => (
              <th
                key={c}
                scope="col"
                className={cn(chromeText.xs, cellCls, 'text-center font-semibold text-ink2')}
              >
                {c}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.values.map((r) => (
            <tr key={r} className="border-t border-edge">
              <th
                scope="row"
                className={cn(chromeText.xs, cellCls, 'text-start font-semibold text-ink2')}
              >
                {r}
              </th>
              {cols.values.map((c) => {
                const combo = byCell.get(`${r}\u0000${c}`);
                if (!combo) return <td key={c} />;
                const exists = existing.has(combo.key);
                return (
                  <td key={c} className="px-1 py-1 text-center">
                    {exists ? (
                      <span
                        className={cn(chromeText.tight, 'text-ink3')}
                        title="This variant exists"
                      >
                        Exists
                      </span>
                    ) : (
                      <label className="inline-flex cursor-pointer items-center justify-center p-1">
                        <span className="sr-only">{`${r} / ${c}`}</span>
                        <input
                          type="checkbox"
                          className="size-4 accent-[var(--eh)]"
                          checked={!excluded.has(combo.key)}
                          onChange={() => onToggle(combo.key)}
                        />
                      </label>
                    )}
                  </td>
                );
              })}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

/** Every combination as a row with its previewed name and SKU. */
export function CombinationList({
  combos,
  existing,
  excluded,
  onToggle,
  productName,
  skuBase,
}: {
  readonly combos: readonly Combination[];
  readonly existing: ReadonlySet<string>;
  readonly excluded: ReadonlySet<string>;
  readonly onToggle: (key: string) => void;
  readonly productName: string;
  /** The product's SKU and name the SKU preview is built from; none while it loads. */
  readonly skuBase: { readonly sku: string; readonly name: string } | null;
}) {
  return (
    <ul className="max-h-[32rem] divide-y divide-edge overflow-y-auto" aria-label="Combinations">
      {combos.map((combo) => {
        const exists = existing.has(combo.key);
        const name = previewVariantName(productName, combo.attributes);
        return (
          <li key={combo.key} className="flex items-center gap-2 px-3 py-1.5">
            <input
              type="checkbox"
              aria-label={name}
              className="size-4 accent-[var(--eh)]"
              disabled={exists}
              checked={!exists && !excluded.has(combo.key)}
              onChange={() => onToggle(combo.key)}
            />
            <span className="min-w-0 flex-1">
              <span className={cn(chromeText.sm, 'block truncate text-ink')}>{name}</span>
              <span className={cn(chromeText.xs, 'block truncate font-mono text-ink3')}>
                {skuBase ? previewVariantSku(skuBase, combo.attributes) : ''}
              </span>
            </span>
            {exists && (
              <Chip tone="default" icon={null}>
                Exists
              </Chip>
            )}
          </li>
        );
      })}
    </ul>
  );
}
