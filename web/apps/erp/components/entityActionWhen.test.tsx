/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { FileTextIcon } from 'lucide-react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { defineEntitySurface, type EntityAction } from '@linearbits/sdk';
import { notViewersOwn, onceStarted } from '@erp/kit/actionRules';
import { listEntities } from '@erp-platform/api/client';
import { resetAccountCloudStorageForTests } from '@/lib/persistence/accountCloudStorage';
import { resetAccountSessionForTests } from '@/lib/session/accountSession';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { EntityTablePage } from './EntityTablePage';
import { QuickActionSheet } from './QuickActionSheet';

const ROWS = [
  { id: 'r1', name: 'Mine', status: 'pending', employee_id: 'e-me' },
  { id: 'r2', name: 'Theirs', status: 'pending', employee_id: 'e-2' },
  { id: 'r3', name: 'Also theirs', status: 'pending', employee_id: 'e-3' },
];

const toast = vi.hoisted(() => ({ push: vi.fn() }));

vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => toast,
}));

vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  listEntities: vi.fn(async () => ({
    items: ROWS,
    total: ROWS.length,
    page: 1,
    size: 25,
    hasMore: false,
  })),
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
const surface = defineEntitySurface({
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
  actions: [
    {
      id: 'approve',
      label: 'Approve',
      from: ['pending'],
      run: approve,
      done: 'Approved',
      ...notViewersOwn({ employees: ['employee_id'] }, "You can't approve your own leave request"),
    },
  ],
});

function renderPage() {
  return render(
    <MemoryRouter>
      <EntityTablePage surface={surface} moduleTitle="HR" icon={FileTextIcon} />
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

describe('an action with `when` on the entity table', () => {
  it('fetches the fields it reads and hides it on the rows it fails', async () => {
    renderPage();
    await screen.findByText('Mine');
    expect(listEntities).toHaveBeenCalledWith(
      'LeaveRequest',
      expect.objectContaining({ fields: expect.arrayContaining(['employee_id']) }),
    );
    expect(within(rowOf('Mine')).queryByRole('button', { name: 'Approve' })).toBeNull();
    expect(within(rowOf('Theirs')).getByRole('button', { name: 'Approve' })).toBeTruthy();
  });

  it('reviews an eligible action on a loaded record before running it', async () => {
    renderPage();
    fireEvent.click(await screen.findByText('Theirs'));
    const review = await screen.findByText(/Review available actions/);
    fireEvent.click(review);
    fireEvent.click(screen.getByRole('button', { name: 'Preview Approve' }));
    expect(approve).not.toHaveBeenCalled();
    const sheet = await screen.findByRole('dialog', { name: /Approve: Theirs/ });
    expect(within(sheet).getByText('Apply Approve to Theirs?')).toBeTruthy();
    fireEvent.click(within(sheet).getByRole('button', { name: 'Approve' }));
    await waitFor(() => expect(approve).toHaveBeenCalledTimes(1));
  });

  it('runs in bulk on the ticked rows it holds for and says how many it skipped', async () => {
    renderPage();
    await screen.findByText('Mine');
    for (const tick of await screen.findAllByRole('checkbox', { name: 'Tick this row' }))
      fireEvent.click(tick);
    const bar = screen.getByRole('toolbar', { name: 'Bulk actions for 3 selected' });
    fireEvent.click(within(bar).getByRole('button', { name: 'Approve' }));
    const dialog = await screen.findByRole('alertdialog', {
      name: 'Approve these 2 leave requests?',
    });
    expect(dialog.textContent).toContain("1 skipped: you can't approve your own leave request.");
    expect(approve).not.toHaveBeenCalled();
    fireEvent.click(within(dialog).getByRole('button', { name: 'Approve' }));
    await waitFor(() => expect(approve).toHaveBeenCalledTimes(2));
    expect(approve.mock.calls.map(([record]) => (record as { id: string }).id)).toEqual([
      'r2',
      'r3',
    ]);
    await waitFor(() =>
      expect(toast.push).toHaveBeenCalledWith(
        "Approve: 2 records. 1 skipped: you can't approve your own leave request.",
        'success',
      ),
    );
  });

  it('is not offered in bulk when no ticked row allows it', async () => {
    renderPage();
    await screen.findByText('Mine');
    fireEvent.click(within(rowOf('Mine')).getByRole('checkbox', { name: 'Tick this row' }));
    const bar = screen.getByRole('toolbar', { name: 'Bulk actions for 1 selected' });
    expect(within(bar).queryByRole('button', { name: 'Approve' })).toBeNull();
  });
});

describe('an action with `when` on a quick sheet', () => {
  const complete = {
    id: 'complete',
    label: 'Mark completed',
    from: ['confirmed'],
    run: vi.fn(async () => undefined),
    done: 'Completed',
    ...onceStarted('appointment_start', 'An appointment can be completed once it has started'),
  };

  const renderSheet = (start: string) =>
    render(
      <MemoryRouter>
        <QuickActionSheet
          record={{ id: 'a1', status: 'confirmed', appointment_start: start }}
          entity="Appointment"
          onClose={() => undefined}
          title="Haircut"
          fields={[]}
          refLabels={new Map()}
          actions={[complete]}
          resource="appointments"
          onDone={() => undefined}
        />
      </MemoryRouter>,
    );

  it('hides a step before the time it needs', () => {
    renderSheet('2026-12-12T11:00:00Z');
    expect(screen.queryByRole('button', { name: 'Mark completed' })).toBeNull();
  });

  it('offers it once that time has passed', () => {
    renderSheet('2026-12-12T09:00:00Z');
    expect(screen.getByRole('button', { name: 'Mark completed' })).toBeTruthy();
  });
});
