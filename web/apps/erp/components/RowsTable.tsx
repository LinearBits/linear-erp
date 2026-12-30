import { useMemo } from 'react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { formatFieldValue, type ErpEntityField, type ErpRecord } from '@erp/kit/entity';
import { rowsFromValue, rowsSpec, visibleRowFields } from '@erp/kit/rows';
import { UNAVAILABLE_LABEL, useRefLabels } from '@erp/hooks/useRefLabels';
import './recordLines.css';

const NUMERIC = new Set(['money', 'number', 'integer', 'percent']);

/** The same visible columns and cells feed the table and the detail search. */
export function displayRows(field: ErpEntityField, value: unknown) {
  const spec = rowsSpec(field);
  const nested =
    field.readOnly && value && typeof value === 'object' && !Array.isArray(value)
      ? (value as ErpRecord)[field.key]
      : undefined;
  const rows = rowsFromValue(field, nested ?? value);
  const columns = spec?.fields.filter((sub) => sub.column !== false) ?? [];
  const visible = spec ? rows.map((row) => new Set(visibleRowFields(spec, row))) : [];
  const refs = rows.map((row, index) =>
    Object.fromEntries(
      columns
        .filter((sub) => sub.type === 'ref' && visible[index]?.has(sub))
        .map((sub) => [sub.key, row[sub.key]]),
    ),
  );
  return { spec, columns, rows, visible, refs };
}

export function displayCells(
  table: ReturnType<typeof displayRows>,
  refLabels: ReadonlyMap<string, string>,
  fallbackCurrency?: string,
) {
  return table.rows.map((row, index) =>
    table.columns.map((sub) => {
      if (!table.visible[index]?.has(sub)) return '';
      const raw = row[sub.key];
      if (sub.type === 'ref' && raw && !refLabels.has(String(raw))) return UNAVAILABLE_LABEL;
      return formatFieldValue(sub, row, { refLabels, fallbackCurrency });
    }),
  );
}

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
  const table = useMemo(() => displayRows(field, value), [field, value]);
  const { spec, columns, rows } = table;
  const fetched = useRefLabels(columns, table.refs);
  if (!spec || rows.length === 0) return <span className="text-ink3">—</span>;
  const refLabels = new Map([...(context.refLabels ?? []), ...fetched]);
  const cells = displayCells(table, refLabels, context.fallbackCurrency);
  const shown = columns
    .map((sub, at) => ({ sub, at, numeric: NUMERIC.has(sub.type) }))
    .filter(({ at }) => cells.some((row) => row[at]));
  if (!shown.length) return <span className="text-ink3">—</span>;
  const cell = 'border-b border-edge/60 px-1.5 py-1 text-start align-top';
  return (
    <div
      className={cn('erp-record-lines overflow-x-auto overscroll-x-contain', focusRing)}
      tabIndex={0}
      role="group"
      aria-label={field.label}
    >
      <table
        aria-label={field.label}
        className={cn(chromeText.xs, 'w-full border-separate border-spacing-0')}
      >
        <thead className="text-ink3">
          <tr>
            <th scope="col" className={cn(cell, 'w-6 font-normal')}>
              <span className="sr-only">{spec.noun}</span>#
            </th>
            {shown.map(({ sub, numeric }) => (
              <th
                key={sub.key}
                scope="col"
                className={cn(cell, 'font-normal', numeric && 'text-end')}
              >
                {sub.label}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {cells.map((row, index) => (
            <tr key={index}>
              <th
                scope="row"
                aria-label={`${spec.noun} ${index + 1}`}
                className={cn(cell, 'font-normal text-ink3 tabular-nums')}
              >
                {index + 1}
              </th>
              {shown.map(({ sub, at, numeric }) => (
                <td
                  key={sub.key}
                  className={cn(cell, numeric && 'text-end tabular-nums whitespace-nowrap')}
                >
                  {row[at] ? <bdi>{row[at]}</bdi> : <span className="text-ink3">—</span>}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
