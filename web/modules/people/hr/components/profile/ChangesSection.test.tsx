// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

const state = vi.hoisted(() => ({
  answer: undefined as unknown,
  error: null as string | null,
  can: new Set<string>(),
}));
const call = vi.hoisted(() => vi.fn());

vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: (...args: unknown[]) => call(...args),
}));
vi.mock('@erp-platform/api/useErpResource', async () => {
  const { employeeChanges } = await import('../../lib/employeeChanges');
  return {
    invalidateErpResources: () => undefined,
    useErpResource: () => ({
      data: state.answer === undefined ? undefined : employeeChanges(state.answer),
      error: state.error,
      loading: false,
      reload: () => undefined,
    }),
  };
});
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string) => state.can.has(permission),
  useErpCompany: () => undefined,
}));
vi.mock('@erp/components/RefPicker', () => ({
  RefPicker: ({ label, value }: { readonly label: string; readonly value: string }) => (
    <input aria-label={label} value={value} readOnly />
  ),
}));

import { ChangesSection } from './ChangesSection';
import { ProfileBanner } from './ProfileBanner';

const record = {
  id: 'e1',
  full_name: 'Mona',
  salary: 3000,
  salary_type: 'monthly',
  job_title: 'Clerk',
};
const history = {
  pay_hidden: false,
  names: { d1: 'Sales' },
  changes: [
    {
      id: 'c2',
      kind: 'pay',
      source: 'dated',
      effective_from: '2030-01-01',
      status: 'scheduled',
      changes: { salary: 3600 },
      reason: 'promotion',
      created_by_name: 'Huda',
    },
    {
      id: 'c1',
      kind: 'job',
      source: 'dated',
      effective_from: '2026-02-01',
      status: 'applied',
      changes: { department_id: 'd1', job_title: 'Lead' },
      previous: { department_id: null, job_title: 'Clerk' },
    },
  ],
};

const show = () =>
  render(
    <MemoryRouter>
      <ChangesSection record={record} name="Mona" currency="USD" canChange />
    </MemoryRouter>,
  );

beforeEach(() => {
  state.answer = history;
  state.error = null;
  state.can = new Set(['employeecompensation:edit', 'employees:edit']);
  call.mockReset().mockResolvedValue({});
});
afterEach(cleanup);

describe('pay and job history', () => {
  it('lists planned and past changes, and cancels a planned one after asking', async () => {
    show();
    expect(screen.getByText(/Salary: \$3,600/)).toBeTruthy();
    expect(screen.getByText('Department: none to Sales')).toBeTruthy();
    expect(screen.getByText('Job title: Clerk to Lead')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: /Cancel the pay change/ }));
    expect(call).not.toHaveBeenCalled();
    fireEvent.click(await screen.findByRole('button', { name: 'Cancel the change' }));
    await waitFor(() =>
      expect(call).toHaveBeenCalledWith('cancelEmployeeChange', { id: 'c2', employee_id: 'e1' }),
    );
  });

  it('leaves out a field the change kept as it was', () => {
    state.answer = {
      ...history,
      changes: [
        {
          id: 'c3',
          kind: 'pay',
          source: 'dated',
          effective_from: '2026-01-05',
          status: 'applied',
          changes: { salary: 3000, salary_type: 'monthly' },
          previous: { salary: null, salary_type: 'monthly' },
        },
      ],
    };
    show();
    expect(screen.getByText(/Salary: none to \$3,000/)).toBeTruthy();
    expect(screen.queryByText(/Pay basis/)).toBeNull();
  });

  it('plans a raise with its day and its reason, and asks for both', async () => {
    show();
    fireEvent.click(screen.getByRole('button', { name: 'Change pay' }));
    fireEvent.change(await screen.findByLabelText(/Salary a month/), { target: { value: '3900' } });
    fireEvent.change(screen.getByLabelText(/^From/), { target: { value: '2031-03-01' } });
    fireEvent.click(screen.getByRole('button', { name: 'Plan the change' }));
    expect(await screen.findByText('Say why the pay changes.')).toBeTruthy();
    expect(call).not.toHaveBeenCalled();
    fireEvent.change(screen.getByLabelText(/^Reason/), { target: { value: 'review' } });
    fireEvent.click(screen.getByRole('button', { name: 'Plan the change' }));
    await waitFor(() =>
      expect(call).toHaveBeenCalledWith('changeEmployeePay', {
        employee_id: 'e1',
        effective_from: '2031-03-01',
        salary_type: 'monthly',
        salary: 3900,
        reason: 'review',
      }),
    );
  });

  it('offers no pay change without the right to pay, and says when pay is hidden', () => {
    state.can = new Set(['employees:edit']);
    state.answer = { ...history, pay_hidden: true, changes: [] };
    show();
    expect(screen.queryByRole('button', { name: 'Change pay' })).toBeNull();
    expect(screen.getByRole('button', { name: 'Change job' })).toBeTruthy();
    expect(screen.getByText(/people who may see pay/)).toBeTruthy();
  });

  it('leaves your own pay to somebody else', () => {
    state.answer = { ...history, own_pay: true };
    show();
    expect(screen.queryByRole('button', { name: 'Change pay' })).toBeNull();
    expect(screen.queryByRole('button', { name: /Cancel the pay change/ })).toBeNull();
    expect(screen.getByRole('button', { name: 'Change job' })).toBeTruthy();
    expect(screen.getByText(/Somebody else changes your own pay/)).toBeTruthy();
  });

  it('says so when the history cannot be read', () => {
    state.answer = undefined;
    state.error = 'Server down';
    show();
    expect(screen.getByText('Could not load the pay and job history.')).toBeTruthy();
  });
});

describe('somebody working their notice', () => {
  it('can have their access closed at once', async () => {
    const changed = vi.fn();
    render(
      <MemoryRouter>
        <ProfileBanner
          record={{
            ...record,
            employment_status: 'active',
            leaving_status: 'resigned',
            termination_date: '2030-01-31',
          }}
          name="Mona"
          today="2030-01-10"
          canCloseAccess
          canSettle
          onChanged={changed}
        />
      </MemoryRouter>,
    );
    expect(screen.getByText('Resigned, working notice')).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Final settlement' }).getAttribute('href')).toContain(
      'employee=e1',
    );
    fireEvent.click(screen.getByRole('button', { name: 'Close access now' }));
    const buttons = await screen.findAllByRole('button', { name: 'Close access now' });
    fireEvent.click(buttons[buttons.length - 1] as HTMLElement);
    await waitFor(() =>
      expect(call).toHaveBeenCalledWith('closeEmployeeAccess', { employee_id: 'e1' }),
    );
    await waitFor(() => expect(changed).toHaveBeenCalled());
  });
});
