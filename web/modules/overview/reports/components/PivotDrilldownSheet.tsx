import { useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import { ArrowUpRightIcon, SearchIcon } from 'lucide-react';
import { chromeText, cn, focusRing, INPUT_CLS } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { formatCount, formatMoney, countOf } from '@erp/kit/format';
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

function recordAmount(row: Row, entity: PivotEntity): { value: number; currency?: string } | null {
  const field = entity.measures[0]?.field;
  if (!field) return null;
  const raw = row[field];
  const n = typeof raw === 'number' ? raw : typeof raw === 'string' ? Number(raw) : NaN;
  if (!Number.isFinite(n)) return null;
  const currency = typeof row['currency'] === 'string' ? row['currency'] : undefined;
  return { value: n, ...(currency ? { currency } : {}) };
}

/**
 * In-place drill-down sheet opened by clicking any non-zero cell in `PivotGrid`
 * (ported from archived linear-erp `PivotDrilldownDialog`). Shows the exact
 * records behind that (row × column) intersection with search, CSV export, and
 * direct links to each record.
 */
export function PivotDrilldownSheet({
  selection,
  entity,
  currency,
  onClose,
}: {
  readonly selection: PivotDrilldownSelection | null;
  readonly entity: PivotEntity;
  readonly currency: string | undefined;
  readonly onClose: () => void;
}) {
  const [query, setQuery] = useState('');
  const records = selection?.records ?? [];
  const filtered = useMemo(() => {
    const needle = query.trim().toLocaleLowerCase();
    if (!needle) return records;
    return records.filter((row) =>
      `${recordLabel(row)} ${String(row['status'] ?? '')} ${String(row['id'] ?? '')}`
        .toLocaleLowerCase()
        .includes(needle),
    );
  }, [records, query]);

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
      open={selection !== null}
      onClose={() => {
        setQuery('');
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
            <ReportCsvButton
              title={`Drilldown ${entity.label} ${title}`}
              header={['Record', 'Status', 'Date', 'Amount']}
              rows={() =>
                filtered.map((row) => {
                  const amt = recordAmount(row, entity);
                  return [
                    recordLabel(row),
                    String(row['status'] ?? ''),
                    String(row[entity.dateField] ?? row['created_at'] ?? ''),
                    amt ? String(amt.value) : '',
                  ];
                })
              }
              disabled={filtered.length === 0}
            />
          </div>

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
                    {entity.measures[0] && (
                      <th
                        scope="col"
                        className={cn(
                          chromeText.xs,
                          'px-3 py-2 text-end font-semibold text-ink3 uppercase',
                        )}
                      >
                        {entity.measures[0].label}
                      </th>
                    )}
                  </tr>
                </thead>
                <tbody>
                  {filtered.map((row, idx) => {
                    const id = typeof row['id'] === 'string' ? row['id'] : null;
                    const label = recordLabel(row);
                    const dateVal = row[entity.dateField] ?? row['created_at'];
                    const amt = recordAmount(row, entity);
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
                        {entity.measures[0] && (
                          <td
                            className={cn(
                              chromeText.sm,
                              'px-3 py-2 text-end text-ink tabular-nums',
                            )}
                          >
                            {amt
                              ? entity.measures[0].money
                                ? formatMoney(amt.value, amt.currency ?? currency)
                                : formatCount(amt.value)
                              : '—'}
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
