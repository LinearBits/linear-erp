import {
  isLineComplete,
  needsValue,
  type Comparison,
  type ConditionLine,
  type ConditionList,
} from './conditions';
import { WorkflowGraphError } from './errors';
import { fieldText, type FieldChoice, type FieldKind } from './recordFields';
import {
  isAlwaysThere,
  pathText,
  stepOutputs,
  typedNumber,
  writeStepValue,
  type StepValue,
} from './stepValues';

/** A condition as one expression. */
export interface ConditionExpression {
  readonly cel_expression: string;
  /** What the names of the expression are read from: a step's results, or one value for each name. */
  readonly input?: string | Readonly<Record<string, string>> | undefined;
}

/** Names an expression cannot use on their own; the server reads them from `input`. */
const RESERVED: ReadonlySet<string> = new Set(
  (
    'input entity as break const continue else false for function if import in let loop package ' +
    'namespace null return true var void while bool bytes double duration dyn int list map ' +
    'null_type string timestamp type uint size has matches'
  ).split(' '),
);

function expressionName(field: string): string {
  const root = field.split('.')[0] ?? '';
  return `${RESERVED.has(root) ? 'input.' : ''}${pathText(field)}`;
}

/** A typed value as what the field holds: "1000" is a number for an amount. */
function typedValue(
  value: string | number | boolean | null,
  kind: FieldKind | undefined,
): string | number | boolean | null {
  if (typeof value !== 'string') return value;
  if (kind === 'number') return typedNumber(value) ?? value;
  if (kind === 'yes_no' && (value === 'true' || value === 'false')) return value === 'true';
  return value;
}

const literal = (value: string | number | boolean | null): string =>
  typeof value === 'string' ? JSON.stringify(value) : String(value);

/** The value's name when it is a field of what the condition looks at. */
function ownField(value: StepValue, source: string): string {
  if (value.from === 'field' && !source) return value.field;
  return value.from === 'step' && value.step === source ? value.path : '';
}

const isInside = (field: string): boolean => field.includes('.');
const isPlain = (field: string): boolean => /^[\w.]+$/.test(field);

/** How an expression calls the fields it compares. */
interface Names {
  own(field: string): string;
  /** Checks that a field is there before it is read. */
  present(field: string): readonly string[];
  /** A value from somewhere else than what the condition looks at. */
  other(value: StepValue): string;
}

/**
 * The fields by their stored names. A name on its own is empty when the record
 * lacks it; one read from another (`custom_fields.region`, `input.type`) stops
 * the run unless the expression asks for it first.
 */
const storedNames: Names = {
  own: expressionName,
  present: (field) => {
    const parts = field.split('.');
    const first = RESERVED.has(parts[0] ?? '') ? 1 : 2;
    return parts
      .slice(first - 1)
      .map((_, i) => `has(${expressionName(parts.slice(0, i + first).join('.'))})`);
  },
  other: (value) => literal(writeStepValue(value)),
};

/**
 * A name of its own for everything the expression reads, spelled out in
 * `input`. A value of another record arrives as data that way: pasted into the
 * expression, a quote inside a customer's name would break it.
 */
function namesOfTheirOwn(source: string, input: Record<string, string>): Names {
  const name = (wanted: string, template: string): string => {
    const known = Object.keys(input).find((key) => input[key] === template);
    if (known) return expressionName(known);
    const base = wanted.replace(/\W+/g, '_').replace(/^(?=\d)/, '_');
    let free = base;
    for (let n = 2; Object.hasOwn(input, free); n += 1) free = `${base}_${n}`;
    input[free] = template;
    return expressionName(free);
  };
  const last = (path: string) => path.split('.').at(-1) ?? path;
  const read = (step: string, path: string) =>
    step ? stepOutputs(step, path, true) : `{{entity.${pathText(path, true)}}}`;
  return {
    own: (field) => name(last(field), read(source, field)),
    present: () => [],
    other: (value) => {
      if (value.from === 'field') return name(`other_${last(value.field)}`, read('', value.field));
      if (value.from === 'step')
        return name(`other_${last(value.path)}`, read(value.step, value.path));
      return name('other_value', String(writeStepValue(value)));
    },
  };
}

/** Whether a line can only be said with names of its own. */
function needsNames({ field, compare, value }: ConditionLine, source: string): boolean {
  if (!isPlain(field)) return true;
  if (!needsValue(compare) || !value || isAlwaysThere(value)) return false;
  const own = ownField(value, source);
  if (!own || !isPlain(own)) return true;
  // Two fields that are both empty are equal, also when neither is there.
  return (compare === 'equals' || compare === 'not_equals') && (isInside(field) || isInside(own));
}

const SIGNS: Partial<Record<Comparison, string>> = {
  gt: '>',
  gte: '>=',
  lt: '<',
  lte: '<=',
};

function comparedWith(value: StepValue, kind: FieldKind | undefined, names: Names): string {
  if (value.from === 'fixed') return literal(typedValue(value.value, kind));
  return isAlwaysThere(value) ? `"${writeStepValue(value)}"` : names.other(value);
}

const negated = (parts: readonly string[]): string[] => [`!(${parts.join(' && ')})`];

/** One comparison as expression text; more than one part needs brackets inside an "or". */
function lineParts(line: ConditionLine, source: string, names: Names): readonly string[] {
  const { compare, kind, value } = line;
  const name = names.own(line.field);
  const present = names.present(line.field);
  if (compare === 'is_empty' || compare === 'is_not_empty') {
    const filled =
      kind === 'data'
        ? [...present, `${name} != null`, `size(${name}) > 0`]
        : [...present, `${name} != ""`];
    if (compare === 'is_not_empty') return filled;
    return filled.length > 1 ? negated(filled) : [`${name} == ""`];
  }
  const own = value ? ownField(value, source) : '';
  const other = own ? names.own(own) : comparedWith(value!, kind, names);
  if (compare === 'equals') return [...present, `${name} == ${other}`];
  if (compare === 'not_equals')
    return present.length > 0
      ? negated([...present, `${name} == ${other}`])
      : [`${name} != ${other}`];
  // Nothing is neither more nor less than something, and holds no text.
  const filled = [
    ...present,
    `${name} != null`,
    ...(own ? names.present(own) : []),
    ...(value?.from === 'field' || value?.from === 'step' ? [`${other} != null`] : []),
  ];
  if (compare === 'contains' || compare === 'not_contains') {
    const holds = kind === 'data' ? `${other} in ${name}` : `${name}.contains(${other})`;
    return compare === 'contains' ? [...filled, holds] : negated([...filled, holds]);
  }
  return [...filled, `${name} ${SIGNS[compare]} ${other}`];
}

/** The finished lines of a condition as one expression, for the server and for the text editor. */
export function conditionExpression({ source, match, lines }: ConditionList): ConditionExpression {
  const finished = lines.filter(isLineComplete);
  const values: Record<string, string> = {};
  const named = finished.some((line) => needsNames(line, source));
  const names = named ? namesOfTheirOwn(source, values) : storedNames;
  const parts = finished.map((line) => lineParts(line, source, names));
  const input = named ? values : source ? stepOutputs(source) : undefined;
  return {
    cel_expression:
      match === 'any' && parts.length > 1
        ? parts
            .map((part) => (part.length > 1 ? `(${part.join(' && ')})` : part.join('')))
            .join(' || ')
        : parts.flat().join(' && '),
    ...(input ? { input } : {}),
  };
}

const QUOTED = /\{\{[\s\S]*?\}\}|"(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*'/g;
const NAMES = /(?:^|[^\w.])(?:(?:input|entity)\.)?([A-Za-z_]\w*)/g;

/**
 * The spelled-out input of an expression somebody edits, with the fields of the
 * record the text has come to use: a name the input lacks would read as empty.
 */
export function withUsedFields(
  input: Readonly<Record<string, unknown>>,
  expression: string,
  fields: readonly FieldChoice[],
): Readonly<Record<string, unknown>> {
  const roots = new Set(fields.map(({ name }) => name.split('.')[0]));
  const used = Array.from(expression.replace(QUOTED, ' ').matchAll(NAMES), ([, name]) => name!);
  const added = used.filter((name) => roots.has(name) && !Object.hasOwn(input, name));
  return added.length === 0
    ? input
    : {
        ...input,
        ...Object.fromEntries(
          added.map((field) => [field, writeStepValue({ from: 'field', field })]),
        ),
      };
}

function requireComplete(list: ConditionList): void {
  const unfinished = list.lines.find((line) => !isLineComplete(line));
  if (!unfinished) return;
  throw new WorkflowGraphError(
    unfinished.field.trim()
      ? `Choose what “${fieldText(unfinished.field)}” is compared with, or remove that line`
      : 'Choose a field for every line of the condition, or remove the empty line',
  );
}

/**
 * The inputs a condition is stored in. A single comparison is stored as field,
 * operator and value, which the server compares as what they are: money to the
 * last digit, days as days. Several become one expression.
 */
export function writeCondition(list: ConditionList): Record<string, unknown> {
  requireComplete(list);
  const [only] = list.lines;
  if (!only) return {};
  if (list.lines.length > 1) return { ...conditionExpression(list) };
  return {
    field: only.field.trim(),
    operator: only.compare,
    ...(needsValue(only.compare)
      ? { value: typedValue(writeStepValue(only.value!), only.kind) }
      : {}),
    ...(list.source ? { input: stepOutputs(list.source) } : {}),
  };
}
