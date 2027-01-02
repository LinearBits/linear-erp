// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { dayRangeLabel, setCompanyTimeZone } from '@erp/kit/days';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';

const { push, createEntity, getEntity, callErpFunction, denied } = vi.hoisted(() => ({
  denied: new Set<string>(),
  push: vi.fn(),
  createEntity: vi.fn<(entity: string, body: Record<string, unknown>) => Promise<unknown>>(),
  getEntity: vi.fn<(entity: string, id: string) => Promise<unknown>>(),
  callErpFunction: vi.fn<(name: string, body: Record<string, unknown>) => Promise<unknown>>(),
}));

const fixtures: Record<string, unknown> = {
  'entity:Timesheet:weekly': {
    items: [
      { id: 't1', name: 'Week 49', status: 'draft' },
      { id: 't2', name: 'Week 48', status: 'submitted' },
    ],
    total: 2,
  },
  'entity:Project:weekly': { items: [], total: 0 },
  'entity:TimesheetEntry:weekly-sheet:': { items: [] },
};

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => ({
    data: key
      ? Object.entries(fixtures).find(([prefix]) => key.startsWith(prefix))?.[1]
      : undefined,
    loading: false,
    error: null,
    reload: vi.fn(),
  }),
}));
vi.mock('@erp-platform/api/client', () => ({
  createEntity,
  getEntity,
  callErpFunction,
  fetchErpBootstrap: vi.fn(async () => null),
  listEntities: vi.fn(),
}));
vi.mock('@erp/hooks/useErpSession', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/hooks/useErpSession')>()),
  useErpCan: () => (permission: string) => !denied.has(permission),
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
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push }),
}));

import WeeklyTimesheetPage from './WeeklyTimesheetPage';

afterEach(() => {
  cleanup();
  push.mockReset();
  createEntity.mockReset();
  callErpFunction.mockReset();
  denied.clear();
  delete fixtures['fn:getHRSettings:'];
  fixtures['entity:TimesheetEntry:weekly-sheet:'] = { items: [] };
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

function renderPage(url = '/erp/timesheets/weekly') {
  render(
    <MemoryRouter initialEntries={[url]}>
      <WeeklyTimesheetPage />
    </MemoryRouter>,
  );
}

const picker = () => screen.getByRole('combobox', { name: /^Timesheet/ }) as HTMLSelectElement;
const dayInputs = () =>
  within(screen.getByRole('group', { name: 'Hours per day' })).getAllByRole(
    'spinbutton',
  ) as HTMLInputElement[];

describe('WeeklyTimesheetPage', () => {
  it('limits the grid to the pay period, skips logged days and retains the draft per sheet', () => {
    const original = fixtures['entity:Timesheet:weekly'];
    fixtures['entity:Timesheet:weekly'] = {
      items: [
        { id: 't1', status: 'draft', period_start: '2026-11-30', period_end: '2026-12-09' },
        { id: 't2', status: 'draft', period_start: '2026-11-30', period_end: '2026-12-09' },
      ],
      total: 2,
    };
    fixtures['entity:TimesheetEntry:weekly-sheet:'] = {
      items: [{ id: 'a', timesheet_id: 't1', work_date: '2026-12-01', hours: 4 }],
    };
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date('2026-12-01T12:00:00Z'));
    try {
      renderPage('/erp/timesheets/weekly?sheet=t1');
      fireEvent.change(dayInputs()[0]!, { target: { value: '2' } });
      fireEvent.change(screen.getByRole('spinbutton', { name: 'Hours per blank workday' }), {
        target: { value: '6.5' },
      });
      fireEvent.click(screen.getByRole('button', { name: 'Fill blank workdays' }));
      expect(dayInputs().map((input) => input.value)).toEqual([
        '2',
        '',
        '6.5',
        '6.5',
        '',
        '',
        '6.5',
      ]);
      expect(screen.getByText(/Logged 4 h/)).toBeTruthy();
      fireEvent.click(screen.getByRole('button', { name: 'Next week' }));
      expect(dayInputs()).toHaveLength(3);
      expect(screen.getByRole('button', { name: 'Next week' }).getAttribute('aria-disabled')).toBe(
        'true',
      );
      fireEvent.change(picker(), { target: { value: 't2' } });
      expect(dayInputs().every((input) => input.value === '')).toBe(true);
      fireEvent.change(picker(), { target: { value: 't1' } });
      fireEvent.click(screen.getByRole('button', { name: 'Previous week' }));
      expect(dayInputs()[0]?.value).toBe('2');
    } finally {
      vi.useRealTimers();
      fixtures['entity:Timesheet:weekly'] = original;
    }
  });

  it('offers logging and submitting only to roles that may do them', () => {
    denied.add('timesheet_entries:create');
    denied.add('timesheets:edit');
    renderPage();
    fireEvent.change(picker(), { target: { value: 't1' } });
    const log = screen.getByRole('button', { name: 'Log entered hours' });
    const submit = screen.getByRole('button', { name: 'Submit timesheet' });
    expect(log.hasAttribute('disabled')).toBe(true);
    expect(submit.hasAttribute('disabled')).toBe(true);
    expect(
      screen.getByText('Your role can see timesheets but not log hours on them.'),
    ).toBeTruthy();
  });

  it('totals logged hours as payroll pays them: a manual entry replaces the clocked one', () => {
    fixtures['entity:TimesheetEntry:weekly-sheet:'] = {
      items: [
        {
          id: 'a',
          timesheet_id: 't1',
          employee_id: 'e1',
          work_date: '2026-12-01',
          hours: 8,
          source: 'attendance',
          status: 'active',
        },
        {
          id: 'm',
          timesheet_id: 't1',
          employee_id: 'e1',
          work_date: '2026-12-01',
          hours: 6,
          source: 'manual',
          status: 'active',
        },
        {
          id: 'b',
          timesheet_id: 't1',
          employee_id: 'e1',
          work_date: '2026-12-02',
          hours: 7,
          source: 'attendance',
          status: 'active',
        },
      ],
    };
    renderPage('/erp/timesheets/weekly?sheet=t1');
    const logged = screen.getByRole('list', { name: 'Logged entries' });
    expect(within(logged).getByText('clocked, replaced by the manual entry')).toBeTruthy();
    expect(screen.getByText('Total · 2 counted')).toBeTruthy();
    expect(screen.getByText('13 h')).toBeTruthy();
  });

  it('says when the picker leaves older timesheets out', () => {
    const all = fixtures['entity:Timesheet:weekly'] as { readonly items: readonly unknown[] };
    fixtures['entity:Timesheet:weekly'] = { ...all, total: 73 };
    try {
      renderPage('/erp/timesheets/weekly?sheet=t1');
      expect(screen.getByText(/^The newest 2 of 73 timesheets are listed/)).toBeTruthy();
    } finally {
      fixtures['entity:Timesheet:weekly'] = all;
    }
  });

  it('hides the company’s weekend days, not the default Friday and Saturday', () => {
    fixtures['fn:getHRSettings:'] = { weekend_days: ['saturday', 'sunday'] };
    renderPage();
    fireEvent.change(picker(), { target: { value: 't1' } });
    expect(dayInputs()).toHaveLength(7);
    const toggle = screen.getByRole('switch', { name: 'Weekend' });
    expect(
      document.getElementById(toggle.getAttribute('aria-describedby') ?? '')?.textContent,
    ).toBe('Show Saturday and Sunday');

    fireEvent.click(toggle);

    expect(dayInputs()).toHaveLength(5);
    const shown = screen.getByRole('group', { name: 'Hours per day' }).textContent ?? '';
    expect(shown).toContain('Fri (');
    expect(shown).not.toContain('Sat (');
    expect(shown).not.toContain('Sun (');
  });

  it('shows the week of the company’s today, not of the UTC day', () => {
    // Sunday 6 Dec, 17:00 in Los Angeles is already Monday 7 Dec in UTC.
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date('2026-12-07T01:00:00Z'));
    setCompanyTimeZone('America/Los_Angeles');
    try {
      renderPage();
      fireEvent.change(picker(), { target: { value: 't1' } });
      const shown = screen.getByRole('group', { name: 'Hours per day' }).textContent ?? '';
      expect(shown).toContain(`(${dayRangeLabel('2026-12-06', '2026-12-06')})`);
      expect(shown).toContain(`(${dayRangeLabel('2026-11-30', '2026-11-30')})`);
      expect(shown).not.toContain(`(${dayRangeLabel('2026-12-07', '2026-12-07')})`);
    } finally {
      setCompanyTimeZone(undefined);
      vi.useRealTimers();
    }
  });

  it("falls back to the server's default, Friday and Saturday, when the work week cannot be read", () => {
    renderPage();
    fireEvent.change(picker(), { target: { value: 't1' } });
    fireEvent.click(screen.getByRole('switch', { name: 'Weekend' }));
    const shown = screen.getByRole('group', { name: 'Hours per day' }).textContent ?? '';
    expect(shown).toContain('Sun (');
    expect(shown).not.toContain('Fri (');
  });

  it('shows the reviewer’s reason only while the selected sheet is sent back', () => {
    const key = 'entity:Timesheet:weekly';
    const original = fixtures[key];
    const rejection_reason = 'Please include Wednesday’s training.';
    fixtures[key] = {
      items: [
        { id: 't1', name: 'Week 49', status: 'rejected', rejection_reason },
        { id: 't2', name: 'Week 48', status: 'submitted', rejection_reason },
      ],
      total: 2,
    };
    try {
      renderPage('/erp/timesheets/weekly?sheet=t1');
      expect(
        screen.getByText(rejection_reason, { exact: false }).closest('[role="status"]'),
      ).toBeTruthy();
      expect(dayInputs()[0]?.disabled).toBe(false);
      fireEvent.change(picker(), { target: { value: 't2' } });
      expect(screen.queryByText(rejection_reason, { exact: false })).toBeNull();
    } finally {
      fixtures[key] = original;
    }
  });

  it('describes a locked timesheet beside its picker, not inside its name', () => {
    renderPage();
    expect(picker().getAttribute('aria-describedby')).toBeNull();

    fireEvent.change(picker(), { target: { value: 't2' } });

    const hintId = picker().getAttribute('aria-describedby') ?? '';
    const hint = document.getElementById(hintId);
    expect(hint?.textContent).toBe('This timesheet is awaiting approval, so its hours are locked.');
    expect(hint?.closest('label')).toBeNull();
    expect(
      (screen.getByRole('button', { name: 'Log entered hours' }) as HTMLButtonElement).disabled,
    ).toBe(true);
  });

  it('keeps the typed hours read-only while they are logged, then clears the logged day', async () => {
    let finish: (value: unknown) => void = () => {};
    createEntity.mockImplementation(
      () =>
        new Promise((resolve) => {
          finish = resolve;
        }),
    );
    renderPage();
    fireEvent.change(picker(), { target: { value: 't1' } });
    const [monday] = dayInputs();
    if (!monday) throw new Error('no day inputs');
    fireEvent.change(monday, { target: { value: '8' } });

    fireEvent.click(screen.getByRole('button', { name: 'Log entered hours' }));
    await waitFor(() => expect(createEntity).toHaveBeenCalledTimes(1));
    expect(createEntity.mock.calls[0]?.[1]).toMatchObject({ timesheet_id: 't1', hours: 8 });
    expect(monday.readOnly).toBe(true);

    finish({});
    await waitFor(() => expect(monday.value).toBe(''));
    expect(monday.readOnly).toBe(false);
    expect(push).toHaveBeenCalledWith('Saved 1 daily entry', 'success');
  });

  it('reopens the timesheet named in the link', () => {
    renderPage('/erp/timesheets/weekly?sheet=t2');
    expect(picker().value).toBe('t2');
    expect(picker().getAttribute('aria-required')).toBe('true');
  });

  it('marks a day outside 0–24 hours and focuses it instead of logging', () => {
    renderPage('/erp/timesheets/weekly?sheet=t1');
    const [monday, tuesday] = dayInputs();
    if (!monday || !tuesday) throw new Error('no day inputs');
    fireEvent.change(monday, { target: { value: '8' } });
    fireEvent.change(tuesday, { target: { value: '30' } });

    expect(tuesday.getAttribute('aria-invalid')).toBe('true');
    const errorId = tuesday.getAttribute('aria-describedby') ?? '';
    expect(document.getElementById(errorId)?.textContent).toBe('Enter 0–24 hours.');

    fireEvent.click(screen.getByRole('button', { name: 'Log entered hours' }));
    expect(createEntity).not.toHaveBeenCalled();
    expect(document.activeElement).toBe(tuesday);
  });

  it('focuses the day it marks, not an earlier day off the quarter-hour step', () => {
    renderPage('/erp/timesheets/weekly?sheet=t1');
    const [monday, tuesday] = dayInputs();
    if (!monday || !tuesday) throw new Error('no day inputs');
    fireEvent.change(monday, { target: { value: '7.3' } });
    fireEvent.change(tuesday, { target: { value: '30' } });
    expect(monday.getAttribute('aria-invalid')).toBeNull();

    fireEvent.click(screen.getByRole('button', { name: 'Log entered hours' }));
    expect(createEntity).not.toHaveBeenCalled();
    expect(document.activeElement).toBe(tuesday);
  });

  it('warns before the tab closes only while typed hours are not logged', () => {
    const leaving = () => {
      const event = new Event('beforeunload', { cancelable: true });
      window.dispatchEvent(event);
      return event.defaultPrevented;
    };
    renderPage('/erp/timesheets/weekly?sheet=t1');
    expect(leaving()).toBe(false);
    const [monday] = dayInputs();
    if (!monday) throw new Error('no day inputs');

    fireEvent.change(monday, { target: { value: '8' } });
    expect(leaving()).toBe(true);

    fireEvent.change(monday, { target: { value: '0' } });
    expect(leaving()).toBe(false);
  });

  it('submits at once with nothing typed, keeping focus on the busy button', async () => {
    let finish: (value: unknown) => void = () => {};
    callErpFunction.mockImplementation(
      () =>
        new Promise((resolve) => {
          finish = resolve;
        }),
    );
    renderPage('/erp/timesheets/weekly?sheet=t1');
    const submit = screen.getByRole('button', { name: 'Submit timesheet' });
    submit.focus();
    fireEvent.click(submit);

    expect(screen.queryByRole('alertdialog')).toBeNull();
    expect(callErpFunction).toHaveBeenCalledWith('submitTimesheet', { id: 't1' });
    const busy = screen.getByRole('button', { name: 'Submitting…' });
    expect(busy.getAttribute('aria-busy')).toBe('true');
    expect(document.activeElement).toBe(busy);

    finish({});
    await waitFor(() =>
      expect(push).toHaveBeenCalledWith('Timesheet submitted for approval', 'success'),
    );
  });

  it('says when the approval rule asks nobody about a timesheet', async () => {
    callErpFunction.mockResolvedValue({ id: 't1', status: 'approved' });
    renderPage('/erp/timesheets/weekly?sheet=t1');
    fireEvent.click(screen.getByRole('button', { name: 'Submit timesheet' }));
    await waitFor(() =>
      expect(push).toHaveBeenCalledWith(
        'Timesheet approved. Your approval rule asks nobody to decide it.',
        'success',
      ),
    );
  });

  it('asks before submitting while typed hours are not logged', async () => {
    callErpFunction.mockResolvedValue({});
    renderPage('/erp/timesheets/weekly?sheet=t1');
    const [monday] = dayInputs();
    if (!monday) throw new Error('no day inputs');
    fireEvent.change(monday, { target: { value: '8' } });

    fireEvent.click(screen.getByRole('button', { name: 'Submit timesheet' }));
    const dialog = await screen.findByRole('alertdialog', {
      name: 'Submit without the typed hours?',
    });
    expect(callErpFunction).not.toHaveBeenCalled();

    fireEvent.click(within(dialog).getByRole('button', { name: 'Submit anyway' }));
    await waitFor(() =>
      expect(callErpFunction).toHaveBeenCalledWith('submitTimesheet', { id: 't1' }),
    );
  });

  it('preserves a deep-linked ?sheet id outside the first page and disables Weekend while saving', async () => {
    fixtures['entity:Timesheet:single:t-old'] = {
      id: 't-old',
      name: 'Older Week',
      status: 'draft',
      period_start: '2026-10-05',
      period_end: '2026-10-11',
    };
    renderPage('/erp/timesheets/weekly?sheet=t-old');
    expect(picker().value).toBe('t-old');
    delete fixtures['entity:Timesheet:single:t-old'];

    let finish!: () => void;
    callErpFunction.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          finish = () => resolve({});
        }),
    );
    renderPage('/erp/timesheets/weekly?sheet=t1');
    const weekendSwitches = screen.getAllByRole('switch', { name: 'Weekend' });
    fireEvent.click(screen.getAllByRole('button', { name: 'Submit timesheet' })[1]!);
    expect((weekendSwitches[1] as HTMLInputElement).disabled).toBe(true);
    finish();
    await waitFor(() => expect((weekendSwitches[1] as HTMLInputElement).disabled).toBe(false));
  });
});
