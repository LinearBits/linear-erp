import type { RuleVocabulary } from '../lib/ruleFields';
import { ANY_VALUE, type ConditionOp, type DecisionCellCondition } from './conditions';
import { emptyRow, matchesAll } from './gridEdit';
import { nextRuleId, type DecisionRuleRow, type DecisionTableDoc } from './model';
import { answerLabel, readLabel } from '../lib/ruleFields';

export interface TableInsights {
  readonly duplicateRowIds: ReadonlySet<string>;
  readonly shadowedRowIds: ReadonlySet<string>;
  readonly emptyAnswerRowIds: ReadonlySet<string>;
  readonly catchAllRowIds: ReadonlySet<string>;
  readonly hasCatchAll: boolean;
  readonly missingCatchAll: boolean;
  readonly specificityOutOfOrder: boolean;
  readonly issueCount: number;
}

const conditionKey = (cell: DecisionCellCondition | undefined): string => {
  if (!cell || cell.op === 'any') return 'any';
  return `${cell.op}:${cell.value.trim()}`;
};

const specificityOf = (doc: DecisionTableDoc, row: DecisionRuleRow): number =>
  doc.inputs.reduce(
    (count, field) => count + ((row.when[field]?.op ?? 'any') === 'any' ? 0 : 1),
    0,
  );

/** Pure client-side health analyzer for a decision table (duplicates, shadowing, catch-all, blank outputs). */
export function analyzeTable(doc: DecisionTableDoc): TableInsights {
  const seen = new Map<string, string>();
  const duplicateRowIds = new Set<string>();
  const shadowedRowIds = new Set<string>();
  const emptyAnswerRowIds = new Set<string>();
  const catchAllRowIds = new Set<string>();

  let sawCatchAll = false;
  let specificityOutOfOrder = false;

  for (const [index, row] of doc.rules.entries()) {
    const isCatchAll = doc.inputs.length > 0 && matchesAll(doc, row);
    if (isCatchAll) catchAllRowIds.add(row.id);

    if (doc.hitPolicy === 'first' && sawCatchAll) {
      shadowedRowIds.add(row.id);
      if (!isCatchAll) specificityOutOfOrder = true;
    }
    if (isCatchAll) sawCatchAll = true;

    const sig = doc.inputs.map((field) => `${field}=${conditionKey(row.when[field])}`).join('|');
    if (doc.inputs.length > 0) {
      const prior = seen.get(sig);
      if (prior) {
        duplicateRowIds.add(prior);
        duplicateRowIds.add(row.id);
      } else {
        seen.set(sig, row.id);
      }
    }

    if (
      doc.outputs.length > 0 &&
      doc.outputs.every((field) => (row.then[field] ?? '').trim() === '')
    ) {
      emptyAnswerRowIds.add(row.id);
    }

    if (doc.hitPolicy === 'first' && index > 0 && !specificityOutOfOrder) {
      const prev = doc.rules[index - 1]!;
      if (matchesAll(doc, prev) && !isCatchAll) specificityOutOfOrder = true;
    }
  }

  const hasCatchAll = catchAllRowIds.size > 0;
  const missingCatchAll =
    doc.hitPolicy === 'first' && doc.inputs.length > 0 && doc.rules.length > 0 && !hasCatchAll;
  const issueCount =
    duplicateRowIds.size + shadowedRowIds.size + emptyAnswerRowIds.size + (missingCatchAll ? 1 : 0);

  return {
    duplicateRowIds,
    shadowedRowIds,
    emptyAnswerRowIds,
    catchAllRowIds,
    hasCatchAll,
    missingCatchAll,
    specificityOutOfOrder,
    issueCount,
  };
}

/** Appends an "any / catch-all" fallback row at the bottom. */
export function withCatchAllRow(doc: DecisionTableDoc): DecisionTableDoc {
  const row: DecisionRuleRow = {
    ...emptyRow(doc),
    description: 'Default fallback',
  };
  return { ...doc, rules: [...doc.rules, row] };
}

/** Inserts a blank row directly after `index` (or at start when index < 0). */
export function withRowInsertedAfter(doc: DecisionTableDoc, index: number): DecisionTableDoc {
  const row = emptyRow(doc);
  const at = Math.max(0, Math.min(doc.rules.length, index + 1));
  return { ...doc, rules: [...doc.rules.slice(0, at), row, ...doc.rules.slice(at)] };
}

/** Stable sort placing more-specific rows above less-specific rows and catch-all rows last. */
export function withRowsOrderedSpecificFirst(doc: DecisionTableDoc): DecisionTableDoc {
  const ranked = doc.rules.map((row, index) => ({
    row,
    index,
    score: specificityOf(doc, row),
  }));
  ranked.sort((a, b) => b.score - a.score || a.index - b.index);
  return { ...doc, rules: ranked.map((entry) => entry.row) };
}

export function withBulkDeleted(doc: DecisionTableDoc, ids: ReadonlySet<string>): DecisionTableDoc {
  if (ids.size === 0) return doc;
  return { ...doc, rules: doc.rules.filter((row) => !ids.has(row.id)) };
}

export function withBulkDuplicated(
  doc: DecisionTableDoc,
  ids: ReadonlySet<string>,
): DecisionTableDoc {
  if (ids.size === 0) return doc;
  const next: DecisionRuleRow[] = [];
  for (const row of doc.rules) {
    next.push(row);
    if (ids.has(row.id)) next.push({ ...row, id: nextRuleId() });
  }
  return { ...doc, rules: next };
}

const formatCellCondition = (cell: DecisionCellCondition | undefined): string => {
  if (!cell || cell.op === 'any') return '*';
  if (cell.op === 'empty') return 'empty';
  if (cell.op === 'filled') return 'not empty';
  if (cell.op === '==') return cell.value;
  if (cell.op === 'expr') return `=${cell.value}`;
  return `${cell.op} ${cell.value}`;
};

export function rowMatchesQuery(
  doc: DecisionTableDoc,
  row: DecisionRuleRow,
  words: RuleVocabulary,
  query: string,
): boolean {
  const term = query.trim().toLowerCase();
  if (!term) return true;
  const parts: string[] = [row.description ?? ''];
  for (const field of doc.inputs) {
    parts.push(readLabel(words, field), formatCellCondition(row.when[field]));
  }
  for (const field of doc.outputs) {
    parts.push(answerLabel(words, field), row.then[field] ?? '');
  }
  return parts.some((part) => part.toLowerCase().includes(term));
}

const mdEscape = (raw: string): string => raw.replace(/\|/g, '\\|').replace(/\r?\n/g, ' ');

/** Exports the decision table as a shareable Markdown table. */
export function tableToMarkdown(doc: DecisionTableDoc, words: RuleVocabulary): string {
  const headers = [
    '#',
    ...doc.inputs.map((field) => readLabel(words, field)),
    ...doc.outputs.map((field) => `${answerLabel(words, field)} (out)`),
    'Note',
  ];
  const lines = [
    `| ${headers.map(mdEscape).join(' | ')} |`,
    `| ${headers.map(() => '---').join(' | ')} |`,
    ...doc.rules.map((row, index) => {
      const cells = [
        String(index + 1),
        ...doc.inputs.map((field) => formatCellCondition(row.when[field])),
        ...doc.outputs.map((field) => row.then[field] ?? ''),
        row.description ?? '',
      ];
      return `| ${cells.map(mdEscape).join(' | ')} |`;
    }),
  ];
  return lines.join('\n');
}

const csvEscape = (raw: string): string =>
  /[",\r\n]/.test(raw) ? `"${raw.replace(/"/g, '""')}"` : raw;

/** RFC 4180 CSV export using raw field keys as headers for lossless round-tripping. */
export function tableToCsv(doc: DecisionTableDoc): string {
  const headers = [...doc.inputs, ...doc.outputs, 'note'];
  const rows = doc.rules.map((row) => [
    ...doc.inputs.map((field) => formatCellCondition(row.when[field])),
    ...doc.outputs.map((field) => row.then[field] ?? ''),
    row.description ?? '',
  ]);
  return [headers, ...rows].map((cells) => cells.map(csvEscape).join(',')).join('\n');
}

function parseCsvLines(text: string): string[][] {
  const rows: string[][] = [];
  let row: string[] = [];
  let cell = '';
  let inQuotes = false;
  for (let i = 0; i < text.length; i += 1) {
    const ch = text[i]!;
    if (inQuotes) {
      if (ch === '"' && text[i + 1] === '"') {
        cell += '"';
        i += 1;
      } else if (ch === '"') {
        inQuotes = false;
      } else {
        cell += ch;
      }
      continue;
    }
    if (ch === '"') {
      inQuotes = true;
    } else if (ch === ',') {
      row.push(cell);
      cell = '';
    } else if (ch === '\n' || ch === '\r') {
      if (ch === '\r' && text[i + 1] === '\n') i += 1;
      row.push(cell);
      cell = '';
      if (row.some((part) => part.trim() !== '')) rows.push(row);
      row = [];
    } else {
      cell += ch;
    }
  }
  row.push(cell);
  if (row.some((part) => part.trim() !== '')) rows.push(row);
  return rows;
}

const OP_PREFIXES: readonly (readonly [string, ConditionOp])[] = [
  ['>=', '>='],
  ['<=', '<='],
  ['!=', '!='],
  ['==', '=='],
  ['>', '>'],
  ['<', '<'],
  ['contains ', 'contains'],
  ['in ', 'in'],
];

function parseConditionCell(raw: string): DecisionCellCondition {
  const trimmed = raw.trim();
  if (!trimmed || trimmed === '*' || trimmed.toLowerCase() === 'any') return ANY_VALUE;
  if (trimmed.toLowerCase() === 'empty') return { op: 'empty', value: '' };
  if (trimmed.toLowerCase() === 'not empty') return { op: 'filled', value: '' };
  if (trimmed.startsWith('=')) return { op: 'expr', value: trimmed.slice(1).trim() };
  for (const [prefix, op] of OP_PREFIXES) {
    if (trimmed.toLowerCase().startsWith(prefix)) {
      return { op, value: trimmed.slice(prefix.length).trim() };
    }
  }
  return { op: '==', value: trimmed };
}

/** Parses pasted or uploaded CSV into rows matching `doc`'s columns. */
export function parseTableCsv(
  csvText: string,
  doc: DecisionTableDoc,
): { readonly rows: readonly DecisionRuleRow[]; readonly error: string | null } {
  const matrix = parseCsvLines(csvText);
  if (matrix.length < 2) {
    return { rows: [], error: 'Include a header row and at least one rule row.' };
  }
  const headers = matrix[0]!.map((h) => h.trim());
  const indexOf = (name: string) =>
    headers.findIndex((h) => h.toLowerCase() === name.toLowerCase());
  const noteIdx = indexOf('note');
  const mappedInputs = doc.inputs.map((field) => [field, indexOf(field)] as const);
  const mappedOutputs = doc.outputs.map((field) => [field, indexOf(field)] as const);
  const positional =
    mappedInputs.every(([, idx]) => idx < 0) && mappedOutputs.every(([, idx]) => idx < 0);

  const rows: DecisionRuleRow[] = matrix.slice(1).map((cells) => {
    const when: Record<string, DecisionCellCondition> = {};
    const then: Record<string, string> = {};
    doc.inputs.forEach((field, i) => {
      const idx = positional ? i : mappedInputs[i]![1];
      when[field] = parseConditionCell(idx >= 0 ? (cells[idx] ?? '') : '');
    });
    doc.outputs.forEach((field, i) => {
      const idx = positional ? doc.inputs.length + i : mappedOutputs[i]![1];
      then[field] = idx >= 0 ? (cells[idx] ?? '').trim() : '';
    });
    const descIdx = positional ? doc.inputs.length + doc.outputs.length : noteIdx;
    const description = descIdx >= 0 ? (cells[descIdx] ?? '').trim() : '';
    return {
      id: nextRuleId(),
      ...(description ? { description } : {}),
      when,
      then,
    };
  });
  return { rows, error: null };
}
