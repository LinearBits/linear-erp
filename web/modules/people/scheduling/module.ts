import { CalendarCheckIcon, CalendarRangeIcon, LayoutGridIcon } from 'lucide-react';
import { defineEntitySurface } from '@erp/kit/entity';
import { COMMON_TIMEZONE_OPTIONS } from '@erp/kit/formDefaults';
import { defineModule } from '@linearbits/sdk';
import { SCHEDULE_ACTIONS, SHIFT_ACTIONS } from './lib/actions';

const PUBLISH_STATUS = [
  { value: 'draft', label: 'Draft', tone: 'neutral', selectable: false },
  { value: 'published', label: 'Published', tone: 'good', selectable: false },
  { value: 'cancelled', label: 'Cancelled', tone: 'bad', selectable: false },
] as const;

/** A cancelled schedule or shift is final; drafts and published ones still change. */
const LIVE = ['draft', 'published'];

/**
 * Staff scheduling (linear-erp `domains/scheduling`, Schedules and Shifts).
 * A schedule is a rota for a date range; publishing or cancelling it moves
 * its shifts with it. A published shift is cancelled, a draft one deleted.
 * The week rota lays the shifts out per employee per day.
 */
export default defineModule({
  id: 'scheduling',
  suite: 'people',
  title: 'Staff scheduling',
  description: 'Staff rotas and the shifts employees work.',
  icon: CalendarRangeIcon,
  category: 'People',
  order: 35,
  pages: [
    {
      path: '',
      title: 'Week rota',
      icon: LayoutGridIcon,
      permission: 'shifts:view',
      load: () => import('./pages/RotaPage'),
    },
    {
      path: 'rota',
      title: 'Week rota',
      icon: LayoutGridIcon,
      permission: 'shifts:view',
      nav: false,
      load: () => import('./pages/RotaPage'),
    },
    {
      path: 'check',
      title: 'Roster check',
      icon: CalendarCheckIcon,
      permission: 'schedules:view',
      load: () => import('./pages/RosterCheckPage'),
    },
  ],
  entities: [
    defineEntitySurface({
      id: 'shifts',
      entity: 'Shift',
      title: 'Shifts',
      noun: 'Shift',
      description: 'Who works when, in which role and where.',
      resource: 'shifts',
      titleField: 'employee_id',
      defaultSort: '-created_at',
      searchFields: ['role', 'location'],
      allowCreate: true,
      allowEdit: true,
      allowDelete: true,
      deletableIn: ['draft'],
      statusTabs: ['published', 'draft', 'cancelled'],
      initialStatus: '',
      actions: SHIFT_ACTIONS,
      fields: [
        {
          key: 'employee_id',
          editableIn: LIVE,
          label: 'Employee',
          type: 'ref',
          refEntity: 'Employee',
          required: true,
          column: true,
        },
        {
          key: 'schedule_id',
          form: 'create',
          label: 'Schedule',
          type: 'ref',
          refEntity: 'Schedule',
          autoSelect: 'sole',
          required: true,
          column: true,
        },
        {
          key: 'shift_start',
          editableIn: LIVE,
          label: 'Starts',
          type: 'datetime',
          required: true,
          column: true,
        },
        {
          key: 'shift_end',
          editableIn: LIVE,
          label: 'Ends',
          type: 'datetime',
          required: true,
          column: true,
        },
        {
          key: 'role',
          editableIn: LIVE,
          label: 'Role',
          type: 'text',
          column: true,
          placeholder: 'e.g. Cashier',
        },
        { key: 'location', editableIn: LIVE, label: 'Location', type: 'text', column: true },
        {
          key: 'status',
          label: 'Status',
          type: 'enum',
          column: true,
          readOnly: true,
          options: PUBLISH_STATUS,
        },
        { key: 'description', editableIn: LIVE, label: 'Notes', type: 'longtext', column: false },
      ],
    }),
    defineEntitySurface({
      id: 'schedules',
      entity: 'Schedule',
      title: 'Schedules',
      noun: 'Schedule',
      description: 'Rotas for a date range. Publishing one sends its shifts to the employees.',
      resource: 'schedules',
      titleField: 'name',
      defaultSort: '-created_at',
      searchFields: ['name', 'schedule_code'],
      allowCreate: true,
      allowEdit: true,
      allowDelete: true,
      deletableIn: ['draft'],
      statusTabs: ['draft', 'published', 'cancelled'],
      initialStatus: '',
      actions: SCHEDULE_ACTIONS,
      fields: [
        {
          key: 'name',
          editableIn: LIVE,
          label: 'Schedule',
          type: 'text',
          required: true,
          column: true,
        },
        { key: 'schedule_code', editableIn: LIVE, label: 'Code', type: 'text', column: true },
        {
          key: 'start_date',
          editableIn: LIVE,
          label: 'From',
          type: 'date',
          required: true,
          column: true,
          defaultFrom: 'weekStart',
        },
        {
          key: 'end_date',
          editableIn: LIVE,
          label: 'To',
          type: 'date',
          required: true,
          column: true,
          defaultFrom: 'weekEnd',
        },
        {
          key: 'timezone',
          editableIn: LIVE,
          label: 'Time zone',
          type: 'text',
          required: true,
          column: true,
          defaultFrom: 'companyTimezone',
          suggestions: COMMON_TIMEZONE_OPTIONS,
          placeholder: 'e.g. Africa/Cairo',
        },
        {
          key: 'status',
          label: 'Status',
          type: 'enum',
          column: true,
          readOnly: true,
          options: PUBLISH_STATUS,
        },
        {
          key: 'published_at',
          label: 'Published',
          type: 'datetime',
          column: false,
          readOnly: true,
        },
        {
          key: 'description',
          editableIn: LIVE,
          label: 'Description',
          type: 'longtext',
          column: false,
        },
      ],
    }),
  ],
});
