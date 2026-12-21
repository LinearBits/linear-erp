// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { ApprovalNeed } from '../lib/approval';
import { ManagerApproval } from './ManagerApproval';

const call = vi.fn();
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: (...args: unknown[]) => call(...args) as Promise<unknown>,
  listEntities: vi.fn(),
  fetchEntitiesById: vi.fn(),
}));
vi.mock('@erp/hooks/useErpSession', () => ({ useErpCan: () => () => true }));

const need: ApprovalNeed = {
  action: 'apply_discount',
  resourceId: 'sess-1',
  amount: 12.5,
  message: 'a 25.00% discount is over your 10% limit; it needs approval',
  refused: false,
  tokenField: 'discount_approval_token',
  title: 'Discount over the limit',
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
    expect(call).toHaveBeenLastCalledWith('claimPosRemoteApproval', { id: 'apr-2', cancel: true });
  });

  it('says so when the manager turns it down', async () => {
    call.mockImplementation(async (name: string) =>
      name === 'requestPosRemoteApproval'
        ? { id: 'apr-3', status: 'pending' }
        : { status: 'rejected', approved_by_name: 'Mona' },
    );
    render(<ManagerApproval need={need} session={session} money={money} onApproved={vi.fn()} />);
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Ask a manager' }));
      await Promise.resolve();
    });
    await act(async () => {
      await vi.advanceTimersByTimeAsync(1500);
    });
    expect(screen.getByText('Mona turned it down.')).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Ask again' })).toBeTruthy();
  });

  it('approves with a manager’s email and password, and never keeps the password', async () => {
    const onApproved = vi.fn();
    call.mockResolvedValue({ success: true, data: { verified: true, approval_token: 'tok-9' } });
    render(<ManagerApproval need={need} session={session} money={money} onApproved={onApproved} />);
    fireEvent.click(screen.getByRole('button', { name: 'Email and password' }));
    fireEvent.change(screen.getByLabelText("Manager's email"), {
      target: { value: 'mona@nile.example' },
    });
    const password = screen.getByLabelText('Password');
    fireEvent.change(password, { target: { value: 's3cret' } });
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Approve' }));
      await Promise.resolve();
    });
    expect(call).toHaveBeenCalledWith('verifyManagerCredentials', {
      email: 'mona@nile.example',
      password: 's3cret',
      approver_role_filter: 'approver',
      approval_action: 'apply_discount',
      approval_resource_id: 'sess-1',
      approval_amount: 12.5,
    });
    expect(onApproved).toHaveBeenCalledWith('tok-9');
    expect((password as HTMLInputElement).value).toBe('');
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
    fireEvent.click(screen.getByRole('button', { name: 'Manager PIN' }));
    fireEvent.change(screen.getByLabelText('Their PIN'), { target: { value: '4321' } });
    const approve = screen.getByRole('button', { name: 'Approve' });
    await act(async () => {
      fireEvent.submit(approve.closest('form') as HTMLFormElement);
      await Promise.resolve();
    });
    expect(onApproved).toHaveBeenCalledWith('tok-7');
    expect(outer).not.toHaveBeenCalled();
  });
});
