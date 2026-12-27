import { describe, expect, it } from 'vitest';
import { failureHelp, warningWords } from './failureHelp';
import type { RunStepRecord } from './runs';

const failed = (
  errorCode: string,
  errorParams: Record<string, unknown> = {},
  error = 'raw engine words',
): RunStepRecord => ({
  nodeId: 'n1',
  status: 'error',
  error,
  errorCode,
  errorParams,
  skipReason: '',
  attempt: 1,
  inputs: null,
  outputs: null,
  startedAt: '',
  endedAt: '',
  durationMs: null,
  itemCount: 0,
  warnings: [],
  reusedFrom: '',
});

describe('failureHelp', () => {
  it('names the empty field as the designer does, and sends the reader to the step', () => {
    const help = failureHelp(
      failed('required_input_missing', { input: 'approverRole' }),
      'request_approval',
    );
    expect(help).toMatchObject({ why: '“Role” was empty.', inStep: true });
    expect(
      failureHelp(failed('required_input_missing', { input: 'unit_price' }), undefined).why,
    ).toBe('“Unit price” was empty.');
    expect(failureHelp(failed('required_input_missing'), 'notify').why).toBe(
      'Something it needs was empty.',
    );
  });

  it('counts the items of a step that works through a list', () => {
    expect(failureHelp(failed('too_many_items', { items: 1200, max: 500 }), 'notify').why).toBe(
      'It was given 1,200 items; at most 500 go through one step.',
    );
    expect(failureHelp(failed('items_failed', { failed: 2, total: 9 }), 'notify')).toMatchObject({
      why: '2 of 9 items failed.',
      inStep: false,
    });
  });

  it('says how long a step or a run may take, and to look before a retry repeats its work', () => {
    const step = failureHelp(failed('node_timeout', { timeoutMs: 30_000 }), 'http_request');
    expect(step.why).toBe('It took longer than the 30 s it may take.');
    expect(step.next).toMatch(/^See whether it had done its work before you retry/);
    expect(failureHelp(failed('run_timeout', { timeoutMs: 900_000 }), undefined).why).toBe(
      'The whole run took longer than the 15 min it may take.',
    );
    expect(failureHelp(failed('node_timeout'), undefined).why).toBe('It took longer than it may.');
  });

  it('puts every kind of failure the engine names in words of its own', () => {
    const codes = [
      'expression_failed',
      'items_not_a_list',
      'input_conflict',
      'invalid_node_settings',
      'invalid_output',
      'unknown_node_type',
      'wait_outside_process',
      'run_cancelled',
      'run_interrupted',
      'node_panicked',
    ];
    for (const code of codes) {
      const { why, next } = failureHelp(failed(code), 'notify');
      expect(why, code).not.toContain('raw engine words');
      expect(next, code).not.toBe('');
    }
  });

  it('sends the reader to the step only for what is changed there', () => {
    const inStep = {
      expression_failed: true,
      items_not_a_list: true,
      too_many_items: true,
      input_conflict: true,
      invalid_node_settings: true,
      items_failed: false,
      node_timeout: false,
      run_timeout: false,
      run_cancelled: false,
      run_interrupted: false,
      node_panicked: false,
      a_new_code: false,
    };
    const said = Object.keys(inStep).map((code) => [
      code,
      failureHelp(failed(code), 'notify').inStep,
    ]);
    expect(Object.fromEntries(said)).toEqual(inStep);
  });

  it('names the setting an action refused to work without', () => {
    const help = failureHelp(
      failed(
        'node_failed',
        {},
        'escalateToRole is required with escalateAfterHours: name the role',
      ),
      'request_approval',
    );
    expect(help).toMatchObject({ why: '“Who may decide then” was empty.', inStep: true });
    // Not one of its settings: the words of the app say more.
    expect(failureHelp(failed('node_failed', {}, 'currency is required'), 'notify').why).toBe(
      'currency is required',
    );
  });

  it('names the field a search does not take, and another way', () => {
    const help = failureHelp(
      failed(
        'node_failed',
        {},
        'unindexed or unsupported filter field(s) for "SalesOrder": delivery_date, notes',
      ),
      'find_record',
    );
    expect(help.why).toBe('Records cannot be searched by “Delivery date” and “Notes”.');
    expect(help.inStep).toBe(true);
  });

  it('keeps what the app said when that is the reason', () => {
    expect(
      failureHelp(failed('node_failed', {}, 'The credit limit is reached.'), 'notify').why,
    ).toBe('The credit limit is reached.');
    expect(failureHelp(failed('', {}, ''), undefined).why).toBe('It did not say why.');
  });
});

describe('warningWords', () => {
  it('names the field that was not there and what was left blank', () => {
    expect(
      warningWords({ code: 'missing_field', input: 'message', read: 'entity.due_date' }, 'notify'),
    ).toBe('‹Due date› was not there, so “Message” was left blank there.');
  });

  it('does not show a code it cannot put in words', () => {
    const said = warningWords(
      { code: 'missing_field', input: '', read: 'item.lines[0].sku ?? "x"' },
      'notify',
    );
    expect(said).toBe('Something it reads was not there, so it was left blank there.');
    expect(warningWords({ code: 'slow_step', input: '', read: '' })).toBe('Slow step');
  });
});
