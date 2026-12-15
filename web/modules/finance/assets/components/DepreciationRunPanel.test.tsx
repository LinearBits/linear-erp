/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { DepreciationRun } from '../hooks/useDepreciationRun';
import { DepreciationRunPanel } from './DepreciationRunPanel';

afterEach(cleanup);

function fakeRun(overrides: Partial<DepreciationRun> = {}): DepreciationRun {
  return {
    today: '2026-04-15',
    month: '2026-03',
    setMonth: vi.fn(),
    monthError: null,
    running: false,
    result: null,
    error: null,
    run: vi.fn(() => Promise.resolve()),
    ...overrides,
  };
}

function renderPanel(run: DepreciationRun, lastPosted: string | null = '2026-02') {
  render(
    <DepreciationRunPanel
      run={run}
      canRun
      activeSchedules={1}
      lastPosted={lastPosted}
      scheduleName={() => 'Van schedule'}
      money={(value) => value.toFixed(2)}
    />,
  );
}

describe('DepreciationRunPanel', () => {
  it('asks before posting the run', async () => {
    const run = fakeRun();
    renderPanel(run);
    expect(screen.getByText(/1 active schedule ·/)).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'Run depreciation' }));
    expect(run.run).not.toHaveBeenCalled();

    const dialog = screen.getByRole('alertdialog');
    const confirm = within(dialog).getByRole('button', { name: 'Run depreciation' });
    expect(confirm.getAttribute('data-variant')).toBe('primary');
    fireEvent.click(confirm);
    expect(run.run).toHaveBeenCalledTimes(1);
    await vi.waitFor(() => expect(screen.queryByRole('alertdialog')).toBeNull());
  });

  it('reports a missing month without asking first', () => {
    const run = fakeRun({ month: '' });
    renderPanel(run);
    fireEvent.click(screen.getByRole('button', { name: 'Run depreciation' }));
    expect(screen.queryByRole('alertdialog')).toBeNull();
    expect(run.run).toHaveBeenCalledTimes(1);
  });

  it('says the run is posting on the confirm while it waits', () => {
    const panel = (run: DepreciationRun) => (
      <DepreciationRunPanel
        run={run}
        canRun
        activeSchedules={1}
        lastPosted="2026-02"
        scheduleName={() => 'Van schedule'}
        money={(value) => value.toFixed(2)}
      />
    );
    const { rerender } = render(panel(fakeRun()));
    fireEvent.click(screen.getByRole('button', { name: 'Run depreciation' }));

    rerender(panel(fakeRun({ running: true })));

    const dialog = screen.getByRole('alertdialog');
    const confirm = within(dialog).getByRole('button', { name: 'Running…' });
    expect(confirm.getAttribute('aria-busy')).toBe('true');
    expect(within(dialog).getByRole('button', { name: 'Cancel' })).toBeTruthy();
  });

  it('claims nothing about posted months until the latest entries are read', () => {
    renderPanel(fakeRun(), null);
    expect(screen.getByText(/^1 active schedule\. The run posts/)).toBeTruthy();
    expect(screen.queryByText(/nothing posted yet/)).toBeNull();
  });

  it('cannot start a second run while one is posting', () => {
    renderPanel(fakeRun({ running: true }));
    const button = screen.getByRole('button', { name: 'Running…' });
    expect(button.getAttribute('aria-disabled')).toBe('true');
    expect(button.getAttribute('aria-busy')).toBe('true');
  });

  it('claims no schedule count, and cannot run, until the schedules are read', () => {
    const run = fakeRun();
    render(
      <DepreciationRunPanel
        run={run}
        canRun
        activeSchedules={null}
        lastPosted=""
        scheduleName={() => 'Van schedule'}
        money={(value) => value.toFixed(2)}
      />,
    );
    expect(screen.getByText(/^Nothing posted yet\. The run posts/)).toBeTruthy();
    expect(screen.queryByText(/active schedules?/)).toBeNull();
    const button = screen.getByRole('button', { name: 'Run depreciation' }) as HTMLButtonElement;
    expect(button.disabled).toBe(true);
  });

  it('puts a missing month on its field and moves focus there', () => {
    renderPanel(fakeRun({ month: '', monthError: 'Pick the month to depreciate through.' }));
    const month = screen.getByLabelText(/^Through/);
    expect(month.getAttribute('aria-invalid')).toBe('true');
    expect(month.getAttribute('aria-required')).toBe('true');
    const describedBy = month.getAttribute('aria-describedby') ?? '';
    expect(document.getElementById(describedBy)?.textContent).toBe(
      'Pick the month to depreciate through.',
    );
    expect(document.activeElement).toBe(month);
  });

  it('takes focus back to a month still missing on another try', () => {
    const run = fakeRun({ month: '', monthError: 'Pick the month to depreciate through.' });
    renderPanel(run);
    const button = screen.getByRole('button', { name: 'Run depreciation' });
    button.focus();

    fireEvent.click(button);

    expect(run.run).toHaveBeenCalledTimes(1);
    expect(document.activeElement).toBe(screen.getByLabelText(/^Through/));
  });

  it('does not start from the month field while nothing is active', () => {
    const run = fakeRun();
    render(
      <DepreciationRunPanel
        run={run}
        canRun
        activeSchedules={0}
        lastPosted=""
        scheduleName={() => 'Van schedule'}
        money={(value) => value.toFixed(2)}
      />,
    );
    const form = screen.getByLabelText(/^Through/).closest('form');
    if (form) fireEvent.submit(form);
    expect(screen.queryByRole('alertdialog')).toBeNull();
    expect(run.run).not.toHaveBeenCalled();
  });
});
