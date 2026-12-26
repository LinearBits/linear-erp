import { Link } from 'react-router-dom';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { drillLink, type PivotTable } from '../lib/pivot';
import type { PivotDimension, PivotEntity } from '../lib/pivotCatalog';
import { ShareBar } from './ReportParts';

const HEAD_CELL = cn(chromeText.xs, 'px-[var(--erp-cell-x,0.75rem)] py-2 font-semibold');
const ROW_HEAD = 'sticky start-0 text-start';
const NUM_CELL = cn(chromeText.sm, 'erp-num');

/**
 * The pivot as a table: one row per group, a column per value of the second
 * field, and totals both ways. `heat` shades each cell by its size; row names
 * open the group's records when the list can filter to it.
 */
export function PivotGrid({
  table,
  entity,
  rowDim,
  colDim,
  valueLabel,
  format,
  heat,
  onDrillCell,
}: {
  readonly table: PivotTable;
  readonly entity: PivotEntity;
  readonly rowDim: PivotDimension;
  readonly colDim: PivotDimension | null;
  readonly valueLabel: string;
  readonly format: (value: number) => string;
  readonly heat: boolean;
  readonly onDrillCell?: ((rowIndex: number, colIndex: number | null) => void) | undefined;
}) {
  const maxRow = Math.max(0, ...table.rowTotals.map(Math.abs));
  const shade = (value: number) =>
    heat && table.maxCell > 0 && value !== 0
      ? {
          background: `color-mix(in oklab, var(--eh) ${Math.round((Math.abs(value) / table.maxCell) * 38)}%, transparent)`,
        }
      : undefined;
  return (
    <div className="erp-table max-h-[70dvh] overflow-auto rounded-[var(--radius)] border border-edge bg-panel">
      <table className="w-full border-collapse">
        <caption className="sr-only">
          {valueLabel} by {rowDim.label}
          {colDim ? ` and ${colDim.label}` : ''}
        </caption>
        <thead className="sticky top-0 z-[1]">
          <tr>
            <th
              scope="col"
              className={cn(HEAD_CELL, 'sticky start-0 z-[1] bg-panel2 text-start text-ink2')}
            >
              {rowDim.label}
              {colDim ? ` / ${colDim.label}` : ''}
            </th>
            {colDim &&
              table.cols.map((col) => (
                <th key={col.key} scope="col" className={cn(HEAD_CELL, 'erp-num text-ink2')}>
                  {col.label}
                </th>
              ))}
            <th scope="col" className={cn(HEAD_CELL, 'erp-num text-[var(--eh-ink)]')}>
              Total
            </th>
          </tr>
        </thead>
        <tbody>
          {table.rows.map((row, r) => {
            const link = drillLink(entity, rowDim, row);
            const total = table.rowTotals[r] ?? 0;
            return (
              <tr key={row.key} className="border-t border-edge">
                <th
                  scope="row"
                  className={cn(chromeText.sm, ROW_HEAD, 'bg-panel font-medium text-ink')}
                >
                  {link ? (
                    <Link
                      to={link}
                      className={cn(
                        focusRing,
                        'rounded-sm hover:text-[var(--eh-ink)] hover:underline',
                      )}
                    >
                      {row.label}
                    </Link>
                  ) : (
                    row.label
                  )}
                </th>
                {colDim &&
                  (table.cells[r] ?? []).map((value, c) => (
                    <td key={table.cols[c]?.key ?? c} className={NUM_CELL} style={shade(value)}>
                      {value === 0 ? (
                        <span className="text-ink3">·</span>
                      ) : onDrillCell ? (
                        <button
                          tabIndex={0}
                          type="button"
                          onClick={() => onDrillCell(r, c)}
                          aria-label={`Inspect ${row.label} × ${table.cols[c]?.label ?? ''}: ${format(value)}`}
                          className={cn(
                            focusRing,
                            'w-full rounded px-1 py-0.5 text-end hover:text-[var(--eh-ink)] hover:underline',
                          )}
                        >
                          {format(value)}
                        </button>
                      ) : (
                        format(value)
                      )}
                    </td>
                  ))}
                <td className={cn(NUM_CELL, 'min-w-32 font-semibold text-ink')}>
                  <span className="flex items-center justify-end gap-2">
                    <ShareBar
                      share={maxRow > 0 ? Math.abs(total) / maxRow : 0}
                      className="hidden h-1.5 w-16 sm:block"
                    />
                    {total !== 0 && onDrillCell ? (
                      <button
                        tabIndex={0}
                        type="button"
                        onClick={() => onDrillCell(r, null)}
                        aria-label={`Inspect ${row.label} total: ${format(total)}`}
                        className={cn(
                          focusRing,
                          'rounded px-1 py-0.5 hover:text-[var(--eh-ink)] hover:underline',
                        )}
                      >
                        {format(total)}
                      </button>
                    ) : (
                      format(total)
                    )}
                  </span>
                </td>
              </tr>
            );
          })}
        </tbody>
        <tfoot>
          <tr className="border-t-2 border-[var(--eh-line)] bg-[var(--eh-soft)]">
            <th
              scope="row"
              className={cn(chromeText.sm, ROW_HEAD, 'bg-[var(--eh-soft)] font-semibold text-ink')}
            >
              Total
            </th>
            {colDim &&
              table.colTotals.map((value, c) => (
                <td
                  key={table.cols[c]?.key ?? c}
                  className={cn(NUM_CELL, 'font-semibold text-ink')}
                >
                  {format(value)}
                </td>
              ))}
            <td className={cn(NUM_CELL, 'font-semibold text-[var(--eh-ink)]')}>
              {format(table.total)}
            </td>
          </tr>
        </tfoot>
      </table>
    </div>
  );
}
