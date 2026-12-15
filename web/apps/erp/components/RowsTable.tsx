import { useMemo } from 'react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { formatFieldValue, type ErpEntityField } from '@erp/kit/entity';
import { rowsFromValue, rowsSpec, visibleRowFields } from '@erp/kit/rows';
import { useRefLabels } from '@erp/hooks/useRefLabels';

/** A `rows` field read-only: a compact table of its rows, one column per sub-field that holds a value. */
export function RowsTable({
  field,
  value,
  context,
}: {
  readonly field: ErpEntityField;
  readonly value: unknown;
  readonly context: {
    readonly refLabels?: ReadonlyMap<string, string> | undefined;
    readonly fallbackCurrency?: string | undefined;
  };
}) {
  const spec = rowsSpec(field);
  const rows = useMemo(() => {
    const nested =
      field.readOnly && value && typeof value === 'object' && !Array.isArray(value)
        ? (value as Record<string, unknown>)[field.key]
        : undefined;
    return rowsFromValue(field, nested ?? value);
  }, [field, value]);
  const columns = useMemo(() => spec?.fields.filter((sub) => sub.column !== false) ?? [], [spec]);
  const fetched = useRefLabels(columns, rows);
  if (!spec || rows.length === 0) return <span className="text-ink3">—</span>;
  const refLabels = new Map([...(context.refLabels ?? []), ...fetched]);
  const cells = rows.map((row) => {
    const visible = new Set(visibleRowFields(spec, row).map((sub) => sub.key));
    return columns.map((sub) =>
      visible.has(sub.key)
        ? formatFieldValue(sub, row, { refLabels, fallbackCurrency: context.fallbackCurrency })
        : '',
    );
  });
  const shown = columns
    .map((sub, at) => ({ sub, at }))
    .filter(({ at }) => cells.some((row) => row[at]));
  const cell = 'border-b border-edge/60 px-1.5 py-1 text-start align-top';
  return (
    <div
      className={cn('erp-record-lines overflow-x-auto overscroll-x-contain', focusRing)}
      tabIndex={0}
      role="group"
      aria-label={field.label}
    >
      <table aria-label={field.label} className={cn(chromeText.xs, 'w-full border-collapse')}>
        <thead className="text-ink3">
          <tr>
            <th scope="col" className={cn(cell, 'w-6 font-normal')}>
              <span className="sr-only">{spec.noun}</span>#
            </th>
            {shown.map(({ sub }) => (
              <th key={sub.key} scope="col" className={cn(cell, 'font-normal')}>
                {sub.label}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {cells.map((row, index) => (
            <tr key={index}>
              <td className={cn(cell, 'text-ink3 tabular-nums')}>{index + 1}</td>
              {shown.map(({ sub, at }) => (
                <td key={sub.key} className={cell}>
                  {row[at] || <span className="text-ink3">—</span>}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
