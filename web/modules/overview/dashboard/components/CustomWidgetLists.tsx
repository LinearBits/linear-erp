import { Link } from 'react-router-dom';
import { AlertTriangleIcon, ArrowUpRightIcon, CompassIcon, ListIcon } from 'lucide-react';
import { Chip, EmptyState, chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { ErpGrid } from '@erp/components/PageKit';
import { formatCount, formatDate, formatMoney } from '@erp/kit/format';
import { humanize } from '@erp/kit/entity';
import type { WidgetInstanceRecord } from '../lib/dashboardDesigner';
import {
  pickAlertColumns,
  pickEntityColumns,
  readConfigString,
  resolveCustomPageRoute,
} from '../lib/customWidgetData';

type Row = Readonly<Record<string, unknown>>;

export const LIST_LIMIT = 8;

function asRows(data: unknown): readonly Row[] {
  if (!Array.isArray(data)) return [];
  return data.filter((item): item is Row => typeof item === 'object' && item !== null);
}

function formatCellValue(key: string, value: unknown, currency: string | undefined): string {
  if (value === null || value === undefined || value === '') return '—';
  if (typeof value === 'number') {
    if (/(total|amount|price|cost|balance|revenue|paid)/i.test(key)) {
      return formatMoney(value, currency);
    }
    return formatCount(value);
  }
  if (typeof value === 'string') {
    if (/^\d{4}-\d{2}-\d{2}/.test(value)) {
      const day = value.slice(0, 10);
      return formatDate(day) || day;
    }
    return value;
  }
  if (typeof value === 'boolean') return value ? 'Yes' : 'No';
  return String(value);
}

/** Quick links and navigation cards: the destinations a widget points at. */
export function NavigationWidgetBody({ widget }: { readonly widget: WidgetInstanceRecord }) {
  const rawLinks = Array.isArray(widget.config['links']) ? widget.config['links'] : [];
  const rawCards = Array.isArray(widget.config['cards']) ? widget.config['cards'] : [];
  const entries = (rawLinks.length > 0 ? rawLinks : rawCards).filter(
    (entry): entry is Row => typeof entry === 'object' && entry !== null,
  );

  if (entries.length === 0) {
    return (
      <EmptyState
        icon={<CompassIcon />}
        title="No destinations configured"
        hint="Add quick links or navigation cards in the Dashboard Designer."
      />
    );
  }

  return (
    <ErpGrid as="ul" min="12rem">
      {entries.map((item, idx) => {
        const label =
          typeof item['label'] === 'string' && item['label'].trim()
            ? item['label']
            : `Link ${idx + 1}`;
        const page = typeof item['page'] === 'string' ? item['page'] : '';
        const description =
          typeof item['description'] === 'string' && item['description'].trim()
            ? item['description']
            : undefined;
        return (
          <li key={`${label}-${idx}`}>
            <Link
              to={resolveCustomPageRoute(page)}
              className={cn(
                focusRing,
                'flex h-full items-center justify-between gap-2 rounded-[var(--radius)] border border-edge bg-panel2/40 px-3 py-2 text-start transition-colors hover:bg-[var(--eh-soft)] motion-reduce:transition-none',
              )}
            >
              <span className="min-w-0">
                <span className={cn(chromeText.sm, 'block truncate font-medium text-ink')}>
                  {label}
                </span>
                {description && (
                  <span className={cn(chromeText.xs, 'block truncate text-ink3')}>
                    {description}
                  </span>
                )}
              </span>
              <ArrowUpRightIcon
                aria-hidden="true"
                className="size-3.5 shrink-0 text-[var(--eh-ink)] rtl:-scale-x-100"
              />
            </Link>
          </li>
        );
      })}
    </ErpGrid>
  );
}

/** Entity and alert lists: the first rows, alert lists narrowed to their alert statuses. */
export function RecordListBody({
  widget,
  data,
  entity,
  currency,
}: {
  readonly widget: WidgetInstanceRecord;
  readonly data: unknown;
  readonly entity: string;
  readonly currency: string | undefined;
}) {
  const alerts = widget.widget_type_key === 'alert-list';
  const allRows = asRows(data);
  const statusField = readConfigString(widget.config, 'statusField', 'status_field') || 'status';
  const alertValues = Array.isArray(widget.config['alert_values'])
    ? new Set(
        widget.config['alert_values']
          .filter((v): v is string => typeof v === 'string')
          .map((v) => v.trim().toLowerCase()),
      )
    : null;
  const displayRows =
    alerts && alertValues && alertValues.size > 0
      ? allRows.filter((row) =>
          alertValues.has(
            String(row[statusField] ?? '')
              .trim()
              .toLowerCase(),
          ),
        )
      : allRows;
  const cols = alerts
    ? pickAlertColumns(displayRows, widget.config)
    : pickEntityColumns(displayRows, widget.config);
  const lead = cols[0] ?? 'name';

  if (displayRows.length === 0) {
    return (
      <EmptyState
        icon={alerts ? <AlertTriangleIcon /> : <ListIcon />}
        title={alerts ? 'No active alerts' : 'No matching records'}
        hint={`No ${entity || 'records'} matched this widget filter.`}
      />
    );
  }
  return (
    <ul className="divide-y divide-edge">
      {displayRows.slice(0, LIST_LIMIT).map((row, idx) => (
        <li
          key={typeof row['id'] === 'string' ? row['id'] : String(idx)}
          className={cn(chromeText.sm, 'flex flex-wrap items-center justify-between gap-2 py-1.5')}
        >
          <div className="flex min-w-0 flex-wrap items-center gap-2">
            <span className="truncate font-medium text-ink">
              {formatCellValue(lead, row[lead], currency)}
            </span>
            {cols.slice(1).map((col) => {
              const val = row[col];
              if (
                (col === 'status' || (alerts && col === statusField)) &&
                typeof val === 'string' &&
                val
              ) {
                return (
                  <Chip key={col} tone="muted" icon={null}>
                    {val}
                  </Chip>
                );
              }
              return (
                <span key={col} className={cn(chromeText.xs, 'text-ink3')}>
                  {humanize(col)}: {formatCellValue(col, val, currency)}
                </span>
              );
            })}
          </div>
        </li>
      ))}
    </ul>
  );
}
