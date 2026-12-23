import { callForRecord, saveStatus } from '@erp/components/entityActions';
import type { ErpActionContext, ActionGate } from '@erp/kit/actionRules';
import type { ErpEntityAction, ErpEntityField, ErpFieldOption, ErpRecord } from '@erp/kit/entity';
import { depositStatus } from './lib/deposit';
import { timePassed } from './lib/labels';

/**
 * Reservation statuses (reservations `AllowedStatuses`). A save may open one
 * pending, draft, scheduled or completed; confirm, cancel and no-show run
 * through the reservations functions.
 */
export const RESERVATION_STATUS: readonly ErpFieldOption[] = [
  { value: 'pending', label: 'Pending', tone: 'warn' },
  { value: 'draft', label: 'Draft', tone: 'neutral' },
  { value: 'scheduled', label: 'Booked', tone: 'accent' },
  { value: 'confirmed', label: 'Confirmed', tone: 'good', selectable: false },
  { value: 'completed', label: 'Seated', tone: 'good', selectable: false },
  { value: 'cancelled', label: 'Cancelled', tone: 'bad', selectable: false },
  { value: 'no_show', label: 'No-show', tone: 'warn', selectable: false },
];

export const RESERVATION_STATUS_FIELD: ErpEntityField = {
  key: 'status',
  label: 'Status',
  type: 'enum',
  options: RESERVATION_STATUS,
};

export const RESERVATION_FIELDS = [
  'id',
  'name',
  'status',
  'reservation_time',
  'party_size',
  'table_layout_id',
  'customer_id',
  'contact_phone',
  'contact_email',
  'description',
  'cancellation_reason',
  'turn_minutes',
  'deposit_status',
  'deposit_amount',
] as const;

export const LAYOUT_FIELDS = [
  'id',
  'name',
  'area',
  'table_count',
  'seat_capacity',
  'status',
] as const;

export const RESERVATION_REFS: readonly ErpEntityField[] = [
  { key: 'customer_id', label: 'Customer', type: 'ref', refEntity: 'Customer' },
  { key: 'table_layout_id', label: 'Table', type: 'ref', refEntity: 'TableLayout' },
];

/** Offered once the reservation time has come: the server seats or no-shows a party only then. */
function onceTimeCame(reason: string): ActionGate {
  return {
    when: (record: ErpRecord, ctx: ErpActionContext) => timePassed(record, ctx.now.getTime()),
    whenFields: ['reservation_time'],
    unavailableReason: reason,
  };
}

/**
 * Confirm, seat, no-show (once the time has passed) and cancel (linear-erp
 * `reservationLifecycleActions`). Shared by the list and the floor plan.
 */
export const RESERVATION_ACTIONS: readonly ErpEntityAction[] = [
  {
    id: 'confirm',
    label: 'Confirm',
    from: ['pending', 'draft', 'scheduled'],
    run: callForRecord('confirmReservation'),
    done: 'Reservation confirmed',
    when: (record: ErpRecord) => depositStatus(record) !== 'due',
    whenFields: ['deposit_status'],
    unavailableReason:
      'The deposit comes first: take it on the floor plan, or let the guest book without it',
  },
  {
    id: 'seat',
    label: 'Mark seated',
    from: ['scheduled', 'confirmed'],
    run: saveStatus('Reservation', 'completed'),
    done: 'Party seated',
    ...onceTimeCame('A party can be seated once the reservation time has come'),
  },
  {
    id: 'no-show',
    label: 'Mark no-show',
    from: ['scheduled', 'confirmed'],
    confirm: 'The party did not come. Possible once the reservation time has passed.',
    run: callForRecord('markReservationNoShow'),
    done: 'Reservation marked as no-show',
    ...onceTimeCame('A reservation can be marked no-show once its time has passed'),
  },
  {
    id: 'cancel',
    label: 'Cancel reservation',
    from: ['pending', 'draft', 'scheduled', 'confirmed'],
    danger: true,
    reason: { label: 'Why is it cancelled? (optional)' },
    run: callForRecord('cancelReservation'),
    done: 'Reservation cancelled',
  },
];
