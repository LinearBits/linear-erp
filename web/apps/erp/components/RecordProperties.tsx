import { useId, useState } from 'react';
import { ChevronDownIcon } from 'lucide-react';
import { chromeText, cn, focusRing, Skeleton } from '@linearbits/sdk/ui';
import {
  formatFieldValue,
  titleFieldOf,
  type ErpEntitySurface,
  type ErpRecord,
} from '@erp/kit/entity';
import { DetailRow } from './DetailRow';
import { FieldValue, type FieldValueContext } from './FieldValue';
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
  const title = titleFieldOf(surface);
  const fields = surface.fields.filter((f) => f.detail !== false && (!review || f.key !== title));
  const empty = (key: string) => record[key] == null || record[key] === '';
  const emptyCount = fields.filter((field) => empty(field.key)).length;
  const mayCollapse = !loading && emptyCount > 0 && emptyCount < fields.length;
  const currency = record['currency'];
  const fieldContext =
    typeof currency === 'string' && /^[A-Z]{3}$/.test(currency)
      ? { ...context, fallbackCurrency: currency }
      : context;
  if (!fields.length) return null;
  return (
    <div className="erp-record-properties">
      <dl id={id} className={cn(chromeText.sm, 'erp-record-properties__list')} aria-busy={loading}>
        {fields.map((field) => {
          if (mayCollapse && !showEmpty && empty(field.key)) return null;
          const pending = loading && record[field.key] === undefined;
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
          const copy =
            !pending && field.type !== 'boolean' && field.type !== 'datetime'
              ? formatFieldValue(field, record, fieldContext)
              : '';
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
      {mayCollapse && (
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
