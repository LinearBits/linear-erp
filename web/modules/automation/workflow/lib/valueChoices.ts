import { sameRecordType } from '@erp/components/automationIndex';
import { entityNoun, humanize } from '@erp/kit/entity';
import type { Choice } from '../components/ChoicePicker';
import { findField, type FieldChoice } from './recordFields';
import { STARTED_FOR, STARTED_FOR_NAME } from './startRecord';
import type { StepResults } from './stepOutputs';
import {
  readStepValue,
  stepOutputs,
  valueWords,
  writeStepValue,
  type StepValue,
} from './stepValues';

/** What the text, values and conditions of a step can read, by the names people know it by. */
export interface ReadableValues {
  /** The type of the record the run is about; empty when it is about none, or about any. */
  readonly recordType: string;
  readonly fields: readonly FieldChoice[];
  /** The kind of record a person starts the workflow for: the run knows which one, not its fields. */
  readonly startedFor: string;
  /** The steps before this one that answer something. */
  readonly results: readonly StepResults[];
}

export const NOTHING_READABLE: ReadableValues = {
  recordType: '',
  fields: [],
  startedFor: '',
  results: [],
};

/** The person and the moment, which every run has. */
const ABOUT_THE_RUN: readonly (readonly [string, string])[] = [
  ['{{user.name}}', 'Name of the person who started it'],
  ['{{user.email}}', 'Email of the person who started it'],
  ['{{date}}', 'Today’s date'],
  ['{{time}}', 'The time'],
  ['{{tenant.name}}', 'Name of the workspace'],
];
const RUN_GROUP = 'Person and time';
const STARTED_WORDS: Readonly<Record<string, string>> = {
  [STARTED_FOR]: 'The record it is started for',
  [STARTED_FOR_NAME]: 'Name or number of the record it is started for',
};
export const STARTER = '{{user.id}}';
const STARTER_WORDS = 'The person who started it';

export const recordTitle = (recordType: string): string =>
  recordType ? humanize(entityNoun(recordType)) : 'The record';

const EVERY_DATE: ReadonlySet<string> = new Set(['date', 'datetime']);

/** Whether a value of `field` can stand where `target` is asked for. */
export function fits(
  field: FieldChoice,
  target: Pick<FieldChoice, 'kind' | 'record'> | undefined,
): boolean {
  const { kind } = field;
  if (!target?.kind || !kind) return true;
  switch (target.kind) {
    case 'number':
    case 'yes_no':
    case 'data':
      return kind === target.kind;
    case 'date':
    case 'datetime':
      return EVERY_DATE.has(kind);
    case 'record':
      return (
        kind === 'record' &&
        (!field.record || !target.record || sameRecordType(field.record, target.record))
      );
    case 'text':
      return kind !== 'data';
  }
}

/** What a run knows of the record it was started for, where `target` can take it. */
function startedForChoices(
  startedFor: string,
  target: Pick<FieldChoice, 'kind' | 'record'> | undefined,
): readonly Choice[] {
  if (!startedFor) return [];
  const group = recordTitle(startedFor);
  const noun = entityNoun(startedFor);
  if (target?.kind === 'record')
    return !target.record || sameRecordType(target.record, startedFor)
      ? [{ value: STARTED_FOR, label: `The ${noun} it is started for`, group }]
      : [];
  return !target?.kind || target.kind === 'text'
    ? [{ value: STARTED_FOR_NAME, label: `Name or number of the ${noun}`, group }]
    : [];
}

/** A text that names a customer by its field gets the id of the customer, not the name. */
const inText = (field: FieldChoice, words: string): string =>
  field.kind === 'record' ? `${words} (id)` : words;

/** Every field of the record and of earlier steps that can stand for `target`, as template text. */
export function valueChoices(
  { recordType, fields, startedFor, results }: ReadableValues,
  target?: Pick<FieldChoice, 'kind' | 'record'>,
): readonly Choice[] {
  const itself = (type: string) =>
    Boolean(type) && target?.kind === 'record' && sameRecordType(target.record ?? '', type);
  const labelOf = (field: FieldChoice) =>
    target?.kind === 'text' ? inText(field, field.label) : field.label;
  const own = recordTitle(recordType);
  return [
    ...startedForChoices(startedFor, target),
    ...(itself(recordType)
      ? [{ value: '{{entity.id}}', label: `This ${entityNoun(recordType)}`, group: own }]
      : []),
    ...fields
      .filter((field) => fits(field, target) && !(itself(recordType) && field.name === 'id'))
      .map((field) => ({
        value: String(writeStepValue({ from: 'field', field: field.name })),
        label: labelOf(field),
        group: own,
      })),
    ...results.flatMap((step): Choice[] => [
      ...(itself(step.recordType)
        ? [
            {
              value: stepOutputs(step.id, 'record.id'),
              label: `The ${entityNoun(step.recordType)} itself`,
              group: step.title,
            },
          ]
        : []),
      ...step.fields
        .filter(
          (field) =>
            fits(field, target) && !(itself(step.recordType) && field.name === 'record.id'),
        )
        .map((field) => ({
          value: stepOutputs(step.id, field.name),
          label: labelOf(field),
          group: step.title,
        })),
    ]),
  ];
}

/** What a text can hold: the fields, then who started the run and when. */
export function textChoices(values: ReadableValues): readonly Choice[] {
  const named = findField(values.fields, 'name');
  return [
    ...(named || !values.recordType
      ? []
      : [
          {
            value: '{{entity.name}}',
            label: 'Name or number',
            group: recordTitle(values.recordType),
          },
        ]),
    ...valueChoices(values, { kind: 'text' }),
    ...ABOUT_THE_RUN.map(([value, label]) => ({ value, label, group: RUN_GROUP })),
  ];
}

/** The field a value reads, of the record or of an earlier step's answer. */
export function readField(
  value: StepValue | null | undefined,
  { fields, results }: ReadableValues,
): FieldChoice | undefined {
  if (value?.from === 'field') return findField(fields, value.field);
  return value?.from === 'step'
    ? findField(results.find(({ id }) => id === value.step)?.fields, value.path)
    : undefined;
}

/** What a value that reads something is called; empty when nobody named it. */
export function referenceWords(value: StepValue, values: ReadableValues): string {
  const field = readField(value, values);
  switch (value.from) {
    case 'field':
      return field?.label ?? (value.field === 'name' ? 'Name or number' : '');
    case 'step': {
      const step = values.results.find(({ id }) => id === value.step);
      return step && field ? `${field.label} (${step.title})` : '';
    }
    case 'today':
      return value.days === 0 ? 'Today’s date' : '';
    case 'template':
      if (value.text === STARTER) return STARTER_WORDS;
      if (Object.hasOwn(STARTED_WORDS, value.text)) return STARTED_WORDS[value.text]!;
      return ABOUT_THE_RUN.find(([text]) => text === value.text)?.[1] ?? '';
    default:
      return '';
  }
}

/** A text in one line of plain words, where nothing more is known about its fields: "Order ‹Order number›". */
export function plainText(text: string): string {
  return text
    .split(/(\{\{[\s\S]*?\}\})/)
    .map((part) => {
      if (!part.startsWith('{{')) return part;
      const value = readStepValue(part);
      if (!value) return '…';
      const known = referenceWords(value, NOTHING_READABLE);
      if (known) return `‹${known}›`;
      return value.from === 'template' ? '…' : `‹${valueWords(value)}›`;
    })
    .join('')
    .trim();
}

export interface TextPart {
  readonly text: string;
  /** The part stands for something the run fills in. */
  readonly filled: boolean;
}

/** A text as it reads: "Order " and the name of the field that follows it. */
export function textParts(text: string, values: ReadableValues): readonly TextPart[] {
  return text
    .split(/(\{\{[\s\S]*?\}\})/)
    .filter(Boolean)
    .map((part) => {
      if (!part.startsWith('{{')) return { text: part, filled: false };
      const value = readStepValue(part);
      const words = value && referenceWords(value, values);
      const field = readField(value, values);
      return { text: words ? (field ? inText(field, words) : words) : part, filled: true };
    });
}
