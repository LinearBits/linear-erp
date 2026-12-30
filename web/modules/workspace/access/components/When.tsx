import { formatDate } from '@erp/kit/format';
import { Timestamp } from '@erp/components/Timestamp';

/**
 * A stored day or instant as a `<time>` with the full date and time on hover:
 * the day (`date`), or "5 min. ago" within a week (`relative`, for recent
 * activity). `empty` stands in when there is no readable date.
 */
export function When({
  value,
  show = 'date',
  empty = '—',
}: {
  readonly value: string | null | undefined;
  readonly show?: 'date' | 'relative' | 'datetime' | undefined;
  readonly empty?: string | undefined;
}) {
  if (!formatDate(value)) return <span className="text-ink3">{empty}</span>;
  return <Timestamp value={value} show={show} seconds={show === 'datetime'} />;
}
