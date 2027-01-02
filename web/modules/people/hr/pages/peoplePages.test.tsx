// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { addDays, localIsoDay } from '@erp/kit/days';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import type { ChecklistItem, DepartmentRow, LeaveRow, Person } from '../lib/people';

const today = localIsoDay();

const person = (id: string, name: string, extra: Partial<Person> = {}): Person => ({
  id,
  name,
  title: 'Engineer',
  departmentId: 'd1',
  managerId: '',
  status: 'active',
  hireDate: '2020-01-01',
  email: '',
  ...extra,
});

const people: Person[] = [
  person('e1', 'Ada Lovelace', { title: 'Lead' }),
  person('e2', 'Bo Chen', { managerId: 'e1', hireDate: today }),
  person('e3', 'Cy Diaz', { departmentId: 'd2', managerId: 'e1' }),
];
const departments: DepartmentRow[] = [
  { id: 'd1', name: 'Engineering', parentId: '', managerId: 'e1', active: true },
  { id: 'd2', name: 'Sales', parentId: '', managerId: '', active: true },
];
const away: LeaveRow = {
  id: 'l1',
  employeeId: 'e3',
  typeId: 't1',
  start: today,
  end: today,
  days: 1,
  status: 'approved',
};
const checklists: ChecklistItem[] = [
  { id: 'k1', employeeId: 'e2', title: 'Set up work email', done: true },
  { id: 'k2', employeeId: 'e2', title: 'Sign contract', done: false },
];

const state = vi.hoisted(() => ({
  failing: null as string | null,
  mayApprove: true,
  mayViewDepartments: true,
}));
const reads = vi.hoisted(() => new Map<string, unknown>());

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: () => undefined,
  useErpResource: (key: string | null) => {
    const reload = () => undefined;
    if (key === null)
      return { data: undefined, error: null, errorStatus: null, loading: false, reload };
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
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpBootstrap: () => ({ data: undefined }),
  useErpCan: () => (permission: string) =>
    (permission !== 'leave_requests:approve' || state.mayApprove) &&
    (permission !== 'department:view' || state.mayViewDepartments),
  useErpSession: () => ({ status: 'ready', selection: { companyId: 'c1' } }),
  useErpCompanyId: () => 'c1',
  useErpCurrency: () => 'USD',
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
    <main aria-label={title}>
      {actions}
      {children}
    </main>
  ),
}));
vi.mock('@/styles/ensureWorkspaceCss', () => ({
  ensureReactFlowCssLoaded: () => Promise.resolve(),
}));
const canvas = vi.hoisted(() => ({ broken: false }));
vi.mock('../orgChart/OrgCanvas', () => ({
  OrgCanvas: ({
    forest,
    selectedId,
    reports,
    unresolvedManager,
  }: {
    readonly forest: readonly unknown[];
    readonly selectedId: string | null;
    readonly reports: ReadonlyMap<string, number>;
    readonly unresolvedManager: boolean;
  }) => {
    if (canvas.broken) throw new Error('canvas exploded');
    return (
      <>
        <p>{`Canvas with ${forest.length} roots`}</p>
        {selectedId && <p>{`Selected ${selectedId} with ${reports.get(selectedId)} reports`}</p>}
        {unresolvedManager && <p>Unresolved manager</p>}
      </>
    );
  },
}));
vi.mock('@/lib/telemetry/crashReporter', () => ({ reportCrash: () => undefined }));

import OnboardingPage from './OnboardingPage';
import OrgChartPage from './OrgChartPage';
import PeopleHubPage from './PeopleHubPage';
import TeamsPage from './TeamsPage';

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

beforeEach(() => {
  reads.set('entity:Employee:hr-staff', { rows: people, total: 3, truncated: false });
  reads.set('entity:Department:hr-all', departments);
  reads.set('entity:LeaveType:hr-names', new Map([['t1', 'Annual leave']]));
  reads.set('entity:LeaveRequest:hr-today', { rows: [away], total: 1, truncated: false });
  reads.set('entity:LeaveRequest:hr-pending', { rows: [], total: 0 });
  reads.set('entity:Task:onboarding', checklists);
  vi.spyOn(console, 'error').mockImplementation(() => undefined);
});

afterEach(() => {
  cleanup();
  reads.clear();
  state.failing = null;
  state.mayApprove = true;
  state.mayViewDepartments = true;
  canvas.broken = false;
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

describe('PeopleHubPage', () => {
  it('finds hires beyond the preview, filters upcoming starts and expands all matches', () => {
    const rows = Array.from({ length: 10 }, (_, i) =>
      person('hire' + i, 'New hire ' + i, { hireDate: addDays(today, i + 1) }),
    );
    reads.set('entity:Employee:hr-staff', { rows, total: rows.length, truncated: false });
    show(<PeopleHubPage />);
    fireEvent.click(screen.getByRole('button', { name: 'Show all matching hires' }));
    expect(screen.getByText('New hire 9')).toBeTruthy();
    fireEvent.change(screen.getByLabelText('Find hires'), { target: { value: 'hire 9' } });
    expect(screen.queryByText('New hire 1')).toBeNull();
    fireEvent.change(screen.getByLabelText('Hire date period'), { target: { value: 'recent' } });
    expect(screen.getByText('No matching hires')).toBeTruthy();
  });
  it('omits the approval shortcut for staff who cannot decide requests', () => {
    state.mayApprove = false;
    show(<PeopleHubPage />);
    const links = screen.getByRole('navigation', { name: 'People screens' });
    expect(within(links).getByRole('link', { name: /^Employees/ })).toBeTruthy();
    expect(within(links).queryByRole('link', { name: /^Leave approvals/ })).toBeNull();
    expect(screen.queryByRole('link', { name: /^Leave approvals/ })).toBeNull();
    expect(screen.getByRole('link', { name: /^Org chart/ })).toBeTruthy();
    expect(
      within(links)
        .getByRole('link', { name: /^Till staff/ })
        .getAttribute('href'),
    ).toBe('/erp/pos/staff');
  });

  it('shows headcount, who is out today, and when the figures were read', () => {
    show(<PeopleHubPage />);
    const out = screen.getByRole('region', { name: /^Out today/ });
    expect(within(out).getByText('Cy Diaz')).toBeTruthy();
    expect(screen.getByText('Headcount')).toBeTruthy();
    const departments = screen.getByRole('list', { name: 'Current staff per department' });
    expect(within(departments).getByText('67%')).toBeTruthy();
    expect(within(departments).getByText('33%')).toBeTruthy();
    expect(screen.getByText(/^Updated/)).toBeTruthy();
  });

  it('offers a retry when staff could not load', () => {
    state.failing = 'entity:Employee:hr-staff';
    show(<PeopleHubPage />);
    expect(screen.getByRole('alert').textContent).toContain('Could not load staff.');
    expect(screen.getAllByRole('button', { name: 'Try again' }).length).toBeGreaterThan(0);
  });
});

describe('OrgChartPage', () => {
  it('shows reporting lines when department access is missing or the department query fails', async () => {
    state.mayViewDepartments = false;
    const page = show(<OrgChartPage />, '/?view=departments');
    expect(await screen.findByText('Canvas with 1 roots')).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Departments' })).toBeNull();
    page.unmount();
    state.mayViewDepartments = true;
    state.failing = 'entity:Department:hr-all';
    show(<OrgChartPage />);
    expect(await screen.findByText('Canvas with 1 roots')).toBeTruthy();
    expect(screen.getByText(/Could not load departments/)).toBeTruthy();
  });

  it('isolates a branch and lets a search jump outside it', async () => {
    show(<OrgChartPage />, '/?view=departments&focus=dept:d1');
    expect(await screen.findByText('Canvas with 2 roots')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Show only this branch' }));
    expect(address()).toContain('branch=dept%3Ad1');
    expect(screen.getByText('Engineering · 2 people')).toBeTruthy();
    expect(screen.getByText('Canvas with 1 roots')).toBeTruthy();
    const search = screen.getByRole('combobox');
    fireEvent.change(search, { target: { value: 'Cy Diaz' } });
    fireEvent.keyDown(search, { key: 'Enter' });
    expect(address()).toContain('focus=e3');
    expect(address()).not.toContain('branch=');
    expect(screen.getByText('Canvas with 2 roots')).toBeTruthy();
  });

  it('keeps the employee and actual report count when switching arrangements', async () => {
    show(<OrgChartPage />, '/?focus=e1');
    expect(await screen.findByText('Selected e1 with 2 reports')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Departments' }));
    expect(address()).toContain('focus=e1');
    expect(screen.getByText('Selected e1 with 2 reports')).toBeTruthy();
  });

  it('isolates unresolved managers and excludes broken links from the reporting count', async () => {
    reads.set('entity:Employee:hr-staff', {
      rows: [
        ...people,
        person('e4', 'Dan', { managerId: 'missing' }),
        person('e5', 'Eve', { managerId: 'e5' }),
      ],
      total: 5,
      truncated: false,
    });
    show(<OrgChartPage />);
    expect(await screen.findByText('Canvas with 3 roots')).toBeTruthy();
    expect(screen.getByText('2 with a manager set')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: '2 unresolved managers' }));
    expect(screen.getByText('Canvas with 2 roots')).toBeTruthy();
    const search = screen.getByRole('combobox');
    fireEvent.change(search, { target: { value: 'Eve' } });
    fireEvent.keyDown(search, { key: 'Enter' });
    expect(screen.getByText('Unresolved manager')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Show whole chart' }));
    expect(screen.getByText('Canvas with 3 roots')).toBeTruthy();
  });

  it('draws the chart and keeps the arrangement in the address', async () => {
    show(<OrgChartPage />);
    expect(await screen.findByText('Canvas with 1 roots')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Departments' }));
    expect(address()).toContain('view=departments');
  });

  it('keeps the page working when the canvas crashes', async () => {
    canvas.broken = true;
    show(<OrgChartPage />);
    const alert = await screen.findByRole('alert');
    expect(alert.textContent).toContain('Could not show the org chart.');
    expect(screen.getByRole('combobox', { name: 'Find a person' })).toBeTruthy();
  });
});

describe('TeamsPage', () => {
  it('lists departments with a New department shortcut', () => {
    show(<TeamsPage />);
    const list = screen.getByRole('list', { name: 'Departments' });
    expect(within(list).getByText('Engineering')).toBeTruthy();
    expect(
      screen.getByRole('link', { name: 'New department' }).getAttribute('aria-keyshortcuts'),
    ).toBe('n');
  });

  it('says no department matches a search and clears it', () => {
    show(<TeamsPage />, '/?q=zzz');
    expect(screen.getByText('No matches for “zzz”')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear search and filter' }));
    expect(screen.getByRole('list', { name: 'Departments' })).toBeTruthy();
    expect(address()).not.toContain('q=');
  });

  it('filters to departments without a manager and clears search and filter together', async () => {
    show(<TeamsPage />, '/?q=eng');
    fireEvent.click(screen.getByRole('button', { name: /^No manager/ }));
    expect(address()).toContain('show=no-manager');
    expect(screen.getByText('No matches for “eng”')).toBeTruthy();
    expect(
      screen.getByText('Search by department or manager name, or pick another view.'),
    ).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear search and filter' }));
    await waitFor(() => expect(address()).toBe(''));
    expect(
      within(screen.getByRole('list', { name: 'Departments' })).getByText('Engineering'),
    ).toBeTruthy();
  });

  it('filters staffing and preserves the order between cards and table', () => {
    show(<TeamsPage />);
    const list = screen.getByRole('list', { name: 'Departments' });
    fireEvent.change(screen.getByLabelText('Staffing'), { target: { value: 'new' } });
    expect(within(list).queryByText('Sales')).toBeNull();
    fireEvent.change(screen.getByLabelText('Staffing'), { target: { value: '' } });
    fireEvent.change(screen.getByLabelText('Sort teams'), { target: { value: 'direct' } });
    expect(within(list).getAllByRole('listitem')[0]?.textContent).toContain('Sales');
    fireEvent.click(screen.getByRole('button', { name: 'Table' }));
    const table = screen.getByRole('table', { name: 'Departments' });
    expect(within(table).getAllByRole('row')[1]?.textContent).toContain('Sales');
  });

  it('disables headcount exports when the employee list is incomplete', () => {
    reads.set('entity:Employee:hr-staff', { rows: people, total: 4, truncated: true });
    show(<TeamsPage />);
    expect(screen.getByRole('button', { name: /Download Departments .* as CSV/ })).toHaveProperty(
      'disabled',
      true,
    );
  });

  it('sorts the table by headcount and keeps the order in the address', () => {
    show(<TeamsPage />);
    fireEvent.click(screen.getByRole('button', { name: 'Table' }));
    const table = screen.getByRole('table', { name: 'Departments' });
    fireEvent.click(within(table).getByRole('button', { name: /People/ }));
    expect(address()).toContain('sort=direct');
    const rows = within(table).getAllByRole('row').slice(1);
    expect(rows[0]?.textContent).toContain('Sales');
  });
});

describe('OnboardingPage', () => {
  it('filters recent and future hires by department and resets the roster controls', () => {
    reads.set('entity:Employee:hr-staff', {
      rows: [...people, person('e4', 'Dee', { hireDate: addDays(today, 3), departmentId: 'd2' })],
      total: 4,
      truncated: false,
    });
    show(<OnboardingPage />);
    const roster = within(screen.getByRole('list', { name: 'Staff to onboard' }));
    const hire = screen.getByRole('combobox', { name: 'Hire date' });
    fireEvent.change(hire, { target: { value: 'recent' } });
    expect(roster.getAllByRole('button')).toHaveLength(1);
    expect(roster.getByText('Bo Chen')).toBeTruthy();
    fireEvent.change(hire, { target: { value: 'upcoming' } });
    expect(roster.getByText('Dee')).toBeTruthy();
    fireEvent.change(screen.getByRole('combobox', { name: 'Department' }), {
      target: { value: 'd2' },
    });
    expect(address()).toContain('department=d2');
    expect(roster.getAllByRole('button')).toHaveLength(1);
    fireEvent.click(screen.getByRole('button', { name: 'Reset roster' }));
    expect(roster.getAllByRole('button')).toHaveLength(4);
    expect(address()).toBe('');
  });

  it('prioritizes the most open steps with ties in hire order', () => {
    reads.set('entity:Task:onboarding', [
      ...checklists,
      { id: 'k3', employeeId: 'e3', title: 'Laptop', done: false },
      { id: 'k4', employeeId: 'e3', title: 'Training', done: false },
    ]);
    show(<OnboardingPage />);
    fireEvent.change(screen.getByRole('combobox', { name: 'Staff order' }), {
      target: { value: 'open' },
    });
    const roster = within(screen.getByRole('list', { name: 'Staff to onboard' }));
    expect(
      roster.getAllByText(/Cy Diaz|Bo Chen|Ada Lovelace/).map((item) => item.textContent),
    ).toEqual(['Cy Diaz', 'Bo Chen', 'Ada Lovelace']);
    expect(address()).toContain('sort=open');
  });

  it('shows unknown progress instead of an empty checklist when the checklist query fails', () => {
    state.failing = 'entity:Task:onboarding';
    show(<OnboardingPage />, '/?show=none&employee=e2');
    expect(screen.getAllByText('Progress unavailable')).toHaveLength(3);
    expect(screen.queryByText('No checklist')).toBeNull();
    expect(screen.getByText('Could not load the checklist.')).toBeTruthy();
  });

  it('lists current staff with their checklist progress', () => {
    show(<OnboardingPage />);
    const roster = screen.getByRole('list', { name: 'Staff to onboard' });
    expect(within(roster).getAllByRole('button')).toHaveLength(3);
    expect(within(roster).getByText('1/2')).toBeTruthy();
  });

  it('keeps the search in the address and clears a search that hides everyone', async () => {
    show(<OnboardingPage />);
    fireEvent.change(screen.getByRole('searchbox', { name: 'Find a person' }), {
      target: { value: 'nobody' },
    });
    expect(screen.getByText('No matches for “nobody”')).toBeTruthy();
    expect(screen.getByText(/^Try another name, job title or department/)).toBeTruthy();
    await waitFor(() => expect(address()).toContain('q=nobody'));
    fireEvent.click(screen.getByRole('button', { name: 'Clear search and filter' }));
    expect(screen.getByRole('list', { name: 'Staff to onboard' })).toBeTruthy();
    expect(address()).toBe('');
  });

  it('moves a cursor with j and opens the checklist with Enter', () => {
    show(<OnboardingPage />);
    act(() => {
      fireEvent.keyDown(document.body, { key: 'j' });
    });
    const roster = screen.getByRole('list', { name: 'Staff to onboard' });
    const marked = within(roster)
      .getAllByRole('button')
      .filter((item) => item.getAttribute('data-active') === 'true');
    expect(marked).toHaveLength(1);
    expect(marked[0]?.classList.contains('erp-cursor-row')).toBe(true);
    expect(marked[0]?.className).toContain('focus-visible:ring');
    act(() => {
      fireEvent.keyDown(document.body, { key: 'Enter' });
    });
    expect(address()).toMatch(/employee=e\d/);
    expect(marked[0]?.getAttribute('aria-pressed')).toBe('true');
    const row = marked[0]?.closest('li');
    expect(row?.hasAttribute('data-active')).toBe(false);
    expect(row?.classList.contains('erp-cursor-row')).toBe(false);
  });
});
