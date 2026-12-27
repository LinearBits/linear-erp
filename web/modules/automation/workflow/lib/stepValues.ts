import { formatQuantity } from '@erp/kit/format';
import { hasTemplate } from './actions';
import { answerText, fieldText, optionText } from './recordFields';

/**
 * A value a step uses: a fixed one, a field of the record that started the run,
 * a result of an earlier step, or a date counted from the day of the run. The
 * API stores all but the first as `{{template}}` text.
 */
export type StepValue =
  | { readonly from: 'fixed'; readonly value: string | number | boolean }
  | { readonly from: 'field'; readonly field: string }
  | { readonly from: 'step'; readonly step: string; readonly path: string }
  | { readonly from: 'today'; readonly days: number }
  | { readonly from: 'now' }
  /** Leaves a field of a record empty. */
  | { readonly from: 'nothing' }
  /** Template text none of the above says: "Order {{entity.name}}", a calculation. */
  | { readonly from: 'template'; readonly text: string };

const PATH = String.raw`[A-Za-z_]\w*(?:\.\w+|\["[^"\].]+"\])*`;
const FIELD = new RegExp(String.raw`^\{\{\s*entity\.(${PATH})\s*\}\}$`);
const STEP = new RegExp(
  String.raw`^\{\{\s*node(?:\["([^"]+)"\]|\['([^']+)'\]|\.([A-Za-z_]\w*))\.outputs(?:\.(${PATH}))?\s*\}\}$`,
);
const TODAY = /^\{\{\s*date\s*\}\}$/;
const NOW = /^\{\{\s*now\s*\}\}$/;
const SHIFTED =
  /^\{\{\s*formatDate\(\s*dateAdd\(\s*date\s*,\s*(-?\d+)\s*,\s*["']days?["']\s*\)\s*,\s*["']2006-01-02["']\s*\)\s*\}\}$/;

/** `data["order number"]` ⇄ `data.order number`: a path as template text and as the parts it names. */
const pathParts = (text: string): string => text.replace(/\["([^"]+)"\]/g, '.$1');
/** `optional` reads a part that is absent as nothing, without the note a missing field leaves on the run. */
export const pathText = (path: string, optional = false): string =>
  path
    .split('.')
    .map((part, i) => {
      if (i === 0) return part;
      const mark = optional ? '?' : '';
      return /^\w+$/.test(part) ? `.${mark}${part}` : `[${mark}"${part}"]`;
    })
    .join('');

/** The result of an earlier step a template reads, or all of its results (an empty path). */
export function stepReference(text: string): { step: string; path: string } | null {
  const match = STEP.exec(text.trim());
  return match
    ? { step: match[1] ?? match[2] ?? match[3] ?? '', path: pathParts(match[4] ?? '') }
    : null;
}

function templateValue(text: string): StepValue {
  const field = FIELD.exec(text)?.[1];
  if (field) return { from: 'field', field: pathParts(field) };
  const result = stepReference(text);
  if (result?.path) return { from: 'step', step: result.step, path: result.path };
  if (TODAY.test(text)) return { from: 'today', days: 0 };
  if (NOW.test(text)) return { from: 'now' };
  const days = SHIFTED.exec(text)?.[1];
  return days ? { from: 'today', days: Number(days) } : { from: 'template', text };
}

/** A number somebody typed, also one that is not finished ("12."); null for any other text. */
export function typedNumber(text: string): number | null {
  const trimmed = text.trim();
  return /^-?(?:\d+\.?\d*|\.\d+)$/.test(trimmed) ? Number(trimmed) : null;
}

/** A stored input as a value; null when it is a list, an object, or nothing. */
export function readStepValue(raw: unknown): StepValue | null {
  if (typeof raw === 'number' || typeof raw === 'boolean') return { from: 'fixed', value: raw };
  if (typeof raw !== 'string') return null;
  return hasTemplate(raw) ? templateValue(raw.trim()) : { from: 'fixed', value: raw };
}

/** The value of a template that may read its field as one that can be absent (`.?region`). */
export function readOptionalValue(raw: unknown): StepValue | null {
  const value =
    typeof raw === 'string'
      ? readStepValue(raw.replace(/\.\?(?=\w)/g, '.').replaceAll('[?"', '["'))
      : null;
  return value?.from === 'field' || value?.from === 'step' ? value : readStepValue(raw);
}

export const stepOutputs = (step: string, path = '', optional = false): string =>
  `{{node["${step}"].outputs${path ? `.${pathText(path, optional)}` : ''}}}`;

/** The value as the API stores it. */
export function writeStepValue(value: StepValue): string | number | boolean | null {
  switch (value.from) {
    case 'nothing':
      return null;
    case 'fixed':
      return value.value;
    case 'field':
      return `{{entity.${pathText(value.field)}}}`;
    case 'step':
      return stepOutputs(value.step, value.path);
    case 'today':
      return value.days === 0
        ? '{{date}}'
        : `{{formatDate(dateAdd(date, ${Math.trunc(value.days)}, "days"), "2006-01-02")}}`;
    case 'now':
      return '{{now}}';
    case 'template':
      return value.text;
  }
}

/** Whether the value says something: a field is chosen, a text is not blank, a number is one. */
export function isValueSet(value: StepValue | undefined): value is StepValue {
  if (!value) return false;
  switch (value.from) {
    case 'fixed':
      return typeof value.value === 'string'
        ? value.value.trim() !== ''
        : typeof value.value === 'boolean' || Number.isFinite(value.value);
    case 'field':
      return value.field !== '';
    case 'step':
      return value.step !== '' && value.path !== '';
    case 'today':
      return Number.isFinite(value.days);
    case 'now':
    case 'nothing':
      return true;
    case 'template':
      return value.text.trim() !== '';
  }
}

/** Typed, or from the calendar: such a value is never empty when a run reads it. */
export const isAlwaysThere = ({ from }: StepValue): boolean =>
  from === 'fixed' || from === 'today' || from === 'now';

const STORED_CODE = /^[a-z][a-z0-9]*(?:_[a-z0-9]+)+$|^[a-z]+$/;

/** The value in words, for a summary: "today", "Credit limit", "Confirmed". */
export function valueWords(
  value: StepValue | undefined,
  labelOf: (field: string) => string = fieldText,
): string {
  if (!isValueSet(value)) return '…';
  switch (value.from) {
    case 'fixed':
      if (typeof value.value === 'boolean') return value.value ? 'Yes' : 'No';
      if (typeof value.value === 'number') return formatQuantity(value.value);
      return STORED_CODE.test(value.value) ? optionText(value.value) : value.value;
    case 'field':
      return labelOf(value.field);
    case 'step':
      return answerText(value.path);
    case 'today':
      if (value.days === 0) return 'today';
      return value.days > 0
        ? `${value.days} ${value.days === 1 ? 'day' : 'days'} from today`
        : `${-value.days} ${value.days === -1 ? 'day' : 'days'} ago`;
    case 'now':
      return 'now';
    case 'nothing':
      return 'nothing';
    case 'template':
      return value.text;
  }
}
