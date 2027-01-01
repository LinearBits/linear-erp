// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { addDays, localIsoDay } from '@erp/kit/days';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import type { LeaveRow, Person } from '../lib/people';

const today = localIsoDay();
const soon = addDays(today, 3);

const staff: Person[] = [
  {
    id: 'e1',
    name: 'Ada Lovelace',
    title: 'Lead',
    departmentId: 'd1',
    managerId: '',
    status: 'active',
    hireDate: '2020-01-01',
    email: '',
  },
];
const leave = (id: string, status: string, start = today, end = today): LeaveRow => ({
  id,
  employeeId: 'e1',
  typeId: 't1',
  start,
  end,
  days: 1,
  status,
});

const state = vi.hoisted(() => ({ failing: null as string | null, denied: new Set<string>() }));
const reads = vi.hoisted(() => new Map<string, unknown>());
const call = vi.hoisted(() => vi.fn((..._args: unknown[]) => Promise.resolve({})));

vi.mock('@erp-platform/api/useErpResource', async () => {
  const { useEffect, useState } = await import('react');
  return {
    invalidateErpResources: () => undefined,
    useErpResource: (key: string | null, load?: (signal: AbortSignal) => Promise<unknown>) => {
      const [reload] = useState(() => () => undefined);
      const [live, setLive] = useState<{
        key: string | null;
        data: unknown;
        error: string | null;
      }>({ key: null, data: undefined, error: null });
      const isLive = Boolean(key && load && key.startsWith('hr:leave-preview:'));
      useEffect(() => {
        if (!isLive || !key || !load) return undefined;
        const controller = new AbortController();
        void load(controller.signal).then(
          (data) => {
            if (!controller.signal.aborted) setLive({ key, data, error: null });
          },
          (err: unknown) => {
            if (!controller.signal.aborted) {
              setLive({ key, data: undefined, error: err instanceof Error ? err.message : 'err' });
            }
          },
        );
        return () => controller.abort();
        // eslint-disable-next-line react-hooks/exhaustive-deps
      }, [key, isLive]);
      if (key === null)
        return { data: undefined, error: null, errorStatus: null, loading: false, reload };
      if (isLive) {
        return {
          data: live.key === key ? live.data : undefined,
          error: live.key === key ? live.error : null,
          errorStatus: null,
          loading: live.key !== key,
          reload,
        };
      }
      if (state.failing && key.startsWith(state.failing))
        return { data: undefined, error: 'Server down', errorStatus: 503, loading: false, reload };
      const match = [...reads.keys()].find((prefix) => key.startsWith(prefix));
      return {
        data: match === undefined ? undefined : reads.get(match),
        error: null,
        errorStatus: null,
        loading: false,
        reload,
        updatedAt: Date.now() - 60_000,
      };
    },
  };
});
vi.mock('@erp-platform/api/client', () => ({ callErpFunction: call }));
const toast = vi.hoisted(() => vi.fn());
const saveBlob = vi.hoisted(() => vi.fn<(file: Blob, name: string) => void>());
vi.mock('@erp-platform/api/attachments', () => ({ saveBlob }));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: toast }),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string | undefined) => !state.denied.has(permission ?? ''),
}));
const pickerFilters = vi.hoisted(() => new Map<string, unknown>());
vi.mock('@erp/components/RefPicker', () => ({
  RefPicker: ({
    name,
    value,
    onChange,
    filter,
  }: {
    readonly name: string;
    readonly value: string;
    readonly onChange: (value: string) => void;
    readonly filter?: unknown;
  }) => {
    pickerFilters.set(name, filter);
    return <input name={name} value={value} onChange={(event) => onChange(event.target.value)} />;
  },
}));
vi.mock('@erp/components/ErpPage', async () => {
  const kit =
    await vi.importActual<typeof import('@erp/components/PageKit')>('@erp/components/PageKit');
  return {
    ErpPanel: kit.ErpSection,
    ErpPage: ({
      title,
      actions,
      children,
    }: {
      readonly title: string;
      readonly actions?: ReactNode;
      readonly children: ReactNode;
    }) => (
      <main aria-label={title}>
        {actions}
        {children}
      </main>
    ),
  };
});

import LeaveApprovalsPage from './LeaveApprovalsPage';
import LeaveCalendarPage from './LeaveCalendarPage';
import { LeaveSection } from '../components/profile/LeaveSection';
import RequestLeavePage from './RequestLeavePage';

function Where() {
  const location = useLocation();
  return <output aria-label="Address">{`${location.pathname}${location.search}`}</output>;
}

function show(page: ReactNode, path = '/') {
  return render(
    <MemoryRouter initialEntries={[path]}>
      {page}
      <Where />
    </MemoryRouter>,
  );
}

const address = () => screen.getByRole('status', { name: 'Address' }).textContent ?? '';

beforeEach(() => {
  reads.set('entity:Employee:hr-staff', { rows: staff, total: 1, truncated: false });
  reads.set('entity:LeaveType:hr-names', new Map([['t1', 'Annual leave']]));
  reads.set('entity:LeaveRequest:calendar', {
    leave: { rows: [leave('l1', 'approved')], total: 1, truncated: false },
    names: new Map([['e1', 'Ada Lovelace']]),
  });
  reads.set('entity:CompanyHoliday:calendar', []);
  reads.set('entity:LeaveRequest:hr-approvals-pending', {
    rows: [leave('p1', 'pending', soon, soon)],
    total: 1,
    truncated: false,
    reasons: new Map([['p1', 'Family visit']]),
  });
  reads.set('entity:LeaveRequest:hr-approvals-decided', {
    rows: [],
    total: 0,
    truncated: false,
    reasons: new Map(),
  });
  reads.set(
    'hr:leave-review:',
    new Map([
      [
        'p1',
        {
          id: 'p1',
          decision: 'direct',
          approvalId: '',
          years: [{ year: 2026, days: 1, available: 10 }],
        },
      ],
    ]),
  );
  reads.set('entity:LeaveRequest:hr-approvals-away', { rows: [], total: 0, truncated: false });
});

afterEach(() => {
  cleanup();
  reads.clear();
  state.failing = null;
  state.denied.clear();
  call.mockReset();
  call.mockImplementation(() => Promise.resolve({}));
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

describe('Employee leave', () => {
  beforeEach(() => {
    reads.set('entity:LeaveBalance:hr-profile:', [
      { id: 'b1', typeId: 't1', year: 2026, left: 8, used: 2, share: 0.2 },
    ]);
    reads.set('entity:LeaveRequest:hr-year:', {
      rows: [
        { ...leave('l1', 'approved', '2026-12-30', '2027-01-04'), days: 4 },
        leave('l2', 'pending', '2026-11-24', '2026-11-24'),
        { ...leave('l3', 'approved', '2026-11-23', '2026-11-23'), employeeId: 'e2' },
      ],
      total: 3,
      truncated: false,
    });
  });

  const open = () =>
    show(<LeaveSection employeeId="e1" year={2026} onYear={vi.fn()} canRequest={false} />);

  it('reads the year’s usage from balances when a request spans two years', () => {
    open();
    expect(screen.getByText(/2 days used this year/)).toBeTruthy();
    expect(screen.queryByText(/4 days approved this year/)).toBeNull();
    expect(screen.queryByText('Book leave')).toBeNull();
  });

  it('exports the filtered requests and opens the employee’s pending week', async () => {
    open();
    fireEvent.change(screen.getByRole('combobox', { name: 'Request status' }), {
      target: { value: 'pending' },
    });
    const link = screen.getByRole('link', { name: /View week/ }).getAttribute('href');
    expect(link).toContain('employee=e1');
    expect(link).toContain('date=2026-11-24');
    expect(link).toContain('show=all');
    fireEvent.click(screen.getByRole('button', { name: 'Download leave requests as CSV' }));
    const csv = await saveBlob.mock.calls.at(-1)![0].text();
    expect(csv).toContain('2026-11-24');
    expect(csv).not.toContain('2026-12-30');
    expect(csv).not.toContain('2026-11-23');
  });
});

describe('LeaveCalendarPage', () => {
  it('draws a pending request again when an approved day interrupts it', () => {
    reads.set('entity:LeaveRequest:calendar', {
      leave: {
        rows: [
          leave('p1', 'pending', '2026-11-23', '2026-11-25'),
          leave('a1', 'approved', '2026-11-24', '2026-11-24'),
        ],
        total: 2,
        truncated: false,
      },
      names: new Map([['e1', 'Ada Lovelace']]),
    });
    show(<LeaveCalendarPage />, '/?show=all&date=2026-11-24');
    const grid = screen.getByRole('table', { name: /^Leave, / });
    expect(within(grid).getAllByText('Annual leave')).toHaveLength(3);
  });

  it('jumps directly to a date and narrows the calendar by employee and leave type', () => {
    const day = '2026-11-24';
    reads.set(
      'entity:LeaveType:hr-names',
      new Map([
        ['t1', 'Annual leave'],
        ['t2', 'Study leave'],
      ]),
    );
    reads.set('entity:LeaveRequest:calendar', {
      leave: {
        rows: [
          leave('l1', 'approved', day, day),
          { ...leave('l2', 'approved', day, day), typeId: 't2', employeeId: 'e2' },
        ],
        total: 2,
        truncated: false,
      },
      names: new Map([
        ['e1', 'Ada Lovelace'],
        ['e2', 'Lee'],
      ]),
    });
    show(<LeaveCalendarPage />);
    fireEvent.change(screen.getByLabelText('Go to date'), { target: { value: day } });
    expect(address()).toContain('date=2026-11-24');
    fireEvent.change(screen.getByRole('searchbox', { name: 'Find employees' }), {
      target: { value: 'Ada' },
    });
    expect(screen.queryByText('Lee')).toBeNull();
    fireEvent.change(screen.getByRole('combobox', { name: 'Leave type' }), {
      target: { value: 't2' },
    });
    expect(screen.getByText('No matching leave')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(screen.getByText('Lee')).toBeTruthy();
  });

  it('exports only visible leave days and marks holiday dates', async () => {
    const day = '2026-11-24';
    reads.set('entity:CompanyHoliday:calendar', [
      { date: day, name: 'Founders', repeatsYearly: false },
    ]);
    reads.set('entity:LeaveRequest:calendar', {
      leave: {
        rows: [
          leave('l1', 'approved', day, day),
          { ...leave('l2', 'approved', day, day), employeeId: 'e2' },
        ],
        total: 2,
        truncated: false,
      },
      names: new Map([
        ['e1', 'Ada Lovelace'],
        ['e2', 'Lee'],
      ]),
    });
    show(<LeaveCalendarPage />, '/?employee=e1&date=2026-11-24');
    expect(screen.queryByText('Lee')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Download visible leave as CSV' }));
    const csv = await saveBlob.mock.calls.at(-1)![0].text();
    expect(csv).toContain('Ada Lovelace');
    expect(csv).toContain('Founders');
    expect(csv).not.toContain('Lee');
  });

  it('shows who is off this week, with the period for print and when it was read', () => {
    show(<LeaveCalendarPage />);
    const grid = screen.getByRole('table', { name: /^Leave, / });
    expect(within(grid).getByRole('link', { name: 'Ada Lovelace' })).toBeTruthy();
    const controls = screen.getByRole('group', { name: 'Calendar controls' });
    expect(controls.getAttribute('data-print')).toBe('params');
    expect(within(controls).getByRole('group', { name: 'Choose the week' })).toBeTruthy();
    expect(screen.getByText(/^Updated/)).toBeTruthy();
  });

  it('counts days off without the company’s weekend, as a request’s days are counted', () => {
    const monday = addDays(today, -((new Date(`${today}T00:00:00Z`).getUTCDay() + 6) % 7));
    reads.set('fn:getHRSettings:', { weekend_days: ['friday', 'saturday'] });
    reads.set('entity:LeaveRequest:calendar', {
      leave: {
        rows: [leave('l1', 'approved', monday, addDays(monday, 6))],
        total: 1,
        truncated: false,
      },
      names: new Map([['e1', 'Ada Lovelace']]),
    });
    show(<LeaveCalendarPage />);
    const daysOff = screen.getByText('Days off').closest('dt')?.nextElementSibling;
    expect(daysOff?.textContent).toMatch(/^5\D/);
    const off = within(screen.getByRole('table', { name: /^Leave, / })).getByRole('row', {
      name: /^Off/,
    });
    expect([...off.querySelectorAll('td')].map((cell) => cell.textContent)).toEqual([
      '1',
      '1',
      '1',
      '1',
      '0',
      '0',
      '1',
      '5',
    ]);
  });

  it('adds a history entry for each step through the weeks', () => {
    show(<LeaveCalendarPage />);
    fireEvent.click(screen.getByRole('button', { name: 'Next week' }));
    expect(address()).toContain(`date=${addDays(today, 7)}`);
  });

  it('steps through the weeks with the period keys', () => {
    show(<LeaveCalendarPage />);
    const next = screen.getByRole('button', { name: 'Next week' });
    expect(next.getAttribute('aria-keyshortcuts')).toBe('.');
    act(() => {
      fireEvent.keyDown(document.body, { key: ',' });
    });
    expect(address()).toContain(`date=${addDays(today, -7)}`);
    act(() => {
      fireEvent.keyDown(document.body, { key: 't' });
    });
    expect(address()).not.toContain('date=');
  });

  it('offers a retry when the leave could not load', () => {
    state.failing = 'entity:LeaveRequest:calendar';
    show(<LeaveCalendarPage />);
    expect(screen.getByRole('alert').textContent).toContain('Could not load leave.');
  });
});

describe('LeaveApprovalsPage', () => {
  it('filters by employee, leave type, decision rights and overdrawn balances', () => {
    reads.set(
      'hr:leave-review:',
      new Map([
        ['p1', { id: 'p1', decision: 'direct', years: [{ year: 2026, days: 3, available: 2 }] }],
      ]),
    );
    show(<LeaveApprovalsPage />);
    const search = screen.getByRole('searchbox', { name: 'Search leave requests' });
    fireEvent.change(search, { target: { value: 'ada annual' } });
    fireEvent.click(screen.getByRole('switch', { name: 'My decisions only' }));
    const attention = screen.getByRole('combobox', { name: 'Requests needing attention' });
    fireEvent.change(attention, { target: { value: 'balance' } });
    expect(screen.getByText('Family visit')).toBeTruthy();
    fireEvent.change(attention, { target: { value: 'overlaps' } });
    expect(screen.getByText('No waiting leave matches these filters')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Show all waiting' }));
    expect(search).toHaveProperty('value', '');
    expect(screen.getByText('Family visit')).toBeTruthy();
  });

  it('does not show duplicate decisions while refreshed waiting and recent lists overlap', () => {
    reads.set('entity:LeaveRequest:hr-approvals-decided', {
      rows: [leave('p1', 'approved', soon, soon)],
      total: 1,
      truncated: false,
      reasons: new Map(),
    });
    show(<LeaveApprovalsPage />);
    const queue = screen.getByRole('list', { name: 'Leave requests' });
    expect(within(queue).getAllByRole('button', { name: /Ada Lovelace/ })).toHaveLength(1);
    expect(within(queue).getByText('Approved')).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Approve Ada Lovelace’s leave' })).toBeNull();
  });

  it('withholds review actions without the leave approval permission', () => {
    state.denied.add('leave_requests:approve');
    show(<LeaveApprovalsPage />);
    expect(screen.getByRole('list', { name: 'Leave requests' })).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Approve Ada Lovelace’s leave' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Reject Ada Lovelace’s leave' })).toBeNull();
  });
  it('reviews leave with its balance and routes chain decisions through the approval id', async () => {
    reads.set(
      'hr:leave-review:',
      new Map([
        [
          'p1',
          {
            id: 'p1',
            decision: 'workflow',
            approvalId: 'ap1',
            years: [{ year: 2026, days: 1, available: 10 }],
          },
        ],
      ]),
    );
    show(<LeaveApprovalsPage />);
    const queue = screen.getByRole('list', { name: 'Leave requests' });
    expect(
      within(queue)
        .getByRole('button', { name: /Ada Lovelace/ })
        .getAttribute('aria-pressed'),
    ).toBe('true');
    expect(screen.getByText('Family visit')).toBeTruthy();
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Approve Ada Lovelace’s leave' }));
    });
    expect(call).toHaveBeenCalledWith('decideApprovalRequest', {
      approval_id: 'ap1',
      decision: 'approved',
    });
    expect(within(queue).getByText('Approved')).toBeTruthy();
  });

  it('keeps a multi-stage approval-chain request waiting when decideApprovalRequest returns pending', async () => {
    call.mockResolvedValueOnce({ id: 'ap1', status: 'pending' });
    reads.set(
      'hr:leave-review:',
      new Map([
        [
          'p1',
          {
            id: 'p1',
            decision: 'workflow',
            approvalId: 'ap1',
            years: [{ year: 2026, days: 1, available: 10 }],
          },
        ],
      ]),
    );
    show(<LeaveApprovalsPage />);
    const queue = screen.getByRole('list', { name: 'Leave requests' });
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Approve Ada Lovelace’s leave' }));
    });
    expect(call).toHaveBeenCalledWith('decideApprovalRequest', {
      approval_id: 'ap1',
      decision: 'approved',
    });
    expect(within(queue).getByText('Waiting')).toBeTruthy();
    expect(within(queue).queryByText('Approved')).toBeNull();
  });

  it('approves a request and keeps focus on its card in the new column', async () => {
    show(<LeaveApprovalsPage />);
    fireEvent.click(screen.getByRole('button', { name: 'Board' }));
    const approve = screen.getByRole('button', { name: 'Approve Ada Lovelace’s leave' });
    approve.focus();
    await act(async () => {
      fireEvent.click(approve);
    });
    expect(call).toHaveBeenCalledWith('approveLeaveRequest', { id: 'p1' });
    const approved = screen.getByRole('listitem', { name: 'Approved: 1' });
    await waitFor(() =>
      expect(document.activeElement).toBe(
        within(approved).getByRole('link', { name: 'Ada Lovelace' }),
      ),
    );
  });

  it('keeps focus on a rejected card in its new column', async () => {
    show(<LeaveApprovalsPage />);
    fireEvent.click(screen.getByRole('button', { name: 'Board' }));
    const reject = screen.getByRole('button', { name: 'Reject Ada Lovelace’s leave' });
    reject.focus();
    fireEvent.click(reject);
    const sheet = screen.getByRole('dialog', { name: 'Reject leave' });
    fireEvent.change(within(sheet).getByRole('textbox'), { target: { value: 'Busy week' } });
    await act(async () => {
      fireEvent.click(within(sheet).getByRole('button', { name: 'Reject leave' }));
    });
    expect(call).toHaveBeenCalledWith('rejectLeaveRequest', { id: 'p1', reason: 'Busy week' });
    const rejected = screen.getByRole('listitem', { name: 'Rejected: 1' });
    await waitFor(() =>
      expect(document.activeElement).toBe(
        within(rejected).getByRole('link', { name: 'Ada Lovelace' }),
      ),
    );
  });

  it('offers a way back when the start filter hides every waiting request', () => {
    show(<LeaveApprovalsPage />, '/?when=later');
    const waiting = screen.getByRole('listitem', { name: 'Waiting: 0' });
    expect(within(waiting).getByText('No waiting leave starts then')).toBeTruthy();
    expect(within(waiting).getByText('Other start dates hold 1 waiting request.')).toBeTruthy();
    const approved = screen.getByRole('listitem', { name: 'Approved: 0' });
    expect(within(approved).getByText('Nothing here')).toBeTruthy();
    fireEvent.click(within(waiting).getByRole('button', { name: 'Show all waiting' }));
    expect(address()).not.toContain('when=');
    expect(screen.getByRole('button', { name: 'Approve Ada Lovelace’s leave' })).toBeTruthy();
  });

  it('measures a request against the stored balance of the year it starts in', () => {
    const nextYear = Number(today.slice(0, 4)) + 1;
    const start = `${nextYear}-01-05`;
    const balance = (year: number, left: number) =>
      [`e1|t1|${year}`, { id: `b${year}`, typeId: 't1', year, left, used: 0, share: 0 }] as const;
    reads.set('entity:LeaveRequest:hr-approvals-pending', {
      rows: [leave('p1', 'pending', start, start)],
      total: 1,
      truncated: false,
      reasons: new Map(),
    });
    reads.set(
      'hr:leave-review:',
      new Map([['p1', { id: 'p1', decision: 'none', approvalId: '', years: [] }]]),
    );
    reads.set(
      'entity:LeaveBalance:hr-approvals',
      new Map([balance(nextYear - 1, 2), balance(nextYear, 7)]),
    );
    show(<LeaveApprovalsPage />);
    expect(screen.getByText(`${nextYear}: 7 available · 6 left after`)).toBeTruthy();
  });

  it('puts what the viewer decides first and says who decides the rest', () => {
    reads.set('entity:LeaveRequest:hr-approvals-pending', {
      rows: [leave('p1', 'pending', soon, soon), leave('p2', 'pending', soon, soon)],
      total: 2,
      truncated: false,
      reasons: new Map([
        ['p1', 'Not mine'],
        ['p2', 'Mine'],
      ]),
    });
    const note = 'Only the employee’s manager or HR can review this leave request.';
    reads.set(
      'hr:leave-review:',
      new Map([
        ['p1', { id: 'p1', decision: 'none', approvalId: '', note, years: [] }],
        ['p2', { id: 'p2', decision: 'direct', approvalId: '', note: '', years: [] }],
      ]),
    );
    show(<LeaveApprovalsPage />);
    // The first request is the one open for review.
    expect(screen.getByText('Mine')).toBeTruthy();
    expect(screen.queryByText(note)).toBeNull();
    const other = document.querySelector('.erp-review__queue button[aria-pressed="false"]');
    fireEvent.click(other as HTMLElement);
    expect(screen.getByText('Not mine')).toBeTruthy();
    expect(screen.getByText(note)).toBeTruthy();
  });

  it('keeps the plain empty text when nothing waits at all', () => {
    reads.set('entity:LeaveRequest:hr-approvals-pending', {
      rows: [],
      total: 0,
      truncated: false,
      reasons: new Map(),
    });
    show(<LeaveApprovalsPage />, '/?when=later');
    const waiting = screen.getByRole('listitem', { name: 'Waiting: 0' });
    expect(within(waiting).getByText('Nothing here')).toBeTruthy();
    const offers = within(waiting)
      .queryAllByRole('button')
      .filter((button) => !/^Collapse /.test(button.getAttribute('aria-label') ?? ''));
    expect(offers).toEqual([]);
  });

  it('asks before throwing away a typed rejection reason', () => {
    show(<LeaveApprovalsPage />);
    fireEvent.click(screen.getByRole('button', { name: 'Reject Ada Lovelace’s leave' }));
    const sheet = screen.getByRole('dialog', { name: 'Reject leave' });
    fireEvent.change(within(sheet).getByRole('textbox'), { target: { value: 'Busy week' } });
    fireEvent.click(within(sheet).getByRole('button', { name: 'Cancel' }));
    expect(screen.getByRole('alertdialog', { name: 'Discard this reason?' })).toBeTruthy();
  });
});

describe('RequestLeavePage', () => {
  it('ignores an employee link for self-service and only sends one request', async () => {
    state.denied.add('employees:edit');
    reads.set('hr:my-leave', {
      year: 2026,
      leaveTypes: [{ id: 't1', name: 'Annual leave', paid: true }],
      balances: [],
      requests: [],
    });
    show(<RequestLeavePage />, '/request?employee=e2&type=t1&from=me');
    fireEvent.change(screen.getByLabelText(/First day/), { target: { value: soon } });
    const form = screen.getByLabelText(/First day/).closest('form')!;
    await act(async () => {
      fireEvent.submit(form);
      fireEvent.submit(form);
    });
    const requests = call.mock.calls.filter((args) => args[0] === 'createLeaveRequest');
    expect(requests).toHaveLength(1);
    expect(requests[0]?.[1]).not.toHaveProperty('employee_id');
  });

  it('counts calendar days and shows the paid and unpaid preview separately', async () => {
    call.mockImplementation(async (name) =>
      name === 'previewLeaveRequest'
        ? { working_days: 5, paid_days: 3, unpaid_days: 2, balance_before: 3, balance_after: 0 }
        : {},
    );
    show(<RequestLeavePage />, '/request?type=t1');
    fireEvent.change(screen.getByLabelText(/First day/), { target: { value: soon } });
    fireEvent.click(screen.getByRole('button', { name: 'One week' }));
    expect(screen.getByLabelText(/Last day/)).toHaveProperty('value', addDays(soon, 6));
    expect(screen.getByText('7 calendar days')).toBeTruthy();
    expect(await screen.findByText('Paid: 3 d')).toBeTruthy();
    expect(screen.getByText('Unpaid: 2 d')).toBeTruthy();
    expect(screen.getByText('Balance before: 3 d')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear dates' }));
    expect(screen.queryByText('Paid: 3 d')).toBeNull();
    expect(screen.getByLabelText(/First day/)).toHaveProperty('value', '');
  });

  it('returns a self-service employee to Me when opening Request leave directly', () => {
    state.denied.add('employees:view');
    state.denied.add('employees:edit');
    show(<RequestLeavePage />, '/request');
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(address()).toBe('/erp/hr/me');
  });

  it('leaves at once when nothing was typed', () => {
    show(<RequestLeavePage />, '/request?from=me');
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(address()).toBe('/erp/hr/me');
  });

  it('asks before discarding a started request', () => {
    show(<RequestLeavePage />, '/request?from=me');
    fireEvent.change(screen.getByLabelText(/First day/), { target: { value: soon } });
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    const confirm = screen.getByRole('alertdialog', { name: 'Discard changes?' });
    fireEvent.click(within(confirm).getByRole('button', { name: 'Discard changes' }));
    expect(address()).toBe('/erp/hr/me');
  });

  it('returns to the profile it came from after another employee was picked', () => {
    show(<RequestLeavePage />, '/request?from=profile&employee=e1');
    const employee = document.querySelector<HTMLInputElement>('input[name="employee_id"]');
    if (!employee) throw new Error('no employee picker');
    fireEvent.change(employee, { target: { value: 'e2' } });
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    const confirm = screen.getByRole('alertdialog', { name: 'Discard changes?' });
    fireEvent.click(within(confirm).getByRole('button', { name: 'Discard changes' }));
    expect(address()).toBe('/erp/hr/profile?id=e1&tab=leave');
  });

  it('puts a last day before the first on that field and focuses it', async () => {
    show(<RequestLeavePage />, '/request?from=me&type=t1');
    fireEvent.change(screen.getByLabelText(/First day/), { target: { value: addDays(soon, 2) } });
    const last = screen.getByLabelText(/Last day/);
    fireEvent.change(last, { target: { value: soon } });
    fireEvent.submit(last.closest('form') as HTMLFormElement);
    expect(screen.getByText('The leave cannot end before it starts.')).toBeTruthy();
    expect(last.getAttribute('aria-invalid')).toBe('true');
    await waitFor(() => expect(document.activeElement).toBe(last));
    expect(call).not.toHaveBeenCalledWith('createLeaveRequest', expect.anything());
  });

  it('drops the preview of dates that turned invalid until the new one arrives', async () => {
    call.mockImplementation((name: unknown) =>
      Promise.resolve(name === 'previewLeaveRequest' ? { working_days: 1, balance_after: 9 } : {}),
    );
    show(<RequestLeavePage />, '/request?from=me&type=t1');
    fireEvent.change(screen.getByLabelText(/First day/), { target: { value: soon } });
    const last = screen.getByLabelText(/Last day/);
    fireEvent.change(last, { target: { value: soon } });
    expect(await screen.findByText('Balance after: 9 d')).toBeTruthy();
    fireEvent.change(last, { target: { value: addDays(soon, -1) } });
    expect(screen.queryByText('Balance after: 9 d')).toBeNull();
    fireEvent.change(last, { target: { value: soon } });
    expect(screen.queryByText('Balance after: 9 d')).toBeNull();
    expect(await screen.findByText('Balance after: 9 d')).toBeTruthy();
  });

  it('starts without dates and books one day until a last day is picked', () => {
    show(<RequestLeavePage />, '/request?from=me&type=t1');
    const first = screen.getByLabelText<HTMLInputElement>(/First day/);
    const last = screen.getByLabelText<HTMLInputElement>(/Last day/);
    expect([first.value, last.value]).toEqual(['', '']);
    fireEvent.change(first, { target: { value: soon } });
    expect(last.value).toBe(soon);
    fireEvent.change(last, { target: { value: addDays(soon, 3) } });
    fireEvent.change(first, { target: { value: addDays(soon, 1) } });
    expect(last.value).toBe(addDays(soon, 3));
  });

  it('says a refusal once when the request is sent anyway', async () => {
    call.mockRejectedValue(new Error('These dates overlap another leave request.'));
    show(<RequestLeavePage />, '/request?from=me&type=t1');
    fireEvent.change(screen.getByLabelText(/First day/), { target: { value: soon } });
    await screen.findByText('These dates overlap another leave request.');
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Send request' }));
    });
    expect(screen.getAllByText('These dates overlap another leave request.')).toHaveLength(1);
  });

  it('says why the dates would be refused instead of dropping the preview silently', async () => {
    call.mockImplementation((name: unknown) =>
      name === 'previewLeaveRequest'
        ? Promise.reject(new Error('These dates overlap another leave request.'))
        : Promise.resolve({}),
    );
    show(<RequestLeavePage />, '/request?from=me&type=t1');
    fireEvent.change(screen.getByLabelText(/First day/), { target: { value: soon } });
    fireEvent.change(screen.getByLabelText(/Last day/), { target: { value: soon } });
    expect(await screen.findByText('These dates overlap another leave request.')).toBeTruthy();
  });

  it('offers only active leave types to HR', () => {
    show(<RequestLeavePage />, '/request?from=me');
    expect(pickerFilters.get('leave_type_id')).toEqual({ is_active: true });
  });

  it('lets staff who cannot read HR records pick from their own leave types', async () => {
    state.denied.add('employees:edit');
    reads.set('hr:my-leave', {
      year: 2026,
      leaveTypes: [
        { id: 't1', name: 'Annual leave', paid: true },
        { id: 't2', name: 'Study leave', paid: false },
      ],
      balances: [
        { typeId: 't1', typeName: 'Annual leave', paid: true, balance: 21, available: 1, used: 20 },
      ],
      requests: [],
    });
    show(<RequestLeavePage />, '/request?from=me');
    expect(document.querySelector('input[name="employee_id"]')).toBeNull();
    const type = screen.getByRole('combobox', { name: /Leave type/ });
    expect(
      within(type)
        .getAllByRole('option')
        .map((o) => o.textContent),
    ).toEqual(['Choose a leave type', 'Annual leave (1 day left in 2026)', 'Study leave (unpaid)']);
    fireEvent.change(type, { target: { value: 't2' } });
    fireEvent.change(screen.getByLabelText(/First day/), { target: { value: soon } });
    fireEvent.change(screen.getByLabelText(/Last day/), { target: { value: soon } });
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Send request' }));
    });
    expect(call).toHaveBeenCalledWith(
      'createLeaveRequest',
      expect.objectContaining({ leave_type_id: 't2' }),
      undefined,
      expect.objectContaining({ idempotencyKey: expect.any(String) }),
    );
    expect(call).not.toHaveBeenCalledWith(
      'createLeaveRequest',
      expect.objectContaining({ employee_id: expect.anything() }),
    );
  });

  it('sends the request and returns where it came from', async () => {
    show(<RequestLeavePage />, '/request?from=me&type=t1');
    fireEvent.change(screen.getByLabelText(/First day/), { target: { value: soon } });
    fireEvent.change(screen.getByLabelText(/Last day/), { target: { value: soon } });
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Send request' }));
    });
    expect(call).toHaveBeenCalledWith(
      'createLeaveRequest',
      expect.objectContaining({ leave_type_id: 't1', start_date: `${soon}T00:00:00Z` }),
      undefined,
      expect.objectContaining({ idempotencyKey: expect.any(String) }),
    );
    expect(address()).toBe('/erp/hr/me');
    expect(toast).toHaveBeenCalledWith(
      'Leave requested. Your approvers will decide it next.',
      'success',
    );
  });

  it('says so when the approval rule approved the request at once', async () => {
    call.mockImplementation((name: unknown) =>
      Promise.resolve(name === 'createLeaveRequest' ? { id: 'lr1', status: 'approved' } : {}),
    );
    show(<RequestLeavePage />, '/request?from=me&type=t1');
    fireEvent.change(screen.getByLabelText(/First day/), { target: { value: soon } });
    fireEvent.change(screen.getByLabelText(/Last day/), { target: { value: soon } });
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Send request' }));
    });
    expect(toast).toHaveBeenCalledWith(
      'Leave approved. Your approval rule asks nobody to decide it.',
      'success',
    );
  });
});
