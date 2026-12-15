import {
  defineEntitySurface,
  type ErpActionInput,
  type ErpFormPreset,
  type ErpRecord,
} from '@erp/kit/entity';
import { registerRefSource } from '@erp/kit/refSources';
import { saveStatus } from '@erp/components/entityActions';
import { updateEntity } from '@erp-platform/api/client';
import { membersById, searchMembers } from './lib/members';
import { taskMovePatch } from './lib/workBoard';

function taskId(record: ErpRecord): string {
  const id = typeof record.id === 'string' ? record.id.trim() : '';
  if (!id) throw new Error('This task has no id.');
  return id;
}

function moveTask(status: 'completed' | 'todo') {
  return (record: ErpRecord) => updateEntity('Task', taskId(record), taskMovePatch(status));
}

/**
 * The people a task can be assigned to: the company's members, read with the
 * right to assign (`tasks:assign`), so the picker needs no `users:view`.
 */
const ASSIGNEES = 'AssignableMember';
registerRefSource(ASSIGNEES, {
  search: (query, size, signal) => searchMembers('listAssignableMembers', query, size, signal),
  byIds: (ids, signal) => membersById('listAssignableMembers', ids, signal),
});

/** The server checks the assignee is an active member and saves their name with them. */
async function assignTask(record: ErpRecord, input: ErpActionInput) {
  const userId = typeof input.value === 'string' ? input.value.trim() : '';
  if (!userId) throw new Error('Choose who to assign the task to.');
  const [member] = await membersById('listAssignableMembers', [userId]);
  if (!member) {
    throw new Error('That person is no longer a member of this company. Choose someone else.');
  }
  return updateEntity('Task', taskId(record), { assigned_to: member.id });
}

const OPEN = ['todo', 'in_progress', 'review'];

export const PRIORITY_OPTIONS = [
  { value: 'low', label: 'Low', tone: 'neutral' },
  { value: 'medium', label: 'Medium', tone: 'accent' },
  { value: 'high', label: 'High', tone: 'warn' },
  { value: 'urgent', label: 'Urgent', tone: 'bad' },
] as const;

const TASK_PRESETS: readonly ErpFormPreset[] = [
  {
    id: 'quick-follow-up',
    label: 'Quick Follow-up',
    description: 'Short 30-minute check-in or follow-up item at medium priority.',
    values: { priority: 'medium', progress: 0, estimated_hours: 0.5 },
  },
  {
    id: 'urgent-today',
    label: 'Urgent Today',
    description: 'Time-sensitive blocker flagged urgent for immediate attention.',
    values: { priority: 'urgent', progress: 0, estimated_hours: 1 },
  },
  {
    id: 'client-deliverable',
    label: 'Client Deliverable',
    description: 'High-priority customer or project deliverable scoped at half a day.',
    values: { priority: 'high', progress: 0, estimated_hours: 4 },
  },
];

/**
 * Tasks (linear-erp `TaskManager`). The status and the assignee move through
 * the actions. Help-desk tickets share the table and keep their own statuses.
 */
export const tasksSurface = defineEntitySurface({
  id: 'tasks',
  entity: 'Task',
  title: 'Tasks',
  noun: 'Task',
  description: 'Work for the team, from to do to done, each with the person who owns it.',
  resource: 'tasks',
  backendModules: ['collaboration'],
  titleField: 'title',
  defaultSort: '-created_at',
  searchFields: ['title'],
  allowCreate: true,
  allowEdit: true,
  allowDelete: true,
  statusTabs: ['todo', 'in_progress', 'review', 'completed'],
  initialStatus: '',
  presets: TASK_PRESETS,
  fields: [
    { key: 'title', label: 'Task', type: 'text', required: true, column: true },
    {
      key: 'status',
      label: 'Status',
      type: 'enum',
      column: true,
      readOnly: true,
      options: [
        { value: 'todo', label: 'To do', tone: 'neutral' },
        { value: 'in_progress', label: 'In progress', tone: 'accent' },
        { value: 'review', label: 'In review', tone: 'warn' },
        { value: 'completed', label: 'Completed', tone: 'good' },
        { value: 'open', label: 'Open', tone: 'accent', selectable: false },
        { value: 'resolved', label: 'Resolved', tone: 'good', selectable: false },
        { value: 'closed', label: 'Closed', tone: 'neutral', selectable: false },
      ],
    },
    {
      key: 'priority',
      label: 'Priority',
      type: 'enum',
      column: true,
      defaultValue: 'medium',
      options: PRIORITY_OPTIONS,
    },
    {
      key: 'assigned_to_name',
      label: 'Assignee',
      type: 'text',
      column: true,
      readOnly: true,
    },
    {
      key: 'assigned_to',
      label: 'Assignee record',
      type: 'ref',
      refEntity: 'User',
      column: false,
      detail: false,
      readOnly: true,
    },
    { key: 'due_at', label: 'Due', type: 'datetime', column: true },
    { key: 'progress', label: 'Progress', type: 'percent', column: true, defaultValue: 0 },
    { key: 'description', label: 'Description', type: 'longtext', column: false },
    { key: 'estimated_hours', label: 'Estimated hours', type: 'number', column: false },
    {
      key: 'linked_entity_name',
      label: 'Linked to',
      type: 'text',
      column: false,
      readOnly: true,
    },
    {
      key: 'completed_date',
      label: 'Completed on',
      type: 'datetime',
      column: false,
      readOnly: true,
    },
    { key: 'created_at', label: 'Created', type: 'datetime', column: false, readOnly: true },
  ],
  actions: [
    {
      id: 'assign',
      label: 'Assign',
      from: OPEN,
      // One permission per action: among the built-in roles only those that may also
      // save a task hold `assign`. The picker lists the company's members with it.
      permission: 'tasks:assign',
      input: {
        key: 'assigned_to',
        type: 'ref',
        refEntity: ASSIGNEES,
        label: 'Assign to',
        required: true,
        placeholder: 'Search people',
      },
      run: assignTask,
      done: 'Task assigned',
    },
    {
      id: 'start',
      label: 'Start',
      from: ['todo'],
      run: saveStatus('Task', 'in_progress'),
      done: 'Task started',
    },
    {
      id: 'review',
      label: 'Send for review',
      from: ['in_progress'],
      run: saveStatus('Task', 'review'),
      done: 'Task sent for review',
    },
    {
      id: 'complete',
      label: 'Complete',
      from: OPEN,
      run: moveTask('completed'),
      done: 'Task completed',
    },
    {
      id: 'reopen',
      label: 'Reopen',
      from: ['completed'],
      run: moveTask('todo'),
      done: 'Task reopened',
    },
  ],
});
