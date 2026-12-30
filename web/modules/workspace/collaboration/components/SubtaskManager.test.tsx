/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createEntity, deleteEntity, listEntities, updateEntity } from '@erp-platform/api/client';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { SubtaskManager } from './SubtaskManager';

vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => () => true,
}));
vi.mock('@erp-platform/api/client', () => ({
  listEntities: vi.fn(async () => ({
    items: [
      { id: 's1', title: 'Draft contract', status: 'completed' },
      { id: 's2', title: 'Send to legal', status: 'todo' },
    ],
    total: 2,
    page: 1,
    size: 100,
    hasMore: false,
  })),
  createEntity: vi.fn(async () => ({ id: 's3', title: 'Collect signature', status: 'todo' })),
  updateEntity: vi.fn(async () => ({ id: 's2', status: 'completed' })),
  deleteEntity: vi.fn(async () => undefined),
}));

beforeEach(() => resetErpResourcesForTests());
afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe('SubtaskManager', () => {
  it('loads subtasks, computes completion progress, toggles status, and creates new subtasks', async () => {
    render(<SubtaskManager parentTaskId="task-1" />);
    expect(await screen.findByText('Draft contract')).toBeTruthy();
    expect(screen.getByText('1 of 2 completed')).toBeTruthy();
    expect(listEntities).toHaveBeenCalledWith(
      'Task',
      expect.objectContaining({ filter: { parent_task_id: 'task-1' } }),
    );

    fireEvent.click(screen.getByRole('button', { name: 'Mark Send to legal complete' }));
    await waitFor(() =>
      expect(updateEntity).toHaveBeenCalledWith('Task', 's2', {
        status: 'completed',
        completed_date: expect.any(String),
      }),
    );

    fireEvent.change(screen.getByLabelText('New subtask title'), {
      target: { value: 'Collect signature' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Add' }));
    await waitFor(() =>
      expect(createEntity).toHaveBeenCalledWith('Task', {
        title: 'Collect signature',
        parent_task_id: 'task-1',
        status: 'todo',
      }),
    );
  });

  it('hides completed subtasks without changing progress and renames an open step', async () => {
    render(<SubtaskManager parentTaskId="task-1" />);
    await screen.findByText('Draft contract');
    fireEvent.click(screen.getByRole('switch', { name: 'Hide completed' }));
    expect(screen.queryByText('Draft contract')).toBeNull();
    expect(screen.getByText('1 of 2 completed')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Rename subtask Send to legal' }));
    fireEvent.change(screen.getByLabelText('Subtask title'), {
      target: { value: '  Verify contract  ' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() =>
      expect(updateEntity).toHaveBeenCalledWith('Task', 's2', { title: 'Verify contract' }),
    );
  });

  it('clears completion time on reopening and asks for confirmation before deleting', async () => {
    render(<SubtaskManager parentTaskId="task-1" />);
    fireEvent.click(await screen.findByRole('button', { name: 'Mark Draft contract incomplete' }));
    await waitFor(() =>
      expect(updateEntity).toHaveBeenCalledWith('Task', 's1', {
        status: 'todo',
        completed_date: null,
      }),
    );
    const remove = await screen.findByRole('button', { name: 'Remove subtask Send to legal' });
    await waitFor(() => expect(remove).toHaveProperty('disabled', false));
    fireEvent.click(remove);
    expect(deleteEntity).not.toHaveBeenCalled();
    fireEvent.click(
      within(screen.getByRole('alertdialog')).getByRole('button', { name: 'Remove' }),
    );
    await waitFor(() => expect(deleteEntity).toHaveBeenCalledWith('Task', 's2'));
  });
});
