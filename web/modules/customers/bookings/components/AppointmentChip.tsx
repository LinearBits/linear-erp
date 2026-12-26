import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { companyTimeZone } from '@erp/kit/days';
import { fieldTone, formatFieldValue, type ErpRecord } from '@erp/kit/entity';
import { formatTime } from '@erp/kit/format';
import { TONE_RULE, ToneDot } from '@erp/components/ToneDot';
import { durationLabel } from '../lib/calendar';
import { APPOINTMENT_STATUS_FIELD } from '../lib/statuses';

/** Who an appointment is for: the customer's name, else its title. */
export function appointmentLabel(record: ErpRecord, refs: ReadonlyMap<string, string>): string {
  const name = typeof record['name'] === 'string' ? record['name'].trim() : '';
  const customer = typeof record['customer_id'] === 'string' ? refs.get(record['customer_id']) : '';
  return customer || name || 'Appointment';
}

/** The start on the company's clock, the one the calendar's days and hours follow. */
export function startTime(record: ErpRecord): string {
  return formatTime(record['appointment_start'], { timeZone: companyTimeZone() }) || '—';
}

/** One appointment on the calendar: time, who, service; opens its quick actions. */
export function AppointmentChip({
  record,
  refs,
  onOpen,
  compact = false,
}: {
  readonly record: ErpRecord;
  readonly refs: ReadonlyMap<string, string>;
  readonly onOpen: (record: ErpRecord) => void;
  readonly compact?: boolean;
}) {
  const tone = fieldTone(APPOINTMENT_STATUS_FIELD, record) ?? 'neutral';
  const status = formatFieldValue(APPOINTMENT_STATUS_FIELD, record);
  const service =
    typeof record['service_id'] === 'string' ? (refs.get(record['service_id']) ?? '') : '';
  const duration = durationLabel(record['appointment_start'], record['appointment_end']);
  const who = appointmentLabel(record, refs);
  const time = startTime(record);
  return (
    <button
      tabIndex={0}
      type="button"
      onClick={() => onOpen(record)}
      aria-label={`${time}, ${who}${service ? `, ${service}` : ''}, ${status}`}
      className={cn(
        focusRing,
        TONE_RULE[tone],
        'erp-cal__item flex w-full min-w-0 flex-col gap-0.5 rounded-[calc(var(--radius)-2px)] border border-s-[3px] border-edge bg-panel px-2 py-1.5 text-start transition-colors hover:bg-[var(--eh-soft,var(--panel2))] motion-reduce:transition-none',
        compact ? 'sm:px-1.5' : 'sm:min-w-[12rem] sm:max-w-xs',
      )}
    >
      <span className={cn(chromeText.xs, 'flex items-center gap-1.5 text-ink3 tabular-nums')}>
        <ToneDot tone={tone} />
        {time}
        {duration && !compact && <span>· {duration}</span>}
      </span>
      <span className={cn(chromeText.sm, 'truncate font-medium text-ink')}>{who}</span>
      {service && <span className={cn(chromeText.xs, 'truncate text-ink3')}>{service}</span>}
    </button>
  );
}
