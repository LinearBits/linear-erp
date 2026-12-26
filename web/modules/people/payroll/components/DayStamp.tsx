import { Timestamp } from '@erp/components/Timestamp';

/** A calendar day as "Nov 18, 2026" with its long form as the tooltip; '—' without one. */
export function DayStamp({ day }: { readonly day: string | null }) {
  return day ? <Timestamp value={day} show="day" /> : <>—</>;
}
