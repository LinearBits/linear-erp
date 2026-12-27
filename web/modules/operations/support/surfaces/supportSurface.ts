import { defineEntitySurface, type ErpEntitySurface, type ErpFormPreset } from '@erp/kit/entity';
import { SUPPORT_CHANNEL_OPTIONS } from '@erp/kit/formDefaults';
import { callForRecord } from '@erp/components/entityActions';

const OPEN = ['open', 'pending'];

const CATEGORY_SUGGESTIONS = [
  { value: 'billing', label: 'Billing' },
  { value: 'delivery', label: 'Delivery' },
  { value: 'outage', label: 'Outage' },
  { value: 'general', label: 'General' },
];

const SUPPORT_PRESETS: readonly ErpFormPreset[] = [
  {
    id: 'urgent-blocker',
    label: 'Urgent Blocker',
    description: 'High-severity outage or service blocker escalated immediately.',
    values: {
      priority: 'urgent',
      channel: 'phone',
      category: 'outage',
      subject: 'Urgent issue blocking service',
    },
  },
  {
    id: 'order-delivery',
    label: 'Order / Delivery Issue',
    description: 'Missing, delayed, or damaged order requiring fulfillment follow-up.',
    values: {
      priority: 'high',
      channel: 'email',
      category: 'delivery',
      subject: 'Order or delivery issue',
    },
  },
  {
    id: 'billing-refund',
    label: 'Billing / Refund',
    description: 'Invoice discrepancy, payment check, or refund request.',
    values: {
      priority: 'normal',
      channel: 'email',
      category: 'billing',
      subject: 'Billing or refund inquiry',
    },
  },
  {
    id: 'walk-in-inquiry',
    label: 'Walk-in Inquiry',
    description: 'In-person question or request logged at the counter.',
    values: {
      priority: 'low',
      channel: 'walk_in',
      category: 'general',
      subject: 'Walk-in customer inquiry',
    },
  },
];

/**
 * A help-desk ticket and a support case share one shape and one lifecycle
 * (escalate, resolve, close); status and resolved_at move only through those
 * functions, and the server numbers each record on create (TKT-000042,
 * CASE-000042), so the form leaves all three out.
 */
export function supportSurface(spec: {
  readonly id: string;
  readonly entity: 'Ticket' | 'SupportCase';
  readonly title: string;
  readonly noun: string;
  readonly description: string;
  readonly resource: string;
  readonly backendModule: 'tickets' | 'support';
  readonly numberField: 'ticket_number' | 'case_number';
  readonly fns: { readonly escalate: string; readonly resolve: string; readonly close: string };
  /** A page of this module that shows one record in full, opened with `?id=`. */
  readonly recordPage?: string | undefined;
}): ErpEntitySurface {
  return defineEntitySurface({
    id: spec.id,
    entity: spec.entity,
    title: spec.title,
    noun: spec.noun,
    description: spec.description,
    resource: spec.resource,
    titleField: 'subject',
    defaultSort: '-created_at',
    searchFields: [spec.numberField, 'subject'],
    statusTabs: ['open', 'pending', 'resolved', 'closed'],
    backendModules: [spec.backendModule],
    ...(spec.recordPage ? { recordPage: spec.recordPage } : {}),
    allowCreate: true,
    allowEdit: true,
    presets: SUPPORT_PRESETS,
    fields: [
      { key: spec.numberField, label: 'Number', type: 'text', column: true, readOnly: true },
      { key: 'subject', label: 'Subject', type: 'text', required: true, column: true },
      { key: 'customer_id', label: 'Customer', type: 'ref', refEntity: 'Customer', column: true },
      ...(spec.entity === 'Ticket'
        ? [
            {
              key: 'contact_email',
              label: 'Contact email',
              type: 'email',
              column: false,
              placeholder: 'mona@example.com',
              hint: 'Replies go here. Left empty, they go to the customer’s own email address.',
            } as const,
          ]
        : []),
      {
        key: 'priority',
        label: 'Priority',
        type: 'enum',
        column: true,
        defaultValue: 'normal',
        options: [
          { value: 'low', label: 'Low', tone: 'neutral' },
          { value: 'normal', label: 'Normal', tone: 'neutral' },
          { value: 'high', label: 'High', tone: 'warn' },
          { value: 'urgent', label: 'Urgent', tone: 'bad' },
        ],
      },
      {
        key: 'category',
        label: 'Category',
        type: 'text',
        column: false,
        suggestions: CATEGORY_SUGGESTIONS,
        placeholder: 'Billing, delivery, outage…',
        hint: 'What it is about. Your support rule can set other times for each category.',
      },
      { key: 'assigned_to_id', label: 'Assigned to', type: 'ref', refEntity: 'User', column: true },
      {
        key: 'status',
        label: 'Status',
        type: 'enum',
        column: true,
        readOnly: true,
        options: [
          { value: 'open', label: 'Open', tone: 'warn' },
          { value: 'pending', label: 'Escalated', tone: 'accent' },
          { value: 'resolved', label: 'Resolved', tone: 'good' },
          { value: 'closed', label: 'Closed', tone: 'neutral' },
        ],
      },
      {
        key: 'channel',
        label: 'Came in by',
        type: 'text',
        column: false,
        defaultValue: 'email',
        suggestions: SUPPORT_CHANNEL_OPTIONS,
        placeholder: 'Phone, email, walk-in…',
      },
      { key: 'opened_at', label: 'Opened', type: 'datetime', column: false },
      { key: 'description', label: 'Details', type: 'longtext', column: false },
      { key: 'resolution', label: 'Resolution', type: 'longtext', column: false, readOnly: true },
      { key: 'resolved_at', label: 'Resolved at', type: 'datetime', column: false, readOnly: true },
    ],
    actions: [
      {
        id: 'escalate',
        label: 'Escalate',
        from: OPEN,
        run: callForRecord(spec.fns.escalate),
        done: 'Escalated',
      },
      {
        id: 'resolve',
        label: 'Resolve',
        from: OPEN,
        reason: { label: 'How was it resolved?', required: true },
        run: callForRecord(spec.fns.resolve, { reasonKey: 'resolution' }),
        done: 'Resolved',
      },
      {
        id: 'close',
        label: 'Close',
        from: [...OPEN, 'resolved'],
        reason: { label: 'Closing note (optional)' },
        run: callForRecord(spec.fns.close, { reasonKey: 'resolution' }),
        done: 'Closed',
      },
    ],
  });
}
