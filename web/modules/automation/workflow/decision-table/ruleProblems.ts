import { treeProblems, type StepProblem } from '../decision-graph/treeProblems';
import { treeWords } from '../decision-graph/treeWords';
import type { LintIssue, ValidationReport } from '../lib/logicStudio';
import type { RuleVocabulary } from '../lib/ruleFields';
import { checkWords, isFalseAlarm, issueWords } from '../lib/ruleIssues';
import { problemOf } from './literals';
import { placeIssues, problemPlace, tableProblems, type TableProblem } from './problems';
import { draftContent, type TableDraft } from './useTableDraft';

/** Something to put right in a rule, where it is, and how to get there. */
export interface RuleProblem {
  /** "Row 2, Total"; empty when it is about the whole rule. */
  readonly place: string;
  readonly message: string;
  /** An error keeps the rule from being saved or published; a warning does not. */
  readonly severity: 'error' | 'warning';
  readonly cell?: TableProblem | undefined;
  readonly step?: StepProblem | undefined;
  /** It is about the tables no step reads. */
  readonly leftovers?: boolean | undefined;
}

type Edited = Pick<TableDraft, 'name' | 'doc' | 'graph' | 'locked'>;

const about = (message: string, severity: RuleProblem['severity'] = 'error'): RuleProblem => ({
  place: '',
  message,
  severity,
});

const sentence = (message: string) => message.charAt(0).toUpperCase() + message.slice(1);

function problemsOfTable(draft: Edited, words: RuleVocabulary): RuleProblem[] {
  const { doc } = draft;
  const problems = tableProblems(doc, words).map((cell): RuleProblem => ({
    place: problemPlace(cell, words),
    message: cell.message,
    severity: cell.severity,
    cell,
  }));
  if (doc.outputs.length === 0) {
    problems.push(about('Add a column under “Then”: without one the rule answers nothing.'));
  } else if (doc.rules.length === 0) {
    problems.push(about('There are no rows yet, so the rule decides nothing.', 'warning'));
  }
  return problems;
}

/** What keeps the rule in the editor from being saved, found before the server is asked. */
export function draftProblems(draft: Edited, words: RuleVocabulary): RuleProblem[] {
  if (draft.locked) return [];
  const unnamed = draft.name.trim() === '' ? [about('Give the rule a name.')] : [];
  const { graph } = draft;
  const problems: RuleProblem[] = graph
    ? treeProblems(graph, treeWords(graph, words)).map((step) => ({
        place: graph.nodes.find((node) => node.id === step.nodeId)?.name ?? '',
        message: step.message,
        severity: 'error',
        step,
      }))
    : problemsOfTable(draft, words);
  const listed = [...unnamed, ...problems];
  if (listed.some((problem) => problem.severity === 'error')) return listed;
  const unwritable = problemOf(() => draftContent(draft));
  return unwritable ? [...listed, about(sentence(unwritable))] : listed;
}

function placed(issue: LintIssue, draft: Edited, words: RuleVocabulary): RuleProblem {
  const { graph } = draft;
  const message = issueWords(issue, words, graph !== null);
  const { severity } = issue;
  if (draft.locked) return { place: issue.table, message, severity };
  const node = graph?.nodes.find((step) => step.name === issue.table);
  const doc = graph ? (node?.kind === 'table' ? node.table : null) : draft.doc;
  const known = graph ? treeWords(graph, words) : words;
  const at = doc ? placeIssues([issue], doc, known)[0] : undefined;
  const cell = at && (at.row > 0 || at.field) ? { ...at, message } : undefined;
  const where = cell ? problemPlace(cell, known) : '';
  if (!graph) return { place: where, message, severity, cell };
  if (!node) return { place: issue.table, message, severity };
  return {
    place: [node.name, where].filter(Boolean).join(', '),
    message,
    severity,
    step: { nodeId: node.id, message, cell },
  };
}

/** What the server found, each finding where it is in the editor. */
export function reportProblems(
  report: ValidationReport,
  draft: Edited,
  words: RuleVocabulary,
): RuleProblem[] {
  const issues = report.issues
    .filter((issue) => !isFalseAlarm(issue))
    .map((issue) => placed(issue, draft, words));
  const checks = report.checks.flatMap((check) => {
    const said = checkWords(check);
    return said ? [{ place: '', ...said }] : [];
  });
  const found = [...issues, ...checks];
  return report.valid || found.some((problem) => problem.severity === 'error')
    ? found
    : [...found, about('The server does not accept this rule as it stands.')];
}
