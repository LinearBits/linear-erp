import type { Ref } from 'react';
import { cn, INPUT_CLS } from '@linearbits/sdk/ui';
import { pickRecordLabel, type ErpRecord } from '@erp/kit/entity';

/**
 * A filter over one reference (staff, service): "All …" or one record. A
 * chosen record missing from `rows` (still loading, inactive, past the first
 * page) keeps its own option, so the select never reads "All …" while it filters.
 */
export function RecordFilter({
  label,
  allLabel,
  value,
  rows,
  selectedLabel,
  onChange,
  ref,
}: {
  readonly label: string;
  readonly allLabel: string;
  readonly value: string;
  readonly rows: readonly ErpRecord[];
  /** The chosen record's name when it is known elsewhere (the calendar's reference labels). */
  readonly selectedLabel?: string | undefined;
  readonly onChange: (value: string) => void;
  readonly ref?: Ref<HTMLSelectElement> | undefined;
}) {
  const listed = !value || rows.some((row) => String(row.id) === value);
  return (
    <select
      ref={ref}
      aria-label={label}
      className={cn(INPUT_CLS, 'w-auto max-w-[12rem] min-w-0')}
      value={value}
      onChange={(e) => onChange(e.target.value)}
    >
      <option value="">{allLabel}</option>
      {!listed && <option value={value}>{selectedLabel || `Chosen ${label.toLowerCase()}`}</option>}
      {rows.map((row) => (
        <option key={String(row.id)} value={String(row.id)}>
          {pickRecordLabel(row)}
        </option>
      ))}
    </select>
  );
}
