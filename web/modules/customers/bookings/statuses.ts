import {
  humanize,
  type ErpEntityField,
  type ErpFieldOption,
  type ErpRecord,
} from '@erp/kit/entity';
import { formatMoney } from '@erp/kit/format';

/**
 * Appointment statuses (bookings `AllowedStatuses`). A plain save may set
 * draft, scheduled or completed; confirm, cancel and no-show go through
 * `confirmBooking`, `cancelBooking` and `markNoShow`.
 */
export const APPOINTMENT_STATUS: readonly ErpFieldOption[] = [
  { value: 'draft', label: 'Draft', tone: 'neutral' },
  { value: 'scheduled', label: 'Scheduled', tone: 'accent' },
  { value: 'confirmed', label: 'Confirmed', tone: 'good', selectable: false },
  { value: 'completed', label: 'Completed', tone: 'good', selectable: false },
  { value: 'cancelled', label: 'Cancelled', tone: 'bad', selectable: false },
  { value: 'no_show', label: 'No-show', tone: 'warn', selectable: false },
];

export const APPOINTMENT_STATUS_FIELD: ErpEntityField = {
  key: 'status',
  label: 'Status',
  type: 'enum',
  options: APPOINTMENT_STATUS,
};

/** Statuses that still hold a slot and may be confirmed, cancelled or missed. */
export const OPEN_APPOINTMENT = ['draft', 'scheduled', 'confirmed'];

/** The server's no-show grace after the start (bookings `appointmentGrace`). */
export const NO_SHOW_GRACE_MS = 15 * 60 * 1000;

export const APPOINTMENT_FIELDS = [
  'id',
  'name',
  'status',
  'appointment_start',
  'appointment_end',
  'customer_id',
  'service_id',
  'staff_id',
  'contact_phone',
  'invitee_email',
  'booked_online',
  'description',
  'price',
  'cancellation_reason',
  'raw_payload',
] as const;

/** Reference fields the calendar names (customer, service, staff member). */
export const APPOINTMENT_REFS: readonly ErpEntityField[] = [
  { key: 'customer_id', label: 'Customer', type: 'ref', refEntity: 'Customer' },
  { key: 'service_id', label: 'Service', type: 'ref', refEntity: 'BookingService' },
  { key: 'staff_id', label: 'Staff', type: 'ref', refEntity: 'Employee' },
];

export interface CancellationPolicySummary {
  readonly badge?: string | undefined;
  readonly summary: string;
}

/**
 * Formats persisted `raw_payload.cancellation_policy` outputs (fee, refund %,
 * reason) recorded when cancelling an appointment.
 */
export function readCancellationPolicySummary(
  record: ErpRecord | null | undefined,
  currency?: string,
): CancellationPolicySummary | null {
  if (!record) return null;
  let raw = record['raw_payload'];
  if (typeof raw === 'string') {
    try {
      raw = JSON.parse(raw);
    } catch {
      return null;
    }
  }
  if (!raw || typeof raw !== 'object') return null;
  const pol = (raw as Record<string, unknown>)['cancellation_policy'];
  if (!pol || typeof pol !== 'object') return null;
  const policy = pol as Record<string, unknown>;
  const parts: string[] = [];
  if (
    typeof policy['cancellation_fee'] === 'number' &&
    Number.isFinite(policy['cancellation_fee'])
  ) {
    const fee = policy['cancellation_fee'];
    parts.push(fee > 0 ? `Fee ${formatMoney(fee, currency)}` : 'No fee');
  }
  if (typeof policy['refund_percent'] === 'number' && Number.isFinite(policy['refund_percent'])) {
    parts.push(`${policy['refund_percent']}% refund`);
  }
  const reason = typeof policy['reason'] === 'string' ? policy['reason'].trim() : '';
  if (parts.length === 0 && !reason) return null;
  return {
    badge: reason ? humanize(reason) : undefined,
    summary: parts.length > 0 ? parts.join(' · ') : humanize(reason),
  };
}
