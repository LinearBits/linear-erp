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

/**
 * The decision table as the editor's grid holds it, its starters, the grid's
 * own JSON (`{ hit_policy, inputs, outputs, rules }`, the editor's JSON view)
 * and a local dry run that matches rows the way the rule engine does. What is
 * stored is the engine's document: see `jdm.ts`.
 */

/** The hit policies the rule engine has. */
export type HitPolicy = 'first' | 'collect';
/**
 * How a condition cell tests its column's field. `expr` is a test written in
 * the rule engine's own language (`> credit_limit`, `$ > 10 and $ < 20`),
 * kept as typed.
 */
export type ConditionOp =
  | 'any'
  | '=='
  | '!='
  | '>'
  | '>='
  | '<'
  | '<='
  | 'contains'
  | 'in'
  | 'expr';

export interface DecisionCellCondition {
  readonly op: ConditionOp;
  readonly value: string;
}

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

export interface DecisionTableStarter {
  readonly id: string;
  readonly name: string;
  readonly description: string;
  readonly sampleInput: Readonly<Record<string, unknown>>;
  readonly doc: DecisionTableDoc;
}

let rowSeq = 0;
export function nextRuleId(): string {
  rowSeq += 1;
  return `rule_${Date.now().toString(36)}_${rowSeq}`;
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

export const DECISION_TABLE_STARTERS: readonly DecisionTableStarter[] = [
  {
    id: 'volume-discount',
    name: 'Volume discount tiers',
    description: 'Tiered discount percent based on order amount and quantity.',
    sampleInput: { amount: 600, quantity: 12 },
    doc: {
      hitPolicy: 'first',
      inputs: ['amount', 'quantity'],
      outputs: ['discount_percent', 'tier_label'],
      rules: [
        {
          id: 'r1',
          description: 'Wholesale tier',
          when: { amount: { op: '>=', value: '1000' }, quantity: { op: '>=', value: '20' } },
          then: { discount_percent: '15', tier_label: 'Wholesale' },
        },
        {
          id: 'r2',
          description: 'Bulk tier',
          when: { amount: { op: '>=', value: '500' }, quantity: { op: 'any', value: '' } },
          then: { discount_percent: '10', tier_label: 'Bulk' },
        },
        {
          id: 'r3',
          description: 'Standard tier',
          when: { amount: { op: '>=', value: '100' }, quantity: { op: 'any', value: '' } },
          then: { discount_percent: '5', tier_label: 'Standard' },
        },
        {
          id: 'r4',
          description: 'Default',
          when: { amount: { op: 'any', value: '' }, quantity: { op: 'any', value: '' } },
          then: { discount_percent: '0', tier_label: 'Base' },
        },
      ],
    },
  },
  {
    id: 'approval-routing',
    name: 'Purchase approval routing',
    description: 'Routes expenses and purchase orders to the right approver role.',
    sampleInput: { amount: 4500, department: 'engineering' },
    doc: {
      hitPolicy: 'first',
      inputs: ['amount', 'department'],
      outputs: ['approver_role', 'auto_approve'],
      rules: [
        {
          id: 'r1',
          description: 'Executive threshold',
          when: { amount: { op: '>=', value: '10000' }, department: { op: 'any', value: '' } },
          then: { approver_role: 'finance_director', auto_approve: 'false' },
        },
        {
          id: 'r2',
          description: 'Manager threshold',
          when: { amount: { op: '>=', value: '1000' }, department: { op: 'any', value: '' } },
          then: { approver_role: 'manager', auto_approve: 'false' },
        },
        {
          id: 'r3',
          description: 'Auto-approve small spend',
          when: { amount: { op: '<', value: '1000' }, department: { op: 'any', value: '' } },
          then: { approver_role: 'none', auto_approve: 'true' },
        },
      ],
    },
  },
  {
    id: 'return-restocking',
    name: 'Return restocking fee',
    description: 'Computes return eligibility and restocking fee from age and condition.',
    sampleInput: { sale_age_days: 18, condition: 'opened' },
    doc: {
      hitPolicy: 'first',
      inputs: ['sale_age_days', 'condition'],
      outputs: ['allowed', 'restocking_fee_pct'],
      rules: [
        {
          id: 'r1',
          description: 'Outside 30-day window',
          when: { sale_age_days: { op: '>', value: '30' }, condition: { op: 'any', value: '' } },
          then: { allowed: 'false', restocking_fee_pct: '0' },
        },
        {
          id: 'r2',
          description: 'Opened box fee',
          when: {
            sale_age_days: { op: '<=', value: '30' },
            condition: { op: '==', value: 'opened' },
          },
          then: { allowed: 'true', restocking_fee_pct: '10' },
        },
        {
          id: 'r3',
          description: 'Unopened full refund',
          when: { sale_age_days: { op: '<=', value: '30' }, condition: { op: 'any', value: '' } },
          then: { allowed: 'true', restocking_fee_pct: '0' },
        },
      ],
    },
  },
];

/** The formula of `{ "expr": "…" }`, how the grid's JSON writes a formula cell. */
function formulaIn(value: object): string | undefined {
  const expr = (value as Record<string, unknown>)['expr'];
  return typeof expr === 'string' ? expr : undefined;
}

const CONDITION_KEYS: readonly ConditionOp[] = ['==', '!=', '>=', '<=', '>', '<', 'contains', 'in'];

function parseCondition(raw: unknown): DecisionCellCondition {
  if (raw === undefined || raw === null || raw === '' || raw === '*') {
    return { op: 'any', value: '' };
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

/** Reads the grid's own JSON into the grid model. */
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
        if (!cell || cell.op === 'any' || text === '') continue;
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
      if (cell && cell.op !== 'any' && cell.value.trim() === '') return `Row ${index + 1}, ${col}`;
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
  return actual <= target;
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
