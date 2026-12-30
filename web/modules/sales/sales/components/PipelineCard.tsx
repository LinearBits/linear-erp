import { useId } from 'react';
import { Link } from 'react-router-dom';
import { CalendarClockIcon } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { formatCount, formatMoney } from '@erp/kit/format';
import { documentPath } from '../lib/documents';
import { shortCalendarDay } from '../lib/format';
import { cardCurrency, daysUntil, deadlineFor, statusOf, type PipelineSpec } from '../lib/pipeline';

interface CardDate {
  readonly label: string;
  readonly tone: 'bad' | 'warn' | null;
}

/** The date line of a card: an order's dates, or how long a quotation stays valid. */
function cardDate(spec: PipelineSpec, record: ErpRecord, today: string): CardDate | null {
  if (spec.kind === 'orders') {
    const deadline = deadlineFor(spec, record, today);
    const ordered = shortCalendarDay(record['order_date']);
    const delivery = shortCalendarDay(record['delivery_date']);
    if (!ordered && !delivery) return null;
    return {
      label: [ordered && `Ordered ${ordered}`, delivery && `due ${delivery}`]
        .filter(Boolean)
        .join(' · '),
      tone: deadline === 'overdue' ? 'bad' : deadline === 'soon' ? 'warn' : null,
    };
  }
  const days = daysUntil(record['valid_until'], today);
  if (days === null) return null;
  const open = ['draft', 'sent'].includes(statusOf(record));
  const urgent = open && days <= 3;
  return {
    label:
      !open || days > 14
        ? `Valid until ${shortCalendarDay(record['valid_until'])}`
        : days < 0
          ? `Expired ${formatCount(Math.abs(days))}d ago`
          : days === 0
            ? 'Expires today'
            : `Expires in ${formatCount(days)}d`,
    tone: urgent ? (days < 0 ? 'bad' : 'warn') : null,
  };
}

/** A quotation or order on the pipeline board: number, amount, customer, and its dates. */
export function PipelineCard({
  spec,
  record,
  today,
  currency,
  showDates,
}: {
  readonly spec: PipelineSpec;
  readonly record: ErpRecord;
  readonly today: string;
  readonly currency: string | undefined;
  readonly showDates: boolean;
}) {
  const number = String(record[spec.numberField] ?? '') || 'Draft';
  const customer = String(record['customer_name'] ?? '') || 'No customer';
  const amount = formatMoney(Number(record['total']) || 0, cardCurrency(record, currency));
  const date = showDates ? cardDate(spec, record, today) : null;
  const dateId = useId();
  return (
    <Link
      to={documentPath(spec.kind === 'quotations' ? 'quotation' : 'order', String(record.id ?? ''))}
      draggable={false}
      aria-label={`${number}, ${customer}, ${amount}`}
      aria-describedby={date ? dateId : undefined}
      className={cn(focusRing, 'flex min-w-0 flex-col gap-0.5 rounded')}
    >
      <span className="flex min-w-0 items-baseline gap-2">
        <span className={cn(chromeText.xs, 'min-w-0 flex-1 truncate font-medium text-ink3')}>
          {number}
        </span>
        <span className={cn(chromeText.sm, 'erp-num shrink-0 font-semibold text-ink')}>
          {amount}
        </span>
      </span>
      <span className={cn(chromeText.sm, 'truncate text-ink')}>{customer}</span>
      {date && (
        <span
          id={dateId}
          className={cn(
            chromeText.xs,
            'inline-flex items-center gap-1',
            date.tone === 'bad' ? 'text-bad' : date.tone === 'warn' ? 'text-warn' : 'text-ink3',
          )}
        >
          {date.tone && <CalendarClockIcon aria-hidden="true" className="size-3" />}
          {date.label}
        </span>
      )}
    </Link>
  );
}
