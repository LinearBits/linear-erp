// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { TillStart, type ColleagueTill } from './TillPicker';

const state = vi.hoisted(() => ({
  tills: [] as unknown[],
  registers: [] as unknown[],
  reload: vi.fn(),
}));

vi.mock('../lib/usePos', () => {
  const read = (items: () => unknown[]) => () => ({
    data: { items: items() },
    loading: false,
    error: null,
    reload: state.reload,
  });
  return {
    useOpenTills: read(() => state.tills),
    useRegisters: read(() => state.registers),
    useAttemptKey: () => ({ keyFor: () => 'attempt-1', done: () => undefined }),
    invalidateTills: vi.fn(),
  };
});
vi.mock('./TillSheets', () => ({
  OpenTillSheet: () => <div role="dialog" aria-label="Open a till" />,
  tillLabel: (s: { register_name: string }) => s.register_name,
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => () => true,
  useErpCurrency: () => 'USD',
  useErpRole: () => 'cashier',
}));

const show = (props: { gone?: boolean; terminalRegisterId?: string; colleague?: ColleagueTill }) =>
  render(
    <MemoryRouter>
      <TillStart paired gone={props.gone ?? false} onPick={vi.fn()} {...props}>
        {null}
      </TillStart>
    </MemoryRouter>,
  );

beforeEach(() => {
  state.tills = [];
  state.registers = [{ id: 'reg-1', name: 'Front', status: 'open' }];
  state.reload.mockReset();
});
afterEach(cleanup);

describe('choosing a till on a paired terminal', () => {
  it('says a colleague’s till is open rather than none', () => {
    show({ gone: true, terminalRegisterId: 'reg-1' });
    expect(screen.getByText(/colleague’s till is still open/)).toBeTruthy();
    expect(screen.queryByText(/no longer open/)).toBeNull();
    expect(screen.queryByRole('button', { name: 'Open a till' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Check again' }));
    expect(state.reload).toHaveBeenCalledTimes(2);
  });

  it('offers to open one when the register is free, or the till is not on a terminal', () => {
    state.registers = [{ id: 'reg-1', name: 'Front', status: 'closed' }];
    show({ gone: true, terminalRegisterId: 'reg-1' });
    expect(screen.getByText(/no longer open/)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Open a till' }));
    expect(screen.getByRole('button', { name: /Open till & start selling/ })).toBeTruthy();
    cleanup();
    state.registers = [{ id: 'reg-1', name: 'Front', status: 'open' }];
    show({});
    expect(screen.getByRole('button', { name: 'Open a till' })).toBeTruthy();
  });

  it('lists the till to somebody who may see it', () => {
    state.tills = [{ id: 's1', register_name: 'Front · Karim' }];
    show({ terminalRegisterId: 'reg-1' });
    expect(screen.getByRole('button', { name: /Front · Karim/ })).toBeTruthy();
    expect(screen.queryByText(/colleague/)).toBeNull();
  });

  it('lets a supervisor count and close a colleague’s till, but not sell on it', () => {
    const onCloseTill = vi.fn();
    const session = { id: 's1', cashier_name: 'Karim' };
    const till = { session, onReport: vi.fn(), onCloseTill, onLeave: null };
    const view = show({ colleague: till });
    expect(screen.getByText(/Only Karim sells on it/)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Count and close it' }));
    expect(onCloseTill).toHaveBeenCalled();
    view.unmount();
    show({ colleague: { ...till, onCloseTill: null } });
    expect(screen.queryByRole('button', { name: 'Count and close it' })).toBeNull();
    expect(screen.getByRole('button', { name: 'Shift report' })).toBeTruthy();
  });
});
