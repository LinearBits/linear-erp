import { CalendarCheckIcon, CalendarDaysIcon } from 'lucide-react';
import { defineEntitySurface } from '@erp/kit/entity';
import { defineModule } from '@linearbits/sdk';
import { APPOINTMENT_ACTIONS } from './actions';
import { APPOINTMENT_STATUS } from './statuses';

const SERVICE_STATUS = [
  { value: 'active', label: 'Active', tone: 'good' },
  { value: 'inactive', label: 'Inactive', tone: 'neutral' },
] as const;

/**
 * Appointment bookings (linear-erp `domains/scheduling`: Appointments,
 * Booking services and the bookings hub; backend module `bookings`). An
 * appointment is booked for a customer, a service and a staff member; it is
 * confirmed, cancelled or marked a no-show by the bookings functions.
 */
export default defineModule({
  id: 'bookings',
  suite: 'crm-ops',
  title: 'Bookings',
  description: 'Appointments with customers, the services they book, and the calendar of the day.',
  icon: CalendarCheckIcon,
  category: 'Customers',
  order: 30,
  backendModules: ['bookings'],
  pages: [
    {
      path: '',
      title: 'Calendar',
      icon: CalendarDaysIcon,
      permission: 'appointments:view',
      load: () => import('./pages/BookingsPage'),
    },
  ],
  entities: [
    defineEntitySurface({
      id: 'appointments',
      entity: 'Appointment',
      title: 'Appointments',
      noun: 'Appointment',
      description: 'Every booking: who comes, for which service, with whom, and when.',
      resource: 'appointments',
      titleField: 'name',
      defaultSort: '-appointment_start',
      searchFields: ['name', 'contact_phone'],
      allowCreate: true,
      allowEdit: true,
      statusTabs: ['draft', 'scheduled', 'confirmed', 'completed', 'cancelled', 'no_show'],
      initialStatus: '',
      actions: APPOINTMENT_ACTIONS,
      fields: [
        {
          key: 'appointment_start',
          label: 'Starts',
          type: 'datetime',
          required: true,
          column: true,
        },
        { key: 'customer_id', label: 'Customer', type: 'ref', refEntity: 'Customer', column: true },
        {
          key: 'service_id',
          label: 'Service',
          type: 'ref',
          refEntity: 'BookingService',
          column: true,
        },
        { key: 'staff_id', label: 'Staff', type: 'ref', refEntity: 'Employee', column: true },
        {
          key: 'appointment_end',
          label: 'Ends',
          type: 'datetime',
          column: true,
          hint: 'Leave empty to take the service’s duration.',
        },
        {
          key: 'status',
          label: 'Status',
          type: 'enum',
          column: true,
          defaultValue: 'scheduled',
          editableIn: ['draft', 'scheduled'],
          options: APPOINTMENT_STATUS,
          hint: 'Confirm, cancel and no-show are steps on the appointment.',
        },
        { key: 'name', label: 'Title', type: 'text', column: false, placeholder: 'e.g. Fitting' },
        { key: 'contact_phone', label: 'Phone', type: 'phone', column: false },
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
        { key: 'no_show_at', label: 'Missed', type: 'datetime', column: false, readOnly: true },
        {
          key: 'price',
          label: 'Price',
          type: 'money',
          column: false,
          hint: 'Leave empty for the service’s price. A priced booking is billed when it is completed.',
        },
        {
          key: 'invoice_id',
          label: 'Billed on invoice',
          type: 'ref',
          refEntity: 'Invoice',
          column: false,
          readOnly: true,
        },
        {
          key: 'sale_id',
          label: 'Charged at the till',
          type: 'ref',
          refEntity: 'Sale',
          column: false,
          readOnly: true,
        },
      ],
    }),
    defineEntitySurface({
      id: 'services',
      entity: 'BookingService',
      title: 'Booking services',
      noun: 'Service',
      description: 'What customers book: how long it takes, what it costs, how many at once.',
      resource: 'booking_services',
      titleField: 'name',
      defaultSort: 'name',
      searchFields: ['name', 'category'],
      allowCreate: true,
      allowEdit: true,
      statusTabs: ['active', 'inactive'],
      initialStatus: 'active',
      fields: [
        { key: 'name', label: 'Service', type: 'text', required: true, column: true },
        {
          key: 'duration_minutes',
          label: 'Minutes',
          type: 'integer',
          required: true,
          column: true,
          defaultValue: 30,
        },
        { key: 'price', label: 'Price', type: 'money', column: true, defaultValue: 0 },
        {
          key: 'product_id',
          label: 'Billed as product',
          type: 'ref',
          refEntity: 'Product',
          column: false,
          hint: 'Its tax and revenue account when a booking is billed or charged at the till.',
        },
        {
          key: 'capacity',
          label: 'At once',
          type: 'integer',
          column: true,
          defaultValue: 1,
          hint: 'How many bookings the service takes in the same slot.',
        },
        { key: 'category', label: 'Category', type: 'text', column: true },
        {
          key: 'status',
          label: 'Status',
          type: 'enum',
          column: true,
          required: true,
          defaultValue: 'active',
          options: SERVICE_STATUS,
        },
        { key: 'description', label: 'Description', type: 'longtext', column: false },
      ],
    }),
  ],
});
