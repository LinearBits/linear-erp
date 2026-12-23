/**
 * What the CSV import wizard can bring in (linear-erp `IMPORT_CONFIGS`, the
 * lists without cross-record lookups): each target's entity, the columns it
 * takes from `backend/erp/docs/entity-schemas.json`, and the header names a
 * spreadsheet commonly uses for them. `importCatalog.test.ts` checks every
 * field against the schema.
 */

import type { ImportTarget } from './importTarget';
import { PEOPLE_TARGETS } from './importTargetsPeople';
import { STOCK_TARGETS } from './importTargetsStock';

export type { ImportField, ImportTarget } from './importTarget';

export const IMPORT_TARGETS: readonly ImportTarget[] = [
  ...PEOPLE_TARGETS,
  ...STOCK_TARGETS,
  {
    id: 'customer-groups',
    entity: 'CustomerGroup',
    match: ['name'],
    label: 'Customer groups',
    one: 'customer group',
    description: 'Segments with their own discount.',
    resource: 'customer_groups',
    backendModules: ['sales'],
    list: ['sales', 'customer-groups'],
    fields: [
      {
        key: 'name',
        label: 'Name',
        type: 'text',
        required: true,
        aliases: ['group', 'group name'],
        example: 'Wholesale',
      },
      {
        key: 'discount_percentage',
        label: 'Discount %',
        type: 'number',
        aliases: ['discount'],
        example: '10',
      },
      { key: 'description', label: 'Description', type: 'text' },
    ],
  },
  {
    id: 'booking-services',
    entity: 'BookingService',
    match: ['name'],
    label: 'Booking services',
    one: 'booking service',
    description: 'What customers book appointments for.',
    resource: 'booking_services',
    backendModules: ['bookings'],
    list: ['bookings', 'services'],
    fields: [
      {
        key: 'name',
        label: 'Name',
        type: 'text',
        required: true,
        aliases: ['service', 'service name'],
        example: 'Haircut',
      },
      {
        key: 'duration_minutes',
        label: 'Minutes',
        type: 'integer',
        aliases: ['duration', 'minutes', 'length'],
        example: '30',
      },
      { key: 'price', label: 'Price', type: 'number' },
      { key: 'capacity', label: 'At once', type: 'integer', aliases: ['capacity', 'seats'] },
      { key: 'category', label: 'Category', type: 'text' },
      { key: 'description', label: 'Description', type: 'text' },
    ],
  },
  {
    id: 'projects',
    entity: 'Project',
    match: ['name'],
    label: 'Projects',
    one: 'project',
    description: 'Work time is booked against.',
    resource: 'projects',
    backendModules: ['timesheets'],
    list: ['collaboration', 'projects'],
    fields: [
      {
        key: 'name',
        label: 'Name',
        type: 'text',
        required: true,
        aliases: ['project', 'project name'],
        example: 'Store refit',
      },
      { key: 'client_name', label: 'Client', type: 'text', aliases: ['client', 'customer'] },
      { key: 'budget', label: 'Budget', type: 'number' },
      { key: 'priority', label: 'Priority (low, medium, high, urgent)', type: 'text' },
      { key: 'description', label: 'Description', type: 'text' },
    ],
  },
];
