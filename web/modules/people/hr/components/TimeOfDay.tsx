import { formatTime } from '@erp/kit/format';
import { Timestamp } from '@erp/components/Timestamp';

/** A timestamp's local clock time, with the full date and time as its tooltip; a dash without one. */
export function TimeOfDay({ value }: { readonly value: string | null }) {
  return formatTime(value) ? <Timestamp value={value} show="time" /> : <>—</>;
}
