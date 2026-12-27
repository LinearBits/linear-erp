import {
  TODAY_FIELD,
  type RuleField,
  type RuleFieldGroup,
  type RuleVocabulary,
} from '../lib/ruleFields';
import { formulaOf, formulaText, isFormula, NUMBER_TEXT, splitList, unquoted } from './cells';
import {
  ANY_VALUE,
  conditionSource,
  isDayOp,
  LIST_OPS,
  needsValue,
  rangeEnds,
  readCondition,
  type ConditionOp,
  type DecisionCellCondition,
} from './conditions';
import { answerProblem, answerSource, isField } from './literals';

/**
 * How a cell of a decision table is put together by its controls: moving from
 * one comparison to another without losing what was typed, days counted from
 * today, and the ways to say what an answer holds.
 */

function sourceOrBlank(cell: DecisionCellCondition): string {
  try {
    return conditionSource(cell);
  } catch {
    return '';
  }
}

function carried(from: DecisionCellCondition, op: ConditionOp): string {
  if (isFormula(from.value) || isDayOp(from.op) !== isDayOp(op)) return '';
  if (from.op === op || (LIST_OPS.has(op) && LIST_OPS.has(from.op))) return from.value;
  const one =
    from.op === 'between'
      ? rangeEnds(from.value)[0]
      : LIST_OPS.has(from.op)
        ? (splitList(from.value)[0] ?? '')
        : from.value;
  if (op !== 'between') return one;
  return NUMBER_TEXT.test(one.trim()) ? `${one.trim()}..` : '';
}

/**
 * The condition with another comparison, against a field when `withField`. The
 * value stays where it still says something. An expression starts from what
 * the cell said before, and gives it back when a comparison can say it.
 */
export function changeOp(
  cell: DecisionCellCondition,
  op: ConditionOp,
  withField = false,
): DecisionCellCondition {
  if (op === 'expr') return cell.op === 'expr' ? cell : { op, value: sourceOrBlank(cell) };
  if (!needsValue(op)) return { op, value: '' };
  const from = cell.op === 'expr' ? (readCondition(cell.value) ?? ANY_VALUE) : cell;
  if (withField) return { op, value: isFormula(from.value) ? from.value : formulaText('') };
  return { op, value: carried(from, op) };
}

const DAY_KINDS: ReadonlySet<string> = new Set(['date', 'datetime']);

/** Whether two fields hold what can be compared, or put in each other's place. */
function sameKind(field: RuleField, other: RuleField): boolean {
  if (field.path === other.path || other.kind === 'data' || other.kind === 'list') return false;
  if (field.kind === 'any' || other.kind === 'any') return true;
  if (field.kind === 'record') return other.kind === 'record' && other.record === field.record;
  if (DAY_KINDS.has(field.kind)) return DAY_KINDS.has(other.kind);
  return field.kind === other.kind;
}

/** The fields a cell of `field` can be compared with, or filled from, in their groups. */
export const likeFields = (words: RuleVocabulary, field: RuleField): readonly RuleFieldGroup[] =>
  words.reads
    .map((group) => ({ ...group, fields: group.fields.filter((other) => sameKind(field, other)) }))
    .filter((group) => group.fields.length > 0);

/** A day as the controls hold it: a date, today, or a number of days before or after it. */
export type DayMode = 'date' | 'today' | 'ago' | 'ahead';

export interface DayParts {
  readonly mode: DayMode;
  readonly date: string;
  /** Blank while the number is not typed yet. */
  readonly days: string;
}

const DAY_SHIFT = /^today([+-])(\d*)$/;

export function dayParts(value: string): DayParts {
  const text = value.trim();
  if (text === 'today') return { mode: 'today', date: '', days: '' };
  const shift = DAY_SHIFT.exec(text);
  if (shift) return { mode: shift[1] === '-' ? 'ago' : 'ahead', date: '', days: shift[2] ?? '' };
  return { mode: 'date', date: unquoted(text), days: '' };
}

export function dayValue({ mode, date, days }: DayParts): string {
  if (mode === 'today') return 'today';
  if (mode === 'date') return date;
  return `today${mode === 'ago' ? '-' : '+'}${days.replaceAll(/\D/g, '').slice(0, 4)}`;
}

const DAY_FORMAT = '"%Y-%m-%d"';
const DAY_FORMULA = new RegExp(
  `^d\\(now\\.date\\)\\.(add|sub)\\((\\d*), "d"\\)\\.format\\(${DAY_FORMAT}\\)$`,
);

/** The day a formula of an answer makes, or null when it makes anything else. */
export function answerDay(raw: string): DayParts | null {
  if (!isFormula(raw)) return raw.trim() === '' ? null : dayParts(raw);
  const formula = formulaOf(raw).trim();
  if (formula === TODAY_FIELD) return { mode: 'today', date: '', days: '' };
  const shift = DAY_FORMULA.exec(formula);
  return shift
    ? { mode: shift[1] === 'sub' ? 'ago' : 'ahead', date: '', days: shift[2] ?? '' }
    : null;
}

/** The answer cell for a day. The engine keeps a day as text, so a moved one is written out. */
export function dayAnswer(parts: DayParts): string {
  if (parts.mode === 'today') return formulaText(TODAY_FIELD);
  if (parts.mode === 'date') return parts.date;
  const days = parts.days.replaceAll(/\D/g, '').slice(0, 4);
  const move = parts.mode === 'ago' ? 'sub' : 'add';
  return formulaText(`d(now.date).${move}(${days}, "d").format(${DAY_FORMAT})`);
}

/** Whether an answer counts days from today but does not say how many. */
export const daysMissing = (raw: string): boolean => {
  const day = answerDay(raw);
  return day !== null && (day.mode === 'ago' || day.mode === 'ahead') && day.days === '';
};

/** How an answer cell says what it holds. A blank one says nothing. */
export type AnswerMode = 'value' | 'field' | 'formula' | DayMode;

/** The mode of a cell. A name that is no field of the rule's is a formula like any other. */
export function answerMode(raw: string, field: RuleField, words: RuleVocabulary): AnswerMode {
  const plain = DAY_KINDS.has(field.kind) ? 'date' : 'value';
  if (!isFormula(raw)) return plain === 'date' ? (answerDay(raw)?.mode ?? plain) : plain;
  const day = plain === 'date' ? answerDay(raw) : null;
  if (day) return day.mode;
  const formula = formulaOf(raw).trim();
  return formula === '' || (isField(formula) && words.readByPath.has(formula))
    ? 'field'
    : 'formula';
}

/** The cell once it says what it holds in another way. A formula starts from what was there. */
export function changeAnswer(raw: string, mode: AnswerMode): string {
  switch (mode) {
    case 'field':
      return formulaText('');
    case 'formula':
      return formulaText(answerProblem(raw) === null ? answerSource(raw) : '');
    case 'today':
    case 'ago':
    case 'ahead':
      return dayAnswer({ mode, date: '', days: '' });
    default:
      return '';
  }
}
