/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createEntity, listEntities, updateEntity } from '@erp-platform/api/client';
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
      expect(updateEntity).toHaveBeenCalledWith('Task', 's2', { status: 'completed' }),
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
});
