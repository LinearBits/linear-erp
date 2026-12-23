import { chromeText, cn, INPUT_CLS } from '@linearbits/sdk/ui';
import { formatQuantity } from '@erp/kit/format';
import { packLabel, unitsIn, type ItemUnit } from '@erp/kit/itemUnits';

/**
 * Chooses the unit a quantity is entered in: the item's own (''), one of its
 * packs, or a measure of the same kind. Nothing to choose, nothing shown.
 */
export function UnitSelect({
  value,
  onChange,
  units,
  own,
  label,
  disabled,
  className,
}: {
  readonly value: string;
  readonly onChange: (name: string) => void;
  readonly units: readonly ItemUnit[];
  /** The item's own unit, as the catalog names it. */
  readonly own: string;
  readonly label: string;
  readonly disabled?: boolean | undefined;
  readonly className?: string | undefined;
}) {
  if (units.length === 0 && !value) return null;
  const packs = units.filter((unit) => unit.pack);
  const others = units.filter((unit) => !unit.pack);
  const known = !value || units.some((unit) => unit.name === value);
  const option = (unit: ItemUnit) => (
    <option key={unit.name} value={unit.name}>
      {packLabel(unit)}
    </option>
  );
  return (
    <select
      aria-label={label}
      className={cn(INPUT_CLS, 'erp-select', className)}
      value={value}
      disabled={disabled}
      onChange={(e) => onChange(e.target.value)}
    >
      <option value="">{own || 'unit'}</option>
      {!known && <option value={value}>{value}</option>}
      {packs.map(option)}
      {packs.length > 0 && others.length > 0 ? (
        <optgroup label="Other units">{others.map(option)}</optgroup>
      ) : (
        others.map(option)
      )}
    </select>
  );
}

/** Under a quantity in packs, what it comes to in the item's own unit. */
export function UnitsNote({
  count,
  unit,
  own,
  className,
}: {
  readonly count: number;
  readonly unit: ItemUnit | null;
  readonly own: string;
  readonly className?: string | undefined;
}) {
  if (!unit || !(count > 0)) return null;
  return (
    <p className={cn(chromeText.xs, 'erp-num m-0 mt-1 text-start text-ink3', className)}>
      {`= ${formatQuantity(unitsIn(count, unit.units))} ${own || 'units'}`}
    </p>
  );
}
