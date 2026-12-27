import { CUSTOM_FIELD_PREFIX } from '@erp-platform/api/customFields';
import { answerText, fieldText, type FieldChoice, type FieldKind } from './recordFields';
import { isValueSet, valueWords, type StepValue } from './stepValues';

/** A condition as a list of comparisons, all of which or any of which must hold. */

export const COMPARISONS = [
  'equals',
  'not_equals',
  'contains',
  'not_contains',
  'gt',
  'gte',
  'lt',
  'lte',
  'is_empty',
  'is_not_empty',
] as const;
export type Comparison = (typeof COMPARISONS)[number];

export interface ConditionLine {
  /** A field of what the condition looks at: `total`, `customer.tier`. */
  readonly field: string;
  readonly compare: Comparison;
  readonly value?: StepValue | undefined;
  /** What the field holds, once known; a list is compared unlike a text. */
  readonly kind?: FieldKind | undefined;
}

export interface ConditionList {
  /** The step whose results it looks at; empty for the record that started the run. */
  readonly source: string;
  readonly match: 'all' | 'any';
  readonly lines: readonly ConditionLine[];
}

export const NO_CONDITION: ConditionList = { source: '', match: 'all', lines: [] };

export const needsValue = (compare: Comparison): boolean =>
  compare !== 'is_empty' && compare !== 'is_not_empty';

export function isComparison(value: unknown): value is Comparison {
  return (COMPARISONS as readonly unknown[]).includes(value);
}

export const isLineComplete = (line: ConditionLine): boolean =>
  line.field.trim() !== '' && (!needsValue(line.compare) || isValueSet(line.value));

// ── Comparisons in words ────────────────────────────────────────────────────

const TEXT_WORDS: Readonly<Record<Comparison, string>> = {
  equals: 'is',
  not_equals: 'is not',
  contains: 'contains',
  not_contains: 'does not contain',
  gt: 'is more than',
  gte: 'is at least',
  lt: 'is less than',
  lte: 'is at most',
  is_empty: 'is empty',
  is_not_empty: 'is filled in',
};
const DATE_WORDS: Partial<Record<Comparison, string>> = {
  gt: 'is after',
  gte: 'is on or after',
  lt: 'is before',
  lte: 'is on or before',
};

const isDateKind = (kind: FieldKind | undefined) => kind === 'date' || kind === 'datetime';

export function compareWords(compare: Comparison, kind?: FieldKind): string {
  return (isDateKind(kind) ? DATE_WORDS[compare] : undefined) ?? TEXT_WORDS[compare];
}

const BY_KIND: Readonly<Record<FieldKind, readonly Comparison[]>> = {
  text: ['equals', 'not_equals', 'contains', 'not_contains', 'is_not_empty', 'is_empty'],
  number: ['equals', 'not_equals', 'gt', 'gte', 'lt', 'lte', 'is_not_empty', 'is_empty'],
  yes_no: ['equals'],
  date: ['lt', 'lte', 'equals', 'gt', 'gte', 'is_not_empty', 'is_empty'],
  // A moment never is a day; it is before or after one.
  datetime: ['lt', 'gte', 'is_not_empty', 'is_empty'],
  data: ['contains', 'not_contains', 'is_not_empty', 'is_empty'],
  record: ['equals', 'not_equals', 'is_not_empty', 'is_empty'],
};

const IS_OR_EMPTY: readonly Comparison[] = ['equals', 'not_equals', 'is_not_empty', 'is_empty'];

/** The comparisons that make sense for a field, given what it holds; every one while that is unknown. */
export function comparisonsFor(
  field: Pick<FieldChoice, 'name' | 'kind' | 'options'> | undefined,
): readonly Comparison[] {
  const kind = field?.kind;
  if (!kind) return COMPARISONS;
  if (kind === 'text' && field.options?.length) return IS_OR_EMPTY;
  // A yes or no question of the company's own may not have been answered.
  if (kind === 'yes_no' && field.name.includes(CUSTOM_FIELD_PREFIX)) return IS_OR_EMPTY;
  return BY_KIND[kind];
}

const DAY_TEXT = /^\d{4}-\d{2}-\d{2}/;

function guessedKind({ kind, value }: ConditionLine): FieldKind | undefined {
  if (kind) return kind;
  if (value?.from === 'today' || value?.from === 'now') return 'date';
  return value?.from === 'fixed' && typeof value.value === 'string' && DAY_TEXT.test(value.value)
    ? 'date'
    : undefined;
}

export function lineWords(
  line: ConditionLine,
  labelOf: (field: string) => string = fieldText,
): string {
  const words = `${labelOf(line.field) || '…'} ${compareWords(line.compare, guessedKind(line))}`;
  return needsValue(line.compare) ? `${words} ${valueWords(line.value, labelOf)}` : words;
}

/** The condition in one sentence: "Total is more than 1,000 and Status is Confirmed". */
export function conditionWords(
  list: ConditionList,
  labelOf: (field: string) => string = list.source ? answerText : fieldText,
): string {
  return list.lines
    .map((line) => lineWords(line, labelOf))
    .join(list.match === 'any' ? ' or ' : ' and ');
}
