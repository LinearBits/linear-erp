import { formatDate, formatList } from '@erp/kit/format';
import {
  ANSWER_ALLOWED,
  ANSWER_MESSAGE,
  ANSWER_ROLE,
  answerLabel,
  FILL_PREFIX,
  readLabel,
  TODAY_FIELD,
  unlistedField,
  type RuleField,
  type RuleFieldKind,
  type RuleVocabulary,
} from '../lib/ruleFields';
import { roleLabel, splitRoles } from '../lib/ruleRoles';
import { cellValue, formulaOf, isFormula, splitList, unquoted } from './cells';
import {
  daysFromToday,
  isDayOp,
  LIST_OPS,
  rangeEnds,
  type ConditionOp,
  type DecisionCellCondition,
} from './conditions';
import { matchesAll } from './gridEdit';
import { isField } from './literals';
import type { DecisionTableDoc } from './model';

/** Conditions, answers and whole rows of a decision table in plain words. */

export const OP_WORDS: Readonly<Record<ConditionOp, string>> = {
  any: 'can be anything',
  '==': 'is',
  '!=': 'is not',
  '>': 'is more than',
  '>=': 'is at least',
  '<': 'is less than',
  '<=': 'is at most',
  between: 'is between',
  in: 'is one of',
  not_in: 'is none of',
  contains: 'contains',
  not_contains: 'does not contain',
  starts: 'starts with',
  before: 'is before',
  on_or_before: 'is on or before',
  on: 'is on',
  not_on: 'is not on',
  on_or_after: 'is on or after',
  after: 'is after',
  has_any: 'includes any of',
  has_none: 'includes none of',
  filled: 'is filled in',
  empty: 'is empty',
  expr: 'follows the expression',
};

const DAYS: readonly ConditionOp[] = [
  'before',
  'on_or_before',
  'on',
  'not_on',
  'on_or_after',
  'after',
  'filled',
  'empty',
];
const CHOICE: readonly ConditionOp[] = ['==', '!=', 'in', 'not_in', 'filled', 'empty'];
const TEXTS: readonly ConditionOp[] = [
  '==',
  '!=',
  'contains',
  'not_contains',
  'starts',
  'in',
  'not_in',
  'filled',
  'empty',
];
const NUMBERS: readonly ConditionOp[] = [
  '>=',
  '>',
  '<=',
  '<',
  'between',
  '==',
  '!=',
  'filled',
  'empty',
];

const OPS: Readonly<Record<RuleFieldKind, readonly ConditionOp[]>> = {
  text: TEXTS,
  number: NUMBERS,
  yes_no: ['==', '!='],
  date: DAYS,
  datetime: DAYS,
  record: ['==', '!=', 'filled', 'empty'],
  role: ['==', '!=', 'in', 'not_in'],
  roles: ['has_any', 'has_none'],
  list: ['has_any', 'has_none'],
  data: ['contains', 'not_contains'],
  any: [...NUMBERS.slice(0, 7), ...TEXTS.slice(2)],
};

/** The comparisons that fit what a field holds. */
export const opsFor = (field: RuleField): readonly ConditionOp[] =>
  field.options && field.kind === 'text' ? CHOICE : OPS[field.kind];

/** The names of records by id, for the ones that could be read. */
export type RecordNames = ReadonlyMap<string, string>;

const numberWords = (value: number) =>
  new Intl.NumberFormat(undefined, { maximumFractionDigits: 15 }).format(value);

export function dayWords(value: string): string {
  const days = daysFromToday(value);
  if (days === null) return formatDate(unquoted(value)) || unquoted(value);
  if (days === 0) return 'today';
  const count = `${Math.abs(days)} ${Math.abs(days) === 1 ? 'day' : 'days'}`;
  return days < 0 ? `${count} ago` : `${count} from today`;
}

/** One stored value as people say it: an option by its label, a role by its name. */
export function valueWords(raw: string, field: RuleField | undefined, names?: RecordNames): string {
  const value = cellValue(raw);
  if (typeof value === 'boolean') return value ? 'Yes' : 'No';
  if (value === null) return 'nothing';
  if (typeof value === 'number') return numberWords(value);
  if (value === '') return 'empty';
  const option = field?.options?.find((o) => o.value === value);
  if (option) return option.label;
  if (field?.kind === 'role' || field?.kind === 'roles') return roleLabel(value);
  if (field?.kind === 'record') return names?.get(value) ?? 'the chosen record';
  if (field?.kind === 'date' || field?.kind === 'datetime') return dayWords(raw);
  return field?.kind === 'text' || field?.kind === 'any' || !field ? `“${value}”` : value;
}

function conditionValueWords(
  cell: DecisionCellCondition,
  field: RuleField,
  words: RuleVocabulary,
  names: RecordNames | undefined,
): string {
  if (cell.op === 'expr') return cell.value.trim();
  if (isFormula(cell.value)) return readLabel(words, formulaOf(cell.value).trim());
  if (cell.value.trim() === '') return '…';
  if (LIST_OPS.has(cell.op)) {
    return formatList(
      splitList(cell.value).map((item) => valueWords(item, field, names)),
      'or',
    );
  }
  if (cell.op === 'between') {
    const [from, to] = rangeEnds(cell.value);
    return `${from ? valueWords(from, field) : '…'} and ${to ? valueWords(to, field) : '…'}`;
  }
  return isDayOp(cell.op) ? dayWords(cell.value) : valueWords(cell.value, field, names);
}

/** Whether a condition says a yes or no field must not be yes; an empty one counts as no. */
export const isNo = (cell: DecisionCellCondition): boolean =>
  (cell.op === '!=' && cell.value.trim() === 'true') ||
  (cell.op === '==' && cell.value.trim() === 'false');

/** What a condition asks of its field: "is at least 1,000". Empty when it takes anything. */
export function conditionCellWords(
  path: string,
  cell: DecisionCellCondition | undefined,
  words: RuleVocabulary,
  names?: RecordNames,
): string {
  if (!cell || cell.op === 'any') return '';
  if (isNo(cell)) return 'is No';
  if (cell.op === 'filled' || cell.op === 'empty') return OP_WORDS[cell.op];
  const field = words.readByPath.get(path) ?? unlistedField(path);
  // "is today", but "is on 1 Dec 2026".
  const relative = (cell.op === 'on' || cell.op === 'not_on') && daysFromToday(cell.value) !== null;
  const op = relative ? (cell.op === 'on' ? '==' : '!=') : cell.op;
  return `${OP_WORDS[op]} ${conditionValueWords(cell, field, words, names)}`;
}

/** One condition in words: "Total is at least 1,000". Empty when it takes anything. */
export function conditionWords(
  path: string,
  cell: DecisionCellCondition | undefined,
  words: RuleVocabulary,
  names?: RecordNames,
): string {
  const asked = conditionCellWords(path, cell, words, names);
  return asked && `${readLabel(words, path)} ${asked}`;
}

const isRefusal = (raw: string | undefined) => raw?.trim() === 'false';
const isPermission = (raw: string | undefined) => raw?.trim() === 'true';

/** What an answer cell puts in its field: a value, another field's, or what a formula makes. */
export function answerValueWords(
  raw: string,
  field: RuleField | undefined,
  words: RuleVocabulary,
  names?: RecordNames,
): string {
  if (!isFormula(raw)) {
    return field?.kind === 'roles'
      ? formatList(
          splitRoles(unquoted(raw.trim())).map((role) => roleLabel(role)),
          'or',
        )
      : valueWords(raw, field, names);
  }
  const formula = formulaOf(raw).trim();
  if (formula === TODAY_FIELD) return 'today';
  const list = /^\[(.*)\]$/s.exec(formula);
  if (list && field?.kind === 'roles') {
    return formatList(
      splitList(list[1] ?? '').map((role) => roleLabel(unquoted(role))),
      'or',
    );
  }
  return isField(formula) && words.readByPath.has(formula) ? readLabel(words, formula) : formula;
}

function hookAnswerWords(
  then: Readonly<Record<string, string>>,
  outputs: readonly string[],
  words: RuleVocabulary,
  names: RecordNames | undefined,
): string[] {
  const said = (path: string) => (outputs.includes(path) ? (then[path] ?? '').trim() : '');
  const parts: string[] = [];
  const allowed = said(ANSWER_ALLOWED);
  const message = said(ANSWER_MESSAGE);
  const told = message
    ? answerValueWords(message, words.answerByPath.get(ANSWER_MESSAGE), words)
    : '';
  if (isRefusal(allowed)) {
    parts.push(told ? `refuse it with ${told}` : 'refuse it');
  } else if (allowed && !isPermission(allowed)) {
    parts.push(`decide by ${answerValueWords(allowed, undefined, words)}`);
  }
  const roles = said(ANSWER_ROLE);
  if (roles) {
    parts.push(
      `ask for the role ${answerValueWords(roles, words.answerByPath.get(ANSWER_ROLE), words)}`,
    );
  }
  for (const path of outputs) {
    const value = said(path);
    if (!path.startsWith(FILL_PREFIX) || value === '') continue;
    const field = words.answerByPath.get(path);
    const label = field?.label ?? unlistedField(path.slice(FILL_PREFIX.length)).label;
    parts.push(`fill in ${label} with ${answerValueWords(value, field, words, names)}`);
  }
  if (isPermission(allowed) && parts.length === 0) parts.push('allow it');
  return parts;
}

/** A row in two parts: what must be so, and what then happens. */
export interface RowWords {
  readonly when: string;
  readonly then: string;
}

export function rowWords(
  doc: DecisionTableDoc,
  index: number,
  words: RuleVocabulary,
  names?: RecordNames,
): RowWords {
  const row = doc.rules[index];
  if (!row) return { when: '', then: '' };
  const conditions = doc.inputs
    .map((path) => conditionWords(path, row.when[path], words, names))
    .filter(Boolean);
  const everything = matchesAll(doc, row);
  const when = everything
    ? index === 0
      ? 'Always'
      : 'In every other case'
    : `If ${conditions.join(' and ')}`;
  const answers = words.hook
    ? hookAnswerWords(row.then, doc.outputs, words, names)
    : doc.outputs
        .filter((path) => (row.then[path] ?? '').trim() !== '')
        .map((path) => {
          const value = answerValueWords(
            row.then[path] ?? '',
            words.answerByPath.get(path),
            words,
            names,
          );
          return `${answerLabel(words, path)}: ${value}`;
        });
  if (answers.length === 0) {
    return { when, then: words.hook ? 'say nothing against it' : 'answer nothing' };
  }
  return { when, then: words.hook ? answers.join(', and ') : answers.join(', ') };
}

/** The ids a table names in columns that hold a record, by the type of record. */
export function recordIdsIn(
  doc: DecisionTableDoc,
  words: RuleVocabulary,
): readonly { readonly entity: string; readonly id: string }[] {
  const found: { entity: string; id: string }[] = [];
  const add = (field: RuleField | undefined, raw: string) => {
    if (field?.kind !== 'record' || !field.record || isFormula(raw)) return;
    const id = unquoted(raw.trim());
    if (id) found.push({ entity: field.record, id });
  };
  for (const row of doc.rules) {
    for (const path of doc.inputs) {
      const cell = row.when[path];
      if (cell && cell.op !== 'expr') add(words.readByPath.get(path), cell.value);
    }
    for (const path of doc.outputs) add(words.answerByPath.get(path), row.then[path] ?? '');
  }
  return found;
}
