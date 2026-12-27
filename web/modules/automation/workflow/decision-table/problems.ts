import type { LintIssue } from '../lib/logicStudio';
import { answerLabel, readLabel, type RuleField, type RuleVocabulary } from '../lib/ruleFields';
import { daysMissing } from './cellEdit';
import { cellValue, isFormula, splitList } from './cells';
import { conditionProblem, LIST_OPS, needsValue, type DecisionCellCondition } from './conditions';
import type { ColumnSide } from './gridEdit';
import { answerProblem } from './literals';
import type { DecisionTableDoc } from './model';

/** What is wrong with a cell, a row or the whole table, and where. */
export interface TableProblem {
  /** 1-based; 0 for the whole table. */
  readonly row: number;
  readonly side?: ColumnSide | undefined;
  readonly field?: string | undefined;
  readonly message: string;
  readonly severity: 'error' | 'warning';
}

const sentence = (message: string) => message.charAt(0).toUpperCase() + message.slice(1);

/** A number field never equals a text, so the row of one would never match. */
function notNumbers(field: RuleField | undefined, cell: DecisionCellCondition): string | null {
  if (field?.kind !== 'number' || cell.op === 'expr' || !needsValue(cell.op)) return null;
  if (isFormula(cell.value) || cell.op === 'between') return null;
  const values = LIST_OPS.has(cell.op) ? splitList(cell.value) : [cell.value.trim()];
  const text = values.find((value) => value !== '' && typeof cellValue(value) === 'string');
  return text === undefined ? null : `${field.label} is a number, and ${text} is not one.`;
}

/** Why a condition cannot be stored, or would never match, as a sentence for the cell. */
export function conditionCellProblem(
  field: RuleField | undefined,
  cell: DecisionCellCondition | undefined,
): string | null {
  const problem = conditionProblem(cell) ?? (cell ? notNumbers(field, cell) : null);
  return problem && sentence(problem);
}

/** Why an answer cannot be stored, or cannot be used, as a sentence for the cell. */
export function answerCellProblem(field: RuleField | undefined, value: string): string | null {
  if (value === '=') return 'Choose the field to take it from.';
  if (daysMissing(value)) return 'Type the number of days.';
  const problem = answerProblem(value);
  if (problem) return sentence(problem);
  const text = value.trim();
  if (field?.kind !== 'number' || text === '' || isFormula(text)) return null;
  return typeof cellValue(text) === 'string'
    ? `${field.label} is a number, and ${text} is not one.`
    : null;
}

/** The cells that keep the table from being saved, row by row. */
export function tableProblems(doc: DecisionTableDoc, words: RuleVocabulary): TableProblem[] {
  const problems: TableProblem[] = [];
  const add = (row: number, side: ColumnSide, field: string, message: string | null) => {
    if (message) problems.push({ row, side, field, message, severity: 'error' });
  };
  for (const [index, row] of doc.rules.entries()) {
    for (const field of doc.inputs) {
      const problem = conditionCellProblem(words.readByPath.get(field), row.when[field]);
      add(index + 1, 'input', field, problem);
    }
    for (const field of doc.outputs) {
      const problem = answerCellProblem(words.answerByPath.get(field), row.then[field] ?? '');
      add(index + 1, 'output', field, problem);
    }
  }
  return problems;
}

/**
 * What the server found in a table, each finding at the cell it is about. The
 * server names a column only inside its sentence: in quotes, or by its label
 * at the start ("Status is never …").
 */
export function placeIssues(
  issues: readonly LintIssue[],
  doc: DecisionTableDoc,
  words: RuleVocabulary,
): TableProblem[] {
  const columns = [
    ...doc.inputs.map((field) => ({ side: 'input' as const, field })),
    ...doc.outputs.map((field) => ({ side: 'output' as const, field })),
  ];
  return issues.map((issue) => {
    const { message, severity } = issue;
    const quoted = [...message.matchAll(/"([^"]+)"/g)].map((match) => match[1]);
    const cells = doc.rules[issue.row - 1];
    const at =
      columns.find(({ field }) => quoted.includes(field)) ??
      columns.find(({ side, field }) => {
        const listed = (side === 'input' ? words.readByPath : words.answerByPath).get(field);
        return listed !== undefined && message.startsWith(`${listed.label} is never`);
      }) ??
      columns.find(({ side, field }) => {
        const cell = side === 'input' ? cells?.when[field]?.value : cells?.then[field];
        return quoted.some((name) => name && cell?.includes(name));
      });
    return { row: issue.row, side: at?.side, field: at?.field, message, severity };
  });
}

/** Where a problem is, in words: "Row 2, Total". */
export function problemPlace(problem: TableProblem, words: RuleVocabulary): string {
  const column = problem.field
    ? problem.side === 'output'
      ? answerLabel(words, problem.field)
      : readLabel(words, problem.field)
    : '';
  if (problem.row === 0) return column;
  return column ? `Row ${problem.row}, ${column}` : `Row ${problem.row}`;
}
