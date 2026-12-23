import type { KeyboardEvent, Ref } from 'react';
import { chromeText, cn, INPUT_CLS } from '@linearbits/sdk/ui';
import { UnitSelect } from '@erp/components/UnitSelect';
import { formatQuantity } from '@erp/kit/format';
import type { ItemUnit } from '@erp/kit/itemUnits';
import { parseCounted } from '../lib/countSheet';
import type { PackCount } from '../lib/countPacks';

/**
 * What was counted of one line: pieces, or packs and the pieces outside them
 * for an item that comes in packs.
 */
export function CountCell({
  label,
  own,
  raw,
  units,
  packs,
  disabled = false,
  inputRef,
  onEntry,
  onPacks,
  onKeyDown,
}: {
  readonly label: string;
  /** The item's own unit. */
  readonly own: string;
  /** The count typed in the item's own unit. */
  readonly raw: string;
  readonly units: readonly ItemUnit[];
  readonly packs: PackCount | undefined;
  readonly disabled?: boolean;
  readonly inputRef: Ref<HTMLInputElement>;
  readonly onEntry: (value: string) => void;
  readonly onPacks: (packs: PackCount) => void;
  readonly onKeyDown: (event: KeyboardEvent<HTMLInputElement>) => void;
}) {
  const field = (
    what: string,
    value: string,
    onChange: (value: string) => void,
    more: { readonly ref?: Ref<HTMLInputElement>; readonly wide?: boolean } = {},
  ) => {
    const invalid = parseCounted(value) === null;
    return (
      <input
        ref={more.ref}
        inputMode="decimal"
        autoComplete="off"
        aria-label={`${what} ${label}`}
        aria-invalid={invalid || undefined}
        className={cn(
          INPUT_CLS,
          'text-end tabular-nums',
          more.wide ? 'w-28' : 'w-20',
          invalid && 'border-bad',
        )}
        value={value}
        disabled={disabled}
        placeholder="—"
        onChange={(e) => onChange(e.target.value)}
        onKeyDown={onKeyDown}
      />
    );
  };
  const total = packs ? parseCounted(raw) : undefined;
  return (
    <div className="inline-flex flex-col items-end gap-1">
      {packs ? (
        <span className="flex items-center gap-1">
          {field(
            `Counted ${packs.unit.name} of`,
            packs.packs,
            (value) => onPacks({ ...packs, packs: value }),
            { ref: inputRef },
          )}
          <span aria-hidden="true" className={cn(chromeText.xs, 'text-ink3')}>
            +
          </span>
          {field('Loose pieces of', packs.loose, (value) => onPacks({ ...packs, loose: value }))}
        </span>
      ) : (
        field('Counted', raw, onEntry, { ref: inputRef, wide: true })
      )}
      {units.length > 0 && !disabled && (
        <UnitSelect
          label={`Count ${label} in`}
          className="w-auto max-w-40"
          value={packs?.unit.name ?? ''}
          units={units}
          own={own}
          onChange={(name) => {
            const unit = units.find((u) => u.name === name);
            if (unit) onPacks({ unit, packs: packs?.packs ?? '', loose: packs?.loose ?? raw });
            else onEntry(raw);
          }}
        />
      )}
      {typeof total === 'number' && (
        <span className={cn(chromeText.xs, 'erp-num text-ink3')}>
          {`= ${formatQuantity(total)} ${own || 'units'}`}
        </span>
      )}
    </div>
  );
}
