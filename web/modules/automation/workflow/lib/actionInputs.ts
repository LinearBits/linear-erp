import {
  fieldApplies,
  hasTemplate,
  isObjectField,
  isUnset,
  WORKFLOW_ACTIONS,
  type ActionDefinition,
  type ActionField,
} from './actions';
import { WorkflowGraphError } from './errors';
import { gatherGroups, spreadGroups } from './fieldGroups';
import { fieldText } from './recordFields';

/** An action step's settings ⇄ the executor inputs its stored node holds. */

function parseJson(text: string): { value: unknown } | undefined {
  try {
    return { value: JSON.parse(text) as unknown };
  } catch {
    return undefined;
  }
}

const isObject = (v: unknown): v is Record<string, unknown> =>
  typeof v === 'object' && v !== null && !Array.isArray(v);

/** What names with values send; refuses text the executor would misread. */
function jsonFieldValue(f: ActionField, value: unknown): unknown {
  const parsed = typeof value === 'string' ? parseJson(value) : { value };
  const read = parsed ?? { value };
  if (hasTemplate(read.value)) return read.value;
  if (!parsed && f.inputType === 'json')
    throw new WorkflowGraphError(`“${f.label}” is not valid JSON`);
  if (f.object && !isObject(read.value))
    throw new WorkflowGraphError(`“${f.label}” must be a JSON object`);
  return isObject(read.value) ? gatherGroups(read.value, f.groups) : read.value;
}

function numberFieldValue(f: ActionField, value: unknown): unknown {
  if (typeof value === 'number' || hasTemplate(value)) return value;
  const n = Number(value);
  if (!Number.isFinite(n)) throw new WorkflowGraphError(`“${f.label}” must be a number`);
  return n;
}

export interface EmittedInput {
  readonly name: string;
  readonly value: unknown;
  readonly type: string;
}

/** The executor inputs of an action step: its fixed inputs, then every filled field it reads. */
export function actionInputs(
  action: ActionDefinition,
  params: Readonly<Record<string, unknown>>,
): EmittedInput[] {
  const fixed = Object.entries(action.fixedInputs ?? {}).map(([name, value]) => ({
    name,
    value,
    type: 'string',
  }));
  // An input the step cannot run without is sent empty when nothing else was said.
  const given = (f: ActionField) =>
    isUnset(params[f.name]) && f.required ? f.default : params[f.name];
  const fields = action.fields
    .filter((f) => fieldApplies(f, params) && !isUnset(given(f)))
    .map((f) => {
      const raw = given(f);
      const value = isObjectField(f)
        ? jsonFieldValue(f, raw)
        : f.kind === 'number'
          ? numberFieldValue(f, raw)
          : raw;
      return { name: f.name, value, type: f.inputType };
    });
  return [...fixed, ...fields];
}

/**
 * Refuses names without a value yet: a field that was added and not filled in
 * would empty the record's field, or have the whole step refused when it runs.
 */
export function requireFinished(
  action: ActionDefinition,
  params: Readonly<Record<string, unknown>>,
): void {
  for (const f of action.fields.filter((other) => isObjectField(other))) {
    const values = params[f.name];
    if (!isObject(values)) continue;
    if (Object.hasOwn(values, ''))
      throw new WorkflowGraphError(`Name the empty line of “${f.label}”, or remove it`);
    const unfinished =
      f.kind === 'recordValues' && Object.keys(values).find((name) => values[name] === '');
    if (unfinished)
      throw new WorkflowGraphError(
        `Give “${fieldText(unfinished)}” a value, or remove it from “${f.label}”`,
      );
  }
}

export function actionParamsFromInputs(
  action: ActionDefinition,
  inputs: Readonly<Record<string, unknown>>,
): Record<string, unknown> {
  const params: Record<string, unknown> = {};
  for (const f of action.fields) {
    const value = inputs[f.name];
    if (value !== undefined && value !== null)
      params[f.name] = isObject(value) ? spreadGroups(value, f.groups) : value;
  }
  return params;
}

/**
 * The action a stored executor node is edited as: the first of its type whose
 * fixed inputs it sends, or `hint` (the action the designer saved it as) while
 * the node still is that action.
 */
export function matchAction(
  backendType: string,
  inputs: Readonly<Record<string, unknown>>,
  hint?: unknown,
): ActionDefinition | undefined {
  const candidates = WORKFLOW_ACTIONS.filter(
    (action) =>
      action.backendType === backendType &&
      Object.entries(action.fixedInputs ?? {}).every(([name, value]) => inputs[name] === value),
  );
  return candidates.find((action) => action.id === hint) ?? candidates[0];
}
