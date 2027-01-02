// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';

const READ_AT = Date.now() - 2 * 60_000;

const { callErpFunction, reload, viewerRef } = vi.hoisted(() => ({
  callErpFunction: vi.fn<(name: string, body: Record<string, unknown>) => Promise<unknown>>(),
  reload: vi.fn(),
  viewerRef: { current: { userId: '', employeeIds: [] as string[], roles: [] as string[] } },
}));

const SHEETS = {
  items: [
    {
      id: 't1',
      name: 'Week 48',
      employee_id: 'e1',
      period_start: '2026-11-23',
      period_end: '2026-11-29',
      status: 'submitted',
      submitted_at: '2026-11-30T09:00:00Z',
    },
    {
      id: 't2',
      name: 'Week 49',
      employee_id: 'e2',
      period_start: '2026-11-30',
      period_end: '2026-12-06',
      status: 'submitted',
      submitted_at: '2026-12-01T09:00:00Z',
    },
  ],
  total: 2,
  truncated: false,
};

const fixtures: Record<string, unknown> = {
  'entity:Timesheet:timesheets-approvals': SHEETS,
  'entity:TimesheetEntry:timesheets-approvals': {
    items: [
      { id: 'n1', timesheet_id: 't1', hours: 8, status: 'active' },
      { id: 'n2', timesheet_id: 't2', hours: 6.5, status: 'active' },
    ],
    total: 2,
    truncated: false,
  },
  'entity:Timesheet:timesheets-approvals-chained': new Set<string>(),
};
const errors: Record<string, string> = {};
const initialEntries = fixtures['entity:TimesheetEntry:timesheets-approvals'];
const staleErrors: Record<string, string> = {};

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (asked: string | null) => {
    const entries = 'entity:TimesheetEntry:timesheets-approvals';
    const key = asked?.startsWith(entries) ? entries : asked;
    return {
      data: key && !errors[key] ? fixtures[key] : undefined,
      loading: false,
      error: key ? (errors[key] ?? staleErrors[key] ?? null) : null,
      reload,
      updatedAt: READ_AT,
    };
  },
}));
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction,
  listEntities: vi.fn(),
}));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: vi.fn() }),
}));
vi.mock('@erp/hooks/useErpActionContext', () => ({
  useErpViewer: () => viewerRef.current,
}));
vi.mock('@erp/hooks/useErpSession', () => ({ useErpCan: () => () => true }));
vi.mock('@erp/hooks/useRefLabels', () => ({
  useRefLabels: () =>
    new Map([
      ['e1', 'Bo Lund'],
      ['e2', 'Ana Ruiz'],
    ]),
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({
    title,
    actions,
    children,
  }: {
    readonly title: string;
    readonly actions?: ReactNode;
    readonly children: ReactNode;
  }) => (
    <section aria-label={title}>
      {actions}
      {children}
    </section>
  ),
}));

import TimesheetApprovalsPage from './TimesheetApprovalsPage';

afterEach(() => {
  cleanup();
  callErpFunction.mockReset();
  reload.mockReset();
  for (const key of Object.keys(errors)) delete errors[key];
  for (const key of Object.keys(staleErrors)) delete staleErrors[key];
  fixtures['entity:Timesheet:timesheets-approvals'] = SHEETS;
  fixtures['entity:TimesheetEntry:timesheets-approvals'] = initialEntries;
  fixtures['entity:Timesheet:timesheets-approvals-chained'] = new Set<string>();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

function Location() {
  const location = useLocation();
  return <output aria-label="Location">{`${location.pathname}${location.search}`}</output>;
}

function renderQueue(url = '/erp/timesheets/approvals') {
  const tree = () => (
    <MemoryRouter initialEntries={[url]}>
      <TimesheetApprovalsPage />
      <Location />
    </MemoryRouter>
  );
  const view = render(tree());
  return { rerender: () => view.rerender(tree()) };
}

function renderTable(url?: string) {
  const view = renderQueue(url);
  fireEvent.click(screen.getByRole('button', { name: 'Table' }));
  return view;
}

const table = () => screen.getByRole('table', { name: 'Submitted timesheets' });
const employees = () =>
  within(table())
    .getAllByRole('link')
    .map((link) => link.textContent);
const location = () => screen.getByRole('status', { name: 'Location' }).textContent;

describe('TimesheetApprovalsPage', () => {
  it('selects earlier weeks beyond the six quick options', () => {
    const items = Array.from({ length: 8 }, (_, index) => ({
      ...SHEETS.items[0],
      id: `t${index}`,
      name: `Sheet ${index}`,
      period_start: `2026-0${index + 1}-01`,
    }));
    fixtures['entity:Timesheet:timesheets-approvals'] = { items, total: 8, truncated: false };
    renderTable();
    const older = screen.getByRole('combobox', { name: 'Older weeks' });
    fireEvent.change(older, { target: { value: '2025-12-29' } });
    expect(location()).toContain('week=2025-12-29');
    expect(within(table()).getByText('Sheet 0')).toBeTruthy();
    expect(employees()).toHaveLength(1);
  });

  it('filters by time waiting and by hours worked', () => {
    fixtures['entity:Timesheet:timesheets-approvals'] = {
      ...SHEETS,
      items: [
        { ...SHEETS.items[0], submitted_at: '2020-01-01' },
        { ...SHEETS.items[1], submitted_at: new Date().toISOString() },
      ],
    };
    fixtures['entity:TimesheetEntry:timesheets-approvals'] = {
      items: [{ id: 'n1', timesheet_id: 't1', hours: 42, status: 'active' }],
      total: 1,
      truncated: false,
    };
    renderTable();
    fireEvent.change(screen.getByRole('combobox', { name: 'Waiting time' }), {
      target: { value: '7' },
    });
    expect(employees()).toEqual(['Bo Lund']);
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    const hours = screen.getByRole('combobox', { name: 'Hours worked' });
    fireEvent.change(hours, { target: { value: 'over40' } });
    expect(employees()).toEqual(['Bo Lund']);
    fireEvent.change(hours, { target: { value: 'empty' } });
    expect(employees()).toEqual(['Ana Ruiz']);
  });

  it('approves only the checked sheets and updates the hours shown', async () => {
    callErpFunction.mockResolvedValue({});
    renderQueue();
    fireEvent.click(screen.getByRole('button', { name: 'Approve all shown (2)' }));
    const dialog = within(screen.getByRole('dialog', { name: 'Approve these timesheets?' }));
    fireEvent.click(dialog.getByRole('checkbox', { name: /Ana Ruiz/ }));
    expect(dialog.getByText(/^Approves 1 timesheet totalling 8 hours/)).toBeTruthy();
    fireEvent.click(dialog.getByRole('button', { name: 'Approve selected' }));
    await waitFor(() => expect(callErpFunction).toHaveBeenCalledTimes(1));
    expect(callErpFunction).toHaveBeenCalledWith('approveTimesheet', { id: 't1' });
  });

  it('withholds decisions on incomplete hours or changed approval chains', () => {
    const { rerender } = renderQueue();
    fireEvent.click(screen.getByRole('button', { name: 'Approve all shown (2)' }));
    fixtures['entity:Timesheet:timesheets-approvals-chained'] = new Set(['t1']);
    rerender();
    expect(screen.getByRole('button', { name: 'Approve all' }).hasAttribute('disabled')).toBe(true);
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    fixtures['entity:TimesheetEntry:timesheets-approvals'] = {
      items: [],
      total: 2,
      truncated: true,
    };
    rerender();
    expect(screen.queryByRole('button', { name: /Approve/ })).toBeNull();
    expect(callErpFunction).not.toHaveBeenCalled();
  });

  it('reviews the active timesheet with the employee’s own entries', () => {
    renderQueue();
    const queue = screen.getByRole('list', { name: 'Submitted timesheets' });
    expect(screen.getByRole('list', { name: 'Logged entries' }).textContent).toContain('6.5 h');
    fireEvent.click(within(queue).getByRole('button', { name: /Bo Lund/ }));
    expect(screen.getByRole('list', { name: 'Logged entries' }).textContent).toContain('8 h');
    expect(screen.getByRole('button', { name: 'Approve Bo Lund’s timesheet' })).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Approve Ana Ruiz’s timesheet' })).toBeNull();
  });

  it('withholds individual and batch decisions until approval-chain membership is known', () => {
    errors['entity:Timesheet:timesheets-approvals-chained'] = 'Could not read the chain';
    renderQueue();
    expect(screen.getByRole('list', { name: 'Submitted timesheets' })).toBeTruthy();
    expect(screen.queryByRole('button', { name: /Approve/ })).toBeNull();
    expect(screen.queryByRole('button', { name: /Send back/ })).toBeNull();
  });

  it('lists the queue newest period first, with a total row and when it was read', () => {
    renderTable();
    expect(employees()).toEqual(['Ana Ruiz', 'Bo Lund']);
    const footer = table().querySelector('tfoot');
    expect(footer?.textContent).toContain('2 timesheets');
    expect(footer?.textContent).toContain('14.5 h');
    expect(screen.getByText(/^Updated/).textContent).toMatch(/2 min/);
    expect(
      within(table())
        .getByRole('columnheader', { name: /Period/ })
        .getAttribute('aria-sort'),
    ).toBe('descending');
  });

  it('sorts by a column and keeps the order in the link', () => {
    renderTable();
    fireEvent.click(within(table()).getByRole('button', { name: /Employee/ }));
    expect(employees()).toEqual(['Ana Ruiz', 'Bo Lund']);
    expect(location()).toContain('sort=employee');
    fireEvent.click(within(table()).getByRole('button', { name: /Employee/ }));
    expect(employees()).toEqual(['Bo Lund', 'Ana Ruiz']);
    expect(location()).toContain('sort=-employee');
  });

  it('says when the search hides every timesheet, and clears it', () => {
    renderTable('/erp/timesheets/approvals?q=zed');
    expect(screen.getByText('No matches for “zed”')).toBeTruthy();
    expect(
      screen.getByText('Clear the search, pick another week, or show approval-chain timesheets.'),
    ).toBeTruthy();
    expect(screen.queryByRole('table', { name: 'Submitted timesheets' })).toBeNull();

    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(employees()).toEqual(['Ana Ruiz', 'Bo Lund']);
    expect(location()).toBe('/erp/timesheets/approvals');
    expect(document.activeElement).toBe(
      screen.getByRole('searchbox', { name: 'Search employee or timesheet' }),
    );
  });

  it('opens the row under the keyboard cursor', () => {
    renderTable();
    fireEvent.keyDown(document.body, { key: 'j' });
    expect(table().querySelector('tr[data-active="true"]')?.getAttribute('data-row-key')).toBe(
      't2',
    );
    fireEvent.keyDown(document.body, { key: 'Enter' });
    expect(location()).toBe('/erp/timesheets/timesheets?record=t2');
  });

  it('moves focus to the next row once an approved timesheet leaves the queue', async () => {
    callErpFunction.mockResolvedValue({});
    const { rerender } = renderQueue();
    const approve = screen.getByRole('button', { name: 'Approve Ana Ruiz’s timesheet' });
    approve.focus();
    fireEvent.click(approve);
    await waitFor(() =>
      expect(callErpFunction).toHaveBeenCalledWith('approveTimesheet', { id: 't2' }),
    );
    expect(document.activeElement).toBe(approve);

    fixtures['entity:Timesheet:timesheets-approvals'] = {
      ...SHEETS,
      items: SHEETS.items.filter((item) => item.id !== 't2'),
      total: 1,
    };
    rerender();
    await waitFor(() => expect(document.activeElement?.getAttribute('data-row-key')).toBe('t1'));
  });

  it('leaves focus alone once the viewer moved on from a cancelled send-back and that timesheet later leaves', async () => {
    const { rerender } = renderTable();
    fireEvent.click(screen.getByRole('button', { name: 'Send back Ana Ruiz’s timesheet' }));
    const sheet = await screen.findByRole('dialog', { name: 'Send the timesheet back?' });
    fireEvent.click(within(sheet).getByRole('button', { name: 'Cancel' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
    fireEvent.pointerDown(document.body);
    (document.activeElement as HTMLElement | null)?.blur();

    fixtures['entity:Timesheet:timesheets-approvals'] = {
      ...SHEETS,
      items: SHEETS.items.filter((item) => item.id !== 't2'),
      total: 1,
    };
    rerender();
    expect(employees()).toEqual(['Bo Lund']);
    expect(document.activeElement).toBe(document.body);
  });

  it('moves focus to the search box once a batch approval empties the queue', async () => {
    callErpFunction.mockResolvedValue({});
    const { rerender } = renderQueue();
    const approveAll = screen.getByRole('button', { name: 'Approve all shown (2)' });
    approveAll.focus();
    fireEvent.click(approveAll);
    const sheet = await screen.findByRole('dialog', { name: 'Approve these timesheets?' });
    fireEvent.click(within(sheet).getByRole('button', { name: 'Approve all' }));
    await waitFor(() => expect(callErpFunction).toHaveBeenCalledTimes(2));
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());

    fixtures['entity:Timesheet:timesheets-approvals'] = { items: [], total: 0, truncated: false };
    rerender();
    expect(screen.queryByRole('button', { name: /Approve all shown/ })).toBeNull();
    await waitFor(() =>
      expect(document.activeElement).toBe(
        screen.getByRole('searchbox', { name: 'Search employee or timesheet' }),
      ),
    );
  });

  it('reads an empty ?week= as the timesheets without a period, and goes back to all weeks', () => {
    fixtures['entity:Timesheet:timesheets-approvals'] = {
      ...SHEETS,
      items: [
        ...SHEETS.items,
        {
          id: 't3',
          name: 'Loose hours',
          employee_id: 'e1',
          period_start: null,
          period_end: null,
          status: 'submitted',
          submitted_at: '2026-12-01T10:00:00Z',
        },
      ],
      total: 3,
    };
    renderTable('/erp/timesheets/approvals?week=');
    const weeks = screen.getByRole('group', { name: 'Week the period starts' });
    expect(
      within(weeks)
        .getByRole('button', { name: /No period/ })
        .getAttribute('aria-pressed'),
    ).toBe('true');
    expect(within(table()).getByText('Loose hours')).toBeTruthy();
    expect(employees()).toEqual(['Bo Lund']);

    fireEvent.click(within(weeks).getByRole('button', { name: /All weeks/ }));
    expect(location()).toBe('/erp/timesheets/approvals');
    expect(employees()).toHaveLength(3);
  });

  it('raises a failed hours read, keeps a failed refresh quiet, and retries', () => {
    errors['entity:TimesheetEntry:timesheets-approvals'] = 'Entries are away.';
    staleErrors['entity:Timesheet:timesheets-approvals'] = 'The server is away.';
    renderTable();
    const hours = screen.getByText(/^Could not load the hours\./);
    expect(hours.closest('[role]')?.getAttribute('role')).toBe('alert');
    const stale = screen.getByText(/^Could not load the latest figures\. The server is away\./);
    expect(stale.closest('[role]')?.getAttribute('role')).toBe('status');
    expect(employees()).toEqual(['Ana Ruiz', 'Bo Lund']);

    fireEvent.click(within(stale.closest('[role]') as HTMLElement).getByRole('button'));
    expect(reload).toHaveBeenCalledTimes(3);
  });

  it('offers a retry when the queue cannot load', () => {
    errors['entity:Timesheet:timesheets-approvals'] = 'The server is away.';
    renderQueue();
    expect(screen.getByText('Timesheets could not load')).toBeTruthy();
    expect(screen.queryByRole('table', { name: 'Submitted timesheets' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(reload).toHaveBeenCalledTimes(1);
  });

  it('hides direct decisions on the viewer’s own submitted timesheet for non-admins', () => {
    viewerRef.current = { userId: 'u1', employeeIds: ['e1'], roles: ['manager'] };
    try {
      renderTable();
      expect(screen.queryByRole('button', { name: 'Approve Bo Lund’s timesheet' })).toBeNull();
      expect(screen.queryByRole('button', { name: 'Send back Bo Lund’s timesheet' })).toBeNull();
      expect(screen.getByRole('button', { name: 'Approve Ana Ruiz’s timesheet' })).toBeTruthy();
      expect(screen.getByRole('button', { name: 'Approve all shown (1)' })).toBeTruthy();
    } finally {
      viewerRef.current = { userId: '', employeeIds: [], roles: [] };
    }
  });
});
