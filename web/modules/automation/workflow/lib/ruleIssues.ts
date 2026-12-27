import type { LintIssue, ValidationCheck } from './logicStudio';
import { answerLabel, readLabel, type RuleVocabulary } from './ruleFields';

/** What the server found in a rule, said for somebody who does not write rules for a living. */

const sentence = (message: string) => message.charAt(0).toUpperCase() + message.slice(1);
const UNREADABLE = /^(.+?)(?: for "[^"]*")? cannot be read, so it would never match \((.+)\)$/s;
const quoted = (message: string) => /"([^"]+)"/.exec(message)?.[1] ?? '';

/** A message with the fields the screen has a name for called by it. */
const byLabel = (message: string, labelOf: (path: string) => string | undefined): string =>
  sentence(
    message.replace(/"([^"]+)"/g, (whole, path: string) => {
      const label = labelOf(path);
      return label ? `“${label}”` : whole;
    }),
  );

/** `tree` when the rule has several steps, not one table. */
export function issueWords(issue: LintIssue, words: RuleVocabulary, tree = false): string {
  const name = quoted(issue.message);
  switch (issue.code) {
    case 'collect_hit_policy':
      return 'Every row that fits would answer, and this rule takes one answer. Choose “Only the first one answers”.';
    case 'unreachable_row': {
      const row = /row (\d+)/.exec(issue.message)?.[1];
      return `${row ? `Row ${row}` : 'A row above'} already fits everything this one does, so this one is never reached. Move it up, or remove it.`;
    }
    case 'no_catch_all_row':
      return 'When no row fits, the rule has no answer and what asked it fails. Add a last row without conditions.';
    case 'missing_decision_output':
      return `This rule has to answer “${answerLabel(words, name)}”, and no column does. Add it as an answer.`;
    case 'row_without_decision':
      return `“${answerLabel(words, name)}” is empty here, so what asked the rule fails when this row fits.`;
    case 'unreachable_field':
      return `“${readLabel(words, name)}” does not reach this step. Turn on “Pass on what came in” in the step before it.`;
    case 'unconnected_step':
      return 'Nothing leads to this step, so it is never asked. Choose it as the next step of another one, or delete it.';
    case 'no_answer':
      return tree
        ? 'No step answers yet. Add an answer to a table, or a step that sets values.'
        : 'The rule answers nothing yet. Add a column under “Then”.';
    case 'bad_expression': {
      const [, typed, reason] = UNREADABLE.exec(issue.message) ?? [];
      return typed
        ? `“${typed}” cannot be read, so it never counts (${reason}).`
        : sentence(issue.message);
    }
    case 'unknown_input':
      return byLabel(issue.message, (path) =>
        words.readByPath.has(path) ? readLabel(words, path) : undefined,
      );
    case 'unknown_output':
      return byLabel(issue.message, (path) =>
        words.answerByPath.has(path) ? answerLabel(words, path) : undefined,
      );
    default:
      return sentence(issue.message);
  }
}

/** A check that did not pass, in words; `leftovers` when a table nobody reads is what stops it. */
export interface CheckWords {
  readonly message: string;
  readonly severity: 'error' | 'warning';
  readonly leftovers: boolean;
}

/** Null for a check with nothing to say to the owner: it passed, or its findings are listed one by one. */
export function checkWords(check: ValidationCheck): CheckWords | null {
  if (check.status === 'pass' || check.status === 'skip' || check.issues.length > 0) return null;
  const severity = check.status === 'fail' ? 'error' : 'warning';
  const say = (message: string, leftovers = false): CheckWords => ({
    message,
    severity,
    leftovers,
  });
  switch (check.id) {
    case 'decision_tables':
      if (/has none/.test(check.detail)) {
        return say('The rule has no table yet. Write one and save it.');
      }
      return say(
        'The rule has a table that it does not read, so what it says never counts. Delete it, or put its rows into the table the rule uses.',
        true,
      );
    case 'golden_fixtures':
      return say(
        'In some of the cases the ERP is tested with, this version answers something other than the standard one. That is fine when it is what you want.',
      );
    // Which record pages list the rule is not the author's to say.
    case 'entity_links':
      return null;
    default:
      return say(sentence(check.detail || check.label));
  }
}
