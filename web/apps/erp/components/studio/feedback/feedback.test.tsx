/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { buildErrorTroubleshootingPrompt, ErrorCodeTooltip } from './ErrorCodeTooltip';

afterEach(cleanup);

describe('studio/feedback components', () => {
  it('ErrorCodeTooltip builds AI prompt and opens popover on click', () => {
    expect(buildErrorTroubleshootingPrompt('ERP-409', 'billing', 'Period locked')).toContain(
      'ERP-409',
    );
    render(
      <ErrorCodeTooltip errorCode="ERP-409" service="billing" description="Period is closed">
        <code>ERP-409</code>
      </ErrorCodeTooltip>,
    );
    const trigger = screen.getByRole('button', { name: /ERP-409/ });
    // Simulate real browser click sequence: pointerDown -> focus -> click.
    fireEvent.pointerDown(trigger);
    fireEvent.focus(trigger);
    fireEvent.click(trigger);
    expect(screen.getByRole('dialog', { name: 'Details for ERP-409' }).textContent).toContain(
      'Period is closed',
    );
    fireEvent.blur(trigger, { relatedTarget: null });
    expect(screen.queryByRole('dialog', { name: 'Details for ERP-409' })).toBeNull();

    fireEvent.click(trigger);
    const behind = vi.fn();
    window.addEventListener('keydown', behind);
    fireEvent.keyDown(trigger, { key: 'Escape' });
    window.removeEventListener('keydown', behind);
    expect(screen.queryByRole('dialog', { name: 'Details for ERP-409' })).toBeNull();
    expect(behind).not.toHaveBeenCalled();
  });
});
