import { defineEntitySurface } from '@erp/kit/entity';
import { saveStatus } from '@erp/components/entityActions';
import { PRIORITY_OPTIONS } from './tasks';

/**
 * Projects (linear-erp `ProjectsList`). The table belongs to the backend's
 * time-tracking module, where time is booked against a project.
 */
export const projectsSurface = defineEntitySurface({
  id: 'projects',
  entity: 'Project',
  title: 'Projects',
  noun: 'Project',
  description: 'Initiatives the team plans and tracks, with their manager, budget and timeline.',
  resource: 'projects',
  titleField: 'name',
  defaultSort: '-start_date',
  searchFields: ['name', 'client_name'],
  backendModules: ['timesheets'],
  recordPage: 'project',
  allowCreate: true,
  allowEdit: true,
  allowDelete: true,
  statusTabs: ['planning', 'active', 'on_hold', 'completed', 'cancelled'],
  initialStatus: '',
  fields: [
    { key: 'name', label: 'Project', type: 'text', required: true, column: true },
    { key: 'client_name', label: 'Client', type: 'text', column: true, placeholder: 'Internal' },
    {
      key: 'status',
      label: 'Status',
      type: 'enum',
      column: true,
      required: true,
      defaultValue: 'planning',
      options: [
        { value: 'planning', label: 'Planning', tone: 'neutral' },
        { value: 'active', label: 'Active', tone: 'accent' },
        { value: 'on_hold', label: 'On hold', tone: 'warn', selectable: false },
        { value: 'completed', label: 'Completed', tone: 'good', selectable: false },
        { value: 'cancelled', label: 'Cancelled', tone: 'bad', selectable: false },
      ],
    },
    { key: 'owner_id', label: 'Manager', type: 'ref', refEntity: 'Employee', column: true },
    {
      key: 'start_date',
      label: 'Starts',
      type: 'date',
      required: true,
      column: true,
      defaultFrom: 'today',
    },
    { key: 'end_date', label: 'Ends', type: 'date', column: true },
    { key: 'progress', label: 'Progress', type: 'percent', column: true, defaultValue: 0 },
    {
      key: 'priority',
      label: 'Priority',
      type: 'enum',
      column: false,
      defaultValue: 'medium',
      options: PRIORITY_OPTIONS,
    },
    { key: 'budget', label: 'Budget', type: 'money', column: false },
    { key: 'description', label: 'Description', type: 'longtext', column: false },
  ],
  actions: [
    {
      id: 'start',
      label: 'Start',
      from: ['planning'],
      run: saveStatus('Project', 'active'),
      done: 'Project started',
    },
    {
      id: 'hold',
      label: 'Put on hold',
      from: ['active'],
      run: saveStatus('Project', 'on_hold'),
      done: 'Project on hold',
    },
    {
      id: 'resume',
      label: 'Resume',
      from: ['on_hold'],
      run: saveStatus('Project', 'active'),
      done: 'Project resumed',
    },
    {
      id: 'complete',
      label: 'Complete',
      from: ['active', 'on_hold'],
      run: saveStatus('Project', 'completed'),
      done: 'Project completed',
    },
    {
      id: 'reopen',
      label: 'Reopen',
      from: ['completed', 'cancelled'],
      run: saveStatus('Project', 'active'),
      done: 'Project reopened',
    },
    {
      id: 'cancel',
      label: 'Cancel',
      from: ['planning', 'active', 'on_hold'],
      run: saveStatus('Project', 'cancelled'),
      done: 'Project cancelled',
      danger: true,
      confirm: 'The project stays on record as cancelled. You can reopen it later.',
    },
  ],
});
