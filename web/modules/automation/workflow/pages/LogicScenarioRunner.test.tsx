// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({ evaluateRule: vi.fn() }));
vi.mock('../lib/logicStudio', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../lib/logicStudio')>()),
  evaluateRule: mocks.evaluateRule,
}));

import { diffExpectedOutput, LogicScenarioRunner, parseScenarioCases } from './LogicScenarioRunner';

afterEach(() => {
  cleanup();
  mocks.evaluateRule.mockReset();
});

describe('LogicScenarioRunner', () => {
  it('parses scenario arrays and diffs expected keys', () => {
    const cases = parseScenarioCases(
      JSON.stringify([{ name: 'VIP', input: { total: 500 }, expected: { discount: 10 } }]),
    );
    expect(cases).toHaveLength(1);
    expect(diffExpectedOutput({ discount: 10, reason: 'vip' }, { discount: 10 })).toEqual([]);
    expect(diffExpectedOutput({ discount: 5 }, { discount: 10 })).toEqual([
      'discount: expected 10, got 5',
    ]);
  });

  it('runs all scenarios sequentially and reports pass/fail badges', async () => {
    mocks.evaluateRule
      .mockResolvedValueOnce({ output: { allowed: true } })
      .mockResolvedValueOnce({ output: { allowed: false } });

    render(
      <LogicScenarioRunner
        ruleKey="sales.credit_check"
        sample={{ amount: 100 }}
        mayEdit
        disabled={false}
      />,
    );
    fireEvent.change(screen.getByLabelText('Scenarios JSON'), {
      target: {
        value: JSON.stringify([
          { name: 'Under limit', input: { amount: 100 }, expected: { allowed: true } },
          { name: 'Over limit', input: { amount: 9000 }, expected: { allowed: true } },
        ]),
      },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Run all scenarios' }));
    expect(await screen.findByText('1 / 2 passed')).toBeTruthy();
    expect(screen.getByText('allowed: expected true, got false')).toBeTruthy();
  });
});
