import { useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import { ArrowUpRightIcon, SearchIcon } from 'lucide-react';
import { chromeText, cn, focusRing, INPUT_CLS } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { formatMoney, formatQuantity, countOf } from '@erp/kit/format';
import { matchTerms } from '@erp/kit/termSearch';
import type { PivotMeasure } from '../lib/pivot';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { Sheet } from '@erp/components/Sheet';
import { Timestamp } from '@erp/components/Timestamp';
import { humanize } from '@erp/kit/entity';
import type { PivotEntity } from '../lib/pivotCatalog';

type Row = Record<string, unknown>;

export interface PivotDrilldownSelection {
  readonly rowKey: string;
  readonly rowLabel: string;
  readonly colKey: string | null;
  readonly colLabel: string | null;
  readonly valueText: string;
  readonly records: readonly Row[];
}

function recordLabel(row: Row): string {
  for (const key of [
    'sale_number',
    'invoice_number',
    'order_number',
    'number',
    'name',
    'title',
    'full_name',
    'sku',
    'code',
  ]) {
    const val = row[key];
    if (typeof val === 'string' && val.trim()) return val.trim();
  }
  return typeof row['id'] === 'string' ? row['id'].slice(0, 8) : 'Record';
}

function recordAmount(row: Row, field: string | undefined): number | null {
  if (!field) return null;
  const raw = row[field];
  const n = typeof raw === 'number' ? raw : typeof raw === 'string' ? Number(raw) : NaN;
  return Number.isFinite(n) ? n : null;
}

/**
 * In-place drill-down sheet opened by clicking a populated cell in `PivotGrid`
 * (ported from archived linear-erp `PivotDrilldownDialog`). Shows the exact
 * records behind that (row × column) intersection with search, CSV export, and
 * direct links to each record.
 */
export function PivotDrilldownSheet({
  selection,
  entity,
  currency,
  measure,
  onClose,
}: {
  readonly selection: PivotDrilldownSelection | null;
  readonly entity: PivotEntity;
  readonly currency: string | undefined;
  readonly measure: PivotMeasure;
  readonly onClose: () => void;
}) {
  const [query, setQuery] = useState('');
  const [sort, setSort] = useState('original');
  const records = selection?.records ?? [];
  const metric = entity.measures.find((m) => m.field === measure.field);
  const field = metric?.field;
  const codeOf = (row: Row) =>
    (String(row[entity.currencyField ?? 'currency'] ?? '').trim() || currency || '')
      .trim()
      .toUpperCase();
  const filtered = useMemo(() => {
    const matches = matchTerms(query);
    const rows = records.filter((row) =>
      matches(
        recordLabel(row),
        String(row['status'] ?? ''),
        String(row['id'] ?? ''),
        String(row[entity.dateField] ?? ''),
      ),
    );
    if (sort === 'name') rows.sort((a, b) => recordLabel(a).localeCompare(recordLabel(b)));
    if (sort === 'date')
      rows.sort((a, b) =>
        String(b[entity.dateField] ?? '').localeCompare(String(a[entity.dateField] ?? '')),
      );
    if (sort === 'value')
      rows.sort((a, b) => (recordAmount(b, field) ?? 0) - (recordAmount(a, field) ?? 0));
    return rows;
  }, [records, query, sort, field, entity.dateField]);
  const totals = new Map<string, { count: number; sum: number }>();
  for (const row of filtered) {
    const key = metric?.money ? codeOf(row) : '';
    const group = totals.get(key) ?? { count: 0, sum: 0 };
    group.count++;
    group.sum += recordAmount(row, field) ?? 0;
    totals.set(key, group);
  }
  const format = (value: number, code: string) =>
    metric?.money ? formatMoney(value, code) : formatQuantity(value);
  const subtotals = [...totals].map(([code, group]) =>
    format(measure.aggregate === 'avg' ? group.sum / group.count : group.sum, code),
  );

  const title = selection
    ? selection.colLabel
      ? `${selection.rowLabel} × ${selection.colLabel}`
      : selection.rowLabel
    : '';
  const surfaceBase = entity.surface
    ? erpModulePath(entity.surface.module, entity.surface.id)
    : null;

  return (
    <Sheet
      size="xl"
      open={selection !== null}
      onClose={() => {
        setQuery('');
        setSort('original');
        onClose();
      }}
      title={title}
      subtitle={
        selection
          ? `${entity.label} · ${countOf(selection.records.length, 'record')} · ${selection.valueText}`
          : undefined
      }
    >
      {selection && (
        <div className="flex flex-col gap-3">
          <div className="flex flex-wrap items-center gap-2">
            <div className="relative min-w-0 flex-1">
              <SearchIcon
                aria-hidden="true"
                className="pointer-events-none absolute start-2.5 top-1/2 size-3.5 -translate-y-1/2 text-ink3"
              />
              <input
                type="search"
                aria-label="Filter drill-down records"
                placeholder="Filter these records…"
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                className={cn(INPUT_CLS, 'ps-8')}
              />
            </div>
            <select
              aria-label="Sort drill-down records"
              className={cn(INPUT_CLS, 'w-auto')}
              value={sort}
              onChange={(event) => setSort(event.target.value)}
            >
              <option value="original">Original order</option>
              <option value="name">Record name</option>
              <option value="date">Newest first</option>
              {metric && (!metric.money || totals.size <= 1) && (
                <option value="value">Highest {metric.label.toLowerCase()}</option>
              )}
            </select>
            <ReportCsvButton
              title={`Drilldown ${entity.label} ${title}`}
              header={[
                'Record',
                'Status',
                entity.dateLabel,
                ...(metric ? [metric.label] : []),
                ...(metric?.money ? ['Currency'] : []),
              ]}
              rows={() =>
                filtered.map((row) => {
                  const amt = recordAmount(row, field);
                  return [
                    recordLabel(row),
                    String(row['status'] ?? ''),
                    String(row[entity.dateField] ?? row['created_at'] ?? ''),
                    ...(metric ? [amt ?? ''] : []),
                    ...(metric?.money ? [codeOf(row)] : []),
                  ];
                })
              }
              disabled={filtered.length === 0}
            />
          </div>
          {filtered.length > 0 && (
            <p className={cn(chromeText.sm, 'text-ink2')} aria-live="polite">
              {countOf(filtered.length, 'record')} shown
              {metric &&
                ` · ${measure.aggregate === 'avg' ? 'Average' : 'Total'} shown ${subtotals.join(' · ')}`}
            </p>
          )}

          {filtered.length === 0 ? (
            <p role="status" className={cn(chromeText.sm, 'py-6 text-center text-ink3')}>
              No records match “{query.trim()}”.
            </p>
          ) : (
            <div className="overflow-x-auto rounded-[var(--radius)] border border-edge">
              <table className="w-full border-collapse text-start">
                <thead>
                  <tr className="border-b border-edge bg-panel2/70">
                    <th
                      scope="col"
                      className={cn(
                        chromeText.xs,
                        'px-3 py-2 text-start font-semibold text-ink3 uppercase',
                      )}
                    >
                      Record
                    </th>
                    <th
                      scope="col"
                      className={cn(
                        chromeText.xs,
                        'px-3 py-2 text-start font-semibold text-ink3 uppercase',
                      )}
                    >
                      Status
                    </th>
                    <th
                      scope="col"
                      className={cn(
                        chromeText.xs,
                        'px-3 py-2 text-start font-semibold text-ink3 uppercase',
                      )}
                    >
                      {entity.dateLabel}
                    </th>
                    {metric && (
                      <th
                        scope="col"
                        className={cn(
                          chromeText.xs,
                          'px-3 py-2 text-end font-semibold text-ink3 uppercase',
                        )}
                      >
                        {metric.label}
                      </th>
                    )}
                  </tr>
                </thead>
                <tbody>
                  {filtered.map((row, idx) => {
                    const id = typeof row['id'] === 'string' ? row['id'] : null;
                    const label = recordLabel(row);
                    const dateVal = row[entity.dateField] ?? row['created_at'];
                    const amt = recordAmount(row, field);
                    return (
                      <tr key={id ?? idx} className="border-b border-edge/60 hover:bg-panel2/40">
                        <td className={cn(chromeText.sm, 'px-3 py-2 font-medium text-ink')}>
                          {surfaceBase && id ? (
                            <Link
                              to={`${surfaceBase}?record=${encodeURIComponent(id)}`}
                              className={cn(
                                focusRing,
                                'inline-flex items-center gap-1 rounded text-[var(--eh-ink)] hover:underline',
                              )}
                            >
                              <span>{label}</span>
                              <ArrowUpRightIcon aria-hidden="true" className="size-3 shrink-0" />
                            </Link>
                          ) : (
                            label
                          )}
                        </td>
                        <td className={cn(chromeText.xs, 'px-3 py-2 text-ink2')}>
                          {typeof row['status'] === 'string' && row['status']
                            ? humanize(row['status'])
                            : '—'}
                        </td>
                        <td className={cn(chromeText.xs, 'px-3 py-2 text-ink2 tabular-nums')}>
                          {typeof dateVal === 'string' && dateVal ? (
                            <Timestamp value={dateVal} show="date" />
                          ) : (
                            '—'
                          )}
                        </td>
                        {metric && (
                          <td
                            className={cn(
                              chromeText.sm,
                              'px-3 py-2 text-end text-ink tabular-nums',
                            )}
                          >
                            {amt === null ? '—' : format(amt, codeOf(row))}
                          </td>
                        )}
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          )}
        </div>
      )}
    </Sheet>
  );
}
