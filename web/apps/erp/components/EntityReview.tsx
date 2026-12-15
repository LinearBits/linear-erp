import type { ReactNode } from 'react';
import { ArrowUpRight } from 'lucide-react';
import { Btn, chromeText, cn, Notice, Skeleton } from '@linearbits/sdk/ui';
import { useRefLabels } from '@erp/hooks/useRefLabels';
import {
  fieldTone,
  formatFieldValue,
  nounInSentence,
  titleFieldOf,
  type ErpEntityField,
  type ErpEntitySurface,
  type ErpRecord,
} from '@erp/kit/entity';
import { getEntity } from '@erp-platform/api/client';
import { useReviewResource } from './useReviewResource';
import { DetailRow } from './DetailRow';
import { FieldValue, type FieldValueContext } from './FieldValue';
import { ReviewQueue } from './ReviewQueue';

export interface EntityReviewControls {
  onSelect: (id: string) => void;
  actions: (record: ErpRecord, size: 'sm') => ReactNode;
}

interface EntityReviewProps extends EntityReviewControls {
  surface: ErpEntitySurface;
  rows: readonly ErpRecord[];
  shownFields: readonly ErpEntityField[];
  context: FieldValueContext;
  cursorKey: string | null;
  selected: ReadonlySet<string>;
  mayBulk: boolean;
  onToggleRow: (id: string, index: number, range: boolean) => void;
  recordTitle: (record: ErpRecord) => string;
  onOpenDetail: (record: ErpRecord) => void;
  onMenu: (record: ErpRecord, x: number, y: number) => void;
}

const rowKey = (row: ErpRecord, index: number) => String(row.id ?? index);

export function EntityReview({
  surface,
  rows,
  shownFields,
  context,
  cursorKey,
  selected,
  mayBulk,
  onToggleRow,
  recordTitle,
  onOpenDetail,
  onMenu,
  onSelect,
  actions,
}: EntityReviewProps) {
  const activeIndex = Math.max(
    0,
    rows.findIndex((row, index) => rowKey(row, index) === cursorKey),
  );
  const statusKey = surface.statusField ?? 'status';
  const titleKey = titleFieldOf(surface);
  const money = shownFields.find((field) => field.type === 'money' && field.key !== titleKey);
  const status = shownFields.find((field) => field.key === statusKey && field.key !== titleKey);
  const secondary = shownFields.find(
    (field) =>
      field !== money && field !== status && field.key !== titleKey && field.type !== 'json',
  );
  return (
    <ReviewQueue
      label={surface.title}
      items={rows}
      activeIndex={activeIndex}
      itemKey={rowKey}
      onSelect={(index) => {
        const row = rows[index];
        if (row) onSelect(rowKey(row, index));
      }}
      onMenu={onMenu}
      leading={(row, index) =>
        mayBulk && (
          <input
            type="checkbox"
            className="erp-check ms-3 shrink-0 accent-[var(--eh)]"
            aria-label={`Tick ${recordTitle(row)}`}
            checked={selected.has(rowKey(row, index))}
            onChange={(event) =>
              onToggleRow(rowKey(row, index), index, (event.nativeEvent as MouseEvent).shiftKey)
            }
          />
        )
      }
      summary={(row) => ({
        title: recordTitle(row),
        subtitle: [secondary, status]
          .map((field) => field && formatFieldValue(field, row, context))
          .filter(Boolean)
          .join(' · '),
        meta: money ? formatFieldValue(money, row, context) : '',
        tone: status ? fieldTone(status, row) : null,
      })}
    >
      {(row) => (
        <>
          <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
            <h2 className="min-w-0 text-base font-semibold text-ink">{recordTitle(row)}</h2>
            <Btn
              size="sm"
              icon={<ArrowUpRight className="size-3.5" />}
              onClick={() => onOpenDetail(row)}
            >
              Open {nounInSentence(surface.noun)}
            </Btn>
          </div>
          <RecordFields surface={surface} row={row} context={context} actions={actions} />
        </>
      )}
    </ReviewQueue>
  );
}

function RecordFields({
  surface,
  row,
  context,
  actions,
}: {
  surface: ErpEntitySurface;
  row: ErpRecord;
  context: FieldValueContext;
  actions: EntityReviewControls['actions'];
}) {
  const id = typeof row.id === 'string' ? row.id : '';
  const full = useReviewResource(id ? `entity:${surface.entity}:record:${id}` : null, (signal) =>
    getEntity(surface.entity, id, signal),
  );
  const record = full.data ? { ...row, ...full.data } : row;
  const refLabels = useRefLabels(surface.fields, [record]);
  if (id && !full.data && full.error)
    return (
      <Notice
        title={`Could not load ${nounInSentence(surface.noun)}`}
        description={full.error}
        actions={
          <Btn variant="ghost" onClick={full.reload}>
            Try again
          </Btn>
        }
      />
    );
  if (id && !full.data && full.loading) return <Skeleton className="h-32 w-full" />;
  const titleKey = titleFieldOf(surface);
  const currency = record['currency'];
  const fallbackCurrency =
    typeof currency === 'string' && /^[A-Z]{3}$/.test(currency)
      ? currency
      : context.fallbackCurrency;
  return (
    <>
      <dl className={cn(chromeText.sm, 'flex min-w-0 flex-col')}>
        {surface.fields
          .filter(
            (field) =>
              field.detail !== false &&
              field.key !== titleKey &&
              record[field.key] != null &&
              record[field.key] !== '',
          )
          .map((field) => {
            const value = (
              <FieldValue
                field={field}
                record={record}
                context={{ fallbackCurrency, refLabels }}
                variant="detail"
              />
            );
            return field.rows ? (
              <div key={field.key} className="my-2 min-w-0">
                <dt className="mb-1 text-xs text-ink3">{field.label}</dt>
                <dd className="m-0 min-w-0 overflow-hidden rounded-[var(--radius)] border border-edge">
                  {value}
                </dd>
              </div>
            ) : (
              <DetailRow key={field.key} property={field.label}>
                {value}
              </DetailRow>
            );
          })}
      </dl>
      <div className="erp-review__actions flex flex-wrap justify-end gap-1.5">
        {actions(record, 'sm')}
      </div>
    </>
  );
}
