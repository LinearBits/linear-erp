import { CalendarDaysIcon, ClipboardCheckIcon, ClockIcon } from 'lucide-react';
import { callForRecord } from '@erp/components/entityActions';
import { allGates, notAwaitingApproval, notSelfApproved } from '@erp/kit/actionRules';
import { defineEntitySurface } from '@erp/kit/entity';
import { defineModule } from '@linearbits/sdk';

/** A submitted or approved timesheet is locked; drafts and sent-back ones change. */
const OPEN = ['draft', 'rejected'];

/**
 * Timesheets (linear-erp `domains/timesheets`). A timesheet's status moves
 * only through submit / approve / reject / reopen; approved hours pay hourly staff.
 * Entries take their timesheet's employee, and attendance writes its own.
 */
export default defineModule({
  id: 'timesheets',
  suite: 'people',
  title: 'Timesheets',
  description: 'Hours worked per pay period, submitted and approved for payroll.',
  icon: ClockIcon,
  category: 'People',
  order: 30,
  pages: [
    {
      path: 'weekly',
      title: 'Weekly grid',
      permission: 'timesheet_entries:view',
      icon: CalendarDaysIcon,
      load: () => import('./pages/WeeklyTimesheetPage'),
    },
    {
      path: 'approvals',
      title: 'Approvals',
      permission: 'timesheets:approve',
      icon: ClipboardCheckIcon,
      load: () => import('./pages/TimesheetApprovalsPage'),
    },
  ],
  entities: [
    defineEntitySurface({
      id: 'timesheets',
      entity: 'Timesheet',
      title: 'Timesheets',
      noun: 'Timesheet',
      description:
        'One employee’s hours for a period. A timesheet on an approval chain is decided in Approvals.',
      resource: 'timesheets',
      titleField: 'name',
      defaultSort: '-created_at',
      searchFields: ['name'],
      statusTabs: ['submitted', 'draft', 'rejected', 'approved'],
      actions: [
        {
          id: 'submit',
          label: 'Submit',
          from: ['draft', 'rejected'],
          run: callForRecord('submitTimesheet'),
          done: 'Timesheet submitted for approval',
        },
        {
          id: 'approve',
          label: 'Approve',
          from: ['submitted'],
          permission: 'timesheets:approve',
          run: callForRecord('approveTimesheet'),
          done: 'Timesheet approved',
          ...allGates(
            notSelfApproved("You can't approve a timesheet that is yours or that you entered"),
            notAwaitingApproval(),
          ),
        },
        {
          id: 'reject',
          label: 'Send back',
          from: ['submitted'],
          permission: 'timesheets:approve',
          danger: true,
          reason: { label: 'Reason (the employee sees this)', required: true },
          run: callForRecord('rejectTimesheet'),
          done: 'Timesheet sent back',
          ...allGates(
            notSelfApproved("You can't send back a timesheet that is yours or that you entered"),
            notAwaitingApproval(),
          ),
        },
        {
          id: 'reopen',
          label: 'Reopen',
          from: ['approved'],
          permission: 'timesheets:approve',
          danger: true,
          confirm:
            'It is a draft again and takes any attendance recorded since. A timesheet payroll already pays cannot be reopened.',
          reason: { label: 'Why it is reopened', required: true },
          run: callForRecord('reopenTimesheet'),
          done: 'Timesheet reopened',
          ...notSelfApproved("You can't reopen a timesheet that is yours or that you entered"),
        },
      ],
      allowCreate: true,
      allowEdit: true,
      allowDelete: true,
      // A sent-back timesheet is fixed and resubmitted; the server deletes only a draft.
      deletableIn: ['draft'],
      fields: [
        {
          key: 'name',
          label: 'Timesheet',
          type: 'text',
          required: true,
          column: true,
          placeholder: 'e.g. Week 12',
          editableIn: OPEN,
        },
        {
          key: 'employee_id',
          label: 'Employee',
          type: 'ref',
          refEntity: 'Employee',
          required: true,
          column: true,
          editableIn: OPEN,
        },
        {
          key: 'period_start',
          label: 'From',
          type: 'date',
          required: true,
          column: true,
          defaultFrom: 'weekStart',
          editableIn: OPEN,
        },
        {
          key: 'period_end',
          label: 'To',
          type: 'date',
          required: true,
          column: true,
          defaultFrom: 'weekEnd',
          editableIn: OPEN,
        },
        {
          key: 'status',
          label: 'Status',
          type: 'enum',
          column: true,
          readOnly: true,
          options: [
            { value: 'draft', label: 'Draft', tone: 'neutral', selectable: false },
            { value: 'submitted', label: 'Awaiting approval', tone: 'warn', selectable: false },
            { value: 'approved', label: 'Approved', tone: 'good', selectable: false },
            { value: 'rejected', label: 'Sent back', tone: 'bad', selectable: false },
            { value: 'archived', label: 'Archived', tone: 'neutral', selectable: false },
          ],
        },
        { key: 'submitted_at', label: 'Submitted', type: 'datetime', column: true, readOnly: true },
        {
          key: 'rejection_reason',
          label: 'Sent back because',
          type: 'longtext',
          column: false,
          readOnly: true,
        },
        { key: 'reopened_at', label: 'Reopened', type: 'datetime', column: false, readOnly: true },
        {
          key: 'reopen_reason',
          label: 'Reopened because',
          type: 'longtext',
          column: false,
          readOnly: true,
        },
        {
          key: 'description',
          label: 'Description',
          type: 'longtext',
          column: false,
          editableIn: OPEN,
        },
      ],
    }),
    defineEntitySurface({
      id: 'entries',
      entity: 'TimesheetEntry',
      title: 'Timesheet entries',
      noun: 'Entry',
      description: 'Hours by day. Attendance entries change through their attendance record.',
      resource: 'timesheet_entries',
      titleField: 'work_date',
      defaultSort: '-created_at',
      allowCreate: true,
      allowEdit: true,
      allowDelete: true,
      lockedWhen: { source: 'attendance' },
      fields: [
        {
          key: 'employee_id',
          label: 'Employee',
          type: 'ref',
          refEntity: 'Employee',
          column: true,
          readOnly: true,
        },
        {
          key: 'work_date',
          label: 'Date',
          type: 'date',
          required: true,
          column: true,
          defaultFrom: 'today',
        },
        { key: 'clock_in', label: 'Clock in', type: 'datetime', column: true },
        { key: 'clock_out', label: 'Clock out', type: 'datetime', column: true },
        {
          key: 'hours',
          label: 'Hours',
          type: 'number',
          column: true,
          hint: 'Leave blank when clock times are set: the server takes the span.',
        },
        {
          key: 'source',
          label: 'Source',
          type: 'enum',
          column: true,
          readOnly: true,
          options: [
            { value: 'manual', label: 'Manual', tone: 'neutral', selectable: false },
            { value: 'attendance', label: 'Attendance', tone: 'accent', selectable: false },
          ],
        },
        {
          key: 'status',
          label: 'Status',
          type: 'enum',
          column: true,
          readOnly: true,
          options: [
            { value: 'active', label: 'Counted', tone: 'good', selectable: false },
            { value: 'voided', label: 'Voided', tone: 'neutral', selectable: false },
          ],
        },
        {
          key: 'timesheet_id',
          label: 'Timesheet',
          type: 'ref',
          refEntity: 'Timesheet',
          autoSelect: 'sole',
          required: true,
          column: false,
        },
        { key: 'project_id', label: 'Project', type: 'ref', refEntity: 'Project', column: false },
        { key: 'description', label: 'Description', type: 'longtext', column: false },
        {
          key: 'paid_in_run_id',
          label: 'Paid in run',
          type: 'ref',
          refEntity: 'PayrollRun',
          column: false,
          readOnly: true,
        },
      ],
    }),
  ],
});
