/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { PanelFailed } from './parts';

afterEach(cleanup);

describe('PanelFailed', () => {
  it('raises an alert for a failure of its own', () => {
    const retry = vi.fn();
    render(<PanelFailed what="deliveries" error="Timed out" onRetry={retry} />);
    const alert = screen.getByRole('alert');
    expect(alert.textContent).toContain('Could not load deliveries.');
    expect(alert.textContent).toContain('Timed out');
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(retry).toHaveBeenCalledTimes(1);
  });

  it('stays a polite status when the page already announced the failure', () => {
    const retry = vi.fn();
    render(<PanelFailed quiet what="their orders" error="Timed out" onRetry={retry} />);
    expect(screen.queryByRole('alert')).toBeNull();
    const status = screen.getByRole('status');
    expect(status.textContent).toContain('Could not load their orders');
    expect(status.textContent).toContain('Timed out');
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(retry).toHaveBeenCalledTimes(1);
  });

  it('leaves the retry to the page when it offers none of its own', () => {
    render(<PanelFailed quiet what="their orders" error="Timed out" />);
    expect(screen.getByRole('status').textContent).toContain('Could not load their orders');
    expect(screen.queryByRole('button')).toBeNull();
  });
});
