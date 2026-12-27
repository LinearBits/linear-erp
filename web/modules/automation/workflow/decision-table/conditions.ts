import {
  formulaOf,
  formulaText,
  isFormula,
  listItem,
  NUMBER_TEXT,
  searchText,
  splitList,
  unquoted,
} from './cells';
import {
  isField,
  literalList,
  literalSource,
  literalText,
  problemOf,
  textOf,
  textSource,
} from './literals';

/**
 * What a condition cell of a decision table says about its column's field,
 * and the expression of the rule engine it stands for.
 *
 * A comparison whose value starts with `=` is with another field
 * (`=customer.credit_limit`). A day is `2026-01-31`, `today`, or days from
 * today (`today-30`). A test the cell has no words for is `expr`: the engine's
 * own language, kept as typed.
 *
 * The engine answers an error, which counts as no match, where it is asked to
 * order or search nothing at all. The forms written here therefore give an
 * empty field the answer a person expects: it is not "gold", it does not
 * contain anything, and it is neither before nor after a day.
 */
export type ConditionOp =
  | 'any'
  | '=='
  | '!='
  | '>'
  | '>='
  | '<'
  | '<='
  | 'between'
  | 'in'
  | 'not_in'
  | 'contains'
  | 'not_contains'
  | 'starts'
  | 'before'
  | 'on_or_before'
  | 'on'
  | 'not_on'
  | 'on_or_after'
  | 'after'
  | 'has_any'
  | 'has_none'
  | 'filled'
  | 'empty'
  | 'expr';

export interface DecisionCellCondition {
  readonly op: ConditionOp;
  readonly value: string;
}

export const ANY_VALUE: DecisionCellCondition = { op: 'any', value: '' };

const NO_VALUE: ReadonlySet<ConditionOp> = new Set<ConditionOp>(['any', 'empty', 'filled']);
export const needsValue = (op: ConditionOp) => !NO_VALUE.has(op);

const ORDERING: ReadonlySet<ConditionOp> = new Set<ConditionOp>(['>', '>=', '<', '<=']);
export const LIST_OPS: ReadonlySet<ConditionOp> = new Set<ConditionOp>([
  'in',
  'not_in',
  'has_any',
  'has_none',
]);
/** The comparisons that take another field in place of a value. */
export const FIELD_OPS: ReadonlySet<ConditionOp> = new Set<ConditionOp>([
  '==',
  '!=',
  '>',
  '>=',
  '<',
  '<=',
  'before',
  'on_or_before',
  'on',
  'not_on',
  'on_or_after',
  'after',
]);

const DAY_METHODS = {
  before: 'isBefore',
  on_or_before: 'isSameOrBefore',
  on: 'isSame',
  on_or_after: 'isSameOrAfter',
  after: 'isAfter',
} as const;
type DayOp = keyof typeof DAY_METHODS;
export const isDayOp = (op: ConditionOp): op is DayOp | 'not_on' =>
  op === 'not_on' || Object.hasOwn(DAY_METHODS, op);

const ISO_DAY = /^\d{4}-\d{2}-\d{2}$/;
const FROM_TODAY = /^today(?:([+-])(\d{1,4}))?$/;

/** Days from today of `today`, `today-30` and `today+7`; null for any other value. */
export function daysFromToday(value: string): number | null {
  const match = FROM_TODAY.exec(value);
  if (!match) return null;
  return match[1] === '-' ? -Number(match[2]) : Number(match[2] ?? 0);
}

export const dayFromToday = (days: number): string =>
  days === 0 ? 'today' : `today${days < 0 ? '-' : '+'}${Math.abs(days)}`;

/** The two ends of a `between` cell (`1..5`), blank where one is not typed yet. */
export function rangeEnds(value: string): readonly [string, string] {
  const at = value.indexOf('..');
  return at < 0 ? [value.trim(), ''] : [value.slice(0, at).trim(), value.slice(at + 2).trim()];
}

function fieldSource(value: string): string {
  const field = formulaOf(value).trim();
  if (field === '') throw new Error('choose the field to compare with.');
  if (!isField(field)) throw new Error(`${field} is not the name of a field.`);
  return field;
}

function daySource(value: string): string {
  if (isFormula(value)) return `d(${fieldSource(value)})`;
  const days = daysFromToday(value);
  if (days === 0) return 'now.date';
  if (days !== null) return `d(now.date).${days < 0 ? 'sub' : 'add'}(${Math.abs(days)}, "d")`;
  if (!ISO_DAY.test(unquoted(value))) throw new Error('choose a date.');
  return `"${unquoted(value)}"`;
}

function rangeSource(value: string): string {
  const [from, to] = rangeEnds(value);
  if (!NUMBER_TEXT.test(from) || !NUMBER_TEXT.test(to)) {
    throw new Error('type both numbers, the smaller one first.');
  }
  if (Number(from) > Number(to)) {
    throw new Error(`nothing is between ${from} and ${to}: put the smaller number first.`);
  }
  return `>= ${literalSource(from)} and <= ${literalSource(to)}`;
}

function listSource(value: string): string {
  const items = splitList(value);
  if (items.length === 0) throw new Error('choose at least one value, or “can be anything”.');
  return `[${items.map(literalSource).join(', ')}]`;
}

/** The engine's test for a condition. Throws an `Error` that says what is missing. */
export function conditionSource(cell: DecisionCellCondition | undefined): string {
  if (!cell || cell.op === 'any') return '';
  const { op } = cell;
  if (op === 'empty') return 'in ["", null]';
  if (op === 'filled') return 'not in ["", null]';
  if (op === 'expr') {
    if (cell.value.trim() === '') {
      throw new Error('type the expression, or choose “can be anything”.');
    }
    return cell.value;
  }
  const value = cell.value.trim();
  if (op === 'in') return `in ${listSource(value)}`;
  if (op === 'not_in') return `not in ${listSource(value)}`;
  if (op === 'has_any') return `some($ ?? [], # in ${listSource(value)})`;
  if (op === 'has_none') return `none($ ?? [], # in ${listSource(value)})`;
  if (value === '') {
    throw new Error('add a value to compare with, or choose “can be anything”.');
  }
  if (op === 'between') return rangeSource(value);
  if (op === 'contains') return `contains($, ${textSource(unquoted(value))})`;
  if (op === 'not_contains') return `not contains($ ?? "", ${textSource(unquoted(value))})`;
  if (op === 'starts') return `startsWith($, ${textSource(unquoted(value))})`;
  if (op === 'not_on') return `$ not in ["", null] and not d($).isSame(${daySource(value)}, "day")`;
  if (isDayOp(op)) return `d($).${DAY_METHODS[op]}(${daySource(value)}, "day")`;
  if (isFormula(value)) return `${op} ${fieldSource(value)}`;
  if (ORDERING.has(op) && !NUMBER_TEXT.test(value)) {
    throw new Error(`${value} is not a number, and only numbers are more or less than another.`);
  }
  return `${op} ${literalSource(value)}`;
}

/** Why a condition cannot be stored as it stands, as a sentence for the cell, or null. */
export const conditionProblem = (cell: DecisionCellCondition | undefined) =>
  problemOf(() => conditionSource(cell));

/** A list cell for the items, when the cell reads back as the same items. */
function listCondition(op: ConditionOp, items: readonly string[] | null) {
  if (!items || items.length === 0) return null;
  const shown = items.map(listItem);
  const value = shown.join(', ');
  const back = splitList(value);
  const faithful = back.length === shown.length && back.every((item, i) => item === shown[i]);
  return faithful ? { op, value } : null;
}

function dayText(raw: string): string | null {
  const source = raw.trim();
  const day = textOf(source);
  if (day !== null) return ISO_DAY.test(day) ? day : null;
  if (source === 'now.date' || source === 'd(now.date)') return 'today';
  const moved = /^d\(now\.date\)\.(add|sub)\((\d{1,4}), "d"\)$/.exec(source);
  if (moved) return dayFromToday(Number(moved[2]) * (moved[1] === 'sub' ? -1 : 1));
  const field = /^d\((.+)\)$/.exec(source)?.[1] ?? '';
  return isField(field) ? formulaText(field) : null;
}

function dayCondition(source: string): DecisionCellCondition | null {
  const other = /^\$ not in \["", null\] and not (.+)$/.exec(source);
  const test = /^d\(\$\)\.(\w+)\((.+), "day"\)$/.exec(other?.[1] ?? source);
  if (!test) return null;
  const op = (Object.keys(DAY_METHODS) as DayOp[]).find((key) => DAY_METHODS[key] === test[1]);
  const value = dayText(test[2] ?? '');
  if (!op || value === null || (other && op !== 'on')) return null;
  return { op: other ? 'not_on' : op, value };
}

const COMPARISON = /^(==|!=|>=|<=|>|<)(.*)$/s;
const NUMBER = String.raw`(-?\d+(?:\.\d+)?)`;
const BETWEEN = [
  new RegExp(`^>=\\s*${NUMBER}\\s+and\\s+<=\\s*${NUMBER}$`),
  new RegExp(`^\\[\\s*${NUMBER}\\s*\\.\\.\\s*${NUMBER}\\s*\\]$`),
];
/** Tests with one text inside, and tests with a list inside. */
const SEARCHES: readonly (readonly [ConditionOp, RegExp])[] = [
  ['contains', /^contains\(\s*\$\s*,(.*)\)$/s],
  ['not_contains', /^not\s+contains\(\s*\$\s*\?\?\s*""\s*,(.*)\)$/s],
  ['starts', /^startsWith\(\s*\$\s*,(.*)\)$/s],
];
const LISTS: readonly (readonly [ConditionOp, RegExp])[] = [
  ['in', /^in\s*\[(.*)\]$/s],
  ['not_in', /^not\s+in\s*\[(.*)\]$/s],
  ['has_any', /^some\(\s*\$\s*(?:\?\?\s*\[\]\s*)?,\s*#\s+in\s*\[(.*)\]\s*\)$/s],
  ['has_none', /^none\(\s*\$\s*\?\?\s*\[\]\s*,\s*#\s+in\s*\[(.*)\]\s*\)$/s],
];
const BLANK = '"", null';

/** The condition for a test of the engine, or null when only the engine's own language says it. */
export function readCondition(raw: string): DecisionCellCondition | null {
  const source = raw.trim();
  if (source === '') return ANY_VALUE;
  for (const [op, pattern] of SEARCHES) {
    const match = pattern.exec(source);
    if (!match) continue;
    const part = textOf(match[1] ?? '');
    return part === null ? null : { op, value: searchText(part) };
  }
  for (const [op, pattern] of LISTS) {
    const match = pattern.exec(source);
    if (!match) continue;
    const inside = (match[1] ?? '').trim();
    if (inside === BLANK && op === 'in') return { op: 'empty', value: '' };
    if (inside === BLANK && op === 'not_in') return { op: 'filled', value: '' };
    return listCondition(op, literalList(inside));
  }
  for (const pattern of BETWEEN) {
    const match = pattern.exec(source);
    if (match) return { op: 'between', value: `${match[1]}..${match[2]}` };
  }
  const day = dayCondition(source);
  if (day) return day;
  const comparison = COMPARISON.exec(source);
  if (comparison) {
    const op = comparison[1] as ConditionOp;
    const target = (comparison[2] ?? '').trim();
    if (isField(target)) return { op, value: formulaText(target) };
    const value = literalText(target);
    if (value === null || (ORDERING.has(op) && !NUMBER_TEXT.test(value))) return null;
    return { op, value };
  }
  // A bare literal tests equality and a bare list membership.
  const items = literalList(source);
  if (!items || items.length === 0 || items.includes('null')) return null;
  const [only] = items;
  return items.length === 1 && only !== undefined
    ? { op: '==', value: only }
    : listCondition('in', items);
}
