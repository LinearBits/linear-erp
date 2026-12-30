/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createEntity, deleteEntity, listEntities } from '@erp-platform/api/client';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { TimeTracker } from './TimeTracker';

vi.mock('@erp/hooks/useErpSession', () => ({
  useErpBootstrap: () => ({ data: undefined }),
  useErpCan: () => () => true,
}));
vi.mock('@erp-platform/api/client', () => ({
  listEntities: vi.fn(async () => ({
    items: [
      { id: 'tl-1', hours: 1.5, description: 'Initial audit', log_date: '2026-12-10T12:00:00Z' },
    ],
    total: 1,
    page: 1,
    size: 100,
    hasMore: false,
  })),
  createEntity: vi.fn(async () => ({ id: 'tl-2', hours: 2 })),
  deleteEntity: vi.fn(async () => undefined),
}));

beforeEach(() => resetErpResourcesForTests());
afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  vi.clearAllMocks();
});

describe('TimeTracker', () => {
  it('displays logged total hours and creates a new TimeLog entry', async () => {
    render(<TimeTracker taskId="task-9" />);
    expect(await screen.findByText('Initial audit')).toBeTruthy();
    expect(screen.getByText('1.5h')).toBeTruthy();
    expect(listEntities).toHaveBeenCalledWith(
      'TimeLog',
      expect.objectContaining({ filter: { task_id: 'task-9' } }),
    );

    fireEvent.change(screen.getByLabelText(/Hours/i), { target: { value: '2' } });
    fireEvent.change(screen.getByLabelText(/Note/i), { target: { value: 'Code review' } });
    fireEvent.click(screen.getByRole('button', { name: 'Log' }));
    await waitFor(() =>
      expect(createEntity).toHaveBeenCalledWith(
        'TimeLog',
        expect.objectContaining({ task_id: 'task-9', hours: 2, description: 'Code review' }),
      ),
    );
  });

  it('keeps a running timer when the tab is left, and forgets it once stopped', async () => {
    const first = render(<TimeTracker taskId="task-timer" />);
    fireEvent.click(screen.getByRole('button', { name: 'Start timer' }));
    first.unmount();

    const again = render(<TimeTracker taskId="task-timer" />);
    fireEvent.click(screen.getByRole('button', { name: 'Stop & fill' }));
    expect(screen.getByLabelText<HTMLInputElement>(/Hours/i).value).toBe('0.25');
    again.unmount();

    render(<TimeTracker taskId="task-timer" />);
    expect(screen.getByRole('button', { name: 'Start timer' })).toBeTruthy();
  });

  it('offers a retry when the logs do not load', async () => {
    vi.mocked(listEntities).mockRejectedValueOnce(new Error('Down'));
    render(<TimeTracker taskId="task-9" />);
    fireEvent.click(await screen.findByRole('button', { name: 'Try again' }));
    expect(await screen.findByText('Initial audit')).toBeTruthy();
  });

  it('persists pauses, excludes the paused interval and adds elapsed time to an existing entry', async () => {
    const first = render(<TimeTracker taskId="task-pause" />);
    await screen.findByText('Initial audit');
    let now = Date.now();
    vi.spyOn(Date, 'now').mockImplementation(() => now);
    fireEvent.click(screen.getByRole('button', { name: 'Start timer' }));
    now += 900_000;
    fireEvent.click(screen.getByRole('button', { name: 'Pause' }));
    first.unmount();
    now += 3_600_000;
    render(<TimeTracker taskId="task-pause" />);
    expect(screen.getByText('00:15:00')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Resume' }));
    now += 900_000;
    fireEvent.click(screen.getByRole('button', { name: '+15 min' }));
    fireEvent.click(screen.getByRole('button', { name: 'Stop & add' }));
    expect(screen.getByLabelText<HTMLInputElement>(/Hours/i).value).toBe('0.75');
    expect(screen.getByRole('button', { name: 'Start timer' })).toBeTruthy();
  });

  it('filters entries by date and confirms removal', async () => {
    render(<TimeTracker taskId="task-filter" />);
    await screen.findByText('Initial audit');
    fireEvent.change(screen.getByLabelText('Entries on'), { target: { value: '2026-12-09' } });
    expect(screen.getByText('No entries on this date.')).toBeTruthy();
    expect(screen.queryByText('Initial audit')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'All dates' }));
    fireEvent.click(screen.getByRole('button', { name: 'Remove time entry' }));
    expect(deleteEntity).not.toHaveBeenCalled();
    const dialog = screen.getByRole('alertdialog');
    fireEvent.click(within(dialog).getByRole('button', { name: 'Remove' }));
    await waitFor(() => expect(deleteEntity).toHaveBeenCalledWith('TimeLog', 'tl-1'));
  });
});
