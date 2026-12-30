import { useId, useState, type ReactNode } from 'react';
import { HistoryIcon } from 'lucide-react';
import { Btn, chromeText, cn, INPUT_CLS } from '@linearbits/sdk/ui';
import { countOf, formatCount, formatList } from '@erp/kit/format';
import { ErpSection, ErpToolbar } from '@erp/components/PageKit';
import type { CsvTable } from '../lib/csvParse';
import type { ImportField, ImportTarget } from '../lib/importCatalog';
import { mappedColumn, type ColumnMapping, type ImportPlan } from '../lib/importPlan';

const CELL = 'px-[var(--erp-cell-x,0.75rem)] py-[var(--erp-cell-y,0.375rem)]';

/** `mapping` with `key` taking file column `column`, or left empty when it is negative. */
function withColumn(mapping: ColumnMapping, key: string, column: number): ColumnMapping {
  const next: Record<string, number> = { ...mapping };
  for (const [field, index] of Object.entries(next)) {
    if (index === column && field !== key) delete next[field];
  }
  if (column < 0) delete next[key];
  else next[key] = column;
  return next;
}

/**
 * Step two of the import: one row per field with the file column it takes,
 * the first row's value as a check, and the choices recalled from last time.
 */
export function ColumnMapper({
  target,
  table,
  plan,
  fileName,
  mapping,
  recalled,
  missing,
  onMappingChange,
  onForget,
  onAnotherFile,
  onNext,
  children,
}: {
  readonly target: ImportTarget;
  readonly table: CsvTable;
  readonly plan: ImportPlan;
  readonly fileName: string;
  readonly mapping: ColumnMapping;
  readonly recalled: readonly string[];
  readonly missing: readonly ImportField[];
  readonly onMappingChange: (update: (current: ColumnMapping) => ColumnMapping) => void;
  readonly onForget: () => void;
  readonly onAnotherFile: () => void;
  readonly onNext: () => void;
  /** What else to decide before the rows are checked. */
  readonly children?: ReactNode;
}) {
  const missingId = useId();
  const [sampleRow, setSampleRow] = useState(0);
  const used = new Map(Object.entries(mapping).map(([key, index]) => [index, key]));
  const duplicates = new Set(table.headers.filter((name, i) => table.headers.indexOf(name) !== i));
  return (
    <ErpSection
      id="match-columns"
      title={`Match the columns of ${fileName}`}
      count={target.fields.length}
      description="Each field takes one column of the file. Fields marked * need one."
      collapsible={false}
      landmark
    >
      {recalled.length > 0 && (
        <p
          className={cn(
            chromeText.xs,
            'flex flex-wrap items-center gap-2 border-b border-edge bg-[var(--eh-soft)] px-[var(--erp-cell-x,0.75rem)] py-1.5 text-ink2',
          )}
        >
          <HistoryIcon aria-hidden="true" className="size-3.5 text-[var(--eh-ink)]" />
          {`${formatCount(recalled.length)} ${recalled.length === 1 ? 'column is' : 'columns are'} matched the way you did last time for ${target.label.toLowerCase()}.`}
          <Btn size="xs" variant="quiet" onClick={onForget}>
            Forget and match again
          </Btn>
        </p>
      )}
      <div className="overflow-x-auto">
        <table
          aria-label="Fields and the file columns they take"
          className={cn(chromeText.sm, 'w-full min-w-[32rem] border-collapse text-start')}
        >
          <thead className="bg-panel2">
            <tr>
              <th scope="col" className={cn(chromeText.xs, CELL, 'font-medium text-ink3')}>
                Field
              </th>
              <th scope="col" className={cn(chromeText.xs, CELL, 'font-medium text-ink3')}>
                Column in the file
              </th>
              <th scope="col" className={cn(chromeText.xs, CELL, 'font-medium text-ink3')}>
                {table.rows.length > 1 ? (
                  <select
                    aria-label="Sample row"
                    value={sampleRow}
                    className={cn(INPUT_CLS, 'erp-select')}
                    onChange={(event) => setSampleRow(Number(event.target.value))}
                  >
                    {table.lines.map((line, index) => (
                      <option value={index} key={line}>
                        Line {formatCount(line)}
                      </option>
                    ))}
                  </select>
                ) : (
                  'First row'
                )}
              </th>
            </tr>
          </thead>
          <tbody>
            {target.fields.map((field) => {
              const column = mappedColumn(mapping, field.key);
              const sample = column === null ? '' : (table.rows[sampleRow]?.[column] ?? '');
              const absent = field.required && column === null;
              return (
                <tr key={field.key} className="border-t border-edge">
                  <th scope="row" className={cn(CELL, 'text-start font-normal')}>
                    <span className="font-medium text-ink">{field.label}</span>
                    {field.required && (
                      <span className="text-bad">
                        {' *'}
                        <span className="sr-only">(required)</span>
                      </span>
                    )}
                  </th>
                  <td className={CELL}>
                    <select
                      aria-label={`Column for ${field.label}`}
                      aria-required={field.required || undefined}
                      aria-invalid={absent || undefined}
                      aria-describedby={absent ? missingId : undefined}
                      className={cn(INPUT_CLS, 'erp-select', absent && 'border-bad')}
                      value={column ?? -1}
                      onChange={(e) => {
                        const value = Number(e.target.value);
                        onMappingChange((current) => withColumn(current, field.key, value));
                      }}
                    >
                      <option value={-1}>— Leave empty —</option>
                      {table.headers.map((header, i) => (
                        <option
                          key={`${header}-${i}`}
                          value={i}
                          disabled={used.has(i) && used.get(i) !== field.key}
                        >
                          {duplicates.has(header) ? `${header} (column ${i + 1})` : header}
                        </option>
                      ))}
                    </select>
                  </td>
                  <td className={cn(chromeText.xs, CELL, 'max-w-[14rem] truncate text-ink3')}>
                    {sample || '—'}
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
      {children && (
        <div className="border-t border-edge px-[var(--erp-cell-x,0.75rem)] py-3">{children}</div>
      )}
      {missing.length === 0 && (
        <div className={cn(chromeText.sm, 'border-t border-edge px-3 py-2 text-ink2')}>
          <p role="status">
            {countOf(plan.records.length, 'row')} {plan.records.length === 1 ? 'passes' : 'pass'}{' '}
            local checks · {formatCount(plan.issues.length)} with problems ·{' '}
            {countOf(table.headers.length - used.size, 'unmapped column')}
          </p>
          {plan.issues.length > 0 && (
            <details className="mt-1">
              <summary className="cursor-pointer text-warn">Show file problems</summary>
              <ul className="max-h-48 overflow-auto">
                {plan.issues.map((issue) => (
                  <li key={issue.line} className="py-1">
                    Line {formatCount(issue.line)} · {issue.message}
                  </li>
                ))}
              </ul>
            </details>
          )}
        </div>
      )}
      <ErpToolbar
        label="Next step"
        className="border-t border-edge px-[var(--erp-cell-x,0.75rem)] py-2"
        start={
          missing.length > 0 ? (
            <p id={missingId} role="alert" className={cn(chromeText.xs, 'text-bad')}>
              {`Choose a column for ${formatList(missing.map((f) => f.label))}.`}
            </p>
          ) : undefined
        }
        end={
          <>
            <Btn variant="quiet" onClick={onAnotherFile}>
              Another file
            </Btn>
            <Btn variant="primary" disabled={missing.length > 0} onClick={onNext}>
              Check the rows
            </Btn>
          </>
        }
      />
    </ErpSection>
  );
}
