import {
  Bell,
  CircleCheck,
  Code,
  Database,
  Flag,
  GitFork,
  Globe,
  Hourglass,
  ListChecks,
  Mail,
  MessageSquare,
  Receipt,
  Scale,
  Split,
  SquareFunction,
  StickyNote,
  Table2,
  Zap,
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
  trigger: { icon: Zap, ...ACCENT },
  condition: { icon: Split, ...WARN },
  branch: { icon: GitFork, ...WARN },
  action: { icon: Bell, ...GOOD },
  output: { icon: Flag, ...QUIET },
  delay: { icon: Hourglass, ...QUIET },
  script: { icon: Code, ...QUIET },
  logic: { icon: SquareFunction, ...QUIET },
  note: { icon: StickyNote, ...WARN },
};

const ACTION_ICONS: Readonly<Record<string, LucideIcon>> = {
  notify: Bell,
  send_email: Mail,
  post_slack: MessageSquare,
  create_record: Database,
  update_record: Database,
  delete_record: Database,
  find_record: Database,
  business_rule: Scale,
  decision_table: Table2,
  edge_function: Code,
  record_action: CircleCheck,
  request_approval: CircleCheck,
  create_task: ListChecks,
  assign_task: ListChecks,
  complete_task: ListChecks,
  create_invoice: Receipt,
  record_payment: Receipt,
  generate_report: Receipt,
  http_request: Globe,
};

export function actionIcon(actionId: string | undefined): LucideIcon {
  return (actionId && ACTION_ICONS[actionId]) || Bell;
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
