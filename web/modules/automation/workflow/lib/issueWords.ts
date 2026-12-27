import { ruleName } from '@erp/components/automationWords';
import { pluralNoun } from '@erp/kit/actionRules';
import { entityNoun } from '@erp/kit/entity';
import { countOf } from '@erp/kit/format';
import { unfinishedSettings } from './actionFields';
import type { AutomationCatalog } from './automationCatalog';
import { BUILT_IN_ROLES, roleCode } from './ruleRoles';
import { settingLabel } from './settingLabels';
import type { WorkflowNode } from './types';
import { finiteNumber, record, text } from './value';
import { errorMessage, rejectedIssues, type WorkflowIssue } from './workflowApi';

/**
 * What the server's checks found, in the words of the designer: the setting by
 * its label, rules, tables and apps by name. The checks answer with stable
 * codes; the refusals of a publish share one code and are told apart by their
 * text, and a text nobody expected is shown as it came.
 */
export interface IssueNames {
  readonly catalog: Pick<AutomationCatalog, 'rules' | 'decisionTables'> | undefined;
  readonly appTitle: (module: string) => string;
}

const MISSING = 'missing_required_input';

/** The rule, table or function a step asks, by name. */
function chosen(issue: WorkflowIssue, step: WorkflowNode | undefined, names: IssueNames): string {
  const field = issue.field ?? '';
  const value = text(step?.data.params?.[field]) || text(record(issue.params)[field]);
  const title = {
    ruleKey: () => names.catalog?.rules.find(({ key }) => key === value)?.title ?? ruleName(value),
    tableId: () => names.catalog?.decisionTables.find(({ id }) => id === value)?.name,
  }[field];
  return (value && (title ? title() : value)) || settingLabel(step?.data.actionType, field);
}

const notPublished = (name: string) =>
  `“${name}” is not published yet, so only a test run can use it. Publish it under Business rules, or choose another one.`;

/** Why the server would not publish what a step asks for or works on. */
function refusal(issue: WorkflowIssue, step: WorkflowNode | undefined, names: IssueNames): string {
  const { field = '', message } = issue;
  const app = /^module "([^"]+)" is disabled/.exec(message)?.[1];
  if (app)
    return `The app “${names.appTitle(app)}” is turned off, so this step cannot run. Turn the app on, or choose something else.`;
  if (message.startsWith('Edge Functions module is disabled'))
    return 'Edge functions are turned off, so this step cannot run. Turn them on, or choose something else.';
  if (message.startsWith('edge function'))
    return `The edge function “${chosen(issue, step, names)}” is turned off or not there any more. Turn it on, or choose another one.`;
  if (field === 'scheduleExpression' || field === 'timezone')
    return `“${settingLabel(step?.data.actionType, field)}” cannot be read: ${message.replace(/^invalid schedule "[^"]*": /, '')}`;
  if (message.includes('must be published')) return notPublished(chosen(issue, step, names));
  if (message.includes('is switched off'))
    return `The rule “${chosen(issue, step, names)}” is turned off for your company. Turn it on under Business rules, or choose another one.`;
  if (message.includes('process rule'))
    return `“${chosen(issue, step, names)}” decides in several steps of its own, so a workflow cannot ask it. Choose another rule.`;
  if (/does not exist|is not a known|is not available|is not supported/.test(message))
    return `What was chosen for “${settingLabel(step?.data.actionType, field)}” is not there any more. Choose again.`;
  if (message.startsWith('could not verify'))
    return 'The ERP could not check everything this workflow uses. Try again in a moment.';
  return message;
}

function longestWait(ms: number | null): string {
  if (!ms) return '';
  const minutes = Math.floor(ms / 60_000);
  const hours = minutes / 60;
  const longest =
    hours % 24 === 0
      ? countOf(hours / 24, 'day')
      : Number.isInteger(hours)
        ? countOf(hours, 'hour')
        : countOf(minutes, 'minute');
  return ` The longest is ${longest}.`;
}

/** A text the server could not read: the piece of it, and the reason without what a parser expected there. */
function unreadable(label: string, reason: string): string {
  const [, piece, problem] = /^expression (\{\{[\s\S]*?\}\}): ([\s\S]*)$/.exec(reason) ?? [];
  const why = (problem ?? reason)
    .replace(/^Syntax error: /, '')
    .replace(/ expecting \{[\s\S]*$/, '');
  const said = why.includes('<EOF>') ? 'something is missing at its end' : why;
  return piece
    ? `“${label}” holds ${piece}, which cannot be read: ${said}.`
    : `“${label}” cannot be read: ${said}.`;
}

type Say = (issue: WorkflowIssue, step: WorkflowNode | undefined, names: IssueNames) => string;

const BY_CODE: Readonly<Record<string, Say>> = {
  [MISSING]: ({ field = '' }, step) =>
    `“${settingLabel(step?.data.actionType, field)}” is still empty. The step needs it.`,
  invalid_expression: ({ field = '', message, params }, step) => {
    const label = settingLabel(step?.data.actionType, field);
    const reason = message.replace(/^input "[^"]*": /, '');
    return reason.endsWith('which this workflow does not have')
      ? `“${label}” uses a value of a step that is not there any more: ${text(record(params)['expression'])}`
      : unreadable(label, reason);
  },
  unknown_trigger_event: () =>
    'Nothing in the ERP sends this event, so the workflow would never start. Choose another start.',
  unknown_record_type: ({ params }) =>
    `There is no kind of record called “${text(record(params)['entityType'])}”, so nothing would start the workflow. Choose another one.`,
  unknown_node_type: () =>
    'The ERP does not know this step. Put an action in its place, or delete it.',
  node_not_connected: () =>
    'Nothing leads to this step. It runs each time, without the record that started the workflow.',
  missing_trigger: () => 'The workflow has no start. It only runs when somebody starts it.',
  cycle: () => 'The steps go round in a circle. A step cannot lead back to itself.',
  edge_source_missing: () => 'A connection comes from a step that is not there any more.',
  edge_target_missing: () => 'A connection leads to a step that is not there any more.',
  unknown_source_port: () =>
    'The connection to the next step leaves from an exit that this step does not have. Connect them again.',
  incompatible_ports: () =>
    'Two connected steps do not fit together: the second cannot take what the first one gives.',
  fan_in_conflict: ({ field = '' }, step) =>
    `Two steps bring a value for “${settingLabel(step?.data.actionType, field)}” each time, and only one can. Remove one of the connections.`,
  delay_too_long: ({ params }) =>
    `The wait is too long.${longestWait(finiteNumber(record(params)['maxMs']))}`,
  node_limit_exceeded: ({ params }) => {
    const limit = finiteNumber(record(params)['limit']);
    return `The workflow has too many steps.${limit === null ? '' : ` ${limit} is the most it can have.`}`;
  },
  duplicate_node_id: () => 'This step is there twice. Delete it and add it again.',
  invalid_decision_table_ref: () => 'Choose one of your own decision tables.',
  decision_table_unpublished: (issue, step, names) => notPublished(chosen(issue, step, names)),
  role_without_members: ({ params }) => {
    const role = roleCode(text(record(params)['role']));
    const known = BUILT_IN_ROLES.find(({ value }) => value === role);
    return `Nobody in your company has ${known ? `the role ${known.label}` : 'this role'}, so the step would fail. Give somebody the role, or choose another role or one person.`;
  },
  trigger_owner_cannot_view: ({ params }) =>
    `It will not start. A run may do what the owner of the workflow may, and the owner may not see ${pluralNoun(entityNoun(text(record(params)['entityType'])))}.`,
  invalid_business_rule: refusal,
  invalid_node_setting: refusal,
};

export const issueWords: Say = (issue, step, names) =>
  (Object.hasOwn(BY_CODE, issue.code ?? '') ? BY_CODE[issue.code ?? ''] : undefined)?.(
    issue,
    step,
    names,
  ) ?? issue.message;

/** Why the server refused a whole version: the first problem its checks name, or what it says. */
export function refusalWords(err: unknown, fallback: string, names: IssueNames): string {
  const [first] = rejectedIssues(err) ?? [];
  return first ? `${fallback} ${issueWords(first, undefined, names)}` : errorMessage(err, fallback);
}

/** What the server found, and the empty settings it does not know of, worded as it words its own. */
export const withMissingSettings = (
  found: readonly WorkflowIssue[],
  nodes: readonly WorkflowNode[],
  catalog: Pick<AutomationCatalog, 'actions'> | undefined,
): readonly WorkflowIssue[] => [
  ...found,
  ...unfinishedSettings(nodes, catalog?.actions)
    .filter(
      ({ nodeId, field }) =>
        !found.some(
          (issue) => issue.code === MISSING && issue.nodeId === nodeId && issue.field === field,
        ),
    )
    .map((missing) => ({ ...missing, severity: 'warning', code: MISSING, message: '' }) as const),
];
