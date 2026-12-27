import { CalendarDaysIcon, TicketIcon } from 'lucide-react';
import { defineEntitySurface, type ErpActionInput, type ErpRecord } from '@erp/kit/entity';
import { ISO_CURRENCY_OPTIONS } from '@erp/kit/formDefaults';
import { defineModule } from '@linearbits/sdk';
import { updateEntity } from '@erp-platform/api/client';
import { callForRecord, saveStatus } from '@erp/components/entityActions';
import { EVENT_REF, EVENT_STATUS_OPTIONS } from './lib/fields';
import { issuedTicketsSurface } from './lib/tickets';

/** A signed change to a ticket type's places; availability is never written directly after creation. */
async function adjustPlaces(record: ErpRecord, input: ErpActionInput): Promise<unknown> {
  const delta = Number(input.value);
  if (!Number.isInteger(delta) || delta === 0)
    throw new Error('Enter a whole number other than zero, like 50 or -10.');
  return updateEntity('TicketType', String(record.id), { quantity_adjustment: delta });
}

/**
 * Events and ticketing (linear-erp `domains/events`; backend modules `events`
 * and `ticketing`, gated per screen). Events and issued tickets move only
 * through their lifecycle functions; selling is the box office page.
 */
export default defineModule({
  id: 'events',
  suite: 'crm-ops',
  title: 'Events',
  description:
    'Events and their sessions, the tickets on sale for each, and the box office at the door.',
  icon: CalendarDaysIcon,
  category: 'Operations',
  order: 50,
  backendModules: ['events', 'ticketing'],
  pages: [
    {
      path: 'box-office',
      title: 'Box office',
      permission: 'issuedtickets:view',
      icon: TicketIcon,
      backendModules: ['ticketing'],
      load: () => import('./pages/BoxOfficePage'),
    },
  ],
  entities: [
    defineEntitySurface({
      id: 'events',
      entity: 'Event',
      title: 'Events',
      noun: 'Event',
      description:
        'Every event from draft to finished. Status moves only with the actions: schedule, put on sale, start, finish, or cancel.',
      resource: 'events',
      titleField: 'name',
      defaultSort: '-created_at',
      searchFields: ['name', 'event_code', 'venue'],
      statusTabs: ['draft', 'scheduled', 'published', 'active', 'completed', 'cancelled'],
      backendModules: ['events'],
      allowCreate: true,
      allowEdit: true,
      loadPresets: () => import('./lib/eventPresets').then((m) => m.EVENT_PRESETS),
      fields: [
        {
          key: 'name',
          label: 'Name',
          type: 'text',
          required: true,
          column: true,
          placeholder: 'Coffee tasting evening',
        },
        { key: 'event_code', label: 'Code', type: 'text', column: true, placeholder: 'TASTE-03' },
        {
          key: 'venue',
          label: 'Venue',
          type: 'text',
          column: true,
          placeholder: 'Main branch, upper floor',
        },
        { key: 'starts_at', label: 'Starts', type: 'datetime', required: true, column: true },
        { key: 'capacity', label: 'Capacity', type: 'integer', column: true, placeholder: '20' },
        {
          key: 'status',
          label: 'Status',
          type: 'enum',
          column: true,
          readOnly: true,
          options: EVENT_STATUS_OPTIONS,
        },
        { key: 'ends_at', label: 'Ends', type: 'datetime', column: false },
        {
          key: 'description',
          label: 'Description',
          type: 'longtext',
          column: false,
          placeholder: 'What happens, who it is for, and what to bring.',
        },
        {
          key: 'cancel_reason',
          label: 'Cancelled because',
          type: 'text',
          column: false,
          readOnly: true,
        },
      ],
      actions: [
        {
          id: 'schedule',
          label: 'Schedule',
          from: ['draft'],
          run: callForRecord('scheduleEvent'),
          done: 'Event scheduled',
        },
        {
          id: 'publish',
          label: 'Put on sale',
          from: ['draft', 'scheduled'],
          run: callForRecord('publishEvent'),
          done: 'Event on sale',
        },
        {
          id: 'start',
          label: 'Start',
          from: ['published'],
          run: callForRecord('startEvent'),
          done: 'Event started',
        },
        {
          id: 'complete',
          label: 'Finish',
          from: ['active'],
          run: callForRecord('completeEvent'),
          done: 'Event finished',
        },
        {
          id: 'cancel',
          label: 'Cancel',
          from: ['draft', 'scheduled', 'published', 'active'],
          danger: true,
          reason: { label: 'Why is it cancelled? (optional)' },
          run: callForRecord('cancelEvent'),
          done: 'Event cancelled',
        },
      ],
    }),
    defineEntitySurface({
      id: 'sessions',
      entity: 'EventSession',
      title: 'Sessions',
      noun: 'Session',
      description:
        'Talks, shows, and time slots inside an event. A new session is scheduled; its actions start, finish, or cancel it.',
      resource: 'eventsessions',
      titleField: 'name',
      defaultSort: '-created_at',
      searchFields: ['name', 'session_code', 'room'],
      statusTabs: ['draft', 'scheduled', 'published', 'active', 'completed', 'cancelled'],
      backendModules: ['events'],
      allowCreate: true,
      allowEdit: true,
      loadPresets: () => import('./lib/eventPresets').then((m) => m.SESSION_PRESETS),
      fields: [
        { ...EVENT_REF, autoSelect: 'sole', required: true, column: true },
        { key: 'name', label: 'Session', type: 'text', column: true, placeholder: 'Opening talk' },
        { key: 'room', label: 'Room', type: 'text', column: true, placeholder: 'Hall A' },
        { key: 'starts_at', label: 'Starts', type: 'datetime', required: true, column: true },
        { key: 'capacity', label: 'Capacity', type: 'integer', column: true, placeholder: '60' },
        {
          key: 'status',
          label: 'Status',
          type: 'enum',
          column: true,
          readOnly: true,
          options: EVENT_STATUS_OPTIONS.map((o) =>
            o.value === 'scheduled' ? o : { ...o, selectable: false },
          ),
        },
        { key: 'ends_at', label: 'Ends', type: 'datetime', column: false },
        { key: 'session_code', label: 'Code', type: 'text', column: false, placeholder: 'S-01' },
        {
          key: 'description',
          label: 'Description',
          type: 'longtext',
          column: false,
          placeholder: 'Speaker, topic and what the room needs.',
        },
      ],
      actions: [
        {
          id: 'start',
          label: 'Start',
          from: ['scheduled', 'published'],
          run: saveStatus('EventSession', 'active'),
          done: 'Session started',
        },
        {
          id: 'finish',
          label: 'Finish',
          from: ['active'],
          run: saveStatus('EventSession', 'completed'),
          done: 'Session finished',
        },
        {
          id: 'cancel',
          label: 'Cancel',
          from: ['draft', 'scheduled', 'published', 'active'],
          danger: true,
          confirm: 'The session is marked cancelled.',
          run: saveStatus('EventSession', 'cancelled'),
          done: 'Session cancelled',
        },
      ],
    }),
    defineEntitySurface({
      id: 'ticket-types',
      entity: 'TicketType',
      title: 'Ticket types',
      noun: 'Ticket type',
      description: 'What is on sale for each event, at what price, and how many places are left.',
      resource: 'tickettypes',
      titleField: 'name',
      defaultSort: 'name',
      searchFields: ['name'],
      statusTabs: ['active', 'inactive'],
      backendModules: ['ticketing'],
      allowCreate: true,
      allowEdit: true,
      loadPresets: () => import('./lib/eventPresets').then((m) => m.TICKET_PRESETS),
      fields: [
        { ...EVENT_REF, autoSelect: 'sole', required: true, column: true },
        {
          key: 'name',
          label: 'Name',
          type: 'text',
          required: true,
          column: true,
          placeholder: 'General admission',
        },
        { key: 'price', label: 'Price', type: 'money', column: true, placeholder: '25' },
        {
          key: 'product_id',
          label: 'Sold as product',
          type: 'ref',
          refEntity: 'Product',
          column: false,
          hint: 'Selling this product at the till or on an invoice issues one ticket per unit.',
        },
        {
          key: 'quantity_available',
          label: 'Places left',
          type: 'integer',
          column: true,
          form: 'create',
          hint: 'Set once here; selling, voiding, and Adjust places move it afterwards.',
          placeholder: '100',
        },
        { key: 'sales_end', label: 'Sales end', type: 'datetime', column: true },
        {
          key: 'status',
          label: 'Status',
          type: 'enum',
          required: true,
          column: true,
          defaultValue: 'active',
          options: [
            { value: 'active', label: 'On sale', tone: 'good' },
            { value: 'inactive', label: 'Off sale', tone: 'neutral' },
          ],
        },
        {
          key: 'currency',
          label: 'Currency',
          type: 'text',
          column: false,
          defaultFrom: 'companyCurrency',
          suggestions: ISO_CURRENCY_OPTIONS,
          placeholder: 'e.g. EUR',
          hint: 'Leave empty for the company’s currency.',
        },
        { key: 'sales_start', label: 'Sales start', type: 'datetime', column: false },
        {
          key: 'description',
          label: 'Description',
          type: 'longtext',
          column: false,
          placeholder: 'What the ticket includes.',
        },
      ],
      actions: [
        {
          id: 'adjust-places',
          label: 'Adjust places',
          input: {
            key: 'quantity_adjustment',
            label: 'Change by',
            type: 'integer',
            required: true,
            hint: '50 adds places, -10 removes them.',
          },
          run: adjustPlaces,
          done: 'Places adjusted',
        },
      ],
    }),
    issuedTicketsSurface,
  ],
});
