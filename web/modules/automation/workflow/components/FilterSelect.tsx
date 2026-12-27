import { chromeText, cn, INPUT_CLS } from '@linearbits/sdk/ui';

/** A list's filter by one of the values its rows have; hidden while they have none. */
export function FilterSelect({
  label,
  everything,
  value,
  current,
  options,
  onChange,
}: {
  readonly label: string;
  /** What no filter is called: "All apps". */
  readonly everything: string;
  readonly value: string;
  /** What `value` is called, for one no row has. */
  readonly current: string;
  /** Values with their names, repeated as the rows repeat them. */
  readonly options: readonly (readonly [value: string, label: string])[];
  readonly onChange: (value: string) => void;
}) {
  const named = new Map(options);
  if (value && !named.has(value)) named.set(value, current);
  if (named.size === 0) return null;
  const sorted = [...named].sort(([, a], [, b]) => a.localeCompare(b));
  return (
    <label className="flex min-w-0 max-w-full items-center gap-2">
      <span className={cn(chromeText.xs, 'shrink-0 text-ink3')}>{label}</span>
      <select
        className={cn(INPUT_CLS, 'erp-select w-44 min-w-0 max-w-full')}
        value={value}
        onChange={(event) => onChange(event.target.value)}
      >
        <option value="">{everything}</option>
        {sorted.map(([option, name]) => (
          <option key={option} value={option}>
            {name}
          </option>
        ))}
      </select>
    </label>
  );
}
