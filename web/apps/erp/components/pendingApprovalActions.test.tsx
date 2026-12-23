/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { FileTextIcon } from 'lucide-react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { defineEntitySurface, type EntityAction } from '@linearbits/sdk';
import { allGates, notAwaitingApproval, notViewersOwn } from '@erp/kit/actionRules';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { resetAccountCloudStorageForTests } from '@/lib/persistence/accountCloudStorage';
import { resetAccountSessionForTests } from '@/lib/session/accountSession';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { EntityTablePage } from './EntityTablePage';

const ROWS = [
  { id: 'r1', name: 'Free', status: 'pending', employee_id: 'e-2' },
  { id: 'r2', name: 'On a chain', status: 'pending', employee_id: 'e-3' },
  { id: 'r3', name: 'Mine to decide', status: 'pending', employee_id: 'e-4' },
];

vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  listEntities: vi.fn(async () => ({
    items: ROWS,
    total: ROWS.length,
    page: 1,
    size: 25,
    hasMore: false,
  })),
  callErpFunction: vi.fn(async (name: string) =>
    name === 'getPendingApprovals'
      ? {
          items: [
            { record_id: 'r2', approval_id: 'ap-2', requested_by_me: false, can_decide: false },
            { record_id: 'r3', approval_id: 'ap-3', requested_by_me: false, can_decide: true },
          ],
        }
      : {},
  ),
  getEntityLifecycle: vi.fn(async () => ({ can_delete: false, archivable: false })),
  erpRequest: vi.fn(),
  getEntity: vi.fn(async (_entity: string, id: string) => ROWS.find((row) => row.id === id)),
}));

vi.mock('@erp/hooks/useErpActionContext', async (importOriginal) => {
  const { actionAvailable } = await import('@erp/kit/actionRules');
  const now = new Date('2026-12-12T10:00:00Z');
  return {
    ...(await importOriginal<typeof import('@erp/hooks/useErpActionContext')>()),
    useActionAvailable: () => (action: EntityAction, record: Record<string, unknown>) =>
      actionAvailable(action, record, { userId: 'u-me', employeeIds: ['e-me'], now }),
  };
});

const approve = vi.fn(async () => undefined);
const leaveSurface = (actions: readonly EntityAction[]) =>
  defineEntitySurface({
    id: 'leave',
    entity: 'LeaveRequest',
    title: 'Leave requests',
    noun: 'Leave request',
    resource: 'employees',
    titleField: 'name',
    fields: [
      { key: 'name', label: 'Name', type: 'text', column: true },
      {
        key: 'status',
        label: 'Status',
        type: 'enum',
        options: [{ value: 'pending', label: 'Pending' }],
      },
    ],
    actions,
  });

const gatedApprove: EntityAction = {
  id: 'approve',
  label: 'Approve',
  from: ['pending'],
  run: approve,
  done: 'Approved',
  ...allGates(
    notViewersOwn({ employees: ['employee_id'] }, "You can't approve your own leave request"),
    notAwaitingApproval(),
  ),
};

function renderPage(actions: readonly EntityAction[] = [gatedApprove]) {
  return render(
    <MemoryRouter>
      <EntityTablePage surface={leaveSurface(actions)} moduleTitle="HR" icon={FileTextIcon} />
    </MemoryRouter>,
  );
}

const rowOf = (name: string) => screen.getByText(name).closest('tr') as HTMLElement;

beforeEach(() => {
  vi.clearAllMocks();
  window.localStorage.clear();
  resetAccountSessionForTests();
  resetAccountCloudStorageForTests();
  resetErpResourcesForTests();
});

afterEach(() => cleanup());

describe('a record waiting for its approval request', () => {
  it('reads the page’s requests in one call, never as a list field', async () => {
    renderPage();
    await screen.findByText('Free');
    await waitFor(() =>
      expect(callErpFunction).toHaveBeenCalledWith(
        'getPendingApprovals',
        { record_type: 'leave_request', record_ids: ['r1', 'r2', 'r3'] },
        expect.anything(),
      ),
    );
    expect(callErpFunction).toHaveBeenCalledTimes(1);
    const fields = vi.mocked(listEntities).mock.calls[0]?.[1]?.fields ?? [];
    expect(fields).toContain('employee_id');
    expect(fields).not.toContain('pending_approval');
  });

  it('hides the decision and links to the request in Approvals', async () => {
    renderPage();
    const waiting = await screen.findByRole('link', { name: 'Waiting for approval' });
    expect(rowOf('On a chain').contains(waiting)).toBe(true);
    expect(waiting.getAttribute('href')).toBe('/erp/operations/approvals?record=ap-2');
    expect(within(rowOf('On a chain')).queryByRole('button', { name: 'Approve' })).toBeNull();
    const decide = within(rowOf('Mine to decide')).getByRole('link', {
      name: 'Decide in Approvals',
    });
    expect(decide.getAttribute('href')).toBe('/erp/operations/approvals?record=ap-3');
    expect(within(rowOf('Mine to decide')).queryByRole('button', { name: 'Approve' })).toBeNull();
    expect(within(rowOf('Free')).getByRole('button', { name: 'Approve' })).toBeTruthy();
  });

  it('is skipped by a bulk run, which says why', async () => {
    renderPage();
    await screen.findByRole('link', { name: 'Waiting for approval' });
    for (const tick of await screen.findAllByRole('checkbox', { name: 'Tick this row' }))
      fireEvent.click(tick);
    const bar = screen.getByRole('toolbar', { name: 'Bulk actions for 3 selected' });
    fireEvent.click(within(bar).getByRole('button', { name: 'Approve' }));
    const dialog = await screen.findByRole('alertdialog', {
      name: 'Approve this leave request?',
    });
    expect(dialog.textContent).toContain(
      "2 skipped: you can't approve your own leave request; waiting for its approvers in Approvals.",
    );
    fireEvent.click(within(dialog).getByRole('button', { name: 'Approve' }));
    await waitFor(() => expect(approve).toHaveBeenCalledTimes(1));
    expect((approve.mock.calls[0] as unknown[])[0]).toMatchObject({ id: 'r1' });
  });

  it('is not looked up on a list whose actions do not wait for requests', async () => {
    renderPage([{ ...gatedApprove, when: undefined, whenFields: undefined }]);
    await screen.findByText('Free');
    expect(within(rowOf('On a chain')).getByRole('button', { name: 'Approve' })).toBeTruthy();
    expect(callErpFunction).not.toHaveBeenCalledWith(
      'getPendingApprovals',
      expect.anything(),
      expect.anything(),
    );
  });
});
