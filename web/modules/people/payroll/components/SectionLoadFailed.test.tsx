// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { SectionLoadFailed } from './SectionLoadFailed';

afterEach(cleanup);

describe('SectionLoadFailed', () => {
  it('shows the failure card when the section has nothing to show', () => {
    const retry = vi.fn();
    render(
      <SectionLoadFailed kind="card" what="the recent runs" error="Offline" onRetry={retry} />,
    );
    const alert = screen.getByRole('alert');
    expect(alert.textContent).toContain('Could not load the recent runs.');
    expect(alert.textContent).toContain('Offline');
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(retry).toHaveBeenCalledTimes(1);
  });

  it('shows the compact line above the last rows read, leaving focus where it is', () => {
    const retry = vi.fn();
    const elsewhere = document.createElement('button');
    document.body.append(elsewhere);
    elsewhere.focus();
    render(
      <SectionLoadFailed
        kind="line"
        what="the payslips"
        error="Timed out"
        onRetry={retry}
        lineClassName="m-2"
      />,
    );
    expect(screen.queryByRole('alert')).toBeNull();
    const line = screen.getByRole('status');
    expect(line.textContent).toContain('Could not load the payslips. Timed out');
    expect(line.className).toContain('m-2');
    expect(document.activeElement).toBe(elsewhere);
    elsewhere.remove();
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(retry).toHaveBeenCalledTimes(1);
  });

  it('keeps the card quiet where another section already raised the failure', () => {
    render(
      <SectionLoadFailed
        kind="card"
        quiet
        what="the approved runs"
        error="Offline"
        onRetry={() => undefined}
      />,
    );
    expect(screen.queryByRole('alert')).toBeNull();
    expect(screen.getByRole('status').textContent).toContain('Could not load the approved runs.');
  });

  it('shows nothing when no read failed', () => {
    const { container } = render(
      <SectionLoadFailed kind={null} what="the year" error={null} onRetry={() => undefined} />,
    );
    expect(container.childElementCount).toBe(0);
  });
});
