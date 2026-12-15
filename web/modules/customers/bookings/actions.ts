import { callForRecord, saveStatus } from '@erp/components/entityActions';
import { onceStarted } from '@erp/kit/actionRules';
import type { ErpEntityAction } from '@erp/kit/entity';
import { canMarkNoShow } from './lib/calendar';

/**
 * Appointment lifecycle (linear-erp `appointmentLifecycleActions`): confirm,
 * cancel and no-show run as bookings functions with the row locked; a plain
 * save records a visit that happened. Shared by the list and the calendar.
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
    run: saveStatus('Appointment', 'completed'),
    done: 'Appointment completed',
    ...onceStarted('appointment_start', 'An appointment can be completed once it has started'),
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
];
