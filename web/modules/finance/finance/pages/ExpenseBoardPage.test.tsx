/** @vitest-environment happy-dom */
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, expect, it, vi } from 'vitest';
import type { EntityAction } from '@linearbits/sdk';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import type { ExpenseRow } from '../lib/expenses';
import ExpenseBoardPage from './ExpenseBoardPage';

const expenses = [
  { id: 'held', description: 'Held expense', status: 'pending', amount: 20 },
  { id: 'mine-to-decide', description: 'Decidable expense', status: 'pending', amount: 30 },
];

vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  listEntities: vi.fn(async (entity: string) => ({
    items: entity === 'Expense' ? expenses : [],
    total: entity === 'Expense' ? expenses.length : 0,
    page: 1,
    size: 300,
    hasMore: false,
  })),
  callErpFunction: vi.fn(async (name: string) =>
    name === 'getPendingApprovals'
      ? {
          items: [
            { record_id: 'held', approval_id: 'held-request', can_decide: false },
            { record_id: 'mine-to-decide', approval_id: 'my-request', can_decide: true },
          ],
        }
      : {},
  ),
}));

vi.mock('@erp/hooks/useErpActionContext', async (importOriginal) => {
  const { actionAvailable } = await import('@erp/kit/actionRules');
  const now = new Date('2026-12-12T10:00:00Z');
  return {
    ...(await importOriginal<typeof import('@erp/hooks/useErpActionContext')>()),
    useActionAvailable: () => (action: EntityAction, record: Record<string, unknown>) =>
      actionAvailable(action, record, { userId: 'viewer', now }),
  };
});

vi.mock('@erp/components/ErpBoard', () => ({
  ErpBoard: ({
    items,
    canMove,
    onMove,
  }: {
    items: readonly ExpenseRow[];
    canMove: (item: ExpenseRow, to: string) => boolean;
    onMove: (item: ExpenseRow, to: string) => unknown;
  }) =>
    items.map((item) => (
      <button
        tabIndex={0}
        key={item.id}
        type="button"
        disabled={!canMove(item, 'approved')}
        onClick={() => void onMove(item, 'approved')}
        onDoubleClick={() => {
          void onMove(item, 'approved');
          void onMove(item, 'approved');
        }}
      >
        Approve {item.description}
      </button>
    )),
}));

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  resetErpResourcesForTests();
});

it('warns about partial totals even when the server only reports more pages', async () => {
  vi.mocked(listEntities).mockResolvedValueOnce({
    items: expenses,
    total: expenses.length,
    size: 2,
    page: 1,
    hasMore: true,
  });
  render(
    <MemoryRouter>
      <ExpenseBoardPage />
    </MemoryRouter>,
  );
  expect(await screen.findByText(/Showing the newest 2 expenses/)).toBeTruthy();
});

it('keeps cached expenses visible but blocks decisions after a failed refresh', async () => {
  render(
    <MemoryRouter>
      <ExpenseBoardPage />
    </MemoryRouter>,
  );
  const button = await screen.findByRole('button', { name: 'Approve Decidable expense' });
  await waitFor(() => expect(button).toHaveProperty('disabled', false));
  vi.mocked(listEntities).mockRejectedValueOnce(new Error('Refresh failed'));
  fireEvent.click(screen.getByRole('button', { name: /Refresh/ }));
  await waitFor(() => expect(button).toHaveProperty('disabled', true));
  await waitFor(() => expect(screen.getByText(/Refresh failed/)).toBeTruthy());
  expect(button).toHaveProperty('disabled', true);
});

it('blocks decisions when the pending approval lookup fails', async () => {
  vi.mocked(callErpFunction).mockRejectedValueOnce(new Error('Approvals unavailable'));
  render(
    <MemoryRouter>
      <ExpenseBoardPage />
    </MemoryRouter>,
  );
  expect(await screen.findByText(/Approvals unavailable/)).toBeTruthy();
  expect(screen.getByRole('button', { name: 'Approve Decidable expense' })).toHaveProperty(
    'disabled',
    true,
  );
  expect(callErpFunction).toHaveBeenCalledTimes(1);
});

it('sends one decision for duplicate moves before the board rerenders', async () => {
  render(
    <MemoryRouter>
      <ExpenseBoardPage />
    </MemoryRouter>,
  );
  const button = await screen.findByRole('button', { name: 'Approve Decidable expense' });
  await waitFor(() => expect(button).toHaveProperty('disabled', false));
  fireEvent.doubleClick(button);
  await waitFor(() =>
    expect(callErpFunction).toHaveBeenCalledWith('decideApprovalRequest', {
      approval_id: 'my-request',
      decision: 'approved',
    }),
  );
  expect(
    vi.mocked(callErpFunction).mock.calls.filter(([name]) => name === 'decideApprovalRequest'),
  ).toHaveLength(1);
});

it('filters the board by search and stage and reviews pending expenses in order', async () => {
  render(
    <MemoryRouter>
      <ExpenseBoardPage />
    </MemoryRouter>,
  );
  await screen.findByRole('button', { name: 'Review pending expenses' });
  fireEvent.change(screen.getByRole('searchbox', { name: 'Search expenses' }), {
    target: { value: 'decidable' },
  });
  expect(screen.queryByRole('button', { name: 'Approve Held expense' })).toBeNull();
  fireEvent.change(screen.getByRole('combobox', { name: 'Expense stage' }), {
    target: { value: 'paid' },
  });
  expect(screen.getByText('No matching expenses')).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
  expect(screen.getByRole('button', { name: 'Approve Held expense' })).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: 'Review pending expenses' }));
  expect(screen.getByText('1 of 2 pending')).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: 'Next expense' }));
  expect(screen.getByText('2 of 2 pending')).toBeTruthy();
  expect(screen.getByRole('button', { name: 'Next expense' })).toHaveProperty('disabled', true);
  fireEvent.click(screen.getByRole('button', { name: 'Previous expense' }));
  expect(screen.getByText('1 of 2 pending')).toBeTruthy();
});

it('holds blocked expense moves and decides the approver’s pending request', async () => {
  render(
    <MemoryRouter>
      <ExpenseBoardPage />
    </MemoryRouter>,
  );

  const held = await screen.findByRole<HTMLButtonElement>('button', {
    name: 'Approve Held expense',
  });
  const decidable = screen.getByRole<HTMLButtonElement>('button', {
    name: 'Approve Decidable expense',
  });
  await waitFor(() => expect(decidable.disabled).toBe(false));
  expect(held.disabled).toBe(true);
  expect(callErpFunction).toHaveBeenCalledWith(
    'getPendingApprovals',
    { record_type: 'expense', record_ids: ['held', 'mine-to-decide'] },
    expect.any(AbortSignal),
  );

  fireEvent.click(decidable);
  await waitFor(() =>
    expect(callErpFunction).toHaveBeenCalledWith('decideApprovalRequest', {
      approval_id: 'my-request',
      decision: 'approved',
    }),
  );
  expect(listEntities).not.toHaveBeenCalledWith('ApprovalWorkflow', expect.anything());
});
