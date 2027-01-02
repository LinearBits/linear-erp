import {
  ActivityIcon,
  BookOpenIcon,
  CableIcon,
  ClipboardCheckIcon,
  LayoutTemplateIcon,
  WorkflowIcon,
} from 'lucide-react';
import { defineEntitySurface } from '@erp/kit/entity';
import { defineModule } from '@linearbits/sdk';
import { APPROVAL_STAGE_ROWS } from './lib/approvalStages';
import { TENANT_TEMPLATE_STATUS_OPTIONS } from './lib/templateStatus';

const FIRST_STAGE = JSON.stringify(
  [
    {
      name: 'Supervisor approval',
      approver: { type: 'role', role: 'supervisor' },
      required_approvals: 1,
    },
  ],
  null,
  2,
);

/**
 * Workflow automation (linear-erp `domains/workflow`): automations and their
 * designer on Learn's React Flow canvas, what acts on every record of every
 * app, run history with a step timeline, the template gallery, approval
 * chains, and the business rules: the standard ones, the company's own before
 * a record or an action, and the changes of them that wait for approval. A
 * workflow is shared with the company, named people, or a read-only link
 * (`shared/:token`); LinearBits library templates install into the workspace's
 * own gallery.
 */
export default defineModule({
  id: 'workflow',
  suite: 'automation',
  title: 'Workflows',
  description:
    'What happens by itself: when a record changes, at a set time, or when somebody starts it.',
  icon: WorkflowIcon,
  category: 'Automation',
  backendModules: ['workflow'],
  order: 10,
  pages: [
    {
      path: '',
      title: 'Workflows',
      permission: 'workflows:view',
      load: () => import('./pages/WorkflowListPage'),
    },
    {
      path: 'connections',
      title: 'Connections',
      permission: 'workflows:view',
      icon: CableIcon,
      load: () => import('./pages/ConnectionsPage'),
    },
    {
      path: 'executions',
      title: 'Runs',
      permission: 'workflows:view',
      icon: ActivityIcon,
      load: () => import('./pages/RunsPage'),
    },
    {
      path: 'executions/:runId',
      title: 'Workflow run',
      permission: 'workflows:view',
      nav: false,
      load: () => import('./pages/RunDetailPage'),
    },
    {
      path: 'templates',
      title: 'Templates',
      permission: 'workflows:view',
      icon: LayoutTemplateIcon,
      load: () => import('./pages/TemplatesPage'),
    },
    {
      path: 'logic',
      title: 'Business rules',
      permission: 'workflowlogic:view',
      icon: BookOpenIcon,
      load: () => import('./pages/LogicRulesHubPage'),
    },
    {
      path: 'logic-changes',
      title: 'Changes to approve',
      permission: 'workflowlogic:view',
      nav: false,
      icon: ClipboardCheckIcon,
      load: () => import('./pages/LogicChangesPage'),
    },
    {
      path: 'logic-studio',
      title: 'Business rule',
      permission: 'workflowlogic:view',
      nav: false,
      load: () => import('./pages/LogicStudioPage'),
    },
    {
      path: 'canvas/:workflowId',
      title: 'Workflow designer',
      permission: 'workflows:view',
      nav: false,
      load: () => import('./pages/WorkflowDesignerPage'),
    },
  ],
  entities: [
    defineEntitySurface({
      id: 'approval-chains',
      entity: 'ApprovalChain',
      title: 'Approval chains',
      noun: 'Approval chain',
      description:
        'Who approves a request, stage by stage. When a record is sent for approval, the most specific active chain whose amount range covers it routes the request.',
      resource: 'approval_chains',
      titleField: 'name',
      searchFields: ['name'],
      defaultSort: 'name',
      allowCreate: true,
      allowEdit: true,
      allowDelete: true,
      loadPresets: () => import('./lib/approvalPresets').then((m) => m.APPROVAL_CHAIN_PRESETS),
      fields: [
        {
          key: 'name',
          label: 'Name',
          type: 'text',
          required: true,
          column: true,
          placeholder: 'Purchase orders over 10,000',
        },
        {
          key: 'record_type',
          label: 'Approves',
          type: 'enum',
          required: true,
          column: true,
          defaultValue: 'purchase_order',
          options: [
            { value: 'purchase_order', label: 'Purchase orders' },
            { value: 'expense', label: 'Expenses' },
            { value: 'leave_request', label: 'Leave requests (days)' },
            { value: 'payroll_run', label: 'Payroll runs (net pay)' },
            { value: 'stock_count', label: 'Stock counts (variance value)' },
            { value: 'stock_adjustment', label: 'Stock adjustments (value at cost)' },
            { value: 'timesheet', label: 'Timesheets (hours)' },
            { value: 'sales_order', label: 'Sales order confirmations' },
            { value: 'journal_entry', label: 'Manual journals' },
            { value: 'budget', label: 'Budgets' },
            { value: 'supplier_bill', label: 'Supplier bills' },
            { value: 'supplier_payment', label: 'Supplier payments and refunds' },
            { value: 'customer_refund', label: 'Customer refunds' },
            { value: 'customer_credit_limit', label: 'Customer credit limits' },
          ],
        },
        {
          key: 'min_amount',
          label: 'From amount',
          type: 'number',
          column: true,
          placeholder: '1000',
          hint: 'Inclusive. Empty means no lower limit.',
        },
        {
          key: 'max_amount',
          label: 'Up to amount',
          type: 'number',
          column: true,
          placeholder: '9999.99',
          hint: 'Inclusive. Empty means no upper limit.',
        },
        { key: 'is_active', label: 'Active', type: 'boolean', column: true, defaultValue: true },
        {
          key: 'stages',
          label: 'Stages',
          type: 'json',
          rows: APPROVAL_STAGE_ROWS,
          required: true,
          column: false,
          defaultValue: FIRST_STAGE,
          hint: 'A request passes each stage in order. A custom role must be based on supervisor, manager or company admin.',
        },
        { key: 'updated_at', label: 'Updated', type: 'datetime', readOnly: true, column: true },
      ],
    }),
    defineEntitySurface({
      id: 'decision-tables',
      entity: 'DecisionTable',
      title: 'Decision tables',
      noun: 'Decision table',
      description:
        'Every table your business rules are written in. Opening one leads to its rule, where it is changed.',
      resource: 'workflowlogic',
      titleField: 'name',
      searchFields: ['name', 'description'],
      defaultSort: '-updated_at',
      recordPage: 'logic-studio',
      fields: [
        { key: 'name', label: 'Name', type: 'text', column: true },
        {
          key: 'draft_status',
          label: 'Status',
          type: 'enum',
          column: true,
          readOnly: true,
          options: [
            { value: 'draft', label: 'Draft', tone: 'neutral' },
            { value: 'published', label: 'Published', tone: 'good' },
          ],
        },
        { key: 'description', label: 'Description', type: 'longtext', column: false },
        { key: 'updated_at', label: 'Updated', type: 'datetime', readOnly: true, column: true },
      ],
    }),
    defineEntitySurface({
      id: 'workflow-templates',
      entity: 'WorkflowTemplate',
      title: 'Saved templates',
      noun: 'Saved template',
      description:
        'Workflows your organization saved to start others from. The Templates page starts one.',
      resource: 'workflows',
      titleField: 'name',
      searchFields: ['name', 'description', 'trigger'],
      defaultSort: '-updated_at',
      allowDelete: true,
      fields: [
        { key: 'name', label: 'Name', type: 'text', column: true },
        { key: 'description', label: 'Description', type: 'longtext', column: true },
        { key: 'updated_at', label: 'Updated', type: 'datetime', readOnly: true, column: true },
      ],
    }),
    defineEntitySurface({
      id: 'tenant-workflow-templates',
      entity: 'TenantWorkflowTemplate',
      title: 'Installed templates',
      noun: 'Installed template',
      description:
        'Templates of the LinearBits library that were installed for every company of the workspace. The Templates page starts one.',
      resource: 'workflows',
      titleField: 'name',
      searchFields: ['name', 'template_key', 'category'],
      defaultSort: '-updated_at',
      allowDelete: true,
      fields: [
        { key: 'name', label: 'Name', type: 'text', column: true },
        { key: 'category', label: 'Category', type: 'text', column: true },
        {
          key: 'status',
          label: 'Status',
          type: 'enum',
          column: true,
          options: TENANT_TEMPLATE_STATUS_OPTIONS,
        },
        { key: 'version', label: 'Version', type: 'integer', column: true, readOnly: true },
        { key: 'description', label: 'Description', type: 'longtext', column: false },
        { key: 'updated_at', label: 'Updated', type: 'datetime', readOnly: true, column: true },
      ],
    }),
  ],
});
