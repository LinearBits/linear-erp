import {
  cellText,
  cellValue,
  formulaOf,
  formulaText,
  isFormula,
  listText,
  searchText,
  splitList,
  unquoted,
} from './cells';
import { ANY_VALUE, needsValue, type ConditionOp, type DecisionCellCondition } from './conditions';

export type { ConditionOp, DecisionCellCondition };

/**
 * The decision table as the editor's grid holds it, the short form
 * (`{ hit_policy, inputs, outputs, rules }`), and a local dry run that matches
 * rows the way the rule engine does. What is stored is the engine's document:
 * see `jdm.ts`.
 */

/** The hit policies the rule engine has: the first row that matches, or every one. */
export type HitPolicy = 'first' | 'collect';

export interface DecisionRuleRow {
  readonly id: string;
  readonly description?: string | undefined;
  readonly when: Readonly<Record<string, DecisionCellCondition>>;
  readonly then: Readonly<Record<string, string>>;
}

export interface DecisionTableDoc {
  readonly hitPolicy: HitPolicy;
  readonly inputs: readonly string[];
  readonly outputs: readonly string[];
  readonly rules: readonly DecisionRuleRow[];
}

export function nextRuleId(): string {
  return `rule_${crypto.randomUUID()}`;
}

export const CONDITION_OPS: readonly { readonly value: ConditionOp; readonly label: string }[] = [
  { value: 'any', label: 'Any' },
  { value: '==', label: '=' },
  { value: '!=', label: '≠' },
  { value: '>', label: '>' },
  { value: '>=', label: '≥' },
  { value: '<', label: '<' },
  { value: '<=', label: '≤' },
  { value: 'contains', label: 'contains' },
  { value: 'in', label: 'in list' },
  { value: 'expr', label: 'formula' },
];

export const HIT_POLICIES: readonly {
  readonly value: HitPolicy;
  readonly label: string;
  readonly hint: string;
}[] = [
  { value: 'first', label: 'First match', hint: 'Stops at the first row whose conditions match.' },
  { value: 'collect', label: 'Collect all', hint: 'Returns every matching row in order.' },
];

/** The formula of `{ "expr": "…" }`, how the short form writes a formula cell. */
function formulaIn(value: object): string | undefined {
  const expr = (value as Record<string, unknown>)['expr'];
  return typeof expr === 'string' ? expr : undefined;
}

const CONDITION_KEYS: readonly ConditionOp[] = ['==', '!=', '>=', '<=', '>', '<', 'contains', 'in'];

function parseCondition(raw: unknown): DecisionCellCondition {
  if (raw === undefined || raw === null || raw === '' || raw === '*') {
    return ANY_VALUE;
  }
  if (typeof raw === 'object' && !Array.isArray(raw)) {
    const obj = raw as Record<string, unknown>;
    if (typeof obj['expr'] === 'string') return { op: 'expr', value: obj['expr'] };
    for (const op of CONDITION_KEYS) {
      if (!(op in obj)) continue;
      const val = obj[op];
      if (op === 'in') return { op, value: listText(Array.isArray(val) ? val : [val]) };
      if (op === 'contains') return { op, value: searchText(String(val ?? '')) };
      return { op, value: val === undefined ? '' : cellText(val) };
    }
  }
  return { op: '==', value: cellText(raw) };
}

/**
 * Reads a table written as `{ hit_policy, inputs, outputs, rules }`, the short
 * form that came before the rule engine's document.
 */
export function parseDecisionTableDoc(raw: unknown): DecisionTableDoc {
  const obj = raw && typeof raw === 'object' ? (raw as Record<string, unknown>) : {};
  const hpRaw = String(obj['hit_policy'] ?? obj['hitPolicy'] ?? 'first').toLowerCase();
  const hitPolicy: HitPolicy = hpRaw === 'collect' ? 'collect' : 'first';

  const rawInputs = Array.isArray(obj['inputs']) ? obj['inputs'] : [];
  const rawOutputs = Array.isArray(obj['outputs']) ? obj['outputs'] : [];
  const inputs = rawInputs
    .map((item) =>
      typeof item === 'string'
        ? item
        : item && typeof item === 'object'
          ? String(
              (item as Record<string, unknown>)['field'] ??
                (item as Record<string, unknown>)['name'] ??
                '',
            )
          : '',
    )
    .filter(Boolean);
  const outputs = rawOutputs
    .map((item) =>
      typeof item === 'string'
        ? item
        : item && typeof item === 'object'
          ? String(
              (item as Record<string, unknown>)['field'] ??
                (item as Record<string, unknown>)['name'] ??
                '',
            )
          : '',
    )
    .filter(Boolean);

  const rawRules = Array.isArray(obj['rules']) ? (obj['rules'] as Record<string, unknown>[]) : [];
  const rules: DecisionRuleRow[] = rawRules.map((r, idx) => {
    const whenRaw =
      r['when'] && typeof r['when'] === 'object' ? (r['when'] as Record<string, unknown>) : {};
    const thenRaw =
      r['then'] && typeof r['then'] === 'object' ? (r['then'] as Record<string, unknown>) : {};
    const when: Record<string, DecisionCellCondition> = {};
    for (const col of inputs) when[col] = parseCondition(whenRaw[col]);
    const then: Record<string, string> = {};
    for (const col of outputs) {
      const val = thenRaw[col];
      const formula = val !== null && typeof val === 'object' ? formulaIn(val) : undefined;
      then[col] =
        formula !== undefined
          ? formulaText(formula)
          : val === undefined || val === null
            ? ''
            : cellText(val);
    }
    return {
      id: typeof r['id'] === 'string' && r['id'] ? r['id'] : `row_${idx + 1}`,
      description: typeof r['description'] === 'string' ? r['description'] : undefined,
      when,
      then,
    };
  });

  return {
    hitPolicy,
    inputs: inputs.length > 0 ? inputs : ['amount'],
    outputs: outputs.length > 0 ? outputs : ['result'],
    rules,
  };
}

/**
 * The grid model as the grid's own JSON. A condition with no value yet and an
 * output left blank are left out (see `unfinishedCondition`); a formula cell
 * is `{ "expr": "…" }`.
 */
export function serializeDecisionTableDoc(doc: DecisionTableDoc): Record<string, unknown> {
  return {
    hit_policy: doc.hitPolicy,
    inputs: [...doc.inputs],
    outputs: [...doc.outputs],
    rules: doc.rules.map((r) => {
      const when: Record<string, unknown> = {};
      for (const col of doc.inputs) {
        const cell = r.when[col];
        const text = cell?.value.trim() ?? '';
        if (!cell || !needsValue(cell.op) || text === '') continue;
        if (cell.op === 'expr') {
          when[col] = { expr: cell.value };
        } else if (cell.op === 'in') {
          when[col] = { in: splitList(cell.value).map(cellValue) };
        } else if (cell.op === 'contains') {
          when[col] = { contains: unquoted(text) };
        } else {
          const value = cellValue(text);
          const bare = cell.op === '==' && value !== null && value !== '' && value !== '*';
          when[col] = bare ? value : { [cell.op]: value };
        }
      }
      const then: Record<string, unknown> = {};
      for (const col of doc.outputs) {
        const typed = r.then[col] ?? '';
        const text = typed.trim();
        if (isFormula(typed)) then[col] = { expr: formulaOf(typed) };
        else if (text !== '') then[col] = cellValue(text);
      }
      return {
        ...(r.description?.trim() ? { description: r.description.trim() } : {}),
        when,
        then,
      };
    }),
  };
}

/**
 * The first condition that has an operator and no value yet, as "Row 2,
 * amount", or null. The grid's JSON has no way to write one: it would come
 * back as Any, a row that matches everything.
 */
export function unfinishedCondition(doc: DecisionTableDoc): string | null {
  for (const [index, row] of doc.rules.entries()) {
    for (const col of doc.inputs) {
      const cell = row.when[col];
      if (cell && needsValue(cell.op) && cell.value.trim() === '')
        return `Row ${index + 1}, ${col}`;
    }
  }
  return null;
}

/** How many cells hold a formula, which only the rule engine reads. */
export function formulaCells(doc: DecisionTableDoc): number {
  let count = 0;
  for (const row of doc.rules) {
    count += doc.inputs.filter((col) => row.when[col]?.op === 'expr').length;
    count += doc.outputs.filter((col) => isFormula(row.then[col] ?? '')).length;
  }
  return count;
}

const same = (actual: unknown, target: unknown) =>
  target === null ? actual === null || actual === undefined : actual === target;

function matchesCondition(actual: unknown, cond: DecisionCellCondition | undefined): boolean {
  if (!cond || cond.op === 'any') return true;
  if (cond.op === 'expr') return false;
  if (cond.op === 'empty') return actual === null || actual === undefined || actual === '';
  if (cond.op === 'filled') return actual !== null && actual !== undefined && actual !== '';
  if (cond.op === 'in') return splitList(cond.value).some((item) => same(actual, cellValue(item)));
  const text = cond.value.trim();
  if (text === '') return false;
  if (cond.op === 'contains') {
    const part = unquoted(text);
    return typeof actual === 'string'
      ? actual.includes(part)
      : Array.isArray(actual) && actual.includes(part);
  }
  const target = cellValue(text);
  if (cond.op === '==') return same(actual, target);
  if (cond.op === '!=') return !same(actual, target);
  if (typeof actual !== 'number' || typeof target !== 'number') return false;
  if (cond.op === '>') return actual > target;
  if (cond.op === '>=') return actual >= target;
  if (cond.op === '<') return actual < target;
  if (cond.op === '<=') return actual <= target;
  return false;
}

/** The value at a field name or a dotted path of them. */
function fieldValue(input: Readonly<Record<string, unknown>>, path: string): unknown {
  let at: unknown = input;
  for (const key of path.split('.')) {
    if (at === null || typeof at !== 'object') return undefined;
    at = (at as Record<string, unknown>)[key];
  }
  return at;
}

function setField(out: Record<string, unknown>, path: string, value: unknown): void {
  const keys = path.split('.');
  let at = out;
  for (const key of keys.slice(0, -1)) {
    const next = at[key];
    if (next === null || typeof next !== 'object') at[key] = {};
    at = at[key] as Record<string, unknown>;
  }
  at[keys[keys.length - 1] ?? path] = value;
}

export interface LocalEvalResult {
  readonly matchedRowIds: readonly string[];
  readonly outputs: readonly Record<string, unknown>[];
}

/**
 * A dry run of the table before it is saved, matching rows as the rule engine
 * does: values compare exactly (text by case, and a number is not the text of
 * one), `>` to `<=` compare numbers only, a missing field is null, `contains`
 * looks in text or in a list, and a condition with no value yet matches
 * nothing. A blank output, like one set to null, is left out of the result.
 * A formula is not read here: a table with one (`formulaCells`) has no dry
 * run, and its formula conditions match nothing.
 */
export function evaluateDecisionTableLocally(
  doc: DecisionTableDoc,
  input: Readonly<Record<string, unknown>>,
): LocalEvalResult {
  const matchedRowIds: string[] = [];
  const outputs: Record<string, unknown>[] = [];
  for (const row of doc.rules) {
    const ok = doc.inputs.every((col) => matchesCondition(fieldValue(input, col), row.when[col]));
    if (!ok) continue;
    matchedRowIds.push(row.id);
    const out: Record<string, unknown> = {};
    for (const col of doc.outputs) {
      const text = (row.then[col] ?? '').trim();
      const value = text === '' || isFormula(text) ? null : cellValue(text);
      if (value !== null) setField(out, col, value);
    }
    outputs.push(out);
    if (doc.hitPolicy === 'first') break;
  }
  return { matchedRowIds, outputs };
}
