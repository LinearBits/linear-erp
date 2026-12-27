// @vitest-environment happy-dom
import { cleanup, render, screen, within } from '@testing-library/react';
import { afterEach, expect, it, vi } from 'vitest';
import type { LogicExecutionRow } from '../lib/logicStudio';
import { ExecutionsTab } from './LogicExecutionsTab';

afterEach(cleanup);

const row = (over: Partial<LogicExecutionRow>): LogicExecutionRow => ({
  id: '0f8fad5b-d9cb-469f-a165-70867728950e',
  logicKey: 'pricing',
  status: 'success',
  input: {},
  output: {},
  error: '',
  trace: null,
  durationMs: 12,
  createdAt: '2026-11-20T10:00:00Z',
  ...over,
});

it('names each run by when it ran and how it ended', () => {
  render(
    <ExecutionsTab
      ruleKey="pricing"
      executions={[row({}), row({ id: 'b', status: 'error', error: 'No price' })]}
      read={{ error: null, reload: vi.fn() } as never}
    />,
  );
  const [first, second] = within(screen.getByRole('list', { name: 'Rule runs' })).getAllByRole(
    'listitem',
  );
  expect(first?.textContent).toContain('Finished');
  expect(first?.querySelector('time')).toBeTruthy();
  expect(first?.textContent).not.toContain('0f8fad5b');
  expect(second?.textContent).toContain('Failed');
});
