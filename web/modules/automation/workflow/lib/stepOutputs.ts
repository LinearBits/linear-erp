import { getAction } from './actions';
import type { AutomationCatalog } from './automationCatalog';
import { KIND_TITLES } from './graph';
import type { FieldChoice } from './recordFields';
import type { WorkflowEdge, WorkflowNode, WorkflowNodeData } from './types';

/** What a step answers, for the conditions, values and texts of the steps after it. */
export interface StepResults {
  readonly id: string;
  readonly title: string;
  /** The type of the record it answers, whose fields start with `record.`; empty for none. */
  readonly recordType: string;
  /** Named by the path below the step's outputs: `record.total`, `approved`. */
  readonly fields: readonly FieldChoice[];
}

type Params = Readonly<Record<string, unknown>>;

const param = (params: Params, name: string): string => {
  const value = params[name];
  return typeof value === 'string' ? value.trim() : '';
};

/** Actions that answer one record. */
const ONE_RECORD: ReadonlySet<string> = new Set([
  'create_record',
  'update_record',
  'create_invoice',
  'record_payment',
  'create_task',
  'assign_task',
  'complete_task',
  'record_action',
]);

/** The type of the record a step answers; empty for one that answers none. */
export function answeredRecordType({
  actionType,
  params = {},
}: Pick<WorkflowNodeData, 'actionType' | 'params'>): string {
  const action = getAction(actionType);
  if (!action) return '';
  if (action.id === 'create_task') return 'Task';
  const type = action.fixedInputs?.['entityType'] ?? param(params, 'entityType');
  if (action.id === 'find_record') return param(params, 'entityId') ? type : '';
  return ONE_RECORD.has(action.id) ? type : '';
}

const lines = (text: string): string[] =>
  text
    .split('\n')
    .map((line) => line.trim())
    .filter(Boolean);

const under = (prefix: string, fields: readonly FieldChoice[]): readonly FieldChoice[] =>
  fields.map((field) => ({ ...field, name: `${prefix}.${field.name}` }));

const WHOLE_NAME = /^[\p{L}\p{N}_ -]+$/u;

function actionFields(
  data: WorkflowNodeData,
  catalog: Pick<AutomationCatalog, 'rules' | 'decisionTables'> | undefined,
  fieldsOf: (entityType: string) => readonly FieldChoice[],
): readonly FieldChoice[] {
  const params = data.params ?? {};
  switch (data.actionType) {
    case 'find_record':
      if (!param(params, 'entityId'))
        return [
          { name: 'total', label: 'How many were found', kind: 'number' },
          { name: 'items', label: 'The records found', kind: 'data' },
        ];
      break;
    case 'business_rule': {
      const key = param(params, 'ruleKey');
      return under('output', catalog?.rules.find((rule) => rule.key === key)?.answers ?? []);
    }
    case 'decision_table': {
      const id = param(params, 'tableId');
      const outputs = catalog?.decisionTables.find((table) => table.id === id)?.outputs ?? [];
      return under(
        'output',
        outputs.map(({ field, name }) => ({ name: field, label: name || field })),
      );
    }
    case 'edge_function':
      return [{ name: 'result', label: 'What the function returned', kind: 'data' }];
    case 'request_approval':
      return [
        {
          name: 'decision',
          label: 'Decision',
          kind: 'text',
          options: ['approved', 'rejected'],
        },
        { name: 'reason', label: 'Reason given', kind: 'text' },
        { name: 'decidedBy', label: 'Who decided', kind: 'record', record: 'User' },
      ];
    case 'generate_report':
      return [
        { name: 'reportName', label: 'Title of the report', kind: 'text' },
        { name: 'summary', label: 'Summary', kind: 'text' },
        { name: 'htmlBody', label: 'The report as an email body', kind: 'text' },
      ];
    case 'http_request':
      return [
        { name: 'ok', label: 'Whether it worked', kind: 'yes_no' },
        { name: 'status', label: 'Status code', kind: 'number' },
        { name: 'body', label: 'The answer', kind: 'data' },
      ];
    case 'ai_write':
      return [{ name: 'text', label: 'The text', kind: 'text' }];
    case 'ai_classify':
      return [
        {
          name: 'category',
          label: 'Category',
          kind: 'text',
          options: lines(param(params, 'categories')),
        },
        { name: 'matched', label: 'Whether a category fits', kind: 'yes_no' },
      ];
    case 'ai_extract':
      return lines(param(params, 'fields'))
        .map((line) => (line.split(':')[0] ?? '').trim())
        .filter((name) => WHOLE_NAME.test(name))
        .map((name) => ({ name: `data.${name}`, label: name }));
    default:
  }
  const type = answeredRecordType(data);
  return type ? under('record', fieldsOf(type)) : [];
}

/** What one step answers; no fields for a step that answers nothing later steps can use. */
export function stepResults(
  node: WorkflowNode,
  catalog: Pick<AutomationCatalog, 'rules' | 'decisionTables'> | undefined,
  fieldsOf: (entityType: string) => readonly FieldChoice[],
): StepResults {
  const kind = node.type ?? 'logic';
  const title =
    node.data.title.trim() || getAction(node.data.actionType)?.label || KIND_TITLES[kind];
  const answer = (name: string, label: string): readonly FieldChoice[] => [{ name, label }];
  const fields =
    kind === 'action'
      ? actionFields(node.data, catalog, fieldsOf)
      : kind === 'script'
        ? answer(
            node.data.scriptLanguage === 'expression' ? 'output' : 'result',
            'What it returned',
          )
        : [];
  return {
    id: node.id,
    title,
    recordType: kind === 'action' ? answeredRecordType(node.data) : '',
    fields,
  };
}

/** The steps that ran before `nodeId` on some path, in the order of the canvas list. */
export function stepsBefore(
  nodeId: string,
  nodes: readonly WorkflowNode[],
  edges: readonly WorkflowEdge[],
): WorkflowNode[] {
  const sources = new Map<string, string[]>();
  for (const edge of edges)
    sources.set(edge.target, [...(sources.get(edge.target) ?? []), edge.source]);
  const seen = new Set<string>();
  const queue = [nodeId];
  for (let next = queue.pop(); next !== undefined; next = queue.pop()) {
    for (const source of sources.get(next) ?? []) {
      if (seen.has(source)) continue;
      seen.add(source);
      queue.push(source);
    }
  }
  seen.delete(nodeId);
  return nodes.filter((node) => seen.has(node.id));
}
