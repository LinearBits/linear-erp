// @vitest-environment happy-dom
import { createRef } from 'react';
import { cleanup, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

const crash = vi.hoisted(() => ({ reportCrash: vi.fn() }));
vi.mock('@/lib/telemetry/crashReporter', () => crash);
vi.mock('@/styles/ensureWorkspaceCss', () => ({
  ensureReactFlowCssLoaded: () => Promise.resolve(),
}));
vi.mock('./expression-canvas', () => ({
  default: () => {
    throw new Error('canvas exploded');
  },
}));

import ExpressionCanvasSlot from './expression-canvas-slot';
import { parseCron } from './cron';

describe('ExpressionCanvasSlot', () => {
  const width = Object.getOwnPropertyDescriptor(HTMLElement.prototype, 'clientWidth');
  beforeEach(() => {
    Object.defineProperty(HTMLElement.prototype, 'clientWidth', {
      configurable: true,
      get: () => 800,
    });
  });
  afterEach(() => {
    cleanup();
    if (width) Object.defineProperty(HTMLElement.prototype, 'clientWidth', width);
    else Reflect.deleteProperty(HTMLElement.prototype, 'clientWidth');
    crash.reportCrash.mockReset();
  });

  it('keeps the plain expression input when the canvas crashes', async () => {
    const quiet = vi.spyOn(console, 'error').mockImplementation(() => undefined);
    const expression = '0 9 * * 1-5';
    render(
      <ExpressionCanvasSlot
        expression={expression}
        parsed={parseCron(expression)}
        caretToken={null}
        caret={0}
        errorFields={new Set()}
        meaning="At 09:00 on weekdays"
        stale={false}
        invalid={false}
        copied={false}
        io={{
          inputRef: createRef<HTMLInputElement>(),
          onChange: () => undefined,
          onKeyDown: () => undefined,
          onCaret: () => undefined,
          onCopy: () => undefined,
        }}
        onPickField={() => undefined}
      />,
    );
    await waitFor(() => expect(crash.reportCrash).toHaveBeenCalled());
    const input = screen.getByRole('textbox', { name: 'Cron expression' }) as HTMLInputElement;
    expect(input.value).toBe(expression);
    expect(screen.getByText('At 09:00 on weekdays')).toBeTruthy();
    expect(screen.queryByText(/Could not show/)).toBeNull();
    quiet.mockRestore();
  });
});
