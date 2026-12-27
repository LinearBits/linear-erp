import { describe, expect, it } from 'vitest';
import type { LintIssue } from './logicStudio';
import { vocabulary } from './ruleFields';
import { checkWords, issueWords } from './ruleIssues';

const WORDS = vocabulary(
  [
    {
      name: '',
      label: 'Sales order',
      fields: [{ path: 'total', label: 'Total', kind: 'number' }],
    },
    {
      name: 'customer',
      label: 'Customer',
      fields: [{ path: 'customer.tier', label: 'Tier', kind: 'text' }],
    },
  ],
  [
    { path: 'allowed', label: 'Allowed', kind: 'yes_no' },
    { path: 'set.priority', label: 'Priority', kind: 'text' },
  ],
  { hook: true },
);

/** What the server writes, word for word. */
const said = (code: string, message: string, tree = false) =>
  issueWords(
    { code, message, severity: 'error', table: 'Limit', row: 2 } as LintIssue,
    WORDS,
    tree,
  );

describe('what the server finds in a rule', () => {
  it('is said without the words of the engine', () => {
    expect(said('unreachable_row', 'can never match: row 1 already matches the same inputs')).toBe(
      'Row 1 already fits everything this one does, so this one is never reached. Move it up, or remove it.',
    );
    expect(
      said(
        'collect_hit_policy',
        'hit policy "collect" returns a list of results; this rule reads a single result, use "first"',
      ),
    ).toContain('Choose “Only the first one answers”.');
    expect(
      said(
        'no_catch_all_row',
        'no catch-all row: inputs that match no row have no result and the evaluation fails',
      ),
    ).toContain('Add a last row without conditions.');
    expect(
      said(
        'unconnected_step',
        'nothing leads to this step, so it is never asked. Choose it as the next step of another one, or delete it',
      ),
    ).toContain('Choose it as the next step of another one, or delete it.');
  });

  it('names fields and answers by their labels', () => {
    expect(
      said(
        'missing_decision_output',
        'has no "allowed" output; every evaluation of this rule must decide it',
      ),
    ).toContain('“Decision”');
    expect(
      said(
        'row_without_decision',
        'does not set "allowed"; the evaluation fails when this row matches',
      ),
    ).toMatch(/^“Decision” is empty here/);
    expect(
      said(
        'unreachable_field',
        '"customer.tier" does not reach this step: the step before it hands on its own results only. Turn on “Pass on what came in” there',
      ),
    ).toBe(
      '“Customer: Tier” does not reach this step. Turn on “Pass on what came in” in the step before it.',
    );
  });

  it('suggests a field or an answer by the name it has on the screen', () => {
    expect(
      said(
        'unknown_input',
        '"custmer.tier" is not a field this rule can read. Did you mean "customer.tier"?',
      ),
    ).toBe('"custmer.tier" is not a field this rule can read. Did you mean “Customer: Tier”?');
    expect(
      said(
        'unknown_output',
        '"priority" is not an answer of this rule, so nobody would read it. To fill in the field, name it "set.priority"',
      ),
    ).toBe(
      '"priority" is not an answer of this rule, so nobody would read it. To fill in the field, name it “Fill in Priority”',
    );
    expect(said('unknown_input', '"colour" is not a field this rule can read')).toBe(
      '"colour" is not a field this rule can read',
    );
  });

  it('says what cannot be read, and why', () => {
    expect(
      said(
        'bad_expression',
        '>< 5 for "total" cannot be read, so it would never match (unexpected token)',
      ),
    ).toBe('“>< 5” cannot be read, so it never counts (unexpected token).');
  });

  it('leads to a column in a table, and to a step in a tree', () => {
    const message =
      'answers nothing: add a column "allowed", or one that starts with "set." to fill in a field';
    expect(said('no_answer', message)).toContain('Add a column under “Then”.');
    expect(said('no_answer', message, true)).toContain('a step that sets values');
  });

  it('keeps a finding it does not know as the server says it', () => {
    expect(said('unknown_value', 'Status is never "drafft". Did you mean "draft"?')).toBe(
      'Status is never "drafft". Did you mean "draft"?',
    );
    expect(said('brand_new', 'the rule is too long')).toBe('The rule is too long');
  });
});

describe('a check that did not pass', () => {
  const check = { id: 'golden_fixtures', label: 'Fixtures', detail: '', issues: [] } as const;

  it('says nothing when it passed, or when its findings are listed one by one', () => {
    expect(checkWords({ ...check, status: 'pass' })).toBeNull();
    const issue = { code: 'x', severity: 'error', table: '', row: 0, message: 'x' } as const;
    expect(checkWords({ ...check, status: 'fail', issues: [issue] })).toBeNull();
    expect(checkWords({ ...check, id: 'entity_links', status: 'warn' })).toBeNull();
  });

  it('says what to do about a rule without a table', () => {
    const none = checkWords({
      ...check,
      id: 'decision_tables',
      status: 'fail',
      detail: 'the rule needs a table and has none',
    });
    expect(none).toEqual({
      message: 'The rule has no table yet. Write one and save it.',
      severity: 'error',
      leftovers: false,
    });
  });

  it('says which step is missing as the server does', () => {
    const detail = 'The step “Final price” is missing: without it the rule answers no price';
    expect(checkWords({ ...check, id: 'graph_structure', status: 'warn', detail })).toEqual({
      message: detail,
      severity: 'warning',
      leftovers: false,
    });
  });

  it('says one it does not know as the server does', () => {
    expect(checkWords({ ...check, id: 'new', status: 'warn', detail: 'nobody looked' })).toEqual({
      message: 'Nobody looked',
      severity: 'warning',
      leftovers: false,
    });
  });
});
