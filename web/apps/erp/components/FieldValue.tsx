import { Link } from 'react-router-dom';
import { Chip, cn, focusRing, HoverStack } from '@linearbits/sdk/ui';
import { fieldTone, formatFieldValue, type ErpEntityField, type ErpRecord } from '@erp/kit/entity';
import { fieldLinkOf } from '@erp/kit/fieldLinks';
import { formatDate, formatDateTime } from '@erp/kit/format';
import { rowsSpec } from '@erp/kit/rows';
import { BooleanDot } from './DetailRow';
import { JsonFormatter } from './JsonFormatter';
import { ReferenceRecordPeek } from './ReferenceRecordPeek';
import { RowsTable } from './RowsTable';
import { Timestamp } from './Timestamp';
import { TimestampInfo } from './TimestampInfo';
import { CHIP_TONE } from './tones';

export interface FieldValueContext {
  readonly refLabels: ReadonlyMap<string, string>;
  readonly fallbackCurrency: string | undefined;
}

/** When something happened ("approved 2 hours ago"); a planned time (a shift start, a due time) shows the clock. */
const PAST_EVENT =
  /^(?!(re)?scheduled_|planned_|expected_)([a-z]+_)*([a-z]+ed|paid|checked_in|no_show|sent|done|won|lost)_(at|on)$/;

/**
 * One field of one record as display: a toned chip for enums and flags, text
 * otherwise, a dash when empty, and a link where the field declares one
 * (`withFieldLink`). In `detail` mode, JSON fields use a collapsible tree,
 * booleans render a circular dot, datetimes show rich Local/UTC/Relative
 * tooltips, and foreign-key refs offer an inline `ReferenceRecordPeek` popover.
 */
export function FieldValue({
  field,
  record,
  context,
  variant = 'table',
}: {
  readonly field: ErpEntityField;
  readonly record: ErpRecord;
  readonly context: FieldValueContext;
  readonly variant?: 'table' | 'detail' | undefined;
}) {
  if (rowsSpec(field))
    return <RowsTable field={field} value={record[field.key]} context={context} />;
  const raw = record[field.key];
  const link = fieldLinkOf(field, record);
  if (link) {
    const anchor = (
      <Link
        to={link.to}
        className={cn(
          focusRing,
          'rounded-sm text-[var(--eh-ink)] underline-offset-2 hover:underline',
        )}
      >
        {link.label}
      </Link>
    );
    if (
      variant === 'detail' &&
      field.type === 'ref' &&
      field.refEntity &&
      typeof raw === 'string' &&
      raw
    ) {
      return (
        <ReferenceRecordPeek
          entity={field.refEntity}
          recordId={raw}
          label={field.label}
          href={link.to}
        >
          {anchor}
        </ReferenceRecordPeek>
      );
    }
    return anchor;
  }
  if (
    variant === 'detail' &&
    field.type === 'json' &&
    raw !== undefined &&
    raw !== null &&
    raw !== ''
  ) {
    return <JsonFormatter value={raw} label={field.label} maxHeightClass="max-h-60" />;
  }
  if (
    Array.isArray(raw) &&
    raw.length > 0 &&
    raw.every((entry) => typeof entry === 'string' && entry.trim() !== '')
  ) {
    const items = (raw as readonly string[]).map((entry, idx) => ({
      id: `${field.key}-${idx}-${entry}`,
      label: entry.trim(),
      tone: (idx === 0 ? 'accent' : 'default') as 'accent' | 'default',
    }));
    return (
      <HoverStack
        label={field.label}
        trayTitle={field.label}
        items={items}
        maxCollapsed={variant === 'detail' ? 4 : 2}
      />
    );
  }
  const text = formatFieldValue(field, record, context);
  if (!text) return <span className="text-ink3">—</span>;
  if (variant === 'detail' && field.type === 'boolean' && typeof raw === 'boolean') {
    return <BooleanDot value={raw} label={text} />;
  }
  if (
    variant === 'detail' &&
    field.type === 'ref' &&
    field.refEntity &&
    typeof raw === 'string' &&
    raw
  ) {
    return (
      <ReferenceRecordPeek entity={field.refEntity} recordId={raw} label={field.label}>
        {text}
      </ReferenceRecordPeek>
    );
  }
  if (field.type === 'datetime' && formatDateTime(raw)) {
    return variant === 'detail' ? (
      <TimestampInfo
        value={raw}
        displayAs={PAST_EVENT.test(field.key) ? 'relative' : 'absolute'}
        copyable
      />
    ) : (
      <Timestamp value={raw} show={PAST_EVENT.test(field.key) ? 'relative' : 'datetime'} />
    );
  }
  if (field.type === 'date' && formatDate(raw)) return <Timestamp value={raw} show="day" />;
  const tone = fieldTone(field, record);
  return tone ? (
    <Chip tone={CHIP_TONE[tone]} icon={null}>
      {text}
    </Chip>
  ) : (
    <>{text}</>
  );
}
