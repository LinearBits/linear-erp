import { objects, record, text } from '../lib/value';
import {
  cellText,
  formulaOf,
  formulaText,
  isExactNumber,
  isFormula,
  listItem,
  MAX_NUMBER_DIGITS,
  NUMBER_TEXT,
  searchText,
  splitList,
  unquoted,
} from './cells';
import {
  CONDITION_OPS,
  parseDecisionTableDoc,
  type ConditionOp,
  type DecisionCellCondition,
  type DecisionRuleRow,
  type DecisionTableDoc,
} from './model';

/**
 * The codec between the editor's grid and the document the backend stores,
 * validates and evaluates: a JDM graph (`{ nodes, edges }`) of a request node,
 * one decision table node and a response node.
 *
 * A grid cell becomes an expression of the rule engine. A condition tests the
 * column's field (`>= 100`, `== "gold"`, `in ["US", "CA"]`,
 * `contains($, "PRO")`, or nothing for any value) and an output is a literal.
 * A formula cell holds an expression of the engine as it is written and is
 * stored and read back unchanged: any stored cell the grid has no condition
 * or literal for opens as one.
 * The engine reads no escapes inside a text literal, so text is quoted with
 * whichever of `"`, `'` and `` ` `` it does not hold. It also takes a column's
 * field as an expression, so a name it would compute (`a-b`) or cannot read
 * (`in`, `1st`) is refused rather than stored as a column that never matches.
 */

export interface JdmDocument {
  readonly nodes: readonly Readonly<Record<string, unknown>>[];
  readonly edges: readonly Readonly<Record<string, unknown>>[];
}

/** A stored table as the grid shows it, or why the grid cannot show it. */
export type StoredTable =
  | { readonly doc: DecisionTableDoc; readonly reason?: undefined }
  | { readonly doc?: undefined; readonly reason: string };

const REQUEST_NODE = 'inputNode';
const TABLE_NODE = 'decisionTableNode';
const RESPONSE_NODE = 'outputNode';
const TABLE_KEYS: ReadonlySet<string> = new Set(['hitPolicy', 'inputs', 'outputs', 'rules']);
const FIELD = /^[A-Za-z_][A-Za-z0-9_]*(\.[A-Za-z_][A-Za-z0-9_]*)*$/;
const RESERVED: ReadonlySet<string> = new Set(['true', 'false', 'null', 'and', 'or', 'not', 'in']);
const KEYWORDS: ReadonlySet<string> = new Set(['true', 'false', 'null']);
const ORDERING: ReadonlySet<ConditionOp> = new Set<ConditionOp>(['>', '>=', '<', '<=']);

const reservedPart = (field: string) => field.split('.').find((part) => RESERVED.has(part));
const isField = (field: string) => FIELD.test(field) && reservedPart(field) === undefined;
const opLabel = (op: ConditionOp) => CONDITION_OPS.find((o) => o.value === op)?.label ?? op;

/** `ids` when each row has one of its own, otherwise the rows numbered. */
function rowIds(ids: readonly string[], prefix: string): readonly string[] {
  const own = ids.every((id) => id !== '') && new Set(ids).size === ids.length;
  return own ? ids : ids.map((_, index) => `${prefix}_${index + 1}`);
}

function textSource(value: string): string {
  if (!value.includes('"')) return `"${value}"`;
  if (!value.includes("'")) return `'${value}'`;
  if (!value.includes('`') && !value.includes('${')) return `\`${value}\``;
  throw new Error('text holding every kind of quote mark cannot be stored.');
}

function literalSource(raw: string): string {
  const value = raw.trim();
  if (KEYWORDS.has(value)) return value;
  if (!NUMBER_TEXT.test(value)) return textSource(unquoted(value));
  if (!isExactNumber(value)) {
    throw new Error(
      `${value} has more than ${MAX_NUMBER_DIGITS} digits, more than a number keeps exactly. Shorten it, or put it in double quotes if it is text, like an ID.`,
    );
  }
  return value;
}

function conditionSource(cell: DecisionCellCondition | undefined): string {
  if (!cell || cell.op === 'any') return '';
  if (cell.op === 'expr') {
    if (cell.value.trim() === '') {
      throw new Error('type the formula, or set the condition to Any.');
    }
    return cell.value;
  }
  if (cell.op === 'in') {
    const items = splitList(cell.value);
    if (items.length === 0) {
      throw new Error('list the values to match, separated by commas.');
    }
    return `in [${items.map(literalSource).join(', ')}]`;
  }
  const value = cell.value.trim();
  if (value === '') {
    throw new Error('add a value to compare with, or set the condition to Any.');
  }
  if (cell.op === 'contains') return `contains($, ${textSource(unquoted(value))})`;
  if (ORDERING.has(cell.op) && !NUMBER_TEXT.test(value)) {
    throw new Error(`${opLabel(cell.op)} compares numbers, and ${value} is not one.`);
  }
  return `${cell.op} ${literalSource(value)}`;
}

function outputSource(raw: string): string {
  if (isFormula(raw)) {
    const formula = formulaOf(raw);
    if (formula.trim() === '') throw new Error('type the formula after =, or clear the cell.');
    return formula;
  }
  return raw.trim() === '' ? '' : literalSource(raw);
}

const problemOf = (read: () => string): string | null => {
  try {
    read();
    return null;
  } catch (err) {
    return err instanceof Error ? err.message : String(err);
  }
};

/** Why a condition cell cannot be stored as it stands, as a sentence for the cell, or null. */
export const conditionProblem = (cell: DecisionCellCondition | undefined) =>
  problemOf(() => conditionSource(cell));

/** Why an output cell cannot be stored as it stands, or null. */
export const outputProblem = (raw: string) => problemOf(() => outputSource(raw));

/** `read`, with what it throws said of the cell at `where`. */
function at(where: string, read: () => string): string {
  try {
    return read();
  } catch (err) {
    throw new Error(`${where}: ${err instanceof Error ? err.message : String(err)}`, {
      cause: err,
    });
  }
}

function columnsOf(fields: readonly string[], prefix: string) {
  return fields.map((field, index) => {
    if (fields.indexOf(field) !== index) throw new Error(`Column "${field}" is there twice.`);
    const word = reservedPart(field);
    if (word !== undefined) {
      throw new Error(`Column "${field}" uses "${word}", a word of the rule engine. Rename it.`);
    }
    if (!FIELD.test(field)) {
      throw new Error(
        `Column "${field}" is not a field name. Use letters, digits and underscores, with dots for a nested field.`,
      );
    }
    return { id: `${prefix}_${index + 1}`, name: field, field, type: 'expression' };
  });
}

/**
 * The document to store for the grid. Throws an `Error` that says which cell
 * or column the rule engine could not read as the grid shows it.
 */
export function gridToJdm(doc: DecisionTableDoc, name = ''): JdmDocument {
  return {
    nodes: [
      { id: 'request', type: REQUEST_NODE, name: 'Request', position: { x: 120, y: 48 } },
      {
        id: 'table',
        type: TABLE_NODE,
        name: name.trim() || 'Decision table',
        position: { x: 120, y: 228 },
        content: tableNodeContent(doc),
      },
      { id: 'response', type: RESPONSE_NODE, name: 'Response', position: { x: 120, y: 408 } },
    ],
    edges: [
      { id: 'request-table', sourceId: 'request', targetId: 'table', type: 'edge' },
      { id: 'table-response', sourceId: 'table', targetId: 'response', type: 'edge' },
    ],
  };
}

/**
 * The content of one decision table node for the grid's table: its hit
 * policy, columns and rows. Throws as `gridToJdm` does.
 */
export function tableNodeContent(doc: DecisionTableDoc): Record<string, unknown> {
  const inputs = columnsOf(doc.inputs, 'in');
  const outputs = columnsOf(doc.outputs, 'out');
  const ids = rowIds(
    doc.rules.map((row) => row.id),
    'rule',
  );
  const rules = doc.rules.map((row, index) => {
    const where = (field: string) => `Row ${index + 1}, ${field}`;
    const rule: Record<string, string> = {
      _id: ids[index] ?? `rule_${index + 1}`,
    };
    const note = row.description?.trim();
    if (note) rule['_description'] = note;
    for (const column of inputs) {
      rule[column.id] = at(where(column.field), () => conditionSource(row.when[column.field]));
    }
    for (const column of outputs) {
      rule[column.id] = at(where(column.field), () => outputSource(row.then[column.field] ?? ''));
    }
    return rule;
  });
  return { hitPolicy: doc.hitPolicy, inputs, outputs, rules };
}

/** The text inside a text literal of the engine, or null when `source` is not one. */
function textOf(raw: string): string | null {
  const source = raw.trim();
  const quote = source.charAt(0);
  if (source.length < 2 || !`"'\``.includes(quote) || !source.endsWith(quote)) return null;
  const inner = source.slice(1, -1);
  return inner.includes(quote) || (quote === '`' && inner.includes('${')) ? null : inner;
}

/** The cell text for a literal of the engine, or null when `source` is anything else. */
function literalText(raw: string): string | null {
  const source = raw.trim();
  if (KEYWORDS.has(source) || NUMBER_TEXT.test(source)) return source;
  const value = textOf(source);
  return value === null ? null : cellText(value);
}

const LIST_ITEM = /^\s*("[^"]*"|'[^']*'|`[^`]*`|[^,"'`\s][^,"'`]*?)\s*(,|$)/s;

function literalList(source: string): string[] | null {
  const items: string[] = [];
  let rest = source;
  while (rest.trim() !== '') {
    const match = LIST_ITEM.exec(rest);
    const item = match ? literalText(match[1] ?? '') : null;
    if (!match || item === null) return null;
    items.push(item);
    rest = rest.slice(match[0].length);
    if (match[2] === ',' && rest.trim() === '') return null;
  }
  return items;
}

/** A list cell for the items, when the cell reads back as the same items. */
function listCondition(items: readonly string[] | null): DecisionCellCondition | null {
  if (!items || items.length === 0) return null;
  const shown = items.map(listItem);
  const value = shown.join(', ');
  const back = splitList(value);
  const faithful = back.length === shown.length && back.every((item, i) => item === shown[i]);
  return faithful ? { op: 'in', value } : null;
}

const COMPARISON = /^(==|!=|>=|<=|>|<)(.*)$/s;
const IN_LIST = /^in\s*\[(.*)\]$/s;
const CONTAINS = /^contains\(\s*\$\s*,(.*)\)$/s;

/** The grid condition for a test of the engine, or null when it is one only a formula cell holds. */
function conditionOf(raw: string): DecisionCellCondition | null {
  const source = raw.trim();
  if (source === '') return { op: 'any', value: '' };
  const contains = CONTAINS.exec(source);
  if (contains) {
    const part = textOf(contains[1] ?? '');
    return part === null ? null : { op: 'contains', value: searchText(part) };
  }
  const list = IN_LIST.exec(source);
  if (list) return listCondition(literalList(list[1] ?? ''));
  const comparison = COMPARISON.exec(source);
  if (comparison) {
    const op = comparison[1] as ConditionOp;
    const value = literalText(comparison[2] ?? '');
    if (value === null || (ORDERING.has(op) && !NUMBER_TEXT.test(value))) return null;
    return { op, value };
  }
  // A bare literal tests equality and a bare list membership.
  const items = literalList(source);
  if (!items || items.length === 0 || items.includes('null')) return null;
  const [only] = items;
  return items.length === 1 && only !== undefined
    ? { op: '==', value: only }
    : listCondition(items);
}

interface StoredColumn {
  readonly id: string;
  readonly field: string;
}

/** The columns, or why the grid cannot show them. */
function storedColumns(list: unknown, kind: 'input' | 'output'): readonly StoredColumn[] | string {
  const columns: StoredColumn[] = [];
  for (const raw of Array.isArray(list) ? list : []) {
    const id = text(record(raw)['id']);
    const field = text(record(raw)['field']).trim();
    if (id === '' || columns.some((column) => column.id === id)) {
      return `an ${kind} column has no id of its own`;
    }
    if (!isField(field)) return `an ${kind} column reads "${field}", which is not a plain field`;
    if (columns.some((column) => column.field === field)) {
      return `two ${kind} columns use the field "${field}"`;
    }
    columns.push({ id, field });
  }
  return columns;
}

const unset = (value: unknown) =>
  value === undefined || value === null || value === false || value === '';
const bare = (content: unknown) => Object.values(record(content)).every(unset);
const cellSource = (value: unknown) =>
  typeof value === 'string' ? value : unset(value) ? '' : null;
const brief = (value: unknown) => {
  const shown = typeof value === 'string' ? value.trim() : String(JSON.stringify(value));
  return shown.length > 60 ? `${shown.slice(0, 57)}…` : shown;
};

/**
 * The grid for a stored table. A document with no nodes is an empty table (or
 * the grid's own JSON, read as such). A cell that is not a condition or a
 * literal of the grid opens as a formula cell holding it as stored. A document
 * the grid has no way to show (a larger graph, a column that computes its
 * value, a cell that is not text) is answered with the reason, never with
 * another table.
 */
export function jdmToGrid(content: unknown): StoredTable {
  const root = record(content);
  const nodes = objects<Record<string, unknown>>(root['nodes']);
  if (nodes.length === 0) return { doc: parseDecisionTableDoc(content) };

  const only = (type: string) => {
    const found = nodes.filter((node) => node['type'] === type);
    return found.length === 1 ? found[0] : undefined;
  };
  const request = only(REQUEST_NODE);
  const table = only(TABLE_NODE);
  const response = only(RESPONSE_NODE);
  const edges = objects<Record<string, unknown>>(root['edges']);
  const linked = (from: Record<string, unknown>, to: Record<string, unknown>) =>
    edges.some((edge) => edge['sourceId'] === from['id'] && edge['targetId'] === to['id']);
  if (
    !request ||
    !table ||
    !response ||
    nodes.length !== 3 ||
    edges.length !== 2 ||
    !linked(request, table) ||
    !linked(table, response)
  ) {
    return { reason: 'it is more than one decision table between a request and a response' };
  }
  if (!bare(request['content']) || !bare(response['content'])) {
    return { reason: 'its request or response carries settings of its own' };
  }
  return tableFromContent(table['content']);
}

/**
 * The grid for the content of one decision table node, or why the grid
 * cannot show it. Settings named in `own` belong to the node (a decision
 * tree keeps them beside the grid) and are not counted against it.
 */
export function tableFromContent(
  content: unknown,
  own: ReadonlySet<string> = new Set(),
): StoredTable {
  const body = record(content);
  const extras = Object.keys(body).filter(
    (key) =>
      !TABLE_KEYS.has(key) &&
      !own.has(key) &&
      !unset(body[key]) &&
      !(key === 'executionMode' && body[key] === 'single'),
  );
  if (extras.length > 0) {
    return { reason: `it has settings the grid does not have (${extras.join(', ')})` };
  }
  const hitPolicy = text(body['hitPolicy']) || 'first';
  if (hitPolicy !== 'first' && hitPolicy !== 'collect') {
    return { reason: `its hit policy is "${hitPolicy}"` };
  }
  const inputs = storedColumns(body['inputs'], 'input');
  if (typeof inputs === 'string') return { reason: inputs };
  const outputs = storedColumns(body['outputs'], 'output');
  if (typeof outputs === 'string') return { reason: outputs };

  const stored = (Array.isArray(body['rules']) ? body['rules'] : []).map(record);
  const ids = rowIds(
    stored.map((rule) => text(rule['_id'])),
    'row',
  );
  const rules: DecisionRuleRow[] = [];
  for (const [index, rule] of stored.entries()) {
    const notText = (column: StoredColumn) => ({
      reason: `row ${index + 1}, ${column.field} is not a text cell (${brief(rule[column.id])})`,
    });
    const when: Record<string, DecisionCellCondition> = {};
    for (const column of inputs) {
      const source = cellSource(rule[column.id]);
      if (source === null) return notText(column);
      when[column.field] = conditionOf(source) ?? { op: 'expr', value: source };
    }
    const then: Record<string, string> = {};
    for (const column of outputs) {
      const source = cellSource(rule[column.id]);
      if (source === null) return notText(column);
      then[column.field] = source.trim() === '' ? '' : (literalText(source) ?? formulaText(source));
    }
    rules.push({
      id: ids[index] ?? `row_${index + 1}`,
      description: text(rule['_description']) || undefined,
      when,
      then,
    });
  }
  return {
    doc: {
      hitPolicy,
      inputs: inputs.map((column) => column.field),
      outputs: outputs.map((column) => column.field),
      rules,
    },
  };
}
