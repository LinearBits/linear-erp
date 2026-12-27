// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { CalculateRunForm } from './CalculateRunForm';

const state = vi.hoisted(() => ({
  leavers: [] as unknown[],
  due: 0,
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
  vi.mocked(callErpFunction).mockResolvedValue({ run_number: 'FP-2026-06', status: 'calculated' });
});
afterEach(() => {
  cleanup();
  state.leavers = [];
  state.due = 0;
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
});
