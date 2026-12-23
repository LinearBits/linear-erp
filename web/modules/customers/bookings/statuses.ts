import type { ErpEntityField, ErpFieldOption } from '@erp/kit/entity';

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
  'cancellation_status',
] as const;

/** Reference fields the calendar names (customer, service, staff member). */
export const APPOINTMENT_REFS: readonly ErpEntityField[] = [
  { key: 'customer_id', label: 'Customer', type: 'ref', refEntity: 'Customer' },
  { key: 'service_id', label: 'Service', type: 'ref', refEntity: 'BookingService' },
  { key: 'staff_id', label: 'Staff', type: 'ref', refEntity: 'Employee' },
];
