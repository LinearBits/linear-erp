import { useId, useState } from 'react';
import { ChevronDownIcon, PinIcon } from 'lucide-react';
import { chromeText, cn, focusRing, PopupMenu, SearchField, Skeleton } from '@linearbits/sdk/ui';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { useRefLabels } from '@erp/hooks/useRefLabels';
import {
  formatFieldValue,
  titleFieldOf,
  type ErpEntitySurface,
  type ErpRecord,
} from '@erp/kit/entity';
import { fieldLinkOf } from '@erp/kit/fieldLinks';
import { CopyButton } from './CopyButton';
import { DetailRow } from './DetailRow';
import { FieldValue, type FieldValueContext } from './FieldValue';
import { displayCells, displayRows } from './RowsTable';
import './recordProperties.css';

export function RecordProperties({
  surface,
  record,
  context,
  loading = false,
  review = false,
}: {
  surface: ErpEntitySurface;
  record: ErpRecord;
  context: FieldValueContext;
  loading?: boolean;
  review?: boolean;
}) {
  const id = useId();
  const [showEmpty, setShowEmpty] = useState(!review);
  const [query, setQuery] = useState('');
  const title = titleFieldOf(surface);
  const fields = surface.fields.filter((f) => f.detail !== false && (!review || f.key !== title));
  const [pinned, setPinned] = useScreenPref<string>(
    `record-field:${surface.entity}:${surface.id}`,
    '',
  );
  const pin = fields.find((field) => field.key === pinned);
  const ordered = pin ? [pin, ...fields.filter((field) => field !== pin)] : fields;
  const needle = query.trim().toLocaleLowerCase();
  const empty = (key: string) => record[key] == null || record[key] === '';
  const emptyCount = fields.filter((field) => field !== pin && empty(field.key)).length;
  const mayCollapse = !loading && emptyCount > 0 && emptyCount < fields.length;
  const currency = record['currency'];
  const fieldContext =
    typeof currency === 'string' && /^[A-Z]{3}$/.test(currency)
      ? { ...context, fallbackCurrency: currency }
      : context;
  const tables = new Map(
    fields
      .filter((field) => needle && field.rows)
      .map((field) => [field, displayRows(field, record[field.key])]),
  );
  const tableRefs = useRefLabels(
    [...tables.values()].flatMap((table) => table.columns),
    [...tables.values()].flatMap((table) => table.refs),
  );
  const labels = new Map([...fieldContext.refLabels, ...tableRefs]);
  if (!fields.length) return null;
  const visible = ordered.flatMap((field) => {
    if (!needle && mayCollapse && !showEmpty && field !== pin && empty(field.key)) return [];
    const pending = loading && record[field.key] === undefined;
    const scalar = !pending && !field.rows && field.type !== 'json';
    const text = scalar
      ? (fieldLinkOf(field, record)?.label ?? formatFieldValue(field, record, fieldContext))
      : '';
    const table = tables.get(field);
    if (
      needle &&
      !field.label.toLocaleLowerCase().includes(needle) &&
      !text.toLocaleLowerCase().includes(needle) &&
      !(
        table &&
        displayCells(table, labels, fieldContext.fallbackCurrency).some((row) =>
          row.some((cell) => cell.toLocaleLowerCase().includes(needle)),
        )
      )
    )
      return [];
    return [{ field, pending, text }];
  });
  const summary = visible
    .filter(({ text }) => text.trim())
    .map(({ field, text }) => `${field.label}: ${text}`)
    .join('\n');
  return (
    <div className="erp-record-properties">
      {!loading && fields.length > 1 && (
        <div className="erp-record-properties__tools">
          <SearchField
            label="Find a field or value"
            value={query}
            onChange={setQuery}
            onClear={() => setQuery('')}
            clearLabel="Clear field search"
            aria-controls={id}
            className="min-w-40 flex-1"
          />
          <PopupMenu
            label={pin ? `Pinned field: ${pin.label}` : 'Pin a field'}
            icon={<PinIcon className="size-3.5 shrink-0" aria-hidden="true" />}
            text={pin ? `Pinned: ${pin.label}` : 'Pin a field'}
          >
            {(close) => (
              <div className="flex w-56 flex-col gap-0.5">
                {fields.map((field) => (
                  <button
                    type="button"
                    tabIndex={0}
                    key={field.key}
                    aria-pressed={field === pin}
                    className={cn(
                      chromeText.sm,
                      focusRing,
                      'rounded px-2 py-1.5 text-start text-ink2 hover:bg-surface-200 pointer-coarse:min-h-11',
                      field === pin && 'bg-surface-200 font-medium text-accent-text',
                    )}
                    onClick={() => {
                      setPinned(field === pin ? '' : field.key);
                      close();
                    }}
                  >
                    {field === pin ? `Unpin ${field.label}` : field.label}
                  </button>
                ))}
              </div>
            )}
          </PopupMenu>
          {summary && (
            <CopyButton value={summary} text="Copy values" label="Copy visible field values" />
          )}
        </div>
      )}
      {needle && (
        <p role="status" className={cn(chromeText.xs, 'mb-2 text-ink3')}>
          {visible.length === 0
            ? 'No matching fields.'
            : `${visible.length} of ${fields.length} fields`}
        </p>
      )}
      <dl id={id} className={cn(chromeText.sm, 'erp-record-properties__list')} aria-busy={loading}>
        {visible.map(({ field, pending, text }) => {
          const value = pending ? (
            <Skeleton className="h-3.5 w-24" />
          ) : (
            <FieldValue field={field} record={record} context={fieldContext} variant="detail" />
          );
          if (field.rows || field.type === 'json') {
            return (
              <div key={field.key} className="erp-record-properties__block">
                <dt>{field.label}</dt>
                <dd>{value}</dd>
              </div>
            );
          }
          const copy = field.type !== 'boolean' && field.type !== 'datetime' ? text : '';
          return (
            <DetailRow
              key={field.key}
              property={field.label}
              copyValue={copy || undefined}
              className={field.type === 'longtext' ? 'erp-record-properties__notes' : undefined}
            >
              {value}
            </DetailRow>
          );
        })}
      </dl>
      {mayCollapse && !needle && (
        <button
          tabIndex={0}
          type="button"
          aria-expanded={showEmpty}
          aria-controls={id}
          className={cn(chromeText.xs, focusRing, 'erp-record-properties__toggle')}
          onClick={() => setShowEmpty(!showEmpty)}
        >
          <ChevronDownIcon
            className={cn('size-3.5', showEmpty && 'rotate-180')}
            aria-hidden="true"
          />
          {showEmpty ? 'Hide' : 'Show'} {emptyCount} empty {emptyCount === 1 ? 'field' : 'fields'}
        </button>
      )}
    </div>
  );
}
