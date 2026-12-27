// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';

const callErpFunction = vi.fn<(...args: unknown[]) => Promise<unknown>>();
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: (...args: unknown[]) => callErpFunction(...args),
}));
vi.mock('@erp/hooks/useErpSession', () => ({ useErpCompanyId: () => 'co-1' }));
vi.mock('@erp/components/RefPicker', () => ({
  RefPicker: ({ name }: { readonly name: string }) => <input name={name} />,
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ children }: { children: ReactNode }) => <main>{children}</main>,
}));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: vi.fn() }),
}));

import CorrectHoursPage from './CorrectHoursPage';

afterEach(() => {
  cleanup();
  invalidateErpResources('entity:PayrollPayItem:');
  callErpFunction.mockReset();
});

const show = (search: string) =>
  render(
    <MemoryRouter initialEntries={[`/${search}`]}>
      <CorrectHoursPage />
    </MemoryRouter>,
  );
const OPENED = '?timesheet=t1&day=2026-06-08&hours=10';
const PAID = {
  employee_name: 'Hana',
  timesheet_hours: 7,
  corrected_hours: 0,
  hours: 7,
  hourly_rate: 10,
  currency: 'USD',
};

describe('CorrectHoursPage', () => {
  it('asks for the day first and reads nothing until it has one', () => {
    show('');
    expect(screen.getByLabelText(/^Day/)).toBeTruthy();
    expect(callErpFunction).not.toHaveBeenCalled();
  });

  it('saves the correction with the hours the clock has, and says what happens next', async () => {
    callErpFunction.mockImplementation((name) =>
      Promise.resolve(name === 'getPaidHours' ? PAID : { kind: 'earning', amount: 30 }),
    );
    show(OPENED);
    const hours = await screen.findByLabelText(/^Hours really worked/);
    expect((hours as HTMLInputElement).value).toBe('10');
    expect(screen.getByText(/Paid as 7 h/)).toBeTruthy();
    fireEvent.change(screen.getByLabelText(/^Why/), { target: { value: 'forgot to clock out' } });
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Save correction' }));
    });
    const saved = callErpFunction.mock.calls.filter(([name]) => name === 'correctPaidHours');
    expect(saved).toEqual([
      [
        'correctPaidHours',
        {
          timesheet_id: 't1',
          work_date: '2026-06-08',
          hours: 10,
          reason: 'forgot to clock out',
        },
      ],
    ]);
    expect(screen.getByText(/A draft pay item adds \$30\.00/)).toBeTruthy();
  });

  it('asks before the tab closes over an unsaved correction', async () => {
    callErpFunction.mockResolvedValue(PAID);
    show(OPENED);
    await screen.findByLabelText(/^Hours really worked/);
    const leaving = () => {
      const event = new Event('beforeunload', { cancelable: true });
      window.dispatchEvent(event);
      return event.defaultPrevented;
    };
    expect(leaving()).toBe(false);
    fireEvent.change(screen.getByLabelText(/^Why/), { target: { value: 'forgot' } });
    expect(leaving()).toBe(true);
  });

  it('asks before another day replaces an unsaved correction, and not once it is saved', async () => {
    callErpFunction.mockImplementation((name) =>
      Promise.resolve(name === 'getPaidHours' ? PAID : { kind: 'earning', amount: 30 }),
    );
    show(OPENED);
    await screen.findByLabelText(/^Hours really worked/);
    const day = () => screen.getByLabelText<HTMLInputElement>(/^Day/);
    const why = () => screen.getByLabelText<HTMLInputElement>(/^Why/);
    fireEvent.change(why(), { target: { value: 'forgot' } });
    fireEvent.change(day(), { target: { value: '2026-06-09' } });
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(day().value).toBe('2026-06-08');
    expect(why().value).toBe('forgot');
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Save correction' }));
    });
    await act(async () => {
      fireEvent.change(day(), { target: { value: '2026-06-09' } });
    });
    expect(screen.queryByRole('alertdialog')).toBeNull();
    expect(day().value).toBe('2026-06-09');
  });

  it('does not save without a reason or with hours no day has', async () => {
    callErpFunction.mockResolvedValue(PAID);
    show(OPENED);
    const hours = await screen.findByLabelText(/^Hours really worked/);
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Save correction' }));
    });
    expect(screen.getByRole('alert').textContent).toContain('why they change');
    fireEvent.change(hours, { target: { value: '30' } });
    expect(screen.getByText('Between 0 and 24 hours.')).toBeTruthy();
    expect(callErpFunction.mock.calls.every(([name]) => name === 'getPaidHours')).toBe(true);
  });

  it('says why a day cannot be corrected', async () => {
    callErpFunction.mockRejectedValue(new Error('reopen it and correct the hours there'));
    show('?timesheet=t2&day=2026-06-09');
    expect(await screen.findByText(/reopen it and correct the hours there/)).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Save correction' })).toBeNull();
  });
});
