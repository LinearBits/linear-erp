// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ErpApiError } from '@erp-platform/api/http';

const mocks = vi.hoisted(() => {
  const call: { next: (...args: unknown[]) => Promise<unknown> } = { next: async () => ({}) };
  return { call };
});

vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: (...args: unknown[]) => mocks.call.next(...args),
}));
vi.mock('@erp/components/RefPicker', () => ({
  RefPicker: ({
    label,
    value,
    onChange,
  }: {
    readonly label: string;
    readonly value: string;
    readonly onChange: (id: string) => void;
  }) => <input aria-label={label} value={value} onChange={(e) => onChange(e.target.value)} />,
}));

import { pollDelayMs } from '../lib/pettyApproval';
import { PettyCashApproval } from './PettyCashApproval';

const need = { sessionId: 's1', amount: 12, message: 'Needs a manager', refused: false };

function renderPanel(onApproved: (token: string) => void) {
  return render(
    <PettyCashApproval
      need={need}
      registerId="r1"
      reason=" Taxi "
      money={(value) => `$${value.toFixed(2)}`}
      onApproved={onApproved}
    />,
  );
}

let polls = 0;

/** Runs up to the next poll and lets its answer reach the screen. */
async function nextPoll() {
  await act(async () => {
    await vi.advanceTimersByTimeAsync(pollDelayMs(polls++) + 10);
  });
}

beforeEach(() => {
  polls = 0;
  vi.useFakeTimers();
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  mocks.call.next = async () => ({});
});

describe('PettyCashApproval', () => {
  it('sends the request bound to the session and amount, waits, and hands over the token', async () => {
    const sent: unknown[][] = [];
    let claims = 0;
    mocks.call.next = async (...args) => {
      sent.push(args);
      if (args[0] === 'requestPosRemoteApproval') return { id: 'req1' };
      claims += 1;
      return claims === 1
        ? { status: 'pending' }
        : { status: 'approved', approval_token: 'tok', approved_by_name: 'Sam' };
    };
    const onApproved = vi.fn();
    renderPanel(onApproved);
    expect(screen.getByText(/\$12\.00/)).toBeTruthy();
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Ask a manager' }));
    });
    expect(sent[0]).toEqual([
      'requestPosRemoteApproval',
      {
        approval_action: 'petty_cash',
        approval_resource_id: 's1',
        approval_amount: 12,
        metadata: { register_id: 'r1', reason: 'Taxi' },
      },
    ]);
    expect(screen.getByText(/Waiting for a manager/)).toBeTruthy();
    await nextPoll();
    expect(onApproved).not.toHaveBeenCalled();
    await nextPoll();
    expect(onApproved).toHaveBeenCalledWith('tok');
    expect(sent.slice(1)).toEqual([
      ['claimPosRemoteApproval', { id: 'req1' }],
      ['claimPosRemoteApproval', { id: 'req1' }],
    ]);
  });

  it('says when the manager turned it down and offers to ask again', async () => {
    mocks.call.next = async (name) =>
      name === 'requestPosRemoteApproval'
        ? { id: 'req1' }
        : { status: 'rejected', approved_by_name: 'Sam' };
    const onApproved = vi.fn();
    renderPanel(onApproved);
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Ask a manager' }));
    });
    await nextPoll();
    expect(screen.getByText('Sam turned it down.')).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Ask again' })).toBeTruthy();
    expect(onApproved).not.toHaveBeenCalled();
  });

  it('withdraws a request still open when the cashier withdraws it or the panel goes', async () => {
    const sent: unknown[][] = [];
    let requests = 0;
    mocks.call.next = async (...args) => {
      sent.push(args);
      if (args[0] !== 'requestPosRemoteApproval') return { status: 'pending' };
      requests += 1;
      return { id: `req${requests}` };
    };
    const view = renderPanel(vi.fn());
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Ask a manager' }));
    });
    fireEvent.click(screen.getByRole('button', { name: 'Withdraw' }));
    expect(sent.at(-1)).toEqual(['claimPosRemoteApproval', { id: 'req1', cancel: true }]);
    expect(screen.getByText('Request withdrawn.')).toBeTruthy();
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Ask again' }));
    });
    view.unmount();
    expect(sent.at(-1)).toEqual(['claimPosRemoteApproval', { id: 'req2', cancel: true }]);
  });

  it('withdraws a request that was recorded after the panel went', async () => {
    const sent: unknown[][] = [];
    let record: (res: unknown) => void = () => undefined;
    mocks.call.next = async (...args) => {
      sent.push(args);
      if (args[0] === 'requestPosRemoteApproval')
        return new Promise((resolve) => (record = resolve));
      return { status: 'cancelled' };
    };
    const view = renderPanel(vi.fn());
    fireEvent.click(screen.getByRole('button', { name: 'Ask a manager' }));
    view.unmount();
    expect(sent).toHaveLength(1);
    await act(async () => {
      record({ id: 'req1' });
      await vi.advanceTimersByTimeAsync(0);
    });
    expect(sent.slice(1)).toEqual([['claimPosRemoteApproval', { id: 'req1', cancel: true }]]);
  });

  it('stops collecting once the claim is refused for good, and offers to ask again', async () => {
    const sent: unknown[][] = [];
    mocks.call.next = async (...args) => {
      sent.push(args);
      if (args[0] === 'requestPosRemoteApproval') return { id: 'req1' };
      throw new ErpApiError('this approval was already collected', 409);
    };
    const view = renderPanel(vi.fn());
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Ask a manager' }));
    });
    await nextPoll();
    expect(screen.getByText('this approval was already collected')).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Ask again' })).toBeTruthy();
    expect(screen.queryByText(/Waiting for a manager/)).toBeNull();
    await nextPoll();
    await nextPoll();
    view.unmount();
    expect(sent.map(([name]) => name)).toEqual([
      'requestPosRemoteApproval',
      'claimPosRemoteApproval',
    ]);
  });

  it('keeps collecting through a lost connection and a rate limit', async () => {
    let claims = 0;
    mocks.call.next = async (name) => {
      if (name === 'requestPosRemoteApproval') return { id: 'req1' };
      claims += 1;
      if (claims === 1) throw new TypeError('Failed to fetch');
      if (claims === 2) throw new ErpApiError('Too many requests', 429);
      return { status: 'approved', approval_token: 'tok' };
    };
    const onApproved = vi.fn();
    renderPanel(onApproved);
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Ask a manager' }));
    });
    await nextPoll();
    expect(screen.getByText('Failed to fetch')).toBeTruthy();
    expect(screen.getByText(/Waiting for a manager/)).toBeTruthy();
    await nextPoll();
    await nextPoll();
    expect(onApproved).toHaveBeenCalledWith('tok');
  });

  it('hands a PIN approval over only while the panel is on screen', async () => {
    let answer: (res: unknown) => void = () => undefined;
    mocks.call.next = async () => new Promise((resolve) => (answer = resolve));
    const submitPin = () => {
      fireEvent.click(screen.getByText('Manager PIN'));
      fireEvent.change(screen.getByLabelText('Manager'), { target: { value: 'emp1' } });
      fireEvent.change(screen.getByLabelText('Their PIN'), { target: { value: '4321' } });
      fireEvent.click(screen.getByRole('button', { name: 'Approve' }));
    };
    const land = () =>
      act(async () => {
        answer({ success: true, data: { approval_token: 'tok' } });
        await vi.advanceTimersByTimeAsync(0);
      });

    const gone = vi.fn();
    const view = renderPanel(gone);
    submitPin();
    view.unmount();
    await land();
    expect(gone).not.toHaveBeenCalled();

    const shown = vi.fn();
    renderPanel(shown);
    submitPin();
    await land();
    expect(shown).toHaveBeenCalledWith('tok');
  });
});
