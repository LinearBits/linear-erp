import { callForRecord } from '@erp/components/entityActions';
import { onceStarted } from '@erp/kit/actionRules';
import { callErpFunction } from '@erp-platform/api/client';
import type { ErpEntityAction, ErpRecord } from '@erp/kit/entity';
import { canMarkNoShow } from './lib/calendar';

/** A booking billed on an invoice or charged at the till is billed once. */
export function bookingIsBilled(record: ErpRecord): boolean {
  return Boolean(record['invoice_id'] || record['sale_id']);
}

/**
 * Appointment lifecycle (linear-erp `appointmentLifecycleActions`): confirm,
 * cancel, no-show and complete run as bookings functions with the row locked;
 * completing a priced booking bills it, and Bill booking bills a completed one
 * whose invoice was voided or credited. Who cancels matters to the company's
 * cancellation rule, so each has its own step. Shared by the list and the
 * calendar.
 */
export const APPOINTMENT_ACTIONS: readonly ErpEntityAction[] = [
  {
    id: 'confirm',
    label: 'Confirm',
    from: ['draft', 'scheduled'],
    run: callForRecord('confirmBooking'),
    done: 'Appointment confirmed',
  },
  {
    id: 'complete',
    label: 'Mark completed',
    from: ['scheduled', 'confirmed'],
    confirm:
      'A booking with a price is billed to its customer on an invoice, unless it was charged at the till.',
    run: callForRecord('completeBooking'),
    done: 'Appointment completed',
    ...onceStarted('appointment_start', 'An appointment can be completed once it has started'),
  },
  {
    id: 'bill',
    label: 'Bill booking',
    from: ['completed'],
    run: callForRecord('billBooking'),
    done: 'Booking billed on an invoice',
    when: (record) => !bookingIsBilled(record),
    whenFields: ['invoice_id', 'sale_id'],
    unavailableReason: 'This booking is already billed',
  },
  {
    id: 'no-show',
    label: 'Mark no-show',
    from: ['scheduled', 'confirmed'],
    confirm: 'The customer did not come. Possible from 15 minutes after the start.',
    run: callForRecord('markNoShow'),
    done: 'Appointment marked as no-show',
    when: (record, ctx) => canMarkNoShow(record, ctx.now),
    whenFields: ['appointment_start'],
    unavailableReason: 'An appointment can be marked no-show from 15 minutes after it starts',
  },
  {
    id: 'cancel',
    label: 'Cancel appointment',
    from: ['draft', 'scheduled', 'confirmed'],
    danger: true,
    reason: { label: 'Why is it cancelled? (optional)' },
    run: callForRecord('cancelBooking'),
    done: 'Appointment cancelled',
  },
  {
    id: 'cancel-ours',
    label: 'Cancel from our side',
    from: ['draft', 'scheduled', 'confirmed'],
    danger: true,
    reason: { label: 'Why do you call it off? (optional)' },
    run: (record, input) =>
      callErpFunction('cancelBooking', {
        id: String(record.id),
        cancelled_by: 'staff',
        ...(input.reason ? { reason: input.reason } : {}),
      }),
    done: 'Appointment cancelled',
  },
];
