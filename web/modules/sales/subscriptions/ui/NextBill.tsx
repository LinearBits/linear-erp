import { isoDayOf } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { Timestamp } from '@erp/components/Timestamp';

/**
 * The day a subscription bills next ("Nov 18, 2026"; "Nov 18" when `short`,
 * for a day within the renewal horizon); nothing when it has none.
 */
export function NextBill({
  row,
  short = false,
}: {
  readonly row: ErpRecord;
  readonly short?: boolean | undefined;
}) {
  const day = row['next_billing_date'];
  return short ? (
    <Timestamp value={isoDayOf(day)} show="short" />
  ) : (
    <Timestamp value={day} show="day" />
  );
}
