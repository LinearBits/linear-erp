import { cellText, formulaText, listText, searchText } from './cells';
import { ANY_VALUE, type ConditionOp, type DecisionCellCondition } from './conditions';

/**
 * The decision table as the editor's grid holds it. What is stored is the
 * engine's document: see `jdm.ts`.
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
