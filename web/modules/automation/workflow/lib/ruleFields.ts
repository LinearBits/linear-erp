import { entityNoun, humanize, startCase } from '@erp/kit/entity';
import { objects, record, strings, text } from './value';

/**
 * What a rule can read and answer, in words: the names of a rule on a record
 * or an action come from its guide (`GET /logic/{key}/guide`), those of a rule
 * that comes with the ERP from its input and output schemas.
 */

/**
 * What a field holds. `role` is one role, `roles` a list of them, `list` a
 * list of values of its own, `data` a document or a list of anything, `any` a
 * field nobody described.
 */
export type RuleFieldKind =
  | 'text'
  | 'number'
  | 'yes_no'
  | 'date'
  | 'datetime'
  | 'record'
  | 'role'
  | 'roles'
  | 'list'
  | 'data'
  | 'any';

export interface RuleOption {
  readonly value: string;
  readonly label: string;
}

export interface RuleField {
  /** The whole name in the rule: `total`, `customer.tier`, `set.priority`. */
  readonly path: string;
  readonly label: string;
  readonly kind: RuleFieldKind;
  /** The type of the record an id field points at. */
  readonly record?: string | undefined;
  readonly options?: readonly RuleOption[] | undefined;
  readonly description?: string | undefined;
  /** Values to suggest; others are right too. */
  readonly examples?: readonly string[] | undefined;
  /** The fields of a document whose content is known, each by its whole name. */
  readonly parts?: readonly RuleField[] | undefined;
}

export interface RuleFieldGroup {
  /** Starts the names of its fields; empty for the record's own. */
  readonly name: string;
  readonly label: string;
  readonly fields: readonly RuleField[];
  /** The type of record whose fields these are. */
  readonly record?: string | undefined;
}

export interface RuleVocabulary {
  readonly reads: readonly RuleFieldGroup[];
  readonly answers: readonly RuleField[];
  /** A name that is not listed may be right too. */
  readonly loose: boolean;
  /** A rule on a record or an action: its answers refuse, ask for a role and fill in fields. */
  readonly hook: boolean;
  /** The type of record the rule is asked about; empty when it is about none the person may open. */
  readonly about: string;
  /** Where the record keeps its status, for a rule that is asked when that changes. */
  readonly statusField: string;
  readonly readByPath: ReadonlyMap<string, RuleField>;
  readonly answerByPath: ReadonlyMap<string, RuleField>;
}

export const ANSWER_ALLOWED = 'allowed';
export const ANSWER_MESSAGE = 'message';
export const ANSWER_ROLE = 'require_role';
export const FILL_PREFIX = 'set.';
export const TODAY_FIELD = 'now.date';

const KINDS: Readonly<Record<string, RuleFieldKind>> = {
  text: 'text',
  number: 'number',
  yes_no: 'yes_no',
  date: 'date',
  datetime: 'datetime',
  record: 'record',
  data: 'data',
};

const HOOK_ROLE_KINDS: Readonly<Record<string, RuleFieldKind>> = {
  'user.role': 'role',
  'user.roles': 'roles',
  [ANSWER_ROLE]: 'roles',
};

/** Id fields of the built-in rules, whose schemas do not say which record they name. */
const SCHEMA_RECORDS: Readonly<Record<string, string>> = {
  customer_id: 'Customer',
  customer_group_id: 'CustomerGroup',
  product_id: 'Product',
  variant_id: 'ProductVariant',
  price_list_id: 'PriceList',
  warehouse_id: 'Warehouse',
  supplier_id: 'Vendor',
  vendor_id: 'Vendor',
  employee_id: 'Employee',
  cashier_id: 'Employee',
  register_id: 'Register',
  session_id: 'CashierSession',
  sale_id: 'Sale',
  invoice_id: 'Invoice',
  leave_type_id: 'LeaveType',
};

const optionsOf = (values: readonly string[]): readonly RuleOption[] =>
  values.map((value) => ({ value, label: humanize(value) }));

export function vocabulary(
  reads: readonly RuleFieldGroup[],
  answers: readonly RuleField[],
  {
    loose = false,
    hook = false,
    about = '',
    statusField = '',
  }: Partial<Pick<RuleVocabulary, 'loose' | 'hook' | 'about' | 'statusField'>> = {},
): RuleVocabulary {
  return {
    reads: reads.filter((group) => group.fields.length > 0),
    answers,
    loose,
    hook,
    about,
    statusField,
    readByPath: new Map(reads.flatMap((g) => g.fields.map((field) => [field.path, field]))),
    answerByPath: new Map(answers.map((field) => [field.path, field])),
  };
}

function guideField(raw: Record<string, unknown>, prefix: string): RuleField | null {
  const name = text(raw['name']);
  if (name === '') return null;
  const path = prefix ? `${prefix}.${name}` : name;
  const options = strings(raw['options']);
  const entity = text(raw['record']);
  return {
    path,
    label: text(raw['label']) || humanize(name),
    kind: HOOK_ROLE_KINDS[path] ?? KINDS[text(raw['kind'])] ?? 'text',
    ...(entity ? { record: entity } : {}),
    ...(options.length > 0 ? { options: optionsOf(options) } : {}),
  };
}

/** `GET /logic/{key}/guide` as the vocabulary of a rule on a record or an action. */
export function parseRuleGuide(raw: unknown): RuleVocabulary {
  const body = record(raw);
  const groups = objects<Record<string, unknown>>(body['reads']).map((group): RuleFieldGroup => {
    const name = text(group['name']);
    const entity = text(group['record']);
    return {
      name,
      label: text(group['label']) || humanize(name),
      ...(entity ? { record: entity } : {}),
      fields: objects<Record<string, unknown>>(group['fields'])
        .map((field) => guideField(field, name))
        .filter((field): field is RuleField => field !== null),
    };
  });
  // The names a change is told by are the record's own fields.
  const own = groups[0]?.name === '' ? groups[0].fields : [];
  const reads = groups.map((group) => ({
    ...group,
    fields: group.fields.map((field) =>
      field.path === 'changed_fields'
        ? {
            ...field,
            kind: 'list' as const,
            options: own.map((f) => ({ value: f.path, label: f.label })),
          }
        : field,
    ),
  }));
  const answers = objects<Record<string, unknown>>(body['answers'])
    .map((field) => guideField(field, ''))
    .filter((field): field is RuleField => field !== null);
  return vocabulary(reads, answers, {
    loose: body['loose'] === true,
    hook: true,
    // An action that makes a new record names its type, but no record to start from.
    about: groups.find((group) => group.name === '' && group.record)?.record ?? '',
    statusField: text(body['statusField']),
  });
}

const isRoleName = (name: string) => name === 'role' || name.endsWith('_role');

/** Whether a text input names a record or a role, which somebody chooses: no made-up text stands for one. */
export const isChosenInput = (name: string): boolean =>
  SCHEMA_RECORDS[name] !== undefined || isRoleName(name);

function schemaKind(name: string, property: Record<string, unknown>): RuleFieldKind {
  const format = text(property['format']);
  switch (text(property['type'])) {
    case 'number':
    case 'integer':
      return 'number';
    case 'boolean':
      return 'yes_no';
    case 'array':
    case 'object':
      return 'data';
    default:
      if (format === 'date') return 'date';
      if (format === 'date-time') return 'datetime';
      if (SCHEMA_RECORDS[name]) return 'record';
      return isRoleName(name) && !Array.isArray(property['enum']) ? 'role' : 'text';
  }
}

/** The server says True and False where the table and the forms say Yes and No. */
const yesNoWords = (description: string): string =>
  description
    .replaceAll(/\btrue\b/gi, '“Yes”')
    .replaceAll(/\bfalse\b/gi, '“No”')
    .replaceAll(/\bBlank\b/g, 'Empty');

/** The fields a JSON schema declares, in its order. `within` starts the names of a document's own fields. */
export function schemaRuleFields(schema: unknown, within = ''): RuleField[] {
  return Object.entries(record(record(schema)['properties'])).map(([name, raw]) => {
    const property = record(raw);
    const kind = schemaKind(name, property);
    const options = strings(property['enum']);
    const examples = strings(property['examples']);
    const said = text(property['description']);
    const description = kind === 'yes_no' ? yesNoWords(said) : said;
    const entity = kind === 'record' ? SCHEMA_RECORDS[name] : undefined;
    const path = `${within}${name}`;
    const parts = schemaRuleFields(property, `${path}.`);
    return {
      path,
      label: text(property['title']) || (entity ? humanize(name.slice(0, -3)) : humanize(name)),
      kind,
      ...(entity ? { record: entity } : {}),
      ...(options.length > 0 ? { options: optionsOf(options) } : {}),
      ...(examples.length > 0 ? { examples } : {}),
      ...(description ? { description } : {}),
      ...(parts.length > 0 ? { parts } : {}),
    };
  });
}

/** The vocabulary of a rule that comes with the ERP, or of a table made for workflows (`loose`). */
export function schemaVocabulary(
  inputs: readonly RuleField[],
  outputs: readonly RuleField[],
  loose: boolean,
): RuleVocabulary {
  const details = inputs.flatMap(({ path, label, parts }) =>
    parts ? [{ name: path, label, fields: parts }] : [],
  );
  return vocabulary(
    [
      {
        name: '',
        label: 'What the rule is told',
        fields: inputs.filter((field) => !field.parts),
      },
      ...details,
    ],
    outputs,
    { loose },
  );
}

/**
 * The words with the columns a table of the rule has beyond them: a step of
 * the rule may work something out before the table reads it.
 */
export function withColumns(
  words: RuleVocabulary,
  inputs: readonly string[],
  outputs: readonly string[],
): RuleVocabulary {
  const reads = inputs.filter((path) => !words.readByPath.has(path)).map(unlistedField);
  const answers = outputs.filter((path) => !words.answerByPath.has(path)).map(unlistedField);
  if (reads.length === 0 && answers.length === 0) return words;
  return vocabulary(
    [...words.reads, { name: '', label: 'Also in this table', fields: reads }],
    [...words.answers, ...answers],
    words,
  );
}

export const EMPTY_VOCABULARY = vocabulary([], [], { loose: true });

/** A field the vocabulary does not list, named after its path. */
export function unlistedField(path: string): RuleField {
  const parts = path.split('.');
  return { path, label: humanize(parts.join(' ')), kind: 'any' };
}

/** The label of a field with its group in front when it is not the record's own: "Customer: Tier". */
export function readLabel(words: RuleVocabulary, path: string): string {
  const field = words.readByPath.get(path);
  if (!field) return unlistedField(path).label;
  const group = words.reads.find((g) => g.name !== '' && g.fields.includes(field));
  return group ? `${group.label}: ${field.label}` : field.label;
}

/** An answer's name in plain words. */
export function answerLabel(words: RuleVocabulary, path: string): string {
  if (words.hook) {
    if (path === ANSWER_ALLOWED) return 'Decision';
    if (path === ANSWER_MESSAGE) return 'Message when refused';
    if (path === ANSWER_ROLE) return 'Ask for a role';
  }
  const label =
    words.answerByPath.get(path)?.label ?? unlistedField(path.replace(FILL_PREFIX, '')).label;
  return words.hook && path.startsWith(FILL_PREFIX) ? `Fill in ${label}` : label;
}

const HOOK_ANSWERS: Readonly<Record<string, string>> = {
  [ANSWER_ALLOWED]: '“No” refuses: it is not done. “Yes” lets it go on.',
  [ANSWER_MESSAGE]: 'The person reads it when the rule refuses.',
  [ANSWER_ROLE]: 'Only somebody with this role may do it. Everybody else is refused.',
};

/** What happens because of an answer; empty when nobody described it. */
export function answerMeaning(words: RuleVocabulary, path: string): string {
  if (!words.hook) return words.answerByPath.get(path)?.description ?? '';
  return path.startsWith(FILL_PREFIX)
    ? 'The field gets this value, in place of what was typed.'
    : (HOOK_ANSWERS[path] ?? '');
}

const KIND_WORDS: Readonly<Record<RuleFieldKind, string>> = {
  text: 'Text',
  number: 'Number',
  yes_no: 'Yes or no',
  date: 'Date',
  datetime: 'Date and time',
  record: 'Record',
  role: 'Role',
  roles: 'Roles',
  list: 'List',
  data: 'List or details',
  any: 'Any value',
};

/** What a field holds, for the list it is chosen from. */
export function kindWords(field: RuleField): string {
  if (field.kind === 'record' && field.record) return startCase(entityNoun(field.record));
  if (field.options && field.kind === 'text') return 'Choice';
  return KIND_WORDS[field.kind];
}
