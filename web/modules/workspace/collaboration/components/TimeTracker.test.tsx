/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createEntity, listEntities } from '@erp-platform/api/client';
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
});
