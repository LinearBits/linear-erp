import {
  actionInputs,
  actionParamsFromInputs,
  matchAction,
  type EmittedInput,
} from './actionInputs';
import { getAction } from './actions';
import { writeCondition } from './conditionExpression';
import { CONDITION_INPUTS, readCondition } from './conditionText';
import { WorkflowGraphError } from './errors';
import {
  CRON_PRESETS,
  CUSTOM_CRON_EVENT,
  DEFAULT_BRANCH_SELECTOR,
  delayFromMilliseconds,
  delayMilliseconds,
  isScheduleEvent,
  MANUAL_EVENT,
  MANUAL_SCHEDULE,
  MAX_DELAY_MS,
  parseDelayNumber,
  RECORD_TYPE_EVENTS,
  SCHEDULED_TRIGGER,
  STATUS_CHANGE_EVENT,
  WEBHOOK_EVENT,
} from './stepKinds';
import {
  WORKFLOW_NODE_KINDS,
  type BranchCase,
  type WorkflowNode,
  type WorkflowNodeData,
  type WorkflowNodeKind,
} from './types';

/** Each step kind's executor inputs ⇄ the settings the designer edits. */

// ── Values ──────────────────────────────────────────────────────────────────

export function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

export function str(value: unknown): string {
  return typeof value === 'string' ? value : '';
}

/** An input as editable text; null when it is not text, a number or a boolean. */
function scalarText(value: unknown): string | null {
  if (value === undefined || value === null) return '';
  if (typeof value === 'string') return value;
  if (typeof value === 'number' || typeof value === 'boolean') return String(value);
  return null;
}

/** Deep equality of JSON-like values; a key holding undefined counts as absent. */
export function sameValue(a: unknown, b: unknown): boolean {
  if (a === b) return true;
  if (Array.isArray(a) || Array.isArray(b)) {
    return (
      Array.isArray(a) &&
      Array.isArray(b) &&
      a.length === b.length &&
      a.every((item, i) => sameValue(item, b[i]))
    );
  }
  if (!isRecord(a) || !isRecord(b)) return false;
  return [...new Set([...Object.keys(a), ...Object.keys(b)])].every((key) =>
    sameValue(a[key], b[key]),
  );
}

const input = (name: string, value: unknown, type: string): EmittedInput => ({ name, value, type });

// ── Editors: executor inputs ⇄ step settings, one pair per kind ─────────────

type Inputs = Readonly<Record<string, unknown>>;
interface Decoded {
  readonly kind: WorkflowNodeKind;
  readonly state: Partial<WorkflowNodeData>;
}
export interface Encoded {
  readonly type: string;
  readonly inputs: readonly EmittedInput[];
  /** Canvas state no input holds, saved in the node's `data`. */
  readonly data?: Record<string, unknown> | undefined;
  /** Inputs that say one thing together: a change of one writes them all anew. */
  readonly replaces?: readonly string[] | undefined;
}

const BRANCH_CASE_ID = /^case_[1-9]\d*$/;
const SCRIPT_TYPES = {
  js: { type: 'logic:core.code_js', codeInput: 'code' },
  expression: { type: 'cel-expression', codeInput: 'expression' },
} as const;

function decodeSchedule(inputs: Inputs): Decoded | null {
  const schedule = scalarText(inputs['scheduleExpression']);
  const timezone = scalarText(inputs['timezone']);
  if (schedule === null || timezone === null) return null;
  const expression = schedule.trim();
  if (!expression || expression === MANUAL_SCHEDULE)
    return { kind: 'trigger', state: { event: MANUAL_EVENT } };
  const preset = Object.keys(CRON_PRESETS).find((event) => CRON_PRESETS[event] === expression);
  return {
    kind: 'trigger',
    state: {
      ...(preset ? { event: preset } : { event: CUSTOM_CRON_EVENT, cron: schedule }),
      ...(timezone.trim() ? { cronTimezone: timezone } : {}),
    },
  };
}

function decodeErpEvent(inputs: Inputs): Decoded | null {
  const event = scalarText(inputs['eventName']);
  const entityType = scalarText(inputs['entityType']);
  const toStatus = scalarText(inputs['toStatus']);
  if (event === null || entityType === null || toStatus === null) return null;
  // The server reads an ERP event trigger without an event as started by hand.
  if (!event.trim()) return { kind: 'trigger', state: { event: MANUAL_EVENT } };
  return {
    kind: 'trigger',
    state: {
      event,
      ...(entityType.trim() ? { entityType } : {}),
      ...(toStatus.trim() ? { toStatus } : {}),
    },
  };
}

function encodeTrigger(data: WorkflowNodeData): Encoded {
  const event = str(data.event).trim();
  if (event === WEBHOOK_EVENT) return { type: 'http-webhook', inputs: [] };
  if (event === MANUAL_EVENT) {
    return {
      type: SCHEDULED_TRIGGER,
      inputs: [input('scheduleExpression', MANUAL_SCHEDULE, 'string')],
    };
  }
  if (isScheduleEvent(event)) {
    const expression =
      event === CUSTOM_CRON_EVENT ? str(data.cron).trim() : (CRON_PRESETS[event] ?? '');
    // The server reads a schedule without an expression as "started by hand".
    if (!expression) throw new WorkflowGraphError('Enter the cron schedule this workflow runs on');
    const timezone = str(data.cronTimezone).trim();
    return {
      type: SCHEDULED_TRIGGER,
      inputs: [
        input('scheduleExpression', expression, 'string'),
        ...(timezone ? [input('timezone', timezone, 'string')] : []),
      ],
    };
  }
  // Saved without one, the trigger would be read as started by hand.
  if (!event) throw new WorkflowGraphError('Enter the ERP event this workflow starts on');
  const entityType = RECORD_TYPE_EVENTS.has(event) ? str(data.entityType).trim() : '';
  const toStatus = event === STATUS_CHANGE_EVENT ? str(data.toStatus).trim() : '';
  return {
    type: 'receive-erp-event',
    inputs: [
      input('eventName', event, 'string'),
      ...(entityType ? [input('entityType', entityType, 'string')] : []),
      ...(toStatus ? [input('toStatus', toStatus, 'string')] : []),
    ],
  };
}

/** A condition a list of comparisons cannot show is edited as text; one that is neither stays read-only. */
function decodeCondition(inputs: Inputs, marker: unknown): Decoded | null {
  const conditions = readCondition(inputs);
  if (conditions && (conditions.lines.length > 0 || marker === 'condition'))
    return { kind: 'condition', state: { conditions } };
  const expression = scalarText(inputs['cel_expression']);
  if (!expression?.trim()) return null;
  const reads = inputs['input'];
  return {
    kind: 'condition',
    state: { expression, ...(isUnsetInput(reads) ? {} : { expressionInput: reads }) },
  };
}

const isUnsetInput = (value: unknown) => value === undefined || value === null || value === '';

const CONDITION_INPUT_TYPES: Readonly<Record<string, string>> = { value: 'any', input: 'json' };

function encodeCondition(data: WorkflowNodeData): Encoded {
  const expression = str(data.expression).trim();
  const inputs = data.conditions
    ? writeCondition(data.conditions)
    : {
        ...(expression ? { cel_expression: expression } : {}),
        ...(isUnsetInput(data.expressionInput) ? {} : { input: data.expressionInput }),
      };
  return {
    type: 'erp-condition',
    inputs: Object.entries(inputs).map(([name, value]) =>
      input(name, value, CONDITION_INPUT_TYPES[name] ?? 'string'),
    ),
    replaces: CONDITION_INPUTS,
  };
}

function storedCaseLabels(stored: unknown): Map<string, string> {
  const labels = new Map<string, string>();
  if (!Array.isArray(stored)) return labels;
  for (const item of stored as unknown[]) {
    if (
      isRecord(item) &&
      typeof item['id'] === 'string' &&
      BRANCH_CASE_ID.test(item['id']) &&
      typeof item['label'] === 'string'
    ) {
      labels.set(item['id'], item['label']);
    }
  }
  return labels;
}

/** A `switch-fork` is a branch only when the designer saved it as one; its case inputs are its ports. */
function decodeBranch(inputs: Inputs, marker: unknown, storedCases: unknown): Decoded | null {
  if (marker !== 'branch') return null;
  const selector = scalarText(inputs['selector']);
  if (selector === null) return null;
  const labels = storedCaseLabels(storedCases);
  const ports = Object.keys(inputs).filter((key) => BRANCH_CASE_ID.test(key));
  const ordered = [
    ...[...labels.keys()].filter((id) => ports.includes(id)),
    ...ports.filter((id) => !labels.has(id)),
  ];
  const cases: BranchCase[] = [];
  for (const id of ordered) {
    const match = scalarText(inputs[id]);
    if (match === null) return null;
    cases.push({ id, label: labels.get(id) ?? match, match });
  }
  return { kind: 'branch', state: { selector, cases } };
}

function encodeBranch(data: WorkflowNodeData): Encoded {
  const cases = data.cases ?? [];
  const ids = new Set(cases.map((c) => c.id));
  if (ids.size !== cases.length || !cases.every((c) => BRANCH_CASE_ID.test(c.id))) {
    throw new WorkflowGraphError('Branch cases have invalid handles');
  }
  return {
    type: 'switch-fork',
    inputs: [
      input('value', true, 'any'),
      input('selector', str(data.selector).trim() || DEFAULT_BRANCH_SELECTOR, 'string'),
      input('cases', cases.length, 'any'),
      ...cases.map((c) => input(c.id, str(c.match).trim() || c.label || c.id, 'string')),
    ],
    data: { cases: cases.map(({ id, label }) => ({ id, label })) },
  };
}

/** `logic-output` takes an object; a plain-text result is saved as `{ value: text }`. */
function decodeOutput(inputs: Inputs, marker: unknown): Decoded | null {
  if (marker !== 'output') return null;
  const stored = inputs['result'];
  if (stored === undefined || stored === null) return { kind: 'output', state: { result: '' } };
  if (!isRecord(stored)) return null;
  if (Object.keys(stored).length === 0) return { kind: 'output', state: { result: '' } };
  const plain =
    Object.keys(stored).length === 1 && typeof stored['value'] === 'string'
      ? stored['value']
      : null;
  const result = plain !== null && !isJsonText(plain) ? plain : JSON.stringify(stored);
  return { kind: 'output', state: { result } };
}

function isJsonText(text: string): boolean {
  try {
    JSON.parse(text);
    return true;
  } catch {
    return false;
  }
}

function outputResult(text: string): Record<string, unknown> {
  if (!text.trim()) return {};
  if (!isJsonText(text)) return { value: text };
  const parsed = JSON.parse(text) as unknown;
  if (isRecord(parsed)) return parsed;
  return parsed === null || parsed === '' ? {} : { value: parsed };
}

function encodeOutput(data: WorkflowNodeData): Encoded {
  return {
    type: 'logic-output',
    inputs: [input('result', outputResult(str(data.result)), 'json')],
  };
}

function decodeDelay(inputs: Inputs): Decoded | null {
  const ms = parseDelayNumber(inputs['delayMs']);
  return ms !== null && ms > 0 ? { kind: 'delay', state: delayFromMilliseconds(ms) } : null;
}

function encodeDelay(data: WorkflowNodeData): Encoded {
  const ms = delayMilliseconds(data);
  if (ms === null) throw new WorkflowGraphError('Delay amount must be a positive number');
  if (ms > MAX_DELAY_MS) throw new WorkflowGraphError('A delay can be at most one year');
  return { type: 'workflow-delay', inputs: [input('delayMs', ms, 'number')] };
}

function decodeScript(
  language: keyof typeof SCRIPT_TYPES,
  inputs: Inputs,
  marker: unknown,
): Decoded | null {
  if (marker !== 'script') return null;
  const code = scalarText(inputs[SCRIPT_TYPES[language].codeInput]);
  return code === null
    ? null
    : { kind: 'script', state: { scriptLanguage: language, scriptCode: code } };
}

function encodeScript(data: WorkflowNodeData): Encoded {
  const language = data.scriptLanguage === 'expression' ? 'expression' : 'js';
  const { type, codeInput } = SCRIPT_TYPES[language];
  const code = str(data.scriptCode);
  return {
    type,
    inputs: [
      // The expression node needs an input object; an empty one reads the trigger's record.
      ...(language === 'expression' ? [input('input', {}, 'json')] : []),
      ...(code.trim() ? [input(codeInput, code, 'string')] : []),
    ],
  };
}

function decodeAction(type: string, inputs: Inputs, hint: unknown): Decoded | null {
  const action = matchAction(type, inputs, hint);
  return action
    ? {
        kind: 'action',
        state: { actionType: action.id, params: actionParamsFromInputs(action, inputs) },
      }
    : null;
}

function encodeAction(data: WorkflowNodeData): Encoded {
  const action = getAction(data.actionType);
  if (!action)
    throw new WorkflowGraphError(`"${data.title || 'Action'}" has no action. Choose one for it.`);
  return {
    type: action.backendType,
    inputs: actionInputs(action, isRecord(data.params) ? data.params : {}),
    data: { actionType: action.id },
  };
}

function encodeLogic(data: WorkflowNodeData): Encoded {
  const type = str(data.backendType).trim();
  if (!type) throw new WorkflowGraphError(`"${data.title || 'Step'}" has no executor type`);
  return { type, inputs: [] };
}

const ENCODERS: Readonly<Record<WorkflowNodeKind, (data: WorkflowNodeData) => Encoded>> = {
  trigger: encodeTrigger,
  condition: encodeCondition,
  branch: encodeBranch,
  action: encodeAction,
  output: encodeOutput,
  delay: encodeDelay,
  script: encodeScript,
  logic: encodeLogic,
  note: () => {
    throw new WorkflowGraphError('A note is not a step');
  },
};

export function encode(node: Pick<WorkflowNode, 'type' | 'data'>): Encoded {
  const kind = WORKFLOW_NODE_KINDS.find((k) => k === node.type);
  if (!kind)
    throw new WorkflowGraphError(`"${node.data.title || String(node.type)}" has an unknown type`);
  const encoded = ENCODERS[kind](node.data);
  // A null input is no input to the executor, and the API stores none.
  return { ...encoded, inputs: encoded.inputs.filter((item) => item.value !== null) };
}

export function decodeCandidates(
  type: string,
  inputs: Inputs,
  stored: Readonly<Record<string, unknown>>,
): Decoded | null {
  const marker = stored['_studioKind'];
  switch (type) {
    case 'receive-erp-event':
      return decodeErpEvent(inputs);
    case SCHEDULED_TRIGGER:
      return decodeSchedule(inputs);
    case 'http-webhook':
      return { kind: 'trigger', state: { event: WEBHOOK_EVENT } };
    case 'erp-condition':
      return decodeCondition(inputs, marker);
    case 'switch-fork':
      return decodeBranch(inputs, marker, stored['cases']);
    case 'logic-output':
      return decodeOutput(inputs, marker);
    case 'workflow-delay':
      return decodeDelay(inputs);
    case SCRIPT_TYPES.js.type:
      return decodeScript('js', inputs, marker);
    case SCRIPT_TYPES.expression.type:
      return decodeScript('expression', inputs, marker);
    default:
      return decodeAction(type, inputs, stored['actionType']);
  }
}

/** Settings an editor would refuse to write back are not offered for editing. */
export function isWritable(decoded: Decoded): boolean {
  try {
    ENCODERS[decoded.kind]({ title: '', ...decoded.state });
    return true;
  } catch (err) {
    if (err instanceof WorkflowGraphError) return false;
    throw err;
  }
}
