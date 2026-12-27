// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { connectErpWorkspace, resetErpSessionForTests } from '@erp-platform/api/session';

const mocks = vi.hoisted(() => ({ evaluateRule: vi.fn() }));
vi.mock('../lib/logicStudio', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../lib/logicStudio')>()),
  evaluateRule: mocks.evaluateRule,
}));

import { diffExpectedOutput, LogicScenarioRunner, parseScenarioCases } from './LogicScenarioRunner';

const cases = () => screen.getByLabelText<HTMLTextAreaElement>(/^Cases, as JSON/);
const write = (value: unknown) =>
  fireEvent.change(cases(), {
    target: { value: typeof value === 'string' ? value : JSON.stringify(value) },
  });
const show = (ruleKey = 'sales.credit_check') =>
  render(<LogicScenarioRunner ruleKey={ruleKey} sample={{ amount: 100 }} disabled={false} />);
const tryAll = () => fireEvent.click(screen.getByRole('button', { name: 'Try all of them' }));

beforeEach(() => {
  window.localStorage.clear();
  connectErpWorkspace({ tenantId: 't1', companyId: 'c1' }, 'me');
});
afterEach(() => {
  cleanup();
  mocks.evaluateRule.mockReset();
  resetErpSessionForTests();
});

describe('many cases at once', () => {
  it('reads a list of cases and compares only what one expects', () => {
    const parsed = parseScenarioCases(
      JSON.stringify([{ name: 'VIP', input: { total: 500 }, expected: { discount: 10 } }]),
    );
    expect(parsed).toHaveLength(1);
    expect(diffExpectedOutput({ discount: 10, reason: 'vip' }, { discount: 10 })).toEqual([]);
    expect(diffExpectedOutput({ discount: 5 }, { discount: 10 })).toEqual([
      'discount: expected 10, answered 5',
    ]);
  });

  it('tries them one after another and says which answered something else', async () => {
    mocks.evaluateRule
      .mockResolvedValueOnce({ output: { allowed: true } })
      .mockResolvedValueOnce({ output: { allowed: false } });
    show();
    write([
      { name: 'Under limit', input: { amount: 100 }, expected: { allowed: true } },
      { name: 'Over limit', input: { amount: 9000 }, expected: { allowed: true } },
    ]);
    tryAll();
    expect(await screen.findByText('1 of 2 as expected')).toBeTruthy();
    expect(screen.getByText('allowed: expected true, answered false')).toBeTruthy();
    expect(mocks.evaluateRule).toHaveBeenLastCalledWith('sales.credit_check', 'simulate', {
      amount: 9000,
    });
  });

  it('says what is wrong with a list it cannot read, and tries nothing', () => {
    show();
    write('[{ "name": "No input" }]');
    tryAll();
    expect(screen.getByText('Case 1 has no "input" object.')).toBeTruthy();
    expect(mocks.evaluateRule).not.toHaveBeenCalled();
  });

  // The server has no place for them, and writing them again for each visit is no way to test.
  it('keeps the cases of a rule in the browser, for this company', () => {
    show();
    expect(cases().value).toContain('"amount": 100');
    write('[{ "name": "Kept", "input": {} }]');
    cleanup();
    show('pricing.resolve');
    expect(cases().value).not.toContain('Kept');
    cleanup();
    show();
    expect(cases().value).toContain('Kept');
    cleanup();
    connectErpWorkspace({ tenantId: 't1', companyId: 'c2' }, 'me');
    show();
    expect(cases().value).not.toContain('Kept');
  });
});
