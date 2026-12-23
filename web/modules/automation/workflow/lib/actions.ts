/**
 * What an action step can do (linear-erp `studio/actions/catalog.ts`): each
 * action names the executor node it is saved as and the inputs that node
 * reads. Field values may hold `{{template}}` text resolved when the step runs.
 */

type ActionFieldKind =
  | 'text'
  | 'multiline'
  | 'select'
  | 'number'
  | 'json'
  | 'rule'
  | 'decisionTable'
  | 'edgeFunction'
  | 'entityType'
  | 'lifecycleAction';
type ActionInputType = 'string' | 'number' | 'json' | 'any';
export type ActionGroup =
  | 'Communication'
  | 'Data'
  | 'Rules'
  | 'Tasks'
  | 'Finance'
  | 'Integration'
  | 'AI';

export interface ActionField {
  readonly name: string;
  readonly label: string;
  readonly kind: ActionFieldKind;
  readonly inputType: ActionInputType;
  readonly required?: boolean | undefined;
  readonly default?: unknown;
  readonly placeholder?: string | undefined;
  readonly options?: readonly { readonly value: string; readonly label: string }[] | undefined;
  /** A JSON field the executor reads as an object. */
  readonly object?: boolean | undefined;
  /** Read only while another field holds one of `values`. */
  readonly appliesWhen?: { readonly field: string; readonly values: readonly string[] } | undefined;
}

export interface ActionDefinition {
  readonly id: string;
  readonly label: string;
  readonly group: ActionGroup;
  readonly backendType: string;
  /** Inputs this action always sends; they also tell its stored nodes apart. */
  readonly fixedInputs?: Readonly<Record<string, string>> | undefined;
  readonly fields: readonly ActionField[];
  /** Named exits instead of the plain output. */
  readonly ports?: readonly { readonly id: string; readonly label: string }[] | undefined;
}

const INPUT_TYPE: Readonly<Record<ActionFieldKind, ActionInputType>> = {
  text: 'string',
  multiline: 'string',
  select: 'string',
  number: 'number',
  json: 'json',
  rule: 'string',
  decisionTable: 'string',
  edgeFunction: 'string',
  entityType: 'string',
  lifecycleAction: 'string',
};

function field(
  name: string,
  kind: ActionFieldKind,
  label: string,
  extras: Partial<Omit<ActionField, 'name' | 'kind' | 'label'>> = {},
): ActionField {
  return { name, kind, label, inputType: INPUT_TYPE[kind], ...extras };
}

const options = (...pairs: readonly (readonly [string, string])[]) =>
  pairs.map(([value, label]) => ({ value, label }));

const RECORD_ID = field('entityId', 'text', 'Record ID', {
  required: true,
  default: '{{entity.id}}',
  placeholder: '{{entity.id}}',
});
const TASK_ID = { ...RECORD_ID, label: 'Task ID' };
const ENTITY_TYPE = field('entityType', 'entityType', 'Record type', {
  required: true,
  placeholder: 'Invoice',
});
const NEW_RECORD_DATA = field('data', 'json', 'Field values', {
  required: true,
  object: true,
  placeholder: '{"status":"open","amount":"{{entity.amount}}"}',
});
const FIELDS_TO_UPDATE = field('data', 'json', 'Fields to update', {
  required: true,
  object: true,
  placeholder: '{"status":"active"}',
});

export const WORKFLOW_ACTIONS: readonly ActionDefinition[] = [
  {
    id: 'notify',
    label: 'Send in-app notification',
    group: 'Communication',
    backendType: 'erp-send-notification',
    fields: [
      field('title', 'text', 'Title', { required: true, placeholder: 'Workflow notification' }),
      field('message', 'multiline', 'Message', {
        required: true,
        placeholder: '{{entity.name}} was updated',
      }),
      field('userId', 'text', 'Send to (user ID)'),
      field('role', 'text', 'Or everyone with role'),
      field('notificationType', 'select', 'Type', {
        default: 'workflow',
        options: options(
          ['workflow', 'Workflow'],
          ['system', 'System'],
          ['alert', 'Alert'],
          ['info', 'Info'],
        ),
      }),
      field('actionUrl', 'text', 'Opens page', { placeholder: '/sales/invoices?id={{entity.id}}' }),
    ],
  },
  {
    id: 'send_email',
    label: 'Send email',
    group: 'Communication',
    backendType: 'send-email',
    fields: [
      field('to', 'text', 'To', { required: true, placeholder: 'ops@company.com' }),
      field('cc', 'text', 'Cc'),
      field('subject', 'text', 'Subject', {
        required: true,
        placeholder: '{{entity.name}} notification',
      }),
      field('html', 'multiline', 'Body (HTML)', { placeholder: '<p>Hello, {{user.name}}</p>' }),
      field('text', 'multiline', 'Body (plain text)'),
    ],
  },
  {
    id: 'post_slack',
    label: 'Post to Slack',
    group: 'Communication',
    backendType: 'bot-send-message-slack',
    fields: [
      field('channelId', 'text', 'Channel', {
        required: true,
        placeholder: '#general or C0XXXXXXX',
      }),
      field('text', 'multiline', 'Message', {
        required: true,
        placeholder: '{{entity.name}} updated — {{entity.status}}',
      }),
    ],
  },
  {
    id: 'create_record',
    label: 'Create record',
    group: 'Data',
    backendType: 'erp-create-entity',
    fields: [ENTITY_TYPE, NEW_RECORD_DATA],
  },
  {
    id: 'update_record',
    label: 'Update record',
    group: 'Data',
    backendType: 'erp-update-entity',
    fields: [ENTITY_TYPE, RECORD_ID, FIELDS_TO_UPDATE],
  },
  {
    id: 'delete_record',
    label: 'Delete record',
    group: 'Data',
    backendType: 'erp-delete-entity',
    fields: [ENTITY_TYPE, RECORD_ID],
  },
  {
    id: 'find_record',
    label: 'Find records',
    group: 'Data',
    backendType: 'erp-find-entity',
    fields: [
      ENTITY_TYPE,
      field('entityId', 'text', 'Record ID (for one record)', { placeholder: '{{entity.id}}' }),
      field('filters', 'json', 'Filters', { object: true, placeholder: '{"status":"active"}' }),
      field('limit', 'number', 'Limit'),
    ],
  },
  {
    id: 'business_rule',
    label: 'Run business rule',
    group: 'Rules',
    backendType: 'business-rule',
    fields: [
      field('ruleKey', 'rule', 'Business rule', { required: true }),
      field('input', 'json', 'Facts to decide on', {
        object: true,
        placeholder: 'Empty: the record that started the run',
      }),
    ],
  },
  {
    id: 'decision_table',
    label: 'Evaluate decision table',
    group: 'Rules',
    backendType: 'decision-table',
    fields: [
      field('tableId', 'decisionTable', 'Decision table', { required: true }),
      field('input', 'json', 'Input object', {
        required: true,
        object: true,
        default: {},
        placeholder: 'Empty object {}: uses the record that started the run',
      }),
    ],
  },
  {
    id: 'edge_function',
    label: 'Call edge function',
    group: 'Rules',
    backendType: 'edge-function',
    fields: [
      field('functionName', 'edgeFunction', 'Edge function', { required: true }),
      field('payload', 'json', 'Input payload', {
        object: true,
        placeholder: 'Empty: the record that started the run',
      }),
    ],
  },
  {
    id: 'request_approval',
    label: 'Request approval',
    group: 'Tasks',
    backendType: 'workflow-request-approval',
    ports: [
      { id: 'approved', label: 'Approved' },
      { id: 'rejected', label: 'Rejected' },
    ],
    fields: [
      field('title', 'text', 'What to approve', {
        required: true,
        placeholder: 'Approve {{entity.name}}',
      }),
      field('message', 'multiline', 'Details for the approver'),
      field('approverType', 'select', 'Approver', {
        default: 'role',
        options: options(['role', 'Anyone with a role'], ['user', 'One person']),
      }),
      field('approverRole', 'text', 'Role', {
        appliesWhen: { field: 'approverType', values: ['role'] },
      }),
      field('approverUserId', 'text', 'Person (user ID)', {
        appliesWhen: { field: 'approverType', values: ['user'] },
      }),
      field('escalateAfterHours', 'number', 'Escalate after (hours)'),
    ],
  },
  {
    id: 'create_task',
    label: 'Create task',
    group: 'Tasks',
    backendType: 'erp-create-task',
    fields: [
      field('title', 'text', 'Title', { required: true, placeholder: 'Review {{entity.name}}' }),
      field('description', 'multiline', 'Description', { placeholder: 'Auto-created by workflow' }),
      field('assignedTo', 'text', 'Assign to (user ID)'),
      field('priority', 'select', 'Priority', {
        default: 'normal',
        options: options(
          ['low', 'Low'],
          ['normal', 'Normal'],
          ['high', 'High'],
          ['urgent', 'Urgent'],
        ),
      }),
    ],
  },
  {
    id: 'assign_task',
    label: 'Assign task',
    group: 'Tasks',
    backendType: 'erp-update-entity',
    fixedInputs: { entityType: 'Task' },
    fields: [TASK_ID, { ...FIELDS_TO_UPDATE, default: { assigned_to: '{{user.id}}' } }],
  },
  {
    id: 'complete_task',
    label: 'Mark task complete',
    group: 'Tasks',
    backendType: 'erp-record-action',
    fixedInputs: { entityType: 'Task', action: 'complete' },
    fields: [TASK_ID],
  },
  {
    id: 'record_action',
    label: 'Run module action',
    group: 'Data',
    backendType: 'erp-record-action',
    fields: [
      ENTITY_TYPE,
      field('action', 'lifecycleAction', 'Action', { required: true }),
      RECORD_ID,
      field('reason', 'text', 'Reason', {
        placeholder: 'Required for rejections and some lifecycle actions',
      }),
    ],
  },
  {
    id: 'create_invoice',
    label: 'Create invoice',
    group: 'Finance',
    backendType: 'erp-create-entity',
    fixedInputs: { entityType: 'Invoice' },
    fields: [NEW_RECORD_DATA],
  },
  {
    id: 'record_payment',
    label: 'Record payment',
    group: 'Finance',
    backendType: 'erp-create-entity',
    fixedInputs: { entityType: 'Payment' },
    fields: [NEW_RECORD_DATA],
  },
  {
    id: 'generate_report',
    label: 'Generate report',
    group: 'Finance',
    backendType: 'erp-generate-report',
    fields: [
      field('reportType', 'select', 'Report', {
        required: true,
        default: 'sales_summary',
        options: options(
          ['sales_summary', 'Sales summary'],
          ['top_products', 'Top products'],
          ['cashier_performance', 'Cashier performance'],
          ['low_stock', 'Low stock'],
          ['inventory_valuation', 'Inventory valuation'],
          ['customer_activity', 'Customer activity'],
        ),
      }),
      field('dateFrom', 'text', 'From (YYYY-MM-DD)', { placeholder: '2026-01-01' }),
      field('dateTo', 'text', 'To (YYYY-MM-DD)', { placeholder: '{{date}}' }),
      field('language', 'select', 'Language', {
        default: 'en',
        options: options(['en', 'English'], ['ar', 'Arabic']),
      }),
    ],
  },
  {
    id: 'http_request',
    label: 'HTTP request',
    group: 'Integration',
    backendType: 'fetch',
    fields: [
      field('url', 'text', 'URL', {
        required: true,
        placeholder: 'https://api.example.com/orders/{{entity.id}}',
      }),
      field('method', 'select', 'Method', {
        default: 'POST',
        options: ['GET', 'POST', 'PUT', 'PATCH', 'DELETE'].map((m) => ({ value: m, label: m })),
      }),
      field('headers', 'json', 'Headers', {
        object: true,
        placeholder: '{"Authorization":"Bearer <token>"}',
      }),
      field('body', 'json', 'Body', { inputType: 'any', placeholder: '{"key":"{{entity.id}}"}' }),
      field('timeout', 'number', 'Timeout (ms)'),
    ],
  },
  // The AI steps ask the platform's language model (linear-erp
  // `workflow/nodes/ai`) and count against the workspace's AI budget. Their
  // outputs are checked by the server: a category is one of those listed here,
  // and extracted data holds exactly the fields named here.
  {
    id: 'ai_write',
    label: 'Write text with AI',
    group: 'AI',
    backendType: 'ai-write-text',
    fields: [
      field('prompt', 'multiline', 'What to write', {
        required: true,
        placeholder:
          'A payment reminder to {{entity.customer_name}} for invoice {{entity.invoice_number}}, {{entity.balance_due}} due on {{entity.due_at}}',
      }),
      field('instructions', 'multiline', 'How to write it', {
        placeholder: 'Polite, three sentences, in the customer’s language',
      }),
      field('maxTokens', 'number', 'Longest reply (tokens)'),
    ],
  },
  {
    id: 'ai_classify',
    label: 'Classify text with AI',
    group: 'AI',
    backendType: 'ai-classify-text',
    fields: [
      field('text', 'multiline', 'Text to classify', {
        required: true,
        placeholder: '{{entity.description}}',
      }),
      field('categories', 'multiline', 'Categories (one per line)', {
        required: true,
        placeholder: 'Billing\nDelivery\nReturns',
      }),
      field('instructions', 'multiline', 'What the categories mean'),
    ],
  },
  {
    id: 'ai_extract',
    label: 'Extract fields with AI',
    group: 'AI',
    backendType: 'ai-extract-fields',
    fields: [
      field('text', 'multiline', 'Text to read', {
        required: true,
        placeholder: '{{entity.notes}}',
      }),
      field('fields', 'multiline', 'Fields to find (one per line)', {
        required: true,
        placeholder: 'order number: the sales order it refers to\nquantity\ndelivery date',
      }),
      field('instructions', 'multiline', 'Notes for the reader', {
        placeholder: 'Dates as YYYY-MM-DD',
      }),
    ],
  },
];

export const ACTION_GROUPS: readonly ActionGroup[] = [
  ...new Set(WORKFLOW_ACTIONS.map((a) => a.group)),
];

export const DEFAULT_ACTION_ID = 'notify';

const BY_ID = new Map(WORKFLOW_ACTIONS.map((action) => [action.id, action]));

export function getAction(id: unknown): ActionDefinition | undefined {
  return typeof id === 'string' ? BY_ID.get(id.trim()) : undefined;
}

export function hasTemplate(value: unknown): value is string {
  return typeof value === 'string' && /\{\{[\s\S]*\}\}/.test(value);
}

export function isUnset(value: unknown): boolean {
  return value === undefined || value === null || (typeof value === 'string' && !value.trim());
}

/** Whether the executor reads `f` with these settings (a templated switch field keeps it). */
export function fieldApplies(f: ActionField, params: Readonly<Record<string, unknown>>): boolean {
  const rule = f.appliesWhen;
  if (!rule) return true;
  const value = params[rule.field];
  return hasTemplate(value) || (typeof value === 'string' && rule.values.includes(value));
}

export function defaultActionParams(action: ActionDefinition): Record<string, unknown> {
  const params: Record<string, unknown> = {};
  for (const f of action.fields)
    if (f.default !== undefined) params[f.name] = structuredClone(f.default);
  return params;
}

/** Settings after switching to `next`: values the new action has a field for carry over. */
export function paramsAfterSwitch(
  next: ActionDefinition,
  previous: Readonly<Record<string, unknown>>,
): Record<string, unknown> {
  const params = defaultActionParams(next);
  for (const f of next.fields) {
    const value = previous[f.name];
    if (isUnset(value)) continue;
    if (f.options && !hasTemplate(value) && !f.options.some((o) => o.value === value)) continue;
    params[f.name] = value;
  }
  return params;
}
