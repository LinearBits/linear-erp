import type { ConditionOp, DecisionTableDoc } from './model';
import { cellValue, formulaOf, isFormula, splitList } from './cells';

/** A decision table read out loud, one sentence for each row. */

const field = (name: string) => name.replace(/[._-]+/g, ' ').trim() || 'the value';

function value(raw: string): string {
  const read = cellValue(raw);
  if (read === true) return 'yes';
  if (read === false) return 'no';
  if (read === null) return 'nothing';
  return typeof read === 'number' ? read.toLocaleString('en-US') : read || 'empty';
}

const COMPARED: Partial<Readonly<Record<ConditionOp, (value: string) => string>>> = {
  '==': (text) => `is ${text}`,
  '!=': (text) => `is not ${text}`,
  '>': (text) => `is over ${text}`,
  '>=': (text) => `is ${text} or more`,
  '<': (text) => `is under ${text}`,
  '<=': (text) => `is ${text} or less`,
  contains: (text) => `contains ${text}`,
};

function test(op: ConditionOp, raw: string): string {
  if (op === 'expr') return `passes ${raw.trim()}`;
  if (op === 'in') return `is ${splitList(raw).map(value).join(' or ')}`;
  return COMPARED[op]?.(value(raw)) ?? '';
}

function outcome(name: string, raw: string): string {
  return isFormula(raw)
    ? `${field(name)} is worked out as ${formulaOf(raw).trim()}`
    : `${field(name)} is ${value(raw)}`;
}

export function rowsInWords(doc: DecisionTableDoc): string[] {
  return doc.rules.map((rule) => {
    const when = doc.inputs.flatMap((name) => {
      const cell = rule.when[name];
      return cell && cell.op !== 'any' ? [`${field(name)} ${test(cell.op, cell.value)}`] : [];
    });
    const then = doc.outputs
      .filter((name) => (rule.then[name] ?? '').trim() !== '')
      .map((name) => outcome(name, rule.then[name] ?? ''));
    const start = when.length > 0 ? `When ${when.join(' and ')}` : 'In every other case';
    return `${start}: ${then.length > 0 ? then.join(', ') : 'nothing is set'}.`;
  });
}
