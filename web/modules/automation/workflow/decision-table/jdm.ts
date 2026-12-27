import { objects, record, text } from '../lib/value';
import { formulaText } from './cells';
import { conditionSource, readCondition, type DecisionCellCondition } from './conditions';
import { answerSource, FIELD, isField, literalText, reservedPart } from './literals';
import { parseDecisionTableDoc, type DecisionRuleRow, type DecisionTableDoc } from './model';

/**
 * The codec between the editor's grid and the document the backend stores,
 * validates and evaluates: a JDM graph (`{ nodes, edges }`) of a request node,
 * one decision table node and a response node.
 *
 * A grid cell becomes an expression of the rule engine. A condition tests the
 * column's field (see `conditions.ts`) and an answer is a literal, or a formula
 * kept as it is written. Any stored condition the grid has no words for opens
 * as an expression of the engine, and is stored and read back unchanged.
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

/** `ids` when each row has one of its own, otherwise the rows numbered. */
function rowIds(ids: readonly string[], prefix: string): readonly string[] {
  const own = ids.every((id) => id !== '') && new Set(ids).size === ids.length;
  return own ? ids : ids.map((_, index) => `${prefix}_${index + 1}`);
}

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
      rule[column.id] = at(where(column.field), () => answerSource(row.then[column.field] ?? ''));
    }
    return rule;
  });
  return { hitPolicy: doc.hitPolicy, inputs, outputs, rules };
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
      when[column.field] = readCondition(source) ?? { op: 'expr', value: source };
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
