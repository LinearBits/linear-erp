import { Armchair, HandCoins, LayoutGrid } from 'lucide-react';
import { defineEntitySurface } from '@erp/kit/entity';
import { defineModule } from '@linearbits/sdk';
import { DEPOSIT_STATUS } from './lib/deposit';
import { RESERVATION_ACTIONS, RESERVATION_STATUS } from './statuses';

const LAYOUT_STATUS = [
  { value: 'active', label: 'Active', tone: 'good' },
  { value: 'inactive', label: 'Inactive', tone: 'neutral' },
] as const;

/**
 * Table reservations (linear-erp `domains/scheduling`: Reservations, Table
 * layouts and the reservations hub; backend module `reservations`). A table
 * layout is an area with a number of tables and seats per table; a booking
 * holds one of its tables for as long as the company's seating rule gives the
 * party, two hours without one.
 */
export default defineModule({
  id: 'reservations',
  suite: 'crm-ops',
  title: 'Reservations',
  description: 'Table bookings, the floor they fill, and the areas and tables the floor has.',
  icon: Armchair,
  category: 'Customers',
  order: 40,
  backendModules: ['reservations'],
  pages: [
    {
      path: '',
      title: 'Floor plan',
      icon: LayoutGrid,
      permission: 'reservations:view',
      load: () => import('./pages/FloorPage'),
    },
  ],
  recordExtensions: [
    {
      id: 'deposit',
      slot: 'panel',
      entity: 'Reservation',
      title: 'Deposit',
      icon: HandCoins,
      permission: 'reservations:view',
      load: () => import('./components/DepositPanel'),
    },
  ],
  entities: [
    defineEntitySurface({
      id: 'bookings',
      entity: 'Reservation',
      title: 'Reservations',
      noun: 'Reservation',
      description: 'Every table booking: the guest, the party, the time, and the area.',
      resource: 'reservations',
      titleField: 'name',
      defaultSort: '-created_at',
      searchFields: ['name', 'contact_phone'],
      allowCreate: true,
      allowEdit: true,
      statusTabs: [
        'pending',
        'draft',
        'scheduled',
        'confirmed',
        'completed',
        'cancelled',
        'no_show',
      ],
      initialStatus: '',
      actions: RESERVATION_ACTIONS,
      fields: [
        {
          key: 'reservation_time',
          label: 'Time',
          type: 'datetime',
          required: true,
          column: true,
        },
        {
          key: 'name',
          label: 'Guest',
          type: 'text',
          column: true,
          placeholder: 'Name the booking is under',
        },
        {
          key: 'party_size',
          label: 'Party',
          type: 'integer',
          required: true,
          column: true,
          defaultValue: 2,
        },
        {
          key: 'table_layout_id',
          label: 'Table layout',
          type: 'ref',
          refEntity: 'TableLayout',
          column: true,
          hint: 'The party must fit its seats per table, and a table must be free then.',
        },
        { key: 'customer_id', label: 'Customer', type: 'ref', refEntity: 'Customer', column: true },
        {
          key: 'status',
          label: 'Status',
          type: 'enum',
          column: true,
          defaultValue: 'scheduled',
          editableIn: ['pending', 'draft', 'scheduled'],
          options: RESERVATION_STATUS,
          hint: 'Confirm, cancel and no-show are steps on the reservation.',
        },
        {
          key: 'deposit_status',
          label: 'Deposit',
          type: 'enum',
          column: true,
          readOnly: true,
          options: DEPOSIT_STATUS,
          hint: 'Asked for by your seating rule. Take, return or keep it below.',
        },
        {
          key: 'deposit_amount',
          label: 'Deposit amount',
          type: 'money',
          column: false,
          readOnly: true,
        },
        {
          key: 'turn_minutes',
          label: 'Minutes at the table',
          type: 'integer',
          column: false,
          readOnly: true,
          hint: 'From your seating rule when the booking was made or moved. Empty is two hours.',
        },
        { key: 'contact_phone', label: 'Phone', type: 'phone', column: false },
        {
          key: 'contact_email',
          label: 'Email',
          type: 'email',
          column: false,
          hint: 'Where confirmations and reminders go. Leave empty to use the customer’s own address.',
        },
        { key: 'description', label: 'Notes', type: 'longtext', column: false },
        {
          key: 'cancellation_reason',
          label: 'Cancellation reason',
          type: 'text',
          column: false,
          readOnly: true,
        },
        {
          key: 'cancelled_at',
          label: 'Cancelled',
          type: 'datetime',
          column: false,
          readOnly: true,
        },
      ],
    }),
    defineEntitySurface({
      id: 'tables',
      entity: 'TableLayout',
      title: 'Table layouts',
      noun: 'Table layout',
      description: 'Areas of the floor: how many tables each has and how many sit at a table.',
      resource: 'table_layouts',
      titleField: 'name',
      defaultSort: 'name',
      searchFields: ['name', 'area'],
      allowCreate: true,
      allowEdit: true,
      statusTabs: ['active', 'inactive'],
      initialStatus: 'active',
      fields: [
        { key: 'name', label: 'Layout', type: 'text', required: true, column: true },
        { key: 'area', label: 'Area', type: 'text', column: true, placeholder: 'e.g. Terrace' },
        {
          key: 'table_count',
          label: 'Tables',
          type: 'integer',
          column: true,
          defaultValue: 1,
          hint: 'Bookings at the same time beyond this are refused.',
        },
        {
          key: 'seat_capacity',
          label: 'Seats per table',
          type: 'integer',
          column: true,
          defaultValue: 4,
          hint: 'A larger party is refused. 0 sets no limit.',
        },
        {
          key: 'status',
          label: 'Status',
          type: 'enum',
          column: true,
          required: true,
          defaultValue: 'active',
          options: LAYOUT_STATUS,
        },
        { key: 'description', label: 'Description', type: 'longtext', column: false },
      ],
    }),
  ],
});
