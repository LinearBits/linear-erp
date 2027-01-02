// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { ApprovalNeed } from '../lib/approval';
import { ManagerApproval } from './ManagerApproval';

const call = vi.fn();
vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  callErpFunction: (...args: unknown[]) => call(...args) as Promise<unknown>,
  listEntities: vi.fn(),
  fetchEntitiesById: vi.fn(),
}));
vi.mock('../lib/tillStaff', () => ({
  fetchTillApprovers: () =>
    Promise.resolve([{ employeeId: 'emp-mona', name: 'Mona', role: 'Manager' }]),
}));

const need: ApprovalNeed = {
  action: 'apply_discount',
  resourceId: 'sess-1',
  amount: 12.5,
  discountPct: 25,
  message: 'a 25% discount is over your 10% limit; it needs approval',
  rule: null,
  refused: false,
  tokenField: 'discount_approval_token',
  title: 'A discount needs a manager',
};
const session = { id: 'sess-1', register_id: 'reg-1', register_name: 'Front till' };
const money = (n: number) => `EGP ${n.toFixed(2)}`;

beforeEach(() => {
  vi.useFakeTimers();
  call.mockReset();
});
afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

describe('ManagerApproval', () => {
  it('asks remotely, waits, and hands the collected token back once', async () => {
    const onApproved = vi.fn();
    call.mockImplementation(async (name: string) => {
      if (name === 'requestPosRemoteApproval') return { id: 'apr-1', status: 'pending' };
      if (name === 'claimPosRemoteApproval') {
        const polls = call.mock.calls.filter(([n]) => n === 'claimPosRemoteApproval').length;
        return polls < 2
          ? { status: 'pending' }
          : { status: 'approved', approval_token: 'tok-1', approved_by_name: 'Mona' };
      }
      throw new Error(`unexpected ${name}`);
    });
    render(
      <ManagerApproval
        need={need}
        session={session}
        reason="Regular customer"
        money={money}
        onApproved={onApproved}
      />,
    );
    expect(screen.getByText('EGP 12.50')).toBeTruthy();

    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Ask a manager' }));
      await Promise.resolve();
    });
    expect(call).toHaveBeenCalledWith('requestPosRemoteApproval', {
      approval_action: 'apply_discount',
      approval_resource_id: 'sess-1',
      approval_amount: 12.5,
      approval_discount_pct: 25,
      metadata: { register_id: 'reg-1', register_name: 'Front till', reason: 'Regular customer' },
    });
    expect(screen.getByText(/Waiting for a manager/)).toBeTruthy();

    await act(async () => {
      await vi.advanceTimersByTimeAsync(1500);
    });
    expect(onApproved).not.toHaveBeenCalled();
    await act(async () => {
      await vi.advanceTimersByTimeAsync(2000);
    });
    expect(onApproved).toHaveBeenCalledTimes(1);
    expect(onApproved).toHaveBeenCalledWith('tok-1');
  });

  it('says what the company’s rule wants and passes on which rule it was', async () => {
    call.mockResolvedValue({ id: 'apr-9', status: 'pending' });
    const rule = { key: 'pos.overring.policy', title: 'Discounts by hand' };
    const asks = { ...need, message: 'Discounts on lamps go through Mona', rule };
    render(
      <MemoryRouter>
        <ManagerApproval need={asks} session={session} money={money} onApproved={vi.fn()} />
      </MemoryRouter>,
    );
    expect(screen.getByText('Discounts on lamps go through Mona')).toBeTruthy();
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Ask a manager' }));
      await Promise.resolve();
    });
    expect(call.mock.calls[0]?.[1]).toMatchObject({ metadata: { rule: 'pos.overring.policy' } });
  });

  it('keeps focus on the ask while it sends', async () => {
    let fail: (error: Error) => void = () => undefined;
    call.mockImplementation(
      () =>
        new Promise((_resolve, reject) => {
          fail = reject;
        }),
    );
    render(<ManagerApproval need={need} session={session} money={money} onApproved={vi.fn()} />);
    const ask = screen.getByRole('button', { name: 'Ask a manager' });
    ask.focus();
    await act(async () => {
      fireEvent.click(ask);
      await Promise.resolve();
    });
    expect(ask.textContent).toMatch(/Sending/);
    expect(document.activeElement).toBe(ask);
    expect(ask.hasAttribute('disabled')).toBe(false);
    expect(ask.getAttribute('aria-disabled')).toBe('true');
    fireEvent.click(ask);
    expect(call).toHaveBeenCalledTimes(1);
    await act(async () => {
      fail(new Error('Offline'));
      await Promise.resolve();
    });
    expect(screen.getByRole('button', { name: 'Ask a manager' })).toBe(ask);
  });

  it('withdraws a request still waiting when the till moves on', async () => {
    call.mockResolvedValue({ id: 'apr-2', status: 'pending' });
    const view = render(
      <ManagerApproval need={need} session={session} money={money} onApproved={vi.fn()} />,
    );
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Ask a manager' }));
      await Promise.resolve();
    });
    view.unmount();
    expect(call).toHaveBeenLastCalledWith(
      'claimPosRemoteApproval',
      { id: 'apr-2', cancel: true },
      undefined,
      { keepalive: true },
    );
  });

  it('withdraws the request when the till’s page closes', async () => {
    call.mockResolvedValue({ id: 'apr-5', status: 'pending' });
    render(<ManagerApproval need={need} session={session} money={money} onApproved={vi.fn()} />);
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Ask a manager' }));
      await Promise.resolve();
    });
    window.dispatchEvent(new Event('pagehide'));
    expect(call).toHaveBeenLastCalledWith(
      'claimPosRemoteApproval',
      { id: 'apr-5', cancel: true },
      undefined,
      { keepalive: true },
    );
    const calls = call.mock.calls.length;
    cleanup();
    expect(call).toHaveBeenCalledTimes(calls);
  });

  it('says so when the manager turns it down', async () => {
    call.mockImplementation(async (name: string) =>
      name === 'requestPosRemoteApproval'
        ? { id: 'apr-3', status: 'pending' }
        : { status: 'rejected', approved_by_name: 'Mona', decision_reason: 'Ten percent at most' },
    );
    render(<ManagerApproval need={need} session={session} money={money} onApproved={vi.fn()} />);
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Ask a manager' }));
      await Promise.resolve();
    });
    await act(async () => {
      await vi.advanceTimersByTimeAsync(1500);
    });
    expect(screen.getByRole('button', { name: 'Ask again' })).toBeTruthy();
    expect(screen.getByText('Mona turned it down: “Ten percent at most”')).toBeTruthy();
    // Answered: nothing is left to withdraw when the till moves on.
    const calls = call.mock.calls.length;
    cleanup();
    expect(call).toHaveBeenCalledTimes(calls);
  });

  it('takes a PIN while a request is still out, and withdraws the request', async () => {
    const onApproved = vi.fn();
    call.mockImplementation(async (name: string) => {
      if (name === 'requestPosRemoteApproval') return { id: 'apr-1', status: 'pending' };
      if (name === 'verifyEmployeePIN') return { approval_token: 'tok-pin' };
      return { status: 'pending' };
    });
    const { unmount } = render(
      <ManagerApproval need={need} session={session} money={money} onApproved={onApproved} />,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Ask remotely' }));
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Ask a manager' }));
      await vi.advanceTimersByTimeAsync(0);
    });
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Manager PIN' }));
      await vi.advanceTimersByTimeAsync(0);
    });
    expect(screen.getByText(/request you sent still waits/)).toBeTruthy();
    fireEvent.click(screen.getByRole('radio', { name: /Mona/ }));
    fireEvent.change(screen.getByLabelText('Their PIN'), { target: { value: '4321' } });
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Approve' }));
      await vi.advanceTimersByTimeAsync(0);
    });
    expect(onApproved).toHaveBeenCalledExactlyOnceWith('tok-pin');
    unmount();
    expect(call).toHaveBeenLastCalledWith(
      'claimPosRemoteApproval',
      { id: 'apr-1', cancel: true },
      undefined,
      { keepalive: true },
    );
  });

  it('approves with a PIN without submitting the form the panel sits in', async () => {
    const onApproved = vi.fn();
    const outer = vi.fn((event: { preventDefault: () => void }) => event.preventDefault());
    call.mockResolvedValue({ success: true, data: { verified: true, approval_token: 'tok-7' } });
    render(
      <form onSubmit={outer}>
        <ManagerApproval need={need} session={session} money={money} onApproved={onApproved} />
      </form>,
    );
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Manager PIN' }));
      await vi.advanceTimersByTimeAsync(0);
    });
    expect(screen.getByRole('radio', { name: /Mona/ }).getAttribute('aria-checked')).toBe('true');
    expect(screen.queryByText('Email and password')).toBeNull();
    fireEvent.change(screen.getByLabelText('Their PIN'), { target: { value: '4321' } });
    const approve = screen.getByRole('button', { name: 'Approve' });
    await act(async () => {
      fireEvent.submit(approve.closest('form') as HTMLFormElement);
      await Promise.resolve();
    });
    expect(call).toHaveBeenCalledWith('verifyEmployeePIN', {
      employee_id: 'emp-mona',
      pin: '4321',
      approver_role_filter: 'approver',
      register_id: 'reg-1',
      approval_action: 'apply_discount',
      approval_resource_id: 'sess-1',
      approval_amount: 12.5,
      approval_discount_pct: 25,
    });
    expect(onApproved).toHaveBeenCalledWith('tok-7');
    expect(outer).not.toHaveBeenCalled();
    // A refused approval asks again the same way, without choosing it again.
    cleanup();
    render(<ManagerApproval need={need} session={session} money={money} onApproved={onApproved} />);
    expect(screen.getByLabelText('Their PIN')).toBeTruthy();
  });
});
