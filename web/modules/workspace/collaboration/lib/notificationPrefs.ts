import { localIsoDay } from '@erp/kit/days';
import { formatDateTime, formatTime } from '@erp/kit/format';

/**
 * Notification preferences (linear-erp `NotificationSettings`), stored on the
 * signed-in user as `notification_preferences`:
 * `{ inApp: { type: bool }, email: { type: bool }, dnd: { enabled, until } }`.
 * The server reads them when it delivers (system `notification_delivery.go`):
 * in the app a type is on until turned off; by email it is off until turned
 * on, except payslips; Do not disturb holds every email back. Late tickets,
 * overdue records and low stock come as one line, and one email, for several.
 */

export type NotificationChannel = 'inApp' | 'email';

export const NOTIFICATION_CHANNELS: readonly {
  readonly id: NotificationChannel;
  readonly label: string;
  readonly description: string;
}[] = [
  { id: 'inApp', label: 'In the app', description: 'The bell and your notification inbox.' },
  { id: 'email', label: 'Email', description: 'Sent to the address on your account.' },
];

export interface NotificationRow {
  readonly id: string;
  readonly label: string;
  readonly description: string;
  /** The notification types one switch covers. */
  readonly typeIds: readonly string[];
}

export interface NotificationCategory {
  readonly id: string;
  readonly label: string;
  readonly rows: readonly NotificationRow[];
}

/** Only the types something sends: a switch for a type nothing sends would do nothing. */
export const NOTIFICATION_CATEGORIES: readonly NotificationCategory[] = [
  {
    id: 'workflows',
    label: 'Workflows and approvals',
    rows: [
      {
        id: 'approval',
        label: 'Approvals',
        description: 'Requests waiting for you, and decisions on yours, such as leave.',
        typeIds: ['approval'],
      },
      {
        id: 'workflow',
        label: 'Workflow messages',
        description: 'Sent by a workflow’s “Send notification” step.',
        typeIds: ['workflow', 'alert', 'info', 'system'],
      },
    ],
  },
  {
    id: 'team',
    label: 'Team',
    rows: [
      {
        id: 'mention',
        label: 'Mentions',
        description: 'When someone mentions you in a comment.',
        typeIds: ['mention'],
      },
      {
        id: 'task_assigned',
        label: 'Task assignments',
        description: 'When a task is assigned to you.',
        typeIds: ['task_assigned'],
      },
      {
        id: 'task_overdue',
        label: 'Overdue tasks',
        description: 'When a task you have passes its due date.',
        typeIds: ['task_overdue'],
      },
    ],
  },
  {
    id: 'support',
    label: 'Support',
    rows: [
      {
        id: 'ticket_assigned',
        label: 'Tickets given to you',
        description: 'When a ticket or a case is assigned to you, or escalated to your role.',
        typeIds: ['ticket_assigned'],
      },
      {
        id: 'late_ticket',
        label: 'Late tickets',
        description:
          'When a ticket or a case you have, or one nobody has, misses its reply or resolution time.',
        typeIds: ['late_ticket'],
      },
    ],
  },
  {
    id: 'business',
    label: 'Money and stock',
    rows: [
      {
        id: 'overdue',
        label: 'Overdue invoices and bills',
        description: 'If you look after invoices: when one passes its due date unpaid.',
        typeIds: ['overdue'],
      },
      {
        id: 'low_stock',
        label: 'Low stock',
        description: 'If you keep stock: when a product falls to its reorder level.',
        typeIds: ['low_stock'],
      },
    ],
  },
  {
    id: 'pay',
    label: 'Pay',
    rows: [
      {
        id: 'payslip',
        label: 'Payslips',
        description: 'When your payslip is ready.',
        typeIds: ['payslip'],
      },
    ],
  },
  {
    id: 'sales',
    label: 'Quotations and invoices',
    rows: [
      {
        id: 'quotation_answer',
        label: 'A customer answered a quotation online',
        description: 'When a customer accepts or declines a quotation through a link you sent.',
        typeIds: ['quotation_answer'],
      },
      {
        id: 'invoice_email',
        label: 'Invoices that were not emailed',
        description:
          'When an invoice of a subscription or recurring invoice you set up could not be sent to its customer.',
        typeIds: ['invoice_email'],
      },
      {
        id: 'recurring_invoice',
        label: 'Recurring invoices that were not made',
        description:
          'When an invoice you set to repeat is due and could not be made, with the reason.',
        typeIds: ['recurring_invoice'],
      },
    ],
  },
  {
    id: 'staff',
    label: 'Staff documents',
    rows: [
      {
        id: 'staff_dates',
        label: 'Dates that come up',
        description:
          'Before a permit, contract, probation period or training certificate runs out: yours, and your staff’s if you check their documents.',
        typeIds: ['staff_dates'],
      },
    ],
  },
];

/** Types that email unless turned off (system `emailByDefault`). */
const EMAIL_BY_DEFAULT = new Set(['payslip']);

/** How long Do not disturb holds emails back. */
export const DND_HOURS = 8;

export interface DndPrefs {
  readonly enabled?: boolean | undefined;
  readonly until?: string | null | undefined;
  readonly [key: string]: unknown;
}

export type NotificationPrefs = Readonly<Record<string, unknown>> & {
  readonly dnd?: DndPrefs | undefined;
};

/** The stored object, or `{}` when it is missing or not an object. */
export function readPrefs(raw: unknown): NotificationPrefs {
  if (typeof raw === 'string') {
    try {
      return readPrefs(JSON.parse(raw));
    } catch {
      return {};
    }
  }
  return raw && typeof raw === 'object' && !Array.isArray(raw) ? (raw as NotificationPrefs) : {};
}

function channelDefault(channel: NotificationChannel, typeId: string | undefined): boolean {
  return channel === 'inApp' || (typeId !== undefined && EMAIL_BY_DEFAULT.has(typeId));
}

function channelMap(
  prefs: NotificationPrefs,
  channel: NotificationChannel,
): Record<string, boolean> {
  const value = prefs[channel];
  return value && typeof value === 'object' && !Array.isArray(value)
    ? (value as Record<string, boolean>)
    : {};
}

export function isRowOn(
  prefs: NotificationPrefs,
  channel: NotificationChannel,
  row: NotificationRow,
): boolean {
  const typeId = row.typeIds[0];
  const stored = typeId ? channelMap(prefs, channel)[typeId] : undefined;
  return typeof stored === 'boolean' ? stored : channelDefault(channel, typeId);
}

/** Every type of every row in `rows` set to `value` on `channel`; other keys kept. */
export function withRows(
  prefs: NotificationPrefs,
  channel: NotificationChannel,
  rows: readonly NotificationRow[],
  value: boolean,
): NotificationPrefs {
  const next: Record<string, boolean> = { ...channelMap(prefs, channel) };
  for (const row of rows) for (const typeId of row.typeIds) next[typeId] = value;
  return { ...prefs, [channel]: next };
}

/** True while a saved Do not disturb still holds emails back. */
export function dndActive(dnd: DndPrefs | undefined, now: number = Date.now()): boolean {
  if (!dnd?.enabled) return false;
  if (!dnd.until) return true;
  const until = Date.parse(dnd.until);
  return Number.isNaN(until) || until > now;
}

/** When Do not disturb ends: the time alone on the same day ("6:30 PM"), else the date too. */
export function dndUntilLabel(until: string, now: Date = new Date()): string {
  const at = new Date(until);
  if (Number.isNaN(at.getTime())) return '';
  return localIsoDay(at) === localIsoDay(now) ? formatTime(at) : formatDateTime(at);
}

export function withDnd(
  prefs: NotificationPrefs,
  on: boolean,
  now: number = Date.now(),
  hours: number = DND_HOURS,
): NotificationPrefs {
  return {
    ...prefs,
    dnd: {
      ...prefs.dnd,
      enabled: on,
      until: on ? new Date(now + hours * 3_600_000).toISOString() : null,
    },
  };
}
