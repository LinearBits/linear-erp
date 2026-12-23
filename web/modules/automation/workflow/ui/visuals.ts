import {
  BellIcon,
  CircleCheckIcon,
  CodeIcon,
  DatabaseIcon,
  FlagIcon,
  GitForkIcon,
  GlobeIcon,
  HourglassIcon,
  ListChecksIcon,
  MailIcon,
  MessageSquareIcon,
  ReceiptIcon,
  ScaleIcon,
  SplitIcon,
  SquareFunctionIcon,
  StickyNoteIcon,
  Table2Icon,
  ZapIcon,
  type LucideIcon,
} from 'lucide-react';
import { getAction, isUnset } from '../lib/actions';
import { KIND_TITLES } from '../lib/graph';
import {
  CUSTOM_CRON_EVENT,
  DEFAULT_BRANCH_SELECTOR,
  delayMilliseconds,
  parseDelayNumber,
  RECORD_TYPE_EVENTS,
  STATUS_CHANGE_EVENT,
  TRIGGER_EVENTS,
} from '../lib/stepKinds';
import type { DelayUnit, WorkflowNodeData, WorkflowNodeKind, WorkflowPort } from '../lib/types';

/** How a step kind reads on the canvas and in the palette: icon, tile tint, and the node's top rail. */
export interface KindVisual {
  readonly icon: LucideIcon;
  readonly tile: string;
  readonly rail: string;
}

const ACCENT = { tile: 'bg-accentbg text-accent', rail: '[--panel-accent:var(--accent)]' };
const WARN = { tile: 'bg-warnbg text-warn', rail: '[--panel-accent:var(--warn)]' };
const GOOD = { tile: 'bg-goodbg text-good', rail: '[--panel-accent:var(--good)]' };
const QUIET = { tile: 'bg-panel2 text-ink2', rail: '[--panel-accent:var(--edge)]' };

export const KIND_VISUALS: Readonly<Record<WorkflowNodeKind, KindVisual>> = {
  trigger: { icon: ZapIcon, ...ACCENT },
  condition: { icon: SplitIcon, ...WARN },
  branch: { icon: GitForkIcon, ...WARN },
  action: { icon: BellIcon, ...GOOD },
  output: { icon: FlagIcon, ...QUIET },
  delay: { icon: HourglassIcon, ...QUIET },
  script: { icon: CodeIcon, ...QUIET },
  logic: { icon: SquareFunctionIcon, ...QUIET },
  note: { icon: StickyNoteIcon, ...WARN },
};

const ACTION_ICONS: Readonly<Record<string, LucideIcon>> = {
  notify: BellIcon,
  send_email: MailIcon,
  post_slack: MessageSquareIcon,
  create_record: DatabaseIcon,
  update_record: DatabaseIcon,
  delete_record: DatabaseIcon,
  find_record: DatabaseIcon,
  business_rule: ScaleIcon,
  decision_table: Table2Icon,
  edge_function: CodeIcon,
  record_action: CircleCheckIcon,
  request_approval: CircleCheckIcon,
  create_task: ListChecksIcon,
  assign_task: ListChecksIcon,
  complete_task: ListChecksIcon,
  create_invoice: ReceiptIcon,
  record_payment: ReceiptIcon,
  generate_report: ReceiptIcon,
  http_request: GlobeIcon,
};

export function actionIcon(actionId: string | undefined): LucideIcon {
  return (actionId && ACTION_ICONS[actionId]) || BellIcon;
}

export function stepIcon(kind: WorkflowNodeKind, data: WorkflowNodeData): LucideIcon {
  return kind === 'action' ? actionIcon(data.actionType) : KIND_VISUALS[kind].icon;
}

/** The step's kind as it reads under its name: the action's label for an action. */
export function stepKindLabel(kind: WorkflowNodeKind, data: WorkflowNodeData): string {
  if (kind === 'action') return getAction(data.actionType)?.label ?? 'Action';
  if (kind === 'logic') return data.backendType ?? 'Logic step';
  return KIND_TITLES[kind];
}

export const DELAY_UNIT_LABELS: Readonly<Record<DelayUnit, string>> = {
  ms: 'milliseconds',
  s: 'seconds',
  m: 'minutes',
  h: 'hours',
  d: 'days',
};

export const PORT_TEXT: Readonly<Record<WorkflowPort['tone'], string>> = {
  good: 'text-good',
  bad: 'text-bad',
  accent: 'text-accent',
  neutral: 'text-ink3',
};

/** Wire colour of an edge leaving a port of this tone; undefined keeps the canvas default. */
export const PORT_STROKE: Readonly<Record<WorkflowPort['tone'], string | undefined>> = {
  good: 'var(--good)',
  bad: 'var(--bad)',
  accent: 'var(--accent)',
  neutral: undefined,
};

/** One line under a step's name saying what it is set to do. */
export function stepSummary(kind: WorkflowNodeKind, data: WorkflowNodeData): string {
  switch (kind) {
    case 'trigger': {
      const event = data.event?.trim() ?? '';
      if (event === CUSTOM_CRON_EVENT)
        return data.cron?.trim() ? `On schedule ${data.cron.trim()}` : 'Add a cron schedule';
      const label =
        TRIGGER_EVENTS.find((e) => e.value === event)?.label ?? (event || 'Choose how it starts');
      const scope =
        RECORD_TYPE_EVENTS.has(event) && data.entityType?.trim()
          ? ` · ${data.entityType.trim()}`
          : '';
      const status =
        event === STATUS_CHANGE_EVENT && data.toStatus?.trim() ? ` → ${data.toStatus.trim()}` : '';
      return `${label}${scope}${status}`;
    }
    case 'condition':
      return data.expression?.trim() || 'Add a condition';
    case 'branch':
      return `Switch on ${data.selector?.trim() || DEFAULT_BRANCH_SELECTOR}`;
    case 'action': {
      const action = getAction(data.actionType);
      if (!action) return 'Choose an action';
      const first = action.fields.find(
        (f) => f.kind !== 'json' && f.kind !== 'select' && !isUnset(data.params?.[f.name]),
      );
      return first ? `${first.label}: ${String(data.params?.[first.name])}` : 'Not set up yet';
    }
    case 'delay': {
      const amount = parseDelayNumber(data.delayAmount ?? '');
      return amount !== null && delayMilliseconds(data) !== null
        ? `Wait ${amount} ${DELAY_UNIT_LABELS[data.delayUnit ?? 's']}`
        : 'Set how long to wait';
    }
    case 'script': {
      const firstLine = data.scriptCode?.trim().split('\n')[0] ?? '';
      return (
        firstLine || (data.scriptLanguage === 'expression' ? 'Empty expression' : 'Empty script')
      );
    }
    case 'output':
      return data.result?.trim() ? `Returns ${data.result.trim()}` : 'Ends the run';
    case 'logic':
      return 'Edited in the linear-erp logic editor';
    case 'note':
      return data.text ?? '';
  }
}
