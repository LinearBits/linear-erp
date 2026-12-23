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
      >
        Approve {item.description}
      </button>
    )),
}));

afterEach(() => {
  cleanup();
  resetErpResourcesForTests();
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
