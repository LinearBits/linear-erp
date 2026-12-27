import { ruleName } from '@erp/components/automationWords';
import { humanize } from '@erp/kit/entity';
import {
  fieldApplies,
  getAction,
  hasTemplate,
  isObjectField,
  isUnset,
  type ActionDefinition,
  type ActionField,
} from './actions';
import { spreadGroups } from './fieldGroups';
import { backendGraphToCanvas, KIND_TITLES } from './graph';
import { sourcePortOf } from './graphConnections';
import { fieldText } from './recordFields';
import { roleLabel } from './ruleRoles';
import { isRecord, sameValue } from './stepCodec';
import { branchCaseLabel, ERROR_PORT, exitsOf } from './stepKinds';
import { readStepValue, valueWords } from './stepValues';
import { stepSummary } from './stepWords';
import type { BackendEdge, BackendNode, WorkflowEdge, WorkflowNode } from './types';
import { objects, record, text } from './value';
import { plainText, recordTitle } from './valueChoices';

/** Two versions of a workflow compared as somebody reads them: what each step does and where it leads. */

export interface WorkflowVersion {
  readonly name: string;
  readonly description: string;
  readonly nodes: readonly WorkflowNode[];
  readonly edges: readonly WorkflowEdge[];
}

export interface WorkflowChange {
  readonly kind: 'added' | 'removed' | 'changed';
  /** The step's name, or the workflow itself. */
  readonly step: string;
  /** What of it: "Message", "“Yes” leads to". */
  readonly setting?: string | undefined;
  readonly before?: string | undefined;
  readonly after?: string | undefined;
}

/** A person, a record, a decision table or an edge function a step names by its id. */
export interface NamedByStep {
  readonly entity: string;
  readonly id: string;
}

/** Names by id, as far as this person may know them. */
export type StepNames = ReadonlyMap<string, string>;

/** What a version keeps (`{ name, description, nodes, edges }`), opened; null when it cannot be read. */
export function openVersion(content: unknown): WorkflowVersion | null {
  const raw = record(content);
  try {
    const { nodes, edges } = backendGraphToCanvas({
      nodes: objects<BackendNode>(raw['nodes']),
      edges: objects<BackendEdge>(raw['edges']),
    });
    return nodes.length > 0
      ? { name: text(raw['name']), description: text(raw['description']), nodes, edges }
      : null;
  } catch {
    return null;
  }
}

const actionOf = (node: WorkflowNode): ActionDefinition | undefined =>
  node.type === 'action' ? getAction(node.data.actionType) : undefined;

/** The people and records a version names by id, to be read with their names. */
export function namedBySteps(version: WorkflowVersion | null): NamedByStep[] {
  return (version?.nodes ?? []).flatMap((node) => {
    const action = actionOf(node);
    const params = node.data.params ?? {};
    const entityType = action?.fixedInputs?.['entityType'] ?? text(params['entityType']);
    return (action?.fields ?? []).flatMap(({ name, kind }) => {
      const id = text(params[name]).trim();
      const entity = kind === 'person' ? 'User' : kind === 'record' ? entityType : '';
      return id && entity && !hasTemplate(id) ? [{ entity, id }] : [];
    });
  });
}

interface Setting {
  readonly label: string;
  readonly raw: unknown;
  readonly words: string;
}

const rawText = (value: unknown): string =>
  isUnset(value) ? '' : typeof value === 'string' ? value : JSON.stringify(value);

/** A setting in words, or as it is stored where nothing names it. */
const said = (setting: Setting | undefined): string => setting?.words || rawText(setting?.raw);

function pairWords(field: ActionField, values: Readonly<Record<string, unknown>>): string {
  const nameOf = (name: string) =>
    field.kind === 'object' && !field.groups ? name : fieldText(name);
  return Object.entries(spreadGroups(values, field.groups))
    .map(([name, value]) => {
      const fixed = hasTemplate(value) ? null : readStepValue(value);
      const words = hasTemplate(value)
        ? plainText(value)
        : fixed
          ? valueWords(fixed)
          : rawText(value) || 'empty';
      return `${nameOf(name)}: ${words}`;
    })
    .join('\n');
}

/** What a setting of an action is set to, by the names people know it by. */
function fieldWords(field: ActionField, value: unknown, names: StepNames): string {
  if (isUnset(value)) return '';
  if (isObjectField(field) && isRecord(value)) return pairWords(field, value);
  if (hasTemplate(value)) return plainText(value);
  const stored = rawText(value);
  switch (field.kind) {
    case 'person':
    case 'record':
    case 'decisionTable':
    case 'edgeFunction':
      return names.get(stored.trim()) ?? '';
    case 'role':
      return roleLabel(stored, field.options);
    case 'rule':
      return ruleName(stored.trim());
    case 'entityType':
      return recordTitle(stored.trim());
    case 'lifecycleAction':
      return humanize(stored.trim());
    case 'select':
      return field.options?.find((option) => option.value === stored)?.label ?? stored;
    default:
      return stored;
  }
}

function actionSettings(
  action: ActionDefinition,
  params: Readonly<Record<string, unknown>>,
  names: StepNames,
): Setting[] {
  return action.fields
    .filter((field) => fieldApplies(field, params))
    .map((field) => ({
      label: field.label,
      raw: isUnset(params[field.name]) ? undefined : params[field.name],
      words: fieldWords(field, params[field.name], names),
    }));
}

/** What a step is set to, one line for each thing its editor asks. */
function doingOf(node: WorkflowNode, names: StepNames): Setting[] {
  const { data } = node;
  const summary = stepSummary(node.type ?? 'logic', data);
  switch (node.type) {
    case 'trigger':
      return [
        {
          label: 'Starts',
          raw: [data.event, data.cron, data.cronTimezone, data.entityType, data.toStatus],
          words: summary,
        },
      ];
    case 'condition':
      return [
        { label: 'Asks', raw: data.conditions ?? data.expression, words: summary },
        ...(isUnset(data.expressionInput)
          ? []
          : [
              {
                label: 'Looks at',
                raw: data.expressionInput,
                words: rawText(data.expressionInput),
              },
            ]),
      ];
    case 'branch':
      return [
        { label: 'Decides by', raw: data.selector, words: summary },
        {
          label: 'Cases',
          raw: data.cases,
          words: (data.cases ?? [])
            .map((each, index) => {
              const label = branchCaseLabel(each, index);
              const match = each.match?.trim();
              return match && match !== label ? `${label}: when it is ${match}` : label;
            })
            .join('\n'),
        },
      ];
    case 'action': {
      const action = actionOf(node);
      return action ? actionSettings(action, data.params ?? {}, names) : [];
    }
    case 'delay':
      return [
        {
          label: 'Waits',
          raw: [data.delayAmount, data.delayUnit],
          words: summary.replace(/^Wait /, ''),
        },
      ];
    case 'script':
      return [{ label: 'Code', raw: data.scriptCode, words: data.scriptCode?.trim() ?? '' }];
    case 'output':
      return [{ label: 'Result', raw: data.result, words: plainText(data.result ?? '') }];
    default:
      return (data.backend?.inputs ?? []).map(({ name, value }) => ({
        label: humanize(name),
        raw: value,
        words: typeof value === 'string' ? plainText(value) : rawText(value),
      }));
  }
}

function whenItFails({ data }: WorkflowNode): Setting[] {
  return [
    { label: 'Retries', raw: data.retries ?? 0, words: String(data.retries ?? 0) },
    {
      label: 'If it fails',
      raw: data.onError ?? 'stop',
      words: data.onError === 'errorPath' ? 'The run goes on another way' : 'The run stops',
    },
  ];
}

const titleOf = (node: WorkflowNode): string =>
  node.data.title.trim() || KIND_TITLES[node.type ?? 'logic'];

/** Where each exit of a step leads. */
function exitSettings(node: WorkflowNode, { nodes, edges }: WorkflowVersion): Setting[] {
  const exits = exitsOf(node.type ?? 'logic', node.data);
  const leads = (port: string | null, label: string): Setting => {
    const targets = edges
      .filter((edge) => edge.source === node.id && sourcePortOf(edge) === port)
      .map((edge) => edge.target)
      .sort();
    return {
      label,
      raw: targets,
      words:
        nodes
          .filter(({ id }) => targets.includes(id))
          .map(titleOf)
          .join('\n') || 'Nothing more',
    };
  };
  return [
    ...(exits.plain ? [leads(null, 'Leads to')] : []),
    ...exits.ports.map(({ id, label }) =>
      leads(id, id === ERROR_PORT ? 'If it fails, leads to' : `“${label}” leads to`),
    ),
  ];
}

/** The steps as a run comes through them, those nothing leads to last. */
function inOrder({ nodes, edges }: WorkflowVersion): WorkflowNode[] {
  const byId = new Map(nodes.map((node) => [node.id, node]));
  const reached = new Set(nodes.filter((node) => node.type === 'trigger').map((node) => node.id));
  for (const id of reached)
    for (const edge of edges)
      if (edge.source === id && byId.has(edge.target)) reached.add(edge.target);
  return [
    ...[...reached].flatMap((id) => byId.get(id) ?? []),
    ...nodes.filter((node) => !reached.has(node.id)),
  ];
}

/** What a step is, apart from its settings: a change of it is a change of everything it does. */
const natureOf = (node: WorkflowNode): string =>
  [node.type, node.data.actionType, node.data.backendType].filter(Boolean).join(' ');

function natureWords(node: WorkflowNode): string {
  if (node.type === 'action') return actionOf(node)?.label ?? 'Choose an action';
  return node.type === 'logic'
    ? humanize(node.data.backendType ?? '')
    : KIND_TITLES[node.type ?? 'logic'];
}

function wholeStep(node: WorkflowNode, names: StepNames): string {
  const nature = natureWords(node);
  return [
    ...(nature === titleOf(node) || node.type === 'trigger' ? [] : [nature]),
    ...doingOf(node, names)
      .filter((setting) => setting.raw !== undefined)
      .map((setting) => `${setting.label}: ${said(setting)}`),
  ].join('\n');
}

function changedSettings(
  step: string,
  before: readonly Setting[],
  after: readonly Setting[],
): WorkflowChange[] {
  const labels = [...new Set([...after, ...before].map(({ label }) => label))];
  return labels.flatMap((label): WorkflowChange[] => {
    const was = before.find((setting) => setting.label === label);
    const is = after.find((setting) => setting.label === label);
    if (sameValue(was?.raw, is?.raw)) return [];
    // Two values that read the same are told apart by what is stored.
    const stored = said(was) === said(is);
    return [
      {
        kind: 'changed',
        step,
        setting: label,
        before: (stored ? rawText(was?.raw) : said(was)) || 'Empty',
        after: (stored ? rawText(is?.raw) : said(is)) || 'Empty',
      },
    ];
  });
}

/** What `after` does otherwise than `before`; every step is new where nothing was there before. */
export function workflowChanges(
  before: WorkflowVersion | null,
  after: WorkflowVersion,
  names: StepNames,
): WorkflowChange[] {
  const old = new Map(before?.nodes.map((node) => [node.id, node]));
  const kept = new Set(after.nodes.map((node) => node.id));
  const about = (setting: string, was: string, is: string): WorkflowChange[] =>
    before && was !== is
      ? [
          {
            kind: 'changed',
            step: 'The workflow',
            setting,
            before: was || 'Empty',
            after: is || 'Empty',
          },
        ]
      : [];
  return [
    ...about('Name', before?.name ?? '', after.name),
    ...about('Description', before?.description ?? '', after.description),
    ...inOrder(after).flatMap((node): WorkflowChange[] => {
      const was = old.get(node.id);
      const step = titleOf(node);
      if (!before || !was) return [{ kind: 'added', step, after: wholeStep(node, names) }];
      const renamed: WorkflowChange[] =
        titleOf(was) === step
          ? []
          : [{ kind: 'changed', step, setting: 'Name', before: titleOf(was), after: step }];
      const doing: WorkflowChange[] =
        natureOf(was) === natureOf(node)
          ? changedSettings(
              step,
              [...doingOf(was, names), ...whenItFails(was)],
              [...doingOf(node, names), ...whenItFails(node)],
            )
          : [
              {
                kind: 'changed',
                step,
                setting: 'What it does',
                before: wholeStep(was, names),
                after: wholeStep(node, names),
              },
            ];
      return [
        ...renamed,
        ...doing,
        ...changedSettings(step, exitSettings(was, before), exitSettings(node, after)),
      ];
    }),
    ...(before ? inOrder(before) : [])
      .filter((node) => !kept.has(node.id))
      .map((node): WorkflowChange => ({
        kind: 'removed',
        step: titleOf(node),
        before: wholeStep(node, names),
      })),
  ];
}
