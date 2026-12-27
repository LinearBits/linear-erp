import { describe, expect, it } from 'vitest';
import { tableAsGraph } from '../decision-graph/graphEdit';
import type { LintIssue, ValidationReport } from '../lib/logicStudio';
import { vocabulary, type RuleField } from '../lib/ruleFields';
import type { DecisionTableDoc } from './model';
import { draftProblems, reportProblems } from './ruleProblems';

const field = (path: string, label: string, kind: RuleField['kind']): RuleField => ({
  path,
  label,
  kind,
});
const words = vocabulary(
  [
    {
      name: '',
      label: 'Sales order',
      fields: [field('total', 'Total', 'number'), field('status', 'Status', 'text')],
    },
  ],
  [field('allowed', 'Allowed', 'yes_no'), field('message', 'Message', 'text')],
  { hook: true },
);
const doc: DecisionTableDoc = {
  hitPolicy: 'first',
  inputs: ['total', 'status'],
  outputs: ['allowed'],
  rules: [
    {
      id: 'a',
      when: { total: { op: '>', value: '500' }, status: { op: '==', value: 'draft' } },
      then: { allowed: 'false' },
    },
  ],
};
const draft = (change: Partial<Parameters<typeof draftProblems>[0]> = {}) => ({
  name: 'Limit',
  doc,
  graph: null,
  locked: null,
  ...change,
});
const issue = (change: Partial<LintIssue>): LintIssue => ({
  code: 'unknown_input',
  severity: 'error',
  table: 'Limit',
  row: 1,
  message: '"totl" is not a field this rule can read',
  ...change,
});
const report = (
  issues: LintIssue[],
  checks: ValidationReport['checks'] = [],
  valid = false,
): ValidationReport => ({ valid, checks, issues });

describe('what keeps a rule from being saved', () => {
  it('has nothing to say about a finished rule', () => {
    expect(draftProblems(draft(), words)).toEqual([]);
  });

  it('asks for a name, an answer and the value of a condition, each at its place', () => {
    expect(draftProblems(draft({ name: ' ' }), words)[0]?.message).toBe('Give the rule a name.');
    const silent = draftProblems(draft({ doc: { ...doc, outputs: [] } }), words);
    expect(silent.map((problem) => problem.severity)).toEqual(['error']);
    const [row] = doc.rules;
    const unfinished = {
      ...doc,
      rules: [{ ...row!, when: { ...row!.when, total: { op: '>' as const, value: '' } } }],
    };
    expect(draftProblems(draft({ doc: unfinished }), words)[0]).toMatchObject({
      place: 'Row 1, Total',
      severity: 'error',
      cell: { row: 1, side: 'input', field: 'total' },
    });
  });

  it('only warns of a table without rows', () => {
    const [problem] = draftProblems(draft({ doc: { ...doc, rules: [] } }), words);
    expect(problem?.severity).toBe('warning');
  });

  it('names the step of a tree', () => {
    const tree = tableAsGraph(doc, 'Limit');
    const loose = { ...tree, edges: tree.edges.slice(0, 1) };
    const places = draftProblems(draft({ graph: loose }), words).map((problem) => problem.place);
    expect(places).toContain('Limit');
  });
});

describe('what the server found', () => {
  it('puts each finding at its cell, in words', () => {
    const [found] = reportProblems(
      report([
        issue({ code: 'row_without_decision', message: 'does not set "allowed"; it fails' }),
      ]),
      draft(),
      words,
    );
    expect(found).toMatchObject({
      place: 'Row 1, Decision',
      message: '“Decision” is empty here, so what asked the rule fails when this row fits.',
      cell: { row: 1, side: 'output', field: 'allowed' },
    });
  });

  it('leads to the step of a tree the finding is in', () => {
    const [found] = reportProblems(
      report([issue({})]),
      draft({ graph: tableAsGraph(doc, 'Limit') }),
      words,
    );
    expect(found?.step?.nodeId).toBe('table');
    expect(found?.place).toBe('Limit, Row 1');
  });

  it('drops the warning that a field with options is never empty', () => {
    const never = issue({
      code: 'unknown_value',
      severity: 'warning',
      message: 'Status is never ""',
    });
    expect(reportProblems(report([never], [], true), draft(), words)).toEqual([]);
  });

  it('says which tables stop it, and leaves out what is not the owner’s to settle', () => {
    const check = (id: string, status: 'fail' | 'warn', detail: string) => ({
      id,
      label: id,
      status,
      detail,
      issues: [],
    });
    const found = reportProblems(
      report(
        [],
        [
          check('decision_tables', 'fail', 'this rule evaluates one decision table and has 2'),
          check('entity_links', 'warn', 'no entity:{Type} tags'),
        ],
      ),
      draft(),
      words,
    );
    expect(found).toHaveLength(1);
    expect(found[0]).toMatchObject({ leftovers: true, severity: 'error' });
  });

  it('never lets a refusal go without a reason', () => {
    expect(reportProblems(report([]), draft(), words)[0]?.severity).toBe('error');
  });
});
