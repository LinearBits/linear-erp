import { describe, expect, it } from 'vitest';
import { failureWords, matchedRows, parseRuleAnswer, parseRuleTrial } from './ruleTrials';

/** `POST /logic/pos.session.close/simulate`, as the server answers it. */
const CLOSED = {
  output: { variance_action: 'allow' },
  trace: {
    mode: 'hybrid',
    decision_path: [
      {
        nodeId: 'policy/e2f3a4b5',
        name: 'Close policy · Session close policy',
        type: 'decisionTableNode',
        order: 0,
        matchedRules: ['rule-default'],
      },
    ],
    graph_steps: [
      { node_id: 'in', status: 'completed', title: 'The count', type: 'logic-input' },
      {
        node_id: 'policy',
        status: 'completed',
        title: 'The table',
        type: 'decision-table',
        changed: [
          { field: 'variance_action', after: 'allow' },
          { field: 'price', before: 10, after: 8.5 },
        ],
      },
    ],
  },
  fallbackUsed: false,
};

describe('what a rule answered', () => {
  it('has what each step changed, and the rows of the table under their own names', () => {
    const { steps, trace } = parseRuleAnswer(CLOSED);
    expect(steps.map((step) => [step.id, step.title, step.ended])).toEqual([
      ['in', 'The count', 'done'],
      ['policy', 'The table', 'done'],
    ]);
    expect(steps[1]?.changed).toEqual([
      { field: 'variance_action', after: 'allow' },
      { field: 'price', before: 10, after: 8.5 },
    ]);
    expect(trace[0]).toMatchObject({ nodeId: 'e2f3a4b5', name: 'Session close policy' });
    expect([...matchedRows(trace)]).toEqual(['rule-default']);
  });

  it('says which step failed, also when only the table answered then', () => {
    const { steps, trace, onlyTable } = parseRuleAnswer({
      output: {},
      trace: {
        mode: 'table_only',
        decision_path: [{ nodeId: 't', name: 'Quantity breaks', type: 'decisionTableNode' }],
        graph_attempt: {
          graph_steps: [
            {
              node_id: 'base',
              status: 'error',
              title: 'Product price',
              type: 'pricing-get-product-base',
              error: '[3001] not_found: product with id "nope" not found',
            },
            { node_id: 'list', status: 'skipped', title: 'Price list', type: 'x' },
          ],
        },
      },
      fallbackUsed: true,
    });
    expect(steps.map((step) => step.ended)).toEqual(['failed', 'not-reached']);
    expect(steps[0]?.error).toBe('product with id "nope" not found');
    expect(onlyTable).toBe(true);
    expect(trace[0]?.name).toBe('Quantity breaks');
  });

  it('does not take a try that cannot wait for a person for a failure', () => {
    const wait = (status: string) =>
      parseRuleAnswer({
        trace: {
          steps: [{ node_id: 'wait', type: 'logic-wait-signal', status, error: 'no signal' }],
        },
      }).steps[0]?.ended;
    expect(wait('error')).toBe('waits');
    expect(wait('waiting')).toBe('waits');
    expect(wait('completed')).toBe('done');
  });

  it('reads one table that was asked alone', () => {
    const answer = parseRuleAnswer({
      result: { rate: 5 },
      trace: [{ nodeId: 't', name: 'Rates', type: 'decisionTableNode', matchedRules: ['r1'] }],
    });
    expect(answer).toMatchObject({ result: { rate: 5 }, steps: [], onlyTable: false, error: '' });
    expect([...matchedRows(answer.trace)]).toEqual(['r1']);
  });
});

it('keeps what a rule on a record filled in, field by field', () => {
  const trial = parseRuleTrial({
    answered: true,
    allowed: true,
    trace: [
      {
        nodeId: 't',
        type: 'decisionTableNode',
        changed: [{ field: 'set.priority', after: 'high' }],
      },
    ],
  });
  expect(trial.trace[0]?.changed).toEqual([{ field: 'set.priority', after: 'high' }]);
});

it.each([
  ['[3001] not_found: product with id "nope" not found', 'product with id "nope" not found'],
  ['The amount has to be a number', 'The amount has to be a number'],
  ['', ''],
])('says what went wrong without its code: %s', (error, said) => {
  expect(failureWords(error)).toBe(said);
});
