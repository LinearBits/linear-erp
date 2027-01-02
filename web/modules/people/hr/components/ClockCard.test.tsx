// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';

const callErpFunction = vi.fn<(...args: unknown[]) => Promise<unknown>>();
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: (...args: unknown[]) => callErpFunction(...args),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => () => true,
}));

import { ClockCard } from './ClockCard';

afterEach(() => {
  cleanup();
  invalidateErpResources('hr:my-clock');
  callErpFunction.mockReset();
});

function card() {
  return render(
    <MemoryRouter>
      <ClockCard />
    </MemoryRouter>,
  );
}

describe('ClockCard', () => {
  it('shows a failed read as the section card, without taking focus', async () => {
    callErpFunction.mockRejectedValue(new Error('Server down'));
    card();
    const alert = await screen.findByRole('alert');
    expect(alert.textContent).toContain('Could not load your time clock.');
    expect(alert.textContent).toContain('Server down');
    expect(screen.getByRole('button', { name: 'Try again' })).toBeTruthy();
    expect(alert.contains(document.activeElement)).toBe(false);
  });

  it('records a clock-out and lets the employee clock in again after a break', async () => {
    let out = false;
    callErpFunction.mockImplementation((name, data) => {
      if (name === 'clockAttendance') {
        out = (data as { action: string }).action === 'out';
        return Promise.resolve({});
      }
      return Promise.resolve({
        clocked_in: !out,
        attendance: {
          work_date: '2026-12-02',
          clock_in: '2026-12-02T08:00:00Z',
          clock_out: out ? '2026-12-02T16:00:00Z' : null,
          status: 'present',
        },
      });
    });
    card();
    const button = await screen.findByRole('button', { name: 'Clock out' });
    button.focus();
    await act(async () => {
      fireEvent.click(button);
    });
    await screen.findByText('Clocked out');
    const clockIn = screen.getByRole('button', { name: 'Clock in' });
    expect(clockIn.hasAttribute('disabled')).toBe(false);
    expect(document.activeElement).toBe(clockIn);
    await act(async () => {
      fireEvent.click(clockIn);
    });
    expect(await screen.findByRole('button', { name: 'Clock out' })).toBeTruthy();
  });

  it('explains an unlinked account instead of offering a retry', async () => {
    callErpFunction.mockRejectedValue(new Error('Your account is not linked to an employee.'));
    card();
    expect(await screen.findByText('No employee record')).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Open employees' })).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Try again' })).toBeNull();
    expect(screen.queryByRole('alert')).toBeNull();
  });

  it('says when the day is not on the timesheet that was already sent', async () => {
    callErpFunction.mockResolvedValue({
      clocked_in: false,
      attendance: {
        work_date: '2026-12-02',
        clock_in: '2026-12-02T08:00:00Z',
        clock_out: '2026-12-02T16:00:00Z',
        status: 'present',
        timesheet_locked_id: 't1',
      },
    });
    card();
    expect(await screen.findByText(/Not on your timesheet/)).toBeTruthy();
  });
});
