// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { addDays, dayLongLabel, localIsoDay } from '@erp/kit/days';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import type { AttendanceRow } from '../lib/attendance';
import type { Person } from '../lib/people';

const today = localIsoDay();
const year = Number(today.slice(0, 4));

const staff: Person[] = [
  {
    id: 'e1',
    name: 'Ada Lovelace',
    title: 'Lead',
    departmentId: 'd1',
    managerId: '',
    status: 'active',
    hireDate: '2020-01-01',
    email: 'ada@example.com',
  },
];
const clocked: AttendanceRow = {
  id: 'a1',
  employeeId: 'e1',
  day: today,
  status: 'present',
  clockIn: `${today}T08:00:00Z`,
  clockOut: `${today}T16:00:00Z`,
};
const settings = {
  weekend_days: ['friday', 'saturday'],
  pay_frequency: 'monthly',
  employee_number_auto: true,
  employee_number_prefix: 'EMP-',
  employee_number_digits: 4,
  leave_manager_hours: 48,
  workday_start: '09:00',
  late_grace_minutes: 15,
  pay_day: 28,
  unpaid_leave_day_basis: 'working_days',
};

const state = vi.hoisted(() => ({
  failing: null as string | null,
  refused: null as string | null,
  hold: null as Promise<void> | null,
  modules: new Set<string>(),
}));
const reads = vi.hoisted(() => new Map<string, unknown>());
const asked = vi.hoisted(() => new Set<string>());
const denied = vi.hoisted(() => new Set<string>());
const called = vi.hoisted(() => [] as { name: string; body: unknown }[]);

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: () => undefined,
  useErpResource: (key: string | null) => {
    const reload = () => undefined;
    if (key === null)
      return { data: undefined, error: null, errorStatus: null, loading: false, reload };
    asked.add(key);
    if (state.failing && key.startsWith(state.failing))
      return { data: undefined, error: 'Server down', errorStatus: 503, loading: false, reload };
    if (state.refused && key.startsWith(state.refused))
      return { data: undefined, error: 'Forbidden', errorStatus: 403, loading: false, reload };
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
}));
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: async (name: string, body?: unknown) => {
    called.push({ name, body });
    await state.hold;
    const leave = reads.get('hr:my-leave') as
      | { readonly requests: readonly { readonly status: string }[] }
      | undefined;
    if (name === 'cancelLeaveRequest' && leave) {
      reads.set('hr:my-leave', {
        ...leave,
        requests: leave.requests.map((request) => ({ ...request, status: 'cancelled' })),
      });
    }
    return {};
  },
  getEntity: () => Promise.resolve({}),
  listEntities: () => Promise.resolve({ items: [], total: 0 }),
  fetchEntitiesById: () => Promise.resolve([]),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpBootstrap: () => ({ data: undefined }),
  useErpCan: () => (permission: string) => !denied.has(permission),
  useErpCurrency: () => 'USD',
  useErpCompany: () => ({ name: 'Acme' }),
}));
vi.mock('@erp/components/ErpRegistry', () => ({
  useBackendModuleOn: () => (id: string) => state.modules.has(id),
  useRelatedSurfaces: () => [],
}));
vi.mock('@erp/components/RefPicker', () => ({
  RefPicker: ({
    name,
    label,
    onChange,
  }: {
    readonly name: string;
    readonly label: string;
    readonly onChange: (id: string) => void;
  }) => <input name={name} aria-label={label} onChange={(event) => onChange(event.target.value)} />,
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

import AttendancePage from './AttendancePage';
import EmployeeProfilePage from './EmployeeProfilePage';
import HrSettingsPage from './HrSettingsPage';
import MePage from './MePage';
import { MyReviewsPanel } from '../components/me/MyWorkPanels';

function Where() {
  const location = useLocation();
  return <output aria-label="Address">{location.search}</output>;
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
const tileText = (label: string) =>
  screen.getByText(label).closest('dt')?.nextElementSibling?.textContent ?? '';

function holdCalls(): () => Promise<void> {
  let release: () => void = () => undefined;
  state.hold = new Promise<void>((resolve) => {
    release = resolve;
  });
  return async () => {
    await act(async () => {
      release();
      await state.hold;
    });
  };
}

beforeEach(() => {
  reads.set('entity:Employee:hr-staff', { rows: staff, total: 1, truncated: false });
  reads.set('entity:Department:hr-all', [
    { id: 'd1', name: 'Engineering', parentId: '', managerId: 'e1', active: true },
    { id: 'd2', name: 'Sales', parentId: '', managerId: '', active: true },
  ]);
  reads.set('entity:LeaveType:hr-names', new Map([['t1', 'Annual leave']]));
  reads.set('entity:Attendance:hr-month', { rows: [clocked], total: 1, truncated: false });
  reads.set('entity:LeaveRequest:hr-month', { rows: [], total: 0, truncated: false });
  reads.set('entity:LeaveRequest:hr-year', { rows: [], total: 0, truncated: false });
  reads.set('entity:CompanyHoliday:hr-month', []);
  reads.set('hr:my-clock', {
    clockedIn: false,
    day: null,
    clockIn: null,
    clockOut: null,
    status: '',
  });
  reads.set('entity:Employee:hr-profile:e1', {
    id: 'e1',
    full_name: 'Ada Lovelace',
    job_title: 'Lead',
    department_id: 'd1',
    employment_status: 'active',
    hire_date: '2020-01-01',
    email: 'ada@example.com',
  });
  reads.set('entity:LeaveBalance:hr-profile', []);
  reads.set('entity:Task:hr-profile', []);
  reads.set('hr:my-profile', {
    id: 'e1',
    name: 'Ada Lovelace',
    email: 'ada@example.com',
    phone: '555 0100',
    jobTitle: 'Lead',
    employeeNumber: 'EMP-0001',
    emergencyName: '',
    emergencyPhone: '',
  });
  reads.set('hr:my-leave', {
    year,
    balances: [
      {
        typeId: 't1',
        typeName: 'Annual leave',
        paid: true,
        balance: 12,
        available: 10,
        used: 2,
      },
    ],
    requests: [],
  });
  reads.set('fn:getHRSettings:', settings);
});

afterEach(() => {
  cleanup();
  reads.clear();
  asked.clear();
  denied.clear();
  called.length = 0;
  state.failing = null;
  state.refused = null;
  state.hold = null;
  state.modules.clear();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

describe('AttendancePage', () => {
  it('searches by name and limits the daily footer to matching employees', () => {
    const second = { ...staff[0]!, id: 'e2', name: 'Grace Hopper' };
    reads.set('entity:Employee:hr-staff', { rows: [...staff, second], total: 2, truncated: false });
    reads.set('entity:Attendance:hr-month', {
      rows: [clocked, { ...clocked, id: 'a2', employeeId: 'e2' }],
      total: 2,
      truncated: false,
    });
    show(<AttendancePage />);
    const month = within(screen.getByRole('region', { name: /^Month at a glance/ }));
    const footer = () => month.getByText('In each day').closest('tr')?.textContent;
    expect(footer()).toBe('In each day2');
    fireEvent.change(screen.getByRole('searchbox', { name: 'Search employees' }), {
      target: { value: ' HOPPER ' },
    });
    expect(month.queryByRole('link', { name: 'Ada Lovelace' })).toBeNull();
    expect(month.getByRole('link', { name: 'Grace Hopper' })).toBeTruthy();
    expect(footer()).toBe('In each day1');
    fireEvent.click(screen.getByRole('button', { name: 'Clear search' }));
    expect(footer()).toBe('In each day2');
  });

  it('ranks employees by hours and filters by late arrivals and absences', () => {
    const second = { ...staff[0]!, id: 'e2', name: 'Grace Hopper' };
    reads.set('entity:Employee:hr-staff', { rows: [...staff, second], total: 2, truncated: false });
    reads.set('entity:Attendance:hr-month', {
      rows: [
        { ...clocked, status: 'absent' },
        { ...clocked, id: 'a2', employeeId: 'e2', status: 'late' },
      ],
      total: 2,
      truncated: false,
    });
    show(<AttendancePage />);
    const month = within(screen.getByRole('region', { name: /^Month at a glance/ }));
    const names = () => month.getAllByRole('rowheader').map((row) => row.textContent);
    expect(names()[0]).toBe('Ada Lovelace');
    fireEvent.change(screen.getByRole('combobox', { name: 'Sort employees' }), {
      target: { value: 'hours' },
    });
    expect(address()).toContain('sort=hours');
    expect(names()[0]).toBe('Grace Hopper');
    fireEvent.click(screen.getByRole('button', { name: 'Absent' }));
    expect(names()).toEqual(['Ada Lovelace', 'In each day']);
    fireEvent.click(screen.getByRole('button', { name: 'Late' }));
    expect(names()).toEqual(['Grace Hopper', 'In each day']);
  });

  it('does not classify missing days from a partial attendance read', () => {
    reads.set('entity:Attendance:hr-month', { rows: [], total: 20, truncated: true });
    show(<AttendancePage />, '/?month=2020-01&show=unrecorded');
    expect(screen.getByText('Missing days need a complete month')).toBeTruthy();
    const figures = within(screen.getByLabelText("The month's attendance"));
    expect(
      figures.getByText('Not recorded').closest('dt')?.nextElementSibling?.textContent,
    ).toMatch(/^—/);
    expect(screen.getByRole('button', { name: 'Missing' }).hasAttribute('disabled')).toBe(true);
  });

  it('shows the month for everyone beside your own clock', () => {
    show(<AttendancePage />);
    const month = screen.getByRole('region', { name: /^Month at a glance/ });
    expect(within(month).getByRole('link', { name: 'Ada Lovelace' })).toBeTruthy();
    expect(screen.getByText('Not clocked in')).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Clock in' })).toBeTruthy();
    expect(screen.getByText(/^Updated/)).toBeTruthy();
  });

  it('says days off could not load instead of counting them as missed', () => {
    state.failing = 'entity:LeaveRequest:hr-month';
    show(<AttendancePage />, '/?month=2020-01');
    expect(screen.getByText('Could not load leave and holidays')).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Try again' })).toBeTruthy();
    const figures = screen.getByLabelText("The month's attendance");
    for (const label of ['Attendance', 'Not recorded'])
      expect(
        within(figures).getByText(label).closest('dt')?.nextElementSibling?.textContent,
      ).toMatch(/^—/);
  });

  it('clears a department filter that leaves nobody to show', () => {
    show(<AttendancePage />, '/?dept=d2');
    const month = screen.getByRole('region', { name: /^Month at a glance/ });
    expect(within(month).getByText('No staff in Sales')).toBeTruthy();
    fireEvent.click(within(month).getByRole('button', { name: 'Clear filters' }));
    expect(address()).not.toContain('dept=');
    expect(within(month).getByRole('link', { name: 'Ada Lovelace' })).toBeTruthy();
  });

  it('counts who is clocked in now whatever month is shown, an overnight shift included', () => {
    const hoursAgo = (hours: number) => new Date(Date.now() - hours * 3_600_000).toISOString();
    const open = { ...clocked, day: addDays(today, -1), clockOut: null };
    reads.set('entity:Attendance:hr-now', {
      rows: [
        { ...open, id: 'n1', clockIn: hoursAgo(3) },
        { ...open, id: 'n2', employeeId: 'e9', clockIn: hoursAgo(30) },
      ],
      total: 2,
      truncated: false,
    });
    show(<AttendancePage />, '/?month=2020-01');
    expect(tileText('Clocked in now')).toMatch(/^1\D/);
  });

  it('marks the company’s weekend days, not Saturday and Sunday', () => {
    show(<AttendancePage />);
    const month = screen.getByRole('region', { name: /^Month at a glance/ });
    const days: string[] = [];
    const monthKey = today.slice(0, 7);
    for (let day = `${monthKey}-01`; day.startsWith(monthKey); day = addDays(day, 1))
      days.push(day);
    const first = (weekday: number) =>
      days.find((day) => day !== today && new Date(`${day}T00:00:00Z`).getUTCDay() === weekday)!;
    const titles = [...month.querySelectorAll('td[title]')].map((cell) =>
      cell.getAttribute('title'),
    );
    expect(titles).toContain(`${dayLongLabel(first(5))}: Weekend`);
    expect(titles).not.toContain(`${dayLongLabel(first(0))}: Weekend`);
  });
});

describe('AttendancePage timesheets', () => {
  it('does not ask for them for somebody who may open neither timesheets nor payroll', () => {
    state.modules.add('timesheets');
    for (const permission of ['timesheets:view', 'payroll_runs:view']) denied.add(permission);
    show(<AttendancePage />);
    expect([...asked].join(' ')).not.toContain('not-on-timesheet');
  });

  it('lists the hours a sent timesheet does not have, with what to do', () => {
    state.modules.add('timesheets');
    reads.set('entity:Attendance:not-on-timesheet', [
      {
        attendanceId: 'a9',
        employeeId: 'e1',
        employeeName: 'Hana',
        day: '2026-06-08',
        attendanceHours: 10,
        paidHours: 8,
        timesheetId: 't1',
        timesheetStatus: 'approved',
        paid: false,
        hourly: true,
      },
    ]);
    show(<AttendancePage />);
    const table = screen.getByRole('table', { name: 'Hours the timesheet does not have' });
    expect(table.textContent).toContain('Hana');
    expect(screen.getByRole('link', { name: 'Reopen it' }).getAttribute('href')).toContain(
      'record=t1',
    );
  });
});

describe('AttendancePage keys', () => {
  it('steps through the months with the period keys', () => {
    show(<AttendancePage />);
    expect(
      screen.getByRole('button', { name: 'Next month' }).getAttribute('aria-keyshortcuts'),
    ).toBe('.');
    act(() => {
      fireEvent.keyDown(document.body, { key: '.' });
    });
    expect(address()).toMatch(/month=\d{4}-\d{2}/);
    act(() => {
      fireEvent.keyDown(document.body, { key: 't' });
    });
    expect(address()).not.toContain('month=');
  });
});

describe('EmployeeProfilePage', () => {
  it('switches employees without losing the current tab or selected period', () => {
    reads.set('entity:Employee:hr-profile:e2', {
      id: 'e2',
      full_name: 'Bo Chen',
      employment_status: 'active',
    });
    show(<EmployeeProfilePage />, '/?id=e1&tab=leave&year=2024');
    fireEvent.change(screen.getByRole('textbox', { name: 'Switch employee' }), {
      target: { value: 'e2' },
    });
    expect(address()).toContain('id=e2');
    expect(screen.getByRole('main', { name: 'Bo Chen' })).toBeTruthy();
    expect(screen.getByRole('heading', { name: /^Requests 2024/ })).toBeTruthy();
    expect(asked.has('entity:LeaveBalance:hr-profile:e2:2024')).toBe(true);
  });

  it('falls back to the current year for invalid leave periods', () => {
    show(<EmployeeProfilePage />, '/?id=e1&tab=leave&year=Infinity');
    expect(screen.getByRole('heading', { name: new RegExp(`^Requests ${year}`) })).toBeTruthy();
    expect(asked.has('entity:LeaveBalance:hr-profile:e1:Infinity')).toBe(false);
  });

  it('expands and collapses the reporting list and excludes an invalid self-report', () => {
    const reports = Array.from({ length: 9 }, (_, index) => ({
      ...staff[0],
      id: `r${index}`,
      name: `Report ${index}`,
      managerId: 'e1',
    }));
    reads.set('entity:Employee:hr-staff', {
      rows: [...reports, { ...staff[0], managerId: 'e1' }],
      total: 10,
      truncated: false,
    });
    show(<EmployeeProfilePage />, '/?id=e1');
    expect(screen.getByText('Direct reports · 9')).toBeTruthy();
    expect(screen.queryByText('Report 8')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Show 1 more report' }));
    expect(screen.getByText('Report 8')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Show fewer reports' }));
    expect(screen.queryByText('Report 8')).toBeNull();
  });

  it('filters clock records and counts two late shifts on the same day once', () => {
    reads.set('entity:Attendance:hr-month', {
      rows: [
        clocked,
        { ...clocked, id: 'a2', status: 'late' },
        { ...clocked, id: 'a3', status: 'late' },
      ],
      total: 3,
      truncated: false,
    });
    show(<EmployeeProfilePage />, '/?id=e1&tab=attendance');
    expect(screen.getByText('1 late')).toBeTruthy();
    const select = screen.getByRole('combobox', { name: 'Clock record status' });
    fireEvent.change(select, { target: { value: 'late' } });
    expect(
      within(screen.getByRole('table', { name: 'Clock records' })).getAllByText('Late'),
    ).toHaveLength(2);
    fireEvent.change(select, { target: { value: 'absent' } });
    expect(screen.getByText('No matching clock records')).toBeTruthy();
  });

  it('opens on the overview and keeps the tab in the address', () => {
    show(<EmployeeProfilePage />, '/?id=e1');
    expect(screen.getByRole('region', { name: 'Employee' }).textContent).toContain('Ada Lovelace');
    expect(screen.getByRole('heading', { name: /^Job/ })).toBeTruthy();
    expect(screen.getByText(/^Updated/)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Leave' }));
    expect(address()).toContain('tab=leave');
    expect(screen.getByRole('heading', { name: /^Requests / })).toBeTruthy();
  });

  it('says when it was read even though the onboarding checklist is not the viewer’s to read', () => {
    state.refused = 'entity:Task:hr-profile';
    show(<EmployeeProfilePage />, '/?id=e1');
    expect(screen.getByText(/^Updated/)).toBeTruthy();
    expect(screen.getByText(/Could not load the checklist/)).toBeTruthy();
  });

  it('counts a day clocked in two shifts as one day in the month', () => {
    reads.set('entity:Attendance:hr-month', {
      rows: [
        clocked,
        { ...clocked, id: 'a2', clockIn: `${today}T17:00:00Z`, clockOut: `${today}T19:00:00Z` },
      ],
      total: 2,
      truncated: false,
    });
    show(<EmployeeProfilePage />, '/?id=e1');
    expect(screen.getByText('1 d')).toBeTruthy();
    expect(screen.queryByText('2 d')).toBeNull();
  });

  it('totals clock records as the month does, leaving an absent record’s clock times out', () => {
    const yesterday = addDays(today, -1);
    reads.set('entity:Attendance:hr-month', {
      rows: [
        clocked,
        {
          ...clocked,
          id: 'a2',
          day: yesterday,
          status: 'absent',
          clockIn: `${yesterday}T08:00:00Z`,
          clockOut: `${yesterday}T10:00:00Z`,
        },
      ],
      total: 2,
      truncated: false,
    });
    show(<EmployeeProfilePage />, `/?id=e1&tab=attendance&month=${today.slice(0, 7)}`);
    const table = screen.getByRole('table', { name: 'Clock records' });
    const total = within(table).getByRole('row', { name: /^Total/ });
    expect(total.textContent).toContain('8 h');
    expect(total.textContent).not.toContain('10 h');
  });

  it('shows the last issued net pay, not a draft still being calculated', () => {
    state.modules.add('payroll');
    const slip = { period_start: '2026-01-01', currency: 'USD' };
    reads.set('entity:Payslip:hr-profile:e1', {
      items: [
        { ...slip, id: 'p2', period_end: '2026-02-28', net_pay: 111, status: 'draft' },
        { ...slip, id: 'p1', period_end: '2026-01-31', net_pay: 950, status: 'paid' },
      ],
      total: 2,
    });
    show(<EmployeeProfilePage />, '/?id=e1');
    expect(tileText('Last net pay')).toContain('950');
    expect(tileText('Last net pay')).not.toContain('111');
  });

  it('asks who to open without an id', () => {
    show(<EmployeeProfilePage />);
    expect(screen.getByRole('heading', { name: 'Open an employee' })).toBeTruthy();
  });

  it('offers a retry when the employee could not load', () => {
    state.failing = 'entity:Employee:hr-profile';
    show(<EmployeeProfilePage />, '/?id=e1');
    expect(screen.queryByRole('link', { name: 'Edit details' })).toBeNull();
    expect(screen.getByRole('alert').textContent).toContain('Could not load this employee.');
  });
});

describe('MePage', () => {
  it('offers the employee contact card and a printable section that can be shared by URL', () => {
    show(<MePage />);
    expect(screen.getByRole('button', { name: 'Copy employee contact card' })).toBeTruthy();
    fireEvent.change(screen.getByRole('combobox', { name: 'Self-service section' }), {
      target: { value: 'personal' },
    });
    expect(screen.queryByText('10 available')).toBeNull();
    expect(screen.getByRole('textbox', { name: 'Emergency contact' })).toBeTruthy();
    const print = vi.fn();
    vi.stubGlobal('print', print);
    fireEvent.click(screen.getByRole('button', { name: 'Print current view' }));
    expect(print).toHaveBeenCalledOnce();
    vi.unstubAllGlobals();
  });
  it('offers the till PIN and the full record only to those who can use them', () => {
    const { unmount } = show(<MePage />);
    expect(screen.getByRole('button', { name: 'Change POS PIN' })).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Full profile' })).toBeTruthy();
    unmount();
    denied.add('sale:create').add('employees:view');
    show(<MePage />);
    expect(screen.queryByRole('button', { name: 'Change POS PIN' })).toBeNull();
    expect(screen.queryByRole('link', { name: 'Full profile' })).toBeNull();
    denied.clear();
  });

  it('shows your own record, leave, and contact details', () => {
    show(<MePage />);
    expect(screen.getByRole('region', { name: 'You' }).textContent).toContain('Ada Lovelace');
    expect(screen.getByText('10 available')).toBeTruthy();
    const save = screen.getByRole('button', { name: 'Save' });
    expect(save.hasAttribute('disabled')).toBe(true);
    fireEvent.change(screen.getByRole('textbox', { name: 'Emergency contact' }), {
      target: { value: 'Bo' },
    });
    expect(save.hasAttribute('disabled')).toBe(false);
  });
});

describe('MePage freshness', () => {
  it('says when your own reads were last refreshed', () => {
    show(<MePage />);
    expect(screen.getByText(/^Updated/)).toBeTruthy();
  });

  it('reads nothing of yours before your account is linked', () => {
    reads.set('hr:my-profile', null);
    show(<MePage />);
    expect(screen.getByText('Your account has no employee record in this company')).toBeTruthy();
    expect(screen.getByText(/^Updated/)).toBeTruthy();
    expect([...asked]).toEqual(['hr:my-profile']);
  });
});

describe('MePage leave', () => {
  it('keeps focus in your requests once a withdrawn request loses its button', async () => {
    const start = addDays(today, 10);
    reads.set('hr:my-leave', {
      year,
      balances: [],
      requests: [
        {
          id: 'r1',
          typeId: 't1',
          typeName: 'Annual leave',
          start,
          end: start,
          days: 1,
          status: 'pending',
          reason: '',
          rejection: '',
        },
      ],
    });
    show(<MePage />);
    const withdraw = screen.getByRole('button', { name: /^Withdraw Annual leave/ });
    withdraw.focus();
    fireEvent.click(withdraw);
    const confirm = screen.getByRole('alertdialog', { name: 'Withdraw this leave?' });
    expect(within(confirm).getByRole('button', { name: 'Keep request' })).toBeTruthy();
    await act(async () => {
      fireEvent.click(within(confirm).getByRole('button', { name: 'Withdraw leave' }));
    });
    expect(screen.queryByRole('button', { name: /^Withdraw Annual leave/ })).toBeNull();
    await waitFor(() =>
      expect(document.activeElement).toBe(
        screen.getByRole('list', { name: 'Your latest requests' }),
      ),
    );
  });

  it('keeps the Withdraw button focusable while its request is withdrawn', async () => {
    const start = addDays(today, 10);
    reads.set('hr:my-leave', {
      year,
      balances: [],
      requests: [
        {
          id: 'r1',
          typeId: 't1',
          typeName: 'Annual leave',
          start,
          end: start,
          days: 1,
          status: 'pending',
          reason: '',
          rejection: '',
        },
      ],
    });
    show(<MePage />);
    const withdraw = screen.getByRole('button', { name: /^Withdraw Annual leave/ });
    withdraw.focus();
    fireEvent.click(withdraw);
    const confirm = screen.getByRole('alertdialog', { name: 'Withdraw this leave?' });
    const release = holdCalls();
    act(() => {
      fireEvent.click(within(confirm).getByRole('button', { name: 'Withdraw leave' }));
    });
    expect(withdraw.hasAttribute('disabled')).toBe(false);
    expect(withdraw.getAttribute('aria-disabled')).toBe('true');
    await release();
  });
});

describe('MyReviewsPanel', () => {
  it('keeps focus on the review being acknowledged while it saves', async () => {
    reads.set('hr:my-reviews', [
      {
        id: 'v1',
        name: 'Mid-year review',
        status: 'approved',
        reviewer: 'Bo Chen',
        start: `${year}-01-01`,
        end: `${year}-06-30`,
        score: 4,
        summary: '',
      },
      {
        id: 'v2',
        name: 'Year-end review',
        status: 'approved',
        reviewer: 'Bo Chen',
        start: `${year}-07-01`,
        end: `${year}-12-31`,
        score: 5,
        summary: '',
      },
    ]);
    show(<MyReviewsPanel />);
    const [first, second] = screen.getAllByRole('button', { name: 'I have read it' });
    first?.focus();
    const release = holdCalls();
    act(() => {
      if (first) fireEvent.click(first);
    });
    expect(first?.hasAttribute('disabled')).toBe(false);
    expect(first?.getAttribute('aria-disabled')).toBe('true');
    expect(second?.hasAttribute('disabled')).toBe(true);
    expect(document.activeElement).toBe(first);
    await release();
    expect(first?.hasAttribute('aria-disabled')).toBe(false);
  });
});

describe('HrSettingsPage', () => {
  it('reviews pending fields, undoes a single edit and discards the remaining draft', () => {
    show(<HrSettingsPage />);
    const day = screen.getByRole('spinbutton', { name: 'Pay day of month' }) as HTMLInputElement;
    fireEvent.change(day, { target: { value: '13' } });
    fireEvent.change(screen.getByRole('combobox', { name: 'Pay frequency' }), {
      target: { value: 'weekly' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Undo pay day' }));
    expect(day.value).toBe('28');
    expect(screen.getByRole('button', { name: 'Undo pay frequency' })).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Discard all changes' }));
    expect(screen.getByRole('button', { name: 'Save HR settings' }).hasAttribute('disabled')).toBe(
      true,
    );
  });
  it('saves only once something changed', () => {
    show(<HrSettingsPage />);
    const save = screen.getByRole('button', { name: 'Save HR settings' });
    expect(save.hasAttribute('disabled')).toBe(true);
    const payDay = screen.getByRole('spinbutton', { name: 'Pay day of month' });
    fireEvent.change(payDay, { target: { value: '25' } });
    expect(save.hasAttribute('disabled')).toBe(false);
    fireEvent.change(payDay, { target: { value: '28' } });
    expect(save.hasAttribute('disabled')).toBe(true);
  });

  it('sends only the changed settings, so untouched ones keep their stored value', async () => {
    show(<HrSettingsPage />);
    fireEvent.change(screen.getByRole('spinbutton', { name: 'Pay day of month' }), {
      target: { value: '0' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Save HR settings' }));
    await waitFor(() => expect(called.map((c) => c.name)).toContain('updateHRSettings'));
    expect(called.find((c) => c.name === 'updateHRSettings')?.body).toEqual({ pay_day: 0 });
  });

  it('offers only the pay settings the server accepts', () => {
    show(<HrSettingsPage />);
    const values = (name: string) =>
      [...(screen.getByRole('combobox', { name }) as HTMLSelectElement).options].map(
        (option) => option.value,
      );
    expect(values('Unpaid leave deduction basis')).toEqual(['working_days', 'calendar_30']);
    expect(values('Pay frequency')).toEqual(['monthly', 'semi_monthly', 'biweekly', 'weekly']);
    expect(screen.queryByLabelText(/A pay period starts on/)).toBeNull();
    fireEvent.change(screen.getByRole('combobox', { name: 'Pay frequency' }), {
      target: { value: 'weekly' },
    });
    expect(screen.getByLabelText(/A pay period starts on/)).toBeTruthy();
  });

  it('explains the grace period beside its field', () => {
    show(<HrSettingsPage />);
    const grace = screen.getByRole('spinbutton', { name: 'Late grace (min)' });
    const hint = document.getElementById(grace.getAttribute('aria-describedby') ?? '');
    expect(hint?.textContent).toContain('counts as late');
  });

  it('ships without end-of-service steps, and sends the ones the company adds', async () => {
    show(<HrSettingsPage />);
    expect(screen.getByText('No steps: no end-of-service pay is worked out.')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Add a step' }));
    fireEvent.change(screen.getByRole('spinbutton', { name: 'Pay for each year, step 1' }), {
      target: { value: '12' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Add a step' }));
    fireEvent.change(screen.getByRole('spinbutton', { name: 'Years of service, step 2' }), {
      target: { value: '5' },
    });
    fireEvent.change(screen.getByRole('combobox', { name: 'Paid in, step 2' }), {
      target: { value: 'months' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Save HR settings' }));
    await waitFor(() => expect(called.map((c) => c.name)).toContain('updateHRSettings'));
    expect(called.find((c) => c.name === 'updateHRSettings')?.body).toEqual({
      end_of_service_tiers: [
        { from_years: 0, amount: 12, unit: 'days' },
        { from_years: 5, amount: 0, unit: 'months' },
      ],
    });
  });

  it('pays no overtime and docks nobody until told to, then sends only what was set', async () => {
    show(<HrSettingsPage />);
    expect(screen.queryByLabelText('Overtime rate (times)')).toBeNull();
    expect(screen.queryByText('What being late costs')).toBeNull();
    const set = (field: HTMLElement, value: string) =>
      fireEvent.change(field, { target: { value } });
    fireEvent.click(screen.getByRole('switch', { name: 'Pay overtime' }));
    set(screen.getByRole('spinbutton', { name: 'Rate on public holidays (times)' }), '2');
    expect(screen.queryByLabelText(/Hours in a month of salary/)).toBeNull();
    set(screen.getByLabelText(/Salaried staff get overtime from/), '2027-01-01');
    set(screen.getByLabelText(/Hours in a month of salary/), '208');
    set(screen.getByLabelText(/Absence comes off salaries from/), '2027-01-01');
    set(screen.getByLabelText(/Lateness comes off salaries from/), '2027-02-01');
    fireEvent.click(screen.getByRole('button', { name: 'Add a late step' }));
    set(screen.getByRole('spinbutton', { name: 'Minutes late, step 1' }), '15');
    set(screen.getByRole('spinbutton', { name: 'Percent of a day, step 1' }), '25');
    fireEvent.click(screen.getByRole('button', { name: 'Save HR settings' }));
    await waitFor(() => expect(called.map((c) => c.name)).toContain('updateHRSettings'));
    expect(called.find((c) => c.name === 'updateHRSettings')?.body).toEqual({
      overtime_enabled: true,
      overtime_holiday_multiplier: 2,
      overtime_salaried_from: '2027-01-01',
      overtime_month_hours: 208,
      absence_deduction_from: '2027-01-01',
      late_deduction_from: '2027-02-01',
      late_deduction_steps: [{ from_minutes: 15, day_percent: 25 }],
    });
  });

  it('offers a retry when the settings could not load', () => {
    state.failing = 'fn:getHRSettings:';
    show(<HrSettingsPage />);
    expect(screen.getByRole('alert').textContent).toContain('Could not load HR settings.');
  });
});
