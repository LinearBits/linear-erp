// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { CalculateRunForm } from './CalculateRunForm';

const state = vi.hoisted(() => ({
  leavers: [] as unknown[],
  due: 0,
  stale: false,
  toast: vi.fn(),
}));

vi.mock('@erp/components/useReviewResource', () => ({
  useReviewResource: (key: string | null, load: (signal: AbortSignal) => unknown) => ({
    load: key?.startsWith('entity:Employee') && load(new AbortController().signal),
    data: key?.startsWith('entity:Employee')
      ? { items: state.leavers, total: state.leavers.length }
      : key
        ? { items: [], total: state.due }
        : undefined,
    error: null,
    lastError: key?.startsWith('entity:Employee') && state.stale ? 'Offline' : null,
    loading: false,
    reload: vi.fn(),
  }),
}));
vi.mock('@erp-platform/api/useErpResource', () => ({ invalidateErpResources: vi.fn() }));
vi.mock('@erp-platform/api/client', () => ({ callErpFunction: vi.fn(), listEntities: vi.fn() }));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: state.toast }),
}));

const form = () =>
  render(
    <MemoryRouter>
      <CalculateRunForm companyId="co-1" runs={[]} />
    </MemoryRouter>,
  );
const setPeriod = () => {
  fireEvent.change(screen.getByLabelText(/^Period start/), { target: { value: '2026-06-01' } });
  fireEvent.change(screen.getByLabelText(/^Period end/), { target: { value: '2026-06-30' } });
  fireEvent.change(screen.getByLabelText(/^Pay date/), { target: { value: '2026-06-12' } });
};

beforeEach(() => {
  vi.mocked(listEntities).mockResolvedValue({ items: [], total: 0, hasMore: false });
  vi.mocked(callErpFunction).mockResolvedValue({ run_number: 'FP-2026-06', status: 'calculated' });
});
afterEach(() => {
  cleanup();
  state.leavers = [];
  state.due = 0;
  state.stale = false;
  vi.mocked(callErpFunction).mockReset();
});

describe('CalculateRunForm', () => {
  it('opens on the final pay of the person a settlement links to', () => {
    state.leavers = [{ id: 'e-1', full_name: 'Mona Ali', termination_date: '2026-06-10' }];
    render(
      <MemoryRouter initialEntries={['/erp/payroll/run?final=e-1&day=2026-06-10']}>
        <CalculateRunForm companyId="co-1" runs={[]} />
      </MemoryRouter>,
    );
    expect(screen.getByLabelText(/^Period start/)).toHaveProperty('value', '2026-06-01');
    expect(screen.getByLabelText(/^Period end/)).toHaveProperty('value', '2026-06-30');
    expect(screen.getByRole('checkbox', { name: /Mona Ali/ })).toHaveProperty('checked', true);
  });

  it('offers people who were archived after they left', () => {
    form();
    fireEvent.click(screen.getByRole('button', { name: 'Final pay' }));
    setPeriod();
    expect(vi.mocked(listEntities).mock.lastCall?.[1]?.filter).toEqual({
      termination_date: { $gte: '2026-06-01', $lte: '2026-06-30' },
      include_archived: true,
    });
  });

  it('pays only the chosen people who left', async () => {
    state.leavers = [
      { id: 'e-1', full_name: 'Mona Ali', termination_date: '2026-06-10' },
      { id: 'e-2', full_name: 'Omar Said', termination_date: '2026-06-20' },
    ];
    form();
    fireEvent.click(screen.getByRole('button', { name: 'Final pay' }));
    setPeriod();
    fireEvent.click(screen.getByRole('button', { name: 'Calculate run' }));
    expect(screen.getByText('Choose who left and is paid now.')).toBeTruthy();
    expect(callErpFunction).not.toHaveBeenCalled();

    fireEvent.click(screen.getByRole('checkbox', { name: /Mona Ali/ }));
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Calculate run' }));
    });
    expect(callErpFunction).toHaveBeenCalledWith('processPayroll', {
      company_id: 'co-1',
      period_start: '2026-06-01',
      period_end: '2026-06-30',
      pay_date: '2026-06-12',
      run_type: 'final',
      employee_ids: ['e-1'],
    });
  });

  it('says how many approved pay items a bonus run will pay', async () => {
    state.due = 3;
    form();
    fireEvent.click(screen.getByRole('button', { name: 'Bonuses and corrections' }));
    expect(screen.getByRole('link', { name: '3 approved pay items due' })).toBeTruthy();
    setPeriod();
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Calculate run' }));
    });
    expect(vi.mocked(callErpFunction).mock.calls[0]?.[1]).toMatchObject({ run_type: 'off_cycle' });
  });

  it('says so when nobody left in the period', () => {
    form();
    fireEvent.click(screen.getByRole('button', { name: 'Final pay' }));
    setPeriod();
    expect(screen.getByText(/Nobody has a last day in this period/)).toBeTruthy();
  });

  it('limits off-cycle payroll to selected employees and never falls back to everyone on an empty selection', async () => {
    state.leavers = [
      { id: 'a', full_name: 'Mona Ali' },
      { id: 'b', full_name: 'Omar Said' },
    ];
    form();
    fireEvent.click(screen.getByRole('button', { name: 'Bonuses and corrections' }));
    setPeriod();
    fireEvent.click(screen.getByRole('checkbox', { name: /Limit this run/ }));
    fireEvent.click(screen.getByRole('button', { name: 'Calculate run' }));
    expect(callErpFunction).not.toHaveBeenCalled();
    fireEvent.change(screen.getByLabelText('Search employees'), { target: { value: 'Mona' } });
    fireEvent.click(screen.getByRole('button', { name: 'Select shown' }));
    expect(screen.getByText('1 employee selected')).toBeTruthy();
    await act(async () => fireEvent.click(screen.getByRole('button', { name: 'Calculate run' })));
    expect(vi.mocked(callErpFunction).mock.calls[0]?.[1]).toMatchObject({
      run_type: 'off_cycle',
      employee_ids: ['a'],
    });
  });

  it('clears a final-pay selection after changing the period and blocks stale reads', () => {
    state.leavers = [{ id: 'a', full_name: 'Mona Ali', termination_date: '2026-06-10' }];
    const view = form();
    fireEvent.click(screen.getByRole('button', { name: 'Final pay' }));
    setPeriod();
    fireEvent.click(screen.getByRole('button', { name: 'Select shown' }));
    fireEvent.change(screen.getByLabelText(/^Period end/), { target: { value: '2026-06-29' } });
    expect(screen.getByRole('checkbox', { name: /Mona Ali/ })).toHaveProperty('checked', false);
    state.stale = true;
    view.rerender(
      <MemoryRouter>
        <CalculateRunForm companyId="co-1" runs={[]} />
      </MemoryRouter>,
    );
    expect(screen.getByRole('button', { name: 'Calculate run' })).toHaveProperty('disabled', true);
    expect(screen.getByText(/Could not load employees/)).toBeTruthy();
  });

  it('explains and lets the user clear an unmatched pre-selected employee', () => {
    state.leavers = [{ id: 'e-1', full_name: 'Mona Ali', termination_date: '2026-06-10' }];
    render(
      <MemoryRouter initialEntries={['/erp/payroll/run?final=e-missing&day=2026-06-10']}>
        <CalculateRunForm companyId="co-1" runs={[]} />
      </MemoryRouter>,
    );
    expect(screen.getByText(/1 selected employee is not in the loaded employee list/)).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Calculate run' })).toHaveProperty('disabled', true);
    fireEvent.click(screen.getByRole('button', { name: 'Clear missing' }));
    expect(screen.getByRole('button', { name: 'Calculate run' })).toHaveProperty('disabled', false);
  });
});
