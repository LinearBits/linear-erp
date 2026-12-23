import { LayoutDashboardIcon, TargetIcon } from 'lucide-react';
import { callForRecord, saveStatus } from '@erp/components/entityActions';
import { isViewersRecord, notViewersOwn } from '@erp/kit/actionRules';
import { defineEntitySurface, type ErpFormPreset } from '@erp/kit/entity';
import { defineModule } from '@linearbits/sdk';

/** Completed and cancelled goals are final. */
const OPEN_GOAL = ['draft', 'active'];
/** Only a draft review is edited; submitting starts its approval. */
const DRAFT = ['draft'];

const REVIEW_PRESETS: readonly ErpFormPreset[] = [
  {
    id: 'quarterly-checkin',
    label: 'Quarterly Check-in',
    description: 'Quarterly goal progress, recent wins, and focus areas for next quarter.',
    values: {
      overall_score: 4,
      description: 'Quarterly goals progress, key wins, and priorities for next quarter.',
    },
  },
  {
    id: 'mid-year-review',
    label: 'Mid-Year Review',
    description: 'Half-year competency check, feedback summary, and second-half objectives.',
    values: {
      overall_score: 4,
      description: 'Mid-year competency assessment, development feedback, and H2 goals.',
    },
  },
  {
    id: 'annual-review',
    label: 'Annual Review',
    description: 'Full-year evaluation covering accomplishments, competencies, and career plan.',
    values: {
      overall_score: 4,
      description: 'Full-year performance evaluation, accomplishments, and career growth plan.',
    },
  },
  {
    id: 'probation-90d',
    label: '90-Day Probation Review',
    description: 'End-of-probation confirmation review covering onboarding and role readiness.',
    values: {
      overall_score: 4,
      description: '90-day onboarding sign-off, role readiness, and confirmation milestones.',
    },
  },
];

/**
 * Performance (linear-erp `domains/performance`). A goal's status is a plain
 * save the server checks (draft → active → completed | cancelled). Reviews are
 * written as drafts and move through the review functions: submit, approve or
 * send back, and the reviewee's acknowledgement.
 */
export default defineModule({
  id: 'performance',
  suite: 'people',
  title: 'Performance',
  description: 'Employee goals and periodic performance reviews.',
  icon: TargetIcon,
  category: 'People',
  order: 50,
  pages: [
    {
      path: '',
      title: 'Performance hub',
      permission: 'performance_goals:view',
      icon: LayoutDashboardIcon,
      load: () => import('./pages/PerformanceHubPage'),
    },
  ],
  entities: [
    defineEntitySurface({
      id: 'goals',
      entity: 'PerformanceGoal',
      title: 'Goals',
      noun: 'Goal',
      description: 'What each employee is working towards, measured against a target.',
      resource: 'performance_goals',
      titleField: 'name',
      defaultSort: 'due_date',
      searchFields: ['name', 'metric'],
      allowCreate: true,
      allowEdit: true,
      allowDelete: true,
      deletableIn: OPEN_GOAL,
      statusTabs: ['active', 'draft', 'completed', 'cancelled'],
      actions: [
        {
          id: 'activate',
          label: 'Activate',
          from: ['draft'],
          run: saveStatus('PerformanceGoal', 'active'),
          done: 'Goal active',
        },
        {
          id: 'complete',
          label: 'Mark completed',
          from: ['active'],
          run: saveStatus('PerformanceGoal', 'completed'),
          done: 'Goal completed',
        },
        {
          id: 'cancel',
          label: 'Cancel goal',
          from: ['draft', 'active'],
          danger: true,
          confirm: 'A cancelled goal is final.',
          run: saveStatus('PerformanceGoal', 'cancelled'),
          done: 'Goal cancelled',
        },
      ],
      fields: [
        {
          key: 'employee_id',
          form: 'create',
          label: 'Employee',
          type: 'ref',
          refEntity: 'Employee',
          required: true,
          column: true,
        },
        {
          key: 'name',
          editableIn: OPEN_GOAL,
          label: 'Goal',
          type: 'text',
          required: true,
          column: true,
        },
        {
          key: 'metric',
          editableIn: OPEN_GOAL,
          label: 'Metric',
          type: 'text',
          column: true,
          placeholder: 'e.g. Monthly sales',
        },
        {
          key: 'target_value',
          editableIn: OPEN_GOAL,
          label: 'Target',
          type: 'number',
          column: true,
        },
        { key: 'due_date', editableIn: OPEN_GOAL, label: 'Due', type: 'date', column: true },
        {
          key: 'status',
          // An active goal moves on through its actions: it cannot go back to draft.
          editableIn: ['draft'],
          label: 'Status',
          type: 'enum',
          column: true,
          defaultValue: 'draft',
          options: [
            { value: 'draft', label: 'Draft', tone: 'neutral' },
            { value: 'active', label: 'Active', tone: 'accent' },
            { value: 'completed', label: 'Completed', tone: 'good', selectable: false },
            { value: 'cancelled', label: 'Cancelled', tone: 'bad', selectable: false },
          ],
          hint: 'A goal can start as draft or active; later steps are its actions.',
        },
        {
          key: 'description',
          editableIn: OPEN_GOAL,
          label: 'Description',
          type: 'longtext',
          column: false,
        },
      ],
    }),
    defineEntitySurface({
      id: 'reviews',
      entity: 'PerformanceReview',
      title: 'Reviews',
      noun: 'Review',
      description:
        'Performance reviews rated 1 to 5, from draft through approval and acknowledgement.',
      resource: 'performance_reviews',
      titleField: 'employee_id',
      defaultSort: '-review_period_end',
      allowCreate: true,
      allowEdit: true,
      statusTabs: ['draft', 'submitted', 'approved', 'acknowledged'],
      initialStatus: '',
      presets: REVIEW_PRESETS,
      actions: [
        {
          id: 'submit',
          label: 'Submit',
          from: ['draft'],
          run: callForRecord('submitPerformanceReview'),
          done: 'Review submitted for approval',
          ...notViewersOwn({ employees: ['employee_id'] }, "You can't submit your own review"),
        },
        {
          id: 'approve',
          label: 'Approve',
          from: ['submitted'],
          permission: 'performance_reviews:approve',
          run: callForRecord('approvePerformanceReview'),
          done: 'Review approved',
          ...notViewersOwn(
            { employees: ['employee_id', 'reviewer_id'] },
            "You can't approve a review of you or one you wrote",
          ),
        },
        {
          id: 'send-back',
          label: 'Send back',
          from: ['submitted'],
          permission: 'performance_reviews:approve',
          danger: true,
          reason: { label: 'What should change', required: true },
          run: callForRecord('rejectPerformanceReview'),
          done: 'Review sent back to its reviewer',
          ...notViewersOwn({ employees: ['employee_id'] }, "You can't send back your own review"),
        },
        {
          id: 'acknowledge',
          label: 'Acknowledge',
          from: ['approved'],
          permission: 'performance_reviews:view',
          confirm: 'Only the reviewed employee can acknowledge their review.',
          run: callForRecord('acknowledgePerformanceReview'),
          done: 'Review acknowledged',
          when: (record, ctx) =>
            ctx.userId === undefined ||
            isViewersRecord(record, ctx, { employees: ['employee_id'] }),
          whenFields: ['employee_id'],
          unavailableReason: 'Only the reviewed employee can acknowledge a review',
        },
      ],
      fields: [
        {
          key: 'employee_id',
          editableIn: DRAFT,
          label: 'Employee',
          type: 'ref',
          refEntity: 'Employee',
          required: true,
          column: true,
        },
        {
          key: 'reviewer_id',
          editableIn: DRAFT,
          label: 'Reviewer',
          type: 'ref',
          refEntity: 'Employee',
          required: true,
          column: true,
        },
        {
          key: 'review_period_start',
          editableIn: DRAFT,
          label: 'Period start',
          type: 'date',
          required: true,
          column: true,
          defaultFrom: 'yearStart',
        },
        {
          key: 'review_period_end',
          editableIn: DRAFT,
          label: 'Period end',
          type: 'date',
          required: true,
          column: true,
          defaultFrom: 'today',
        },
        {
          key: 'overall_score',
          editableIn: DRAFT,
          label: 'Score',
          type: 'number',
          column: true,
          hint: 'From 1 to 5.',
        },
        {
          key: 'status',
          label: 'Status',
          type: 'enum',
          column: true,
          readOnly: true,
          options: [
            { value: 'draft', label: 'Draft', tone: 'neutral', selectable: false },
            { value: 'submitted', label: 'Submitted', tone: 'warn', selectable: false },
            { value: 'approved', label: 'Approved', tone: 'good', selectable: false },
            { value: 'acknowledged', label: 'Acknowledged', tone: 'good', selectable: false },
          ],
        },
        {
          key: 'review_date',
          editableIn: DRAFT,
          label: 'Review date',
          type: 'date',
          column: false,
          defaultFrom: 'today',
        },
        {
          key: 'description',
          editableIn: DRAFT,
          label: 'Summary',
          type: 'longtext',
          column: false,
        },
        {
          key: 'rejection_reason',
          label: 'Sent back because',
          type: 'longtext',
          column: false,
          readOnly: true,
        },
        {
          key: 'submitted_at',
          label: 'Submitted at',
          type: 'datetime',
          column: false,
          readOnly: true,
        },
        {
          key: 'approved_at',
          label: 'Approved at',
          type: 'datetime',
          column: false,
          readOnly: true,
        },
        {
          key: 'acknowledged_at',
          label: 'Acknowledged at',
          type: 'datetime',
          column: false,
          readOnly: true,
        },
      ],
    }),
  ],
});
