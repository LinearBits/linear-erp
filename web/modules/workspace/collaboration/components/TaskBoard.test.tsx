// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter, Route, Routes, useNavigate } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { useState } from 'react';
import type { ErpRecord } from '@erp/kit/entity';
import { TaskBoard } from './TaskBoard';

const { updateEntity, getEntity, toastPush, pushUndo } = vi.hoisted(() => ({
  updateEntity: vi.fn(),
  getEntity: vi.fn(),
  toastPush: vi.fn(),
  pushUndo: vi.fn(),
}));

vi.mock('@erp-platform/api/client', () => ({
  updateEntity: (...args: unknown[]) => updateEntity(...args),
  getEntity: (...args: unknown[]) => getEntity(...args),
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: () => ({ data: undefined, error: null, loading: false, reload: vi.fn() }),
}));

vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => () => true,
}));

vi.mock('@erp/hooks/useErpUndo', () => ({
  useErpUndo: () => ({ pushUndo, versions: new Map() }),
}));

vi.mock('@linearbits/sdk/ui', async (original) => ({
  ...(await original<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: toastPush }),
}));

vi.mock('./RecordCommentsPanel', () => ({
  RecordCommentsPanel: ({ entityId }: { entityId: string }) => {
    const [draft, setDraft] = useState('');
    return (
      <div>
        <span data-testid="comment-target">{entityId}</span>
        <input
          aria-label="Draft comment"
          value={draft}
          onChange={(e) => setDraft(e.target.value)}
        />
      </div>
    );
  },
}));

vi.mock('./SubtaskManager', () => ({ SubtaskManager: () => null }));
vi.mock('./TimeTracker', () => ({ TimeTracker: () => null }));
vi.mock('./templates/TemplateButtons', () => ({ SaveAsTemplateButton: () => null }));

vi.mock('@erp/components/ErpBoard', () => ({
  ErpBoard: ({
    items,
    onMove,
  }: {
    items: readonly ErpRecord[];
    onMove?: (item: ErpRecord, to: string) => void;
  }) => (
    <div>
      {items.map((item) => (
        <button
          tabIndex={0}
          key={String(item.id)}
          type="button"
          onClick={() => onMove?.(item, 'in_progress')}
        >
          {`Move ${String(item.title)}`}
        </button>
      ))}
    </div>
  ),
}));

const TASKS: readonly ErpRecord[] = [
  { id: 't1', title: 'Task One', status: 'todo', updated_at: '2026-10-01T10:00:00Z' },
  { id: 't2', title: 'Task Two', status: 'todo', updated_at: '2026-10-01T11:00:00Z' },
];

function Switcher() {
  const navigate = useNavigate();
  return (
    <button tabIndex={0} type="button" onClick={() => void navigate('/?task=t2')}>
      Switch to t2
    </button>
  );
}

beforeEach(() => {
  updateEntity.mockReset();
  getEntity.mockReset();
  toastPush.mockReset();
  pushUndo.mockReset();
});

afterEach(() => {
  cleanup();
});

describe('TaskBoard hardening', () => {
  it('remounts RecordCommentsPanel when switching tasks and forwards updated_at with single-flight guard on move', async () => {
    let resolveMove!: (v: unknown) => void;
    updateEntity.mockImplementation(
      () =>
        new Promise((resolve) => {
          resolveMove = resolve;
        }),
    );

    render(
      <MemoryRouter initialEntries={['/?task=t1']}>
        <Routes>
          <Route
            path="*"
            element={
              <>
                <Switcher />
                <TaskBoard
                  label="Tasks"
                  view="board"
                  grouping="status"
                  tasks={TASKS}
                  people={[]}
                  hideCompleted={false}
                  loading={false}
                  currency="USD"
                  showLinked={false}
                />
              </>
            }
          />
        </Routes>
      </MemoryRouter>,
    );

    const draftInput = screen.getByLabelText('Draft comment') as HTMLInputElement;
    fireEvent.change(draftInput, { target: { value: 'Secret note for t1' } });
    expect(draftInput.value).toBe('Secret note for t1');

    fireEvent.click(screen.getByRole('button', { name: 'Switch to t2' }));
    await waitFor(() => expect(screen.getByTestId('comment-target').textContent).toBe('t2'));
    expect((screen.getByLabelText('Draft comment') as HTMLInputElement).value).toBe('');

    // Trigger two rapid moves on Task One; second call must be ignored while first is in flight.
    const moveBtn = screen.getByRole('button', { name: 'Move Task One' });
    fireEvent.click(moveBtn);
    fireEvent.click(moveBtn);
    expect(updateEntity).toHaveBeenCalledTimes(1);
    expect(updateEntity).toHaveBeenCalledWith(
      'Task',
      't1',
      { status: 'in_progress', completed_date: null },
      '2026-10-01T10:00:00Z',
    );
    resolveMove({ id: 't1', status: 'in_progress', updated_at: '2026-10-01T10:05:00Z' });
  });
});
