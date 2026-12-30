// @vitest-environment happy-dom
import { createRef } from 'react';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import { formatCount, formatTime } from '@erp/kit/format';
import type { InvocationRun } from '../lib/functions';
import type { RunnerResult } from '../lib/useTestRunner';
import { TestRunner } from './TestRunner';

const AT = Date.UTC(2026, 11, 2, 15, 4, 5);

const run = (over: Partial<InvocationRun>): InvocationRun => ({
  id: 'run-1',
  at: AT,
  name: 'calc',
  durationMs: 1234,
  ok: true,
  preview: '{"ok":true}',
  ...over,
});

function renderRunner({
  payloadError = null,
  result = null,
  history = [],
  running = false,
  onPayloadChange = vi.fn(),
}: {
  payloadError?: string | null;
  result?: RunnerResult | null;
  history?: readonly InvocationRun[];
  running?: boolean;
  onPayloadChange?: (payload: string) => void;
} = {}) {
  render(
    <TestRunner
      target="calc"
      payload="{}"
      onPayloadChange={onPayloadChange}
      onFormat={vi.fn()}
      onClearHistory={vi.fn()}
      payloadError={payloadError}
      payloadRef={createRef<HTMLTextAreaElement>()}
      result={result}
      history={history}
      running={running}
      wrap
    />,
  );
}

afterEach(() => {
  cleanup();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

describe('TestRunner', () => {
  it('prompts for a first invoke and hides the run log until there is a run', () => {
    renderRunner();
    const output = screen.getByRole('region', { name: 'Invocation result' });
    expect(output.textContent).toBe('// Click Invoke to test the selected function');
    expect(screen.queryByRole('region', { name: /Recent runs/ })).toBeNull();
  });

  it('marks the payload field invalid with the parse error and passes edits up', () => {
    const onPayloadChange = vi.fn();
    renderRunner({ payloadError: 'Unexpected token o', onPayloadChange });
    const payload = screen.getByRole('textbox', { name: 'JSON payload' });
    expect(payload.getAttribute('aria-invalid')).toBe('true');
    expect(screen.getByText('Unexpected token o')).toBeTruthy();
    fireEvent.change(payload, { target: { value: '{"a":1}' } });
    expect(onPayloadChange).toHaveBeenCalledWith('{"a":1}');
  });

  it('shows the result indented, or on one line once Pretty-print is off', () => {
    renderRunner({ result: { value: { a: [1] } }, running: true });
    const output = screen.getByRole('region', { name: 'Invocation result' });
    expect(output.getAttribute('aria-busy')).toBe('true');
    expect(output.textContent).toBe('{\n  "a": [\n    1\n  ]\n}');
    fireEvent.click(screen.getByRole('switch', { name: 'Pretty-print' }));
    expect(output.textContent).toBe('{"a":[1]}');
  });

  it('logs each run at its time to the second, with its duration or an error', () => {
    renderRunner({
      history: [run({ id: 'run-2', ok: false, preview: 'Boom' }), run({ id: 'run-1' })],
    });
    const runs = screen.getByRole('region', { name: /Recent runs/ });
    expect(within(runs).getByRole('heading').textContent).toContain('2');
    const items = within(runs).getAllByRole('listitem');
    expect(items).toHaveLength(2);
    const time = items[1]?.querySelector('time');
    expect(time?.getAttribute('datetime')).toBe(new Date(AT).toISOString());
    expect(time?.textContent).toBe(formatTime(AT, { seconds: true }));
    expect(within(items[0] as HTMLElement).getByText('Error')).toBeTruthy();
    expect(within(items[0] as HTMLElement).getByText('Boom')).toBeTruthy();
    expect(within(items[1] as HTMLElement).getByText(`${formatCount(1234)} ms`)).toBeTruthy();
  });

  it('only restores the payload for a run of the selected function', () => {
    const onPayloadChange = vi.fn();
    renderRunner({
      onPayloadChange,
      history: [
        run({ payload: '{"a":1}' }),
        run({ id: 'run-2', name: 'other', payload: '{"b":2}' }),
      ],
    });
    fireEvent.click(screen.getByRole('button', { name: 'Restore payload' }));
    expect(onPayloadChange).toHaveBeenCalledWith('{"a":1}');
  });
});
