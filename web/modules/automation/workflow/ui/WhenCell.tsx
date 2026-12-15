import { Timestamp } from '@erp/components/Timestamp';
import { formatDateTime } from '@erp/kit/format';

/** An API timestamp as a `<time>` with the full date and time as its tooltip, or a dash when absent or unreadable. */
export function WhenCell({
  value,
  show = 'datetime',
}: {
  readonly value: string;
  readonly show?: 'datetime' | 'relative' | undefined;
}) {
  return value && formatDateTime(value) ? (
    <Timestamp value={value} show={show} className="whitespace-nowrap tabular-nums" />
  ) : (
    <span className="text-ink3">—</span>
  );
}
