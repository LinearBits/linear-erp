// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import type { RosterCheck, ShiftCover } from '../lib/roster';

const rules = {
  min_rest_hours: 11,
  max_daily_hours: 12,
  max_weekly_hours: 48,
  max_consecutive_days: 6,
};

const breached: RosterCheck = {
  schedule: { id: 's1' },
  rules,
  violations: [
    {
      rule: 'rest',
      employee_id: 'e1',
      shift_ids: ['late', 'early'],
      day: '2026-06-03',
      measured: 7,
      limit: 11,
      message: '7 hours of rest before the shift on 2026-06-03; 11 are required',
      cover_shift_id: 'early',
    },
    {
      rule: 'leave',
      employee_id: 'e3',
      shift_ids: ['on-leave'],
      day: '2026-06-04',
      measured: 0,
      limit: 0,
      message: 'on approved leave from 2026-06-04 to 2026-06-05',
      cover_shift_id: 'on-leave',
    },
  ],
  employees: [
    { employee_id: 'e1', name: 'Amira Hassan', shifts: 2, hours: 17, breaches: 1 },
    { employee_id: 'e3', name: 'Carim Adel', shifts: 1, hours: 8, breaches: 1 },
    { employee_id: 'e2', name: 'Basil Nour', shifts: 1, hours: 8, breaches: 0 },
  ],
  shifts: 4,
  hours: 33,
  leave_checked: true,
};

const cover: ShiftCover = {
  shift_start: '2026-06-03T06:00:00Z',
  shift_end: '2026-06-03T14:00:00Z',
  role: 'Cashier',
  rules,
  eligible: 1,
  considered: 3,
  leave_checked: true,
  candidates: [
    {
      employee_id: 'e2',
      name: 'Basil Nour',
      job_title: 'Cashier',
      eligible: true,
      busy: false,
      on_leave: false,
      breaches: [],
      week_hours_before: 8,
      week_hours_after: 16,
      rest_before_hours: 13,
      rest_after_hours: null,
      same_role_shifts: 1,
    },
    {
      employee_id: 'e3',
      name: 'Carim Adel',
      job_title: '',
      eligible: false,
      busy: false,
      on_leave: true,
      breaches: [],
      week_hours_before: 8,
      week_hours_after: 16,
      rest_before_hours: null,
      rest_after_hours: null,
      same_role_shifts: 0,
    },
  ],
};

const state = vi.hoisted(() => ({
  check: null as unknown,
  cover: null as unknown,
  coverRead: {} as { loading?: boolean; error?: string; lastError?: string },
  checkRead: {} as { lastError?: string; lastErrorStatus?: number },
  keys: [] as (string | null)[],
  mayAssign: true,
  call: vi.fn(),
  get: vi.fn(),
  update: vi.fn(),
  invalidate: vi.fn(),
  toast: vi.fn(),
}));

const SCHEDULES = [
  { id: 's1', name: 'Week 23', start_date: '2026-06-01', end_date: '2026-06-07', status: 'draft' },
  { id: 's2', name: 'Week 24', start_date: '2026-06-08', end_date: '2026-06-14', status: 'draft' },
];

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: state.invalidate,
  useErpResource: (key: string | null) => {
    state.keys.push(key);
    const data = !key
      ? null
      : key.startsWith('entity:Schedule:')
        ? SCHEDULES
        : key.includes(':cover:')
          ? state.cover
          : state.check;
    const read = key?.includes(':cover:')
      ? state.coverRead
      : key?.startsWith('entity:Shift:')
        ? state.checkRead
        : {};
    return { data, loading: false, error: null, reload: vi.fn(), ...read };
  },
}));
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: state.call,
  getEntity: state.get,
  updateEntity: state.update,
  listEntities: vi.fn(),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string) => state.mayAssign || permission !== 'shifts:update',
}));
vi.mock('@linearbits/sdk/ui', async (original) => ({
  ...(await original<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: state.toast }),
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ title, children }: { readonly title: string; readonly children: ReactNode }) => (
    <section aria-label={title}>{children}</section>
  ),
  ErpPanel: ({ title, children }: { readonly title?: string; readonly children: ReactNode }) => (
    <section aria-label={title}>{children}</section>
  ),
}));

import RosterCheckPage from './RosterCheckPage';

const show = (search = '') =>
  render(
    <MemoryRouter initialEntries={[`/erp/scheduling/check${search}`]}>
      <RosterCheckPage />
    </MemoryRouter>,
  );

beforeEach(() => {
  state.check = breached;
  state.cover = cover;
  state.coverRead = {};
  state.checkRead = {};
  state.keys.length = 0;
  state.mayAssign = true;
  state.call.mockReset().mockResolvedValue(cover);
  state.get.mockReset().mockResolvedValue({
    id: 'early',
    employee_id: 'e1',
    schedule_id: 's1',
    role: 'Cashier',
    shift_start: cover.shift_start,
    shift_end: cover.shift_end,
    updated_at: '2026-06-01T10:00:00Z',
  });
  state.update.mockReset().mockResolvedValue({ id: 'early' });
  state.invalidate.mockReset();
  state.toast.mockReset();
});

afterEach(() => {
  cleanup();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

describe('RosterCheckPage', () => {
  it('checks the newest schedule and lists each breach with who it concerns', () => {
    show();
    expect(state.keys).toContain('entity:Shift:roster-check:s1:rule:rule');
    expect(screen.getByText('1 on approved leave · 1 rest between days')).toBeTruthy();
    expect(screen.getByText('Of 3 rostered')).toBeTruthy();
    expect(screen.getByText('33 h')).toBeTruthy();

    const breaches = screen.getByRole('table', { name: 'Rule breaches' });
    expect(within(breaches).getByText('Amira Hassan')).toBeTruthy();
    expect(within(breaches).getByText('Rest between days')).toBeTruthy();
    expect(within(breaches).getByText(/7 hours of rest before the shift/)).toBeTruthy();
    expect(within(breaches).getByText('On approved leave')).toBeTruthy();

    const people = screen.getByRole('table', { name: 'Rostered employees' });
    expect(within(people).getAllByRole('row')).toHaveLength(4);
    expect(within(people).getByText('17 h')).toBeTruthy();
  });

  it('follows the schedule in the link and re-checks when a rule changes', () => {
    show('?schedule=s2');
    expect(state.keys).toContain('entity:Shift:roster-check:s2:rule:rule');
    for (const choice of ['Rest by rule', 'Week by rule'])
      expect(screen.getByRole('button', { name: choice }).getAttribute('aria-pressed')).toBe(
        'true',
      );
    fireEvent.click(screen.getByRole('button', { name: '8 h rest' }));
    fireEvent.click(screen.getByRole('button', { name: '40 h week' }));
    expect(state.keys).toContain('entity:Shift:roster-check:s2:8:40');

    fireEvent.change(screen.getByRole('combobox', { name: 'Schedule' }), {
      target: { value: 's1' },
    });
    expect(state.keys).toContain('entity:Shift:roster-check:s1:8:40');
  });

  it('ranks cover for the breaching shift and hands it to whoever can take it', async () => {
    show();
    const breaches = screen.getByRole('table', { name: 'Rule breaches' });
    fireEvent.click(
      within(breaches).getAllByRole('button', { name: 'Find cover' })[0] as HTMLElement,
    );
    // The last shift of the breach is the one to move.
    expect(state.keys).toContain('entity:Shift:roster-check:cover:early:rule:rule');

    const sheet = screen.getByRole('dialog');
    expect(within(sheet).getByText(/1 of 3 employees can take it/)).toBeTruthy();
    expect(within(sheet).getByText('Can take it')).toBeTruthy();
    expect(
      within(sheet).getByText('8 h this week, 16 h with it · 13 h of rest before'),
    ).toBeTruthy();
    expect(within(sheet).getByText('On leave')).toBeTruthy();
    // Only the candidate who can take it gets a button.
    expect(within(sheet).getAllByRole('button', { name: 'Assign' })).toHaveLength(1);

    fireEvent.click(within(sheet).getByRole('button', { name: 'Assign' }));
    await waitFor(() =>
      expect(state.toast).toHaveBeenCalledWith('Shift handed to Basil Nour', 'success'),
    );
    expect(state.get).toHaveBeenCalledWith('Shift', 'early');
    expect(state.call).toHaveBeenCalledWith('findShiftCover', {
      shift_id: 'early',
      rules: {},
      limit: 100,
    });
    expect(state.update).toHaveBeenCalledWith(
      'Shift',
      'early',
      { employee_id: 'e2' },
      '2026-06-01T10:00:00Z',
    );
    expect(state.invalidate).toHaveBeenCalledWith('entity:Shift');
    expect(screen.queryByRole('dialog')).toBeNull();
  });

  it('filters both tables by employee and rule while keeping schedule totals', () => {
    show();
    fireEvent.change(screen.getByLabelText('Find employee'), { target: { value: 'Amira' } });
    expect(screen.getByText('1 of 2 breaches · 1 of 3 employees')).toBeTruthy();
    expect(screen.queryByText('Carim Adel')).toBeNull();
    fireEvent.change(screen.getByLabelText('Breach rule'), { target: { value: 'leave' } });
    expect(screen.getByText('No matching breaches')).toBeTruthy();
    expect(screen.getByText('No matching employees')).toBeTruthy();
    expect(screen.getByText('33 h')).toBeTruthy();
    fireEvent.click(
      within(screen.getByRole('region', { name: 'Breaches' })).getByRole('button', {
        name: 'Clear filters',
      }),
    );
    expect(screen.getByText('2 of 2 breaches · 3 of 3 employees')).toBeTruthy();
  });

  it('shows the real rule limits and restores the schedule defaults', () => {
    show();
    expect(screen.getByText(/Rest at least 11 h.*Weekly limit 48 h/)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: '8 h rest' }));
    fireEvent.click(screen.getByRole('button', { name: '40 h week' }));
    fireEvent.click(screen.getByRole('button', { name: 'Restore roster rules' }));
    expect(state.keys).toContain('entity:Shift:roster-check:s1:rule:rule');
    expect(screen.queryByText('Restore roster rules')).toBeNull();
  });

  it('filters to eligible people and rechecks the ranking before assigning', async () => {
    state.call.mockResolvedValueOnce({ ...cover, candidates: [] });
    show();
    fireEvent.click(screen.getAllByRole('button', { name: 'Find cover' })[0]!);
    const sheet = within(screen.getByRole('dialog'));
    fireEvent.click(sheet.getByRole('switch', { name: 'Eligible candidates only' }));
    expect(sheet.queryByText('On leave')).toBeNull();
    expect(sheet.getByText('1 shift in this role')).toBeTruthy();
    fireEvent.click(sheet.getByRole('button', { name: 'Assign' }));
    expect(await sheet.findByText(/Cover has changed/)).toBeTruthy();
    expect(state.update).not.toHaveBeenCalled();
  });

  it('refuses a changed shift time even when the holder has not changed', async () => {
    state.get.mockResolvedValueOnce({
      id: 'early',
      employee_id: 'e1',
      updated_at: 'new',
      shift_start: '2026-06-03T08:00:00Z',
    });
    show();
    fireEvent.click(screen.getAllByRole('button', { name: 'Find cover' })[0]!);
    fireEvent.click(screen.getByRole('button', { name: 'Assign' }));
    expect(await screen.findByText(/moved this shift/)).toBeTruthy();
    expect(state.update).not.toHaveBeenCalled();
  });

  it('does not let a stale roster offer assignment or display denied data', () => {
    state.checkRead = { lastError: 'Offline' };
    const view = show();
    expect(screen.getAllByRole('button', { name: 'Find cover' })[0]).toHaveProperty(
      'disabled',
      true,
    );
    state.checkRead = { lastError: 'Access denied', lastErrorStatus: 403 };
    view.rerender(
      <MemoryRouter>
        <RosterCheckPage />
      </MemoryRouter>,
    );
    expect(screen.queryByText('Amira Hassan')).toBeNull();
  });

  it('does not offer a cached ranking while it is re-read after a handover', () => {
    state.coverRead = { loading: true };
    const first = show();
    fireEvent.click(screen.getAllByRole('button', { name: 'Find cover' })[0] as HTMLElement);
    const sheet = screen.getByRole('dialog');
    expect(within(sheet).getByText('Weighing everyone’s week…')).toBeTruthy();
    expect(within(sheet).queryByRole('table', { name: 'Cover candidates' })).toBeNull();
    expect(within(sheet).queryByRole('button', { name: 'Assign' })).toBeNull();
    first.unmount();

    state.coverRead = { error: 'Server down' };
    show();
    fireEvent.click(screen.getAllByRole('button', { name: 'Find cover' })[0] as HTMLElement);
    expect(within(screen.getByRole('dialog')).getByText('Could not rank cover')).toBeTruthy();
    expect(within(screen.getByRole('dialog')).queryByRole('button', { name: 'Assign' })).toBeNull();
  });

  it('says when leave could not be checked, on the roster and on the cover list', () => {
    state.check = { ...breached, leave_checked: false };
    state.cover = { ...cover, leave_checked: false };
    show();
    expect(
      screen.getByText(/Leave was not checked: your role cannot see leave requests, so/),
    ).toBeTruthy();
    fireEvent.click(screen.getAllByText('Find cover')[0] as HTMLElement);
    expect(
      screen.getByText(/Leave was not checked: your role cannot see leave requests\.$/),
    ).toBeTruthy();
  });

  it('keeps the sheet open across check background refresh when a stale shift blocks assignment', async () => {
    state.get.mockResolvedValueOnce({
      id: 'early',
      employee_id: 'e1',
      updated_at: 'new',
      shift_start: '2026-06-03T08:00:00Z',
    });
    const view = show();
    fireEvent.click(screen.getAllByRole('button', { name: 'Find cover' })[0] as HTMLElement);
    fireEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Assign' }));
    expect(await screen.findByText(/moved this shift/)).toBeTruthy();

    state.checkRead = { loading: true };
    view.rerender(
      <MemoryRouter>
        <RosterCheckPage />
      </MemoryRouter>,
    );
    expect(screen.getByRole('dialog')).toBeTruthy();
    expect(screen.getByText(/moved this shift/)).toBeTruthy();
  });

  it('keeps the sheet open and says why when the handover is refused', async () => {
    state.update.mockRejectedValueOnce(new Error('shift overlaps another shift of this employee'));
    show();
    fireEvent.click(screen.getAllByRole('button', { name: 'Find cover' })[0] as HTMLElement);
    fireEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Assign' }));
    expect(await screen.findByText('shift overlaps another shift of this employee')).toBeTruthy();
    expect(screen.getByRole('dialog')).toBeTruthy();
    expect(state.toast).not.toHaveBeenCalled();
  });

  it('does not hand over a shift someone else has moved since the check', async () => {
    state.get.mockResolvedValueOnce({
      id: 'early',
      employee_id: 'e3',
      updated_at: '2026-06-01T11:00:00Z',
    });
    show();
    fireEvent.click(screen.getAllByRole('button', { name: 'Find cover' })[0] as HTMLElement);
    fireEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Assign' }));
    expect(
      await screen.findByText(/Someone else has moved this shift since the check/),
    ).toBeTruthy();
    expect(state.update).not.toHaveBeenCalled();
    expect(state.invalidate).toHaveBeenCalledWith('entity:Shift');
  });

  it('shows a clean roster as clean, and offers no assigning to a viewer', () => {
    state.check = { ...breached, violations: [] };
    const first = show();
    expect(screen.getByText('Every shift is within the rules')).toBeTruthy();
    expect(screen.getByText('Nothing to fix')).toBeTruthy();
    first.unmount();

    state.check = breached;
    state.mayAssign = false;
    show();
    fireEvent.click(screen.getAllByRole('button', { name: 'Find cover' })[0] as HTMLElement);
    expect(within(screen.getByRole('dialog')).queryByRole('button', { name: 'Assign' })).toBeNull();
  });
});
