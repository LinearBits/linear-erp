import { countOf } from '@erp/kit/format';
import { entityNoun } from '@erp/kit/entity';
import { getAction } from './actions';
import {
  CUSTOM_CRON_EVENT,
  ERROR_PORT,
  exitsOf,
  isScheduleEvent,
  triggerEventLabel,
} from './stepKinds';
import { KIND_TITLES } from './graph';
import { fillSettingText, roleInSentence, type SettingValues } from './templateSettings';
import type { TemplateStep, WorkflowTemplate } from './templates';
import { objects, record, text } from './value';

/**
 * What a template does, in plain words and before it is used: its steps in the
 * order they run with the answer that leads to each, what they leave behind,
 * and what has to be in place for them to work.
 */

export interface OutlineLine {
  readonly step: TemplateStep;
  readonly depth: number;
  /** The answer that leads here: "If yes", "If rejected", "If it fails". */
  readonly lead: string;
  readonly title: string;
  readonly detail: string;
}

const PORT_LEADS: Readonly<Record<string, string>> = {
  true: 'If yes',
  false: 'If no',
  approved: 'If approved',
  rejected: 'If rejected',
  default: 'Otherwise',
  [ERROR_PORT]: 'If it fails',
};

const GENERIC_TITLES: ReadonlySet<string> = new Set(Object.values(KIND_TITLES));

const param = (step: TemplateStep, name: string) => text(step.data.params?.[name]).trim();

/** `{{entity.customer_name}}` as `[customer name]`; an expression that does more reads as `[…]`. */
export function readableText(value: string): string {
  return value
    .replace(/\{\{\s*([^}]*?)\s*\}\}/g, (_, path: string) => {
      if (!/^[\w.[\]]+$/.test(path)) return '[…]';
      const words = path
        .replace(/\[\d+\]/g, '')
        .split('.')
        .filter(Boolean);
      return `[${(words.at(-1) ?? '…').replace(/_/g, ' ')}]`;
    })
    .replace(/\s+/g, ' ')
    .trim();
}

const quoted = (value: string) => (value ? `“${readableText(value)}”` : '');

function roleOf(template: WorkflowTemplate, step: TemplateStep, values: SettingValues): string {
  const setting = template.settingTexts.roles[step.id];
  return (setting && values[setting]) || param(step, 'role') || param(step, 'approverRole');
}

/** A record type as people write it: "sales order", "RMA request". */
const nounOf = (entity: string) =>
  entityNoun(entity).replace(/\b(rma|b2b|pos)\b/g, (word) => word.toUpperCase());

const article = (noun: string) => `${/^([aeio]|RMA)/.test(noun) ? 'an' : 'a'} ${noun}`;

function actionDetail(
  template: WorkflowTemplate,
  step: TemplateStep,
  values: SettingValues,
): string {
  const role = roleOf(template, step, values);
  const entity = param(step, 'entityType');
  switch (step.data.actionType) {
    case 'notify': {
      const to = role
        ? `To ${roleInSentence(role, 'many')}`
        : param(step, 'userId')
          ? 'To one person'
          : '';
      return [to, quoted(param(step, 'title'))].filter(Boolean).join(': ');
    }
    case 'send_email':
      return `Email: ${quoted(param(step, 'subject'))}`;
    case 'create_task': {
      const priority = param(step, 'priority');
      const urgency = priority === 'high' || priority === 'urgent' ? ` (${priority} priority)` : '';
      return `Task: ${quoted(param(step, 'title'))}${urgency}`;
    }
    case 'request_approval':
      return role
        ? `Asks ${roleInSentence(role, 'one')}: ${quoted(param(step, 'title'))}`
        : quoted(param(step, 'title'));
    case 'find_record':
      if (!entity) return '';
      return param(step, 'entityId')
        ? `Reads ${article(nounOf(entity))}`
        : `Reads every matching ${nounOf(entity)}`;
    case 'create_record':
      return entity ? `Creates ${article(nounOf(entity))}` : '';
    case 'update_record':
      return entity ? `Changes ${article(nounOf(entity))}` : '';
    case 'delete_record':
      return entity ? `Deletes ${article(nounOf(entity))}` : '';
    case 'generate_report': {
      const report = getAction('generate_report')?.fields[0]?.options?.find(
        (option) => option.value === param(step, 'reportType'),
      );
      return report ? `Report: ${report.label}` : '';
    }
    case 'business_rule':
      return param(step, 'ruleKey') ? `Rule: ${param(step, 'ruleKey')}` : '';
    default:
      return getAction(step.data.actionType)?.label ?? '';
  }
}

function detailOf(template: WorkflowTemplate, step: TemplateStep, values: SettingValues): string {
  if (step.kind === 'action') return actionDetail(template, step, values);
  if (step.kind === 'condition') {
    return GENERIC_TITLES.has(step.title) ? (step.data.expression?.trim() ?? '') : '';
  }
  return '';
}

export function stepTitle(
  template: WorkflowTemplate,
  step: TemplateStep,
  values: SettingValues,
): string {
  const source = template.settingTexts.steps[step.id];
  if (source) return fillSettingText(source, template.settings, values);
  if (step.title && !GENERIC_TITLES.has(step.title)) return step.title;
  return getAction(step.data.actionType)?.label ?? KIND_TITLES[step.kind];
}

/** Named exits send a run one way or another; any other exit just carries on. */
function leadOf(step: TemplateStep, port: string): string {
  const named = exitsOf(step.kind, step.data).ports.find((item) => item.id === port);
  if (!named && port !== ERROR_PORT) return '';
  return PORT_LEADS[port] ?? `If ${named?.label ?? port}`;
}

/** The steps in the order they run. A step two paths lead to is listed where it is reached first. */
export function templateOutline(
  template: WorkflowTemplate,
  values: SettingValues = {},
): OutlineLine[] {
  const byId = new Map(template.steps.map((step) => [step.id, step]));
  const lines: OutlineLine[] = [];
  const seen = new Set<string>();

  const walk = (step: TemplateStep, depth: number, lead: string) => {
    if (seen.has(step.id)) return;
    seen.add(step.id);
    lines.push({
      step,
      depth,
      lead,
      title: stepTitle(template, step, values),
      detail: detailOf(template, step, values),
    });
    const exits = objects<{ target: string; sourceOutput?: string }>(template.stored.edges)
      .filter((edge) => text(record(edge)['source']) === step.id)
      .map((edge) => ({
        target: byId.get(edge.target),
        lead: leadOf(step, edge.sourceOutput ?? ''),
      }));
    // What goes on comes before what branches off, so a path reads to its end.
    const order = [...exits.filter((exit) => exit.lead), ...exits.filter((exit) => !exit.lead)];
    for (const exit of order) {
      if (exit.target) walk(exit.target, exit.lead ? depth + 1 : depth, exit.lead);
    }
  };

  for (const step of template.steps) {
    if (step.kind === 'trigger') walk(step, 0, '');
  }
  for (const step of template.steps) walk(step, 0, '');
  return lines;
}

/** What starts it: the trigger step's own words, or the event it waits for. */
export function startsWith(template: WorkflowTemplate, values: SettingValues = {}): string {
  const trigger = template.steps.find((step) => step.kind === 'trigger');
  if (!trigger) return '';
  const title = stepTitle(template, trigger, values);
  return title && !GENERIC_TITLES.has(title)
    ? title
    : triggerEventLabel(trigger.data.event?.trim() ?? '');
}

const actionsOf = (template: WorkflowTemplate, ...ids: readonly string[]) =>
  template.steps.filter((step) => ids.includes(step.data.actionType ?? ''));

const listed = (items: readonly string[]) => [...new Set(items)].join(', ');

/** What a run can leave behind, and that it changes nothing else. */
export function templateEffects(template: WorkflowTemplate): string[] {
  const effects: string[] = [];
  const count = (label: string, noun: string, ...ids: readonly string[]) => {
    const found = actionsOf(template, ...ids).length;
    if (found > 0) effects.push(`${label} ${countOf(found, noun)}`);
  };
  count('Asks for up to', 'approval', 'request_approval');
  count('Opens up to', 'task', 'create_task');
  count('Sends up to', 'notification', 'notify');
  count('Sends up to', 'email', 'send_email');
  count('Posts up to', 'Slack message', 'post_slack');
  for (const [id, verb] of [
    ['create_record', 'Creates'],
    ['create_invoice', 'Creates'],
    ['record_payment', 'Creates'],
    ['update_record', 'Changes'],
    ['delete_record', 'Deletes'],
    ['record_action', 'Runs an action on'],
  ] as const) {
    const nouns = actionsOf(template, id).map((step) =>
      nounOf(
        param(step, 'entityType') ||
          (id === 'create_invoice' ? 'Invoice' : id === 'record_payment' ? 'Payment' : 'Record'),
      ),
    );
    if (nouns.length > 0) effects.push(`${verb} ${listed(nouns.map(article))}`);
  }
  if (!effects.some((effect) => /^(Creates|Changes|Deletes|Runs)/.test(effect))) {
    effects.push('Changes no other record');
  }
  return effects;
}

/** What has to be in place before the template works. */
export function templateNeeds(template: WorkflowTemplate, values: SettingValues = {}): string[] {
  const needs: string[] = [];
  const roles = (steps: readonly TemplateStep[]) => [
    ...new Set(steps.map((step) => roleOf(template, step, values)).filter(Boolean)),
  ];
  for (const role of roles(actionsOf(template, 'request_approval'))) {
    needs.push(`At least one person who can decide: ${roleInSentence(role, 'one')}`);
  }
  const told = roles(actionsOf(template, 'notify')).map((role) => roleInSentence(role, 'many'));
  if (told.length > 0) needs.push(`People to notify: ${told.join(' and ')}`);
  if (actionsOf(template, 'send_email').length > 0) {
    needs.push('Email sending set up for the company, and the address on the record');
  }
  if (actionsOf(template, 'post_slack').length > 0) needs.push('Slack connected to the workspace');
  for (const step of actionsOf(template, 'business_rule')) {
    if (param(step, 'ruleKey')) needs.push(`The business rule ${param(step, 'ruleKey')}`);
  }
  if (actionsOf(template, 'decision_table').length > 0) {
    needs.push('The decision table it was saved with');
  }
  const functions = actionsOf(template, 'edge_function').map((step) => param(step, 'functionName'));
  for (const name of new Set(functions.filter(Boolean))) needs.push(`The edge function ${name}`);
  if (actionsOf(template, 'http_request').length > 0) {
    needs.push('The web address it calls, reachable from the server');
  }
  if (actionsOf(template, 'ai_write', 'ai_classify', 'ai_extract').length > 0) {
    needs.push('AI turned on. Its steps count against the workspace’s AI budget');
  }
  const event = template.steps.find((step) => step.kind === 'trigger')?.data.event ?? '';
  if (isScheduleEvent(event) || event === CUSTOM_CRON_EVENT) {
    needs.push('The company’s timezone, so it starts at the right hour');
  }
  return needs;
}
