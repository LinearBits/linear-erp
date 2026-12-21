// @vitest-environment happy-dom
import { renderHook } from '@testing-library/react';
import type { ReactNode } from 'react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { TerminalPerson, tillHold, useTillHold } from './tillHold';

const state = vi.hoisted(() => ({ grants: [] as string[], keys: [] as (string | null)[] }));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string) => state.grants.includes(permission),
}));
vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: (key: string | null) => {
    state.keys.push(key);
    return { data: key ? [{ id: 'emp-samir', user_id: 'u-samir', is_you: true }] : undefined };
  },
}));
vi.mock('./posRegisterApi', () => ({ fetchPosUsers: vi.fn() }));
vi.mock('./terminalAuth', () => ({ fetchTerminalCashiers: vi.fn() }));

const karims = { id: 's1', cashier_id: 'emp-karim' };

describe('tillHold', () => {
  it.each([
    ['their own cashier', 'emp-karim', false, false, 'run'],
    ['another cashier', 'emp-sara', false, false, 'look'],
    ['a supervisor', 'emp-samir', false, true, 'close'],
    ['a manager', 'emp-mona', true, true, 'run'],
    ['somebody not known yet', undefined, false, true, 'run'],
  ] as const)('%s may %s', (_, employeeId, manages, approves, want) => {
    expect(tillHold(karims, { employeeId, manages, approves })).toBe(want);
  });
});

describe('useTillHold', () => {
  beforeEach(() => {
    state.grants = ['pos:approve'];
    state.keys = [];
  });
  const at = (employeeId: string) =>
    function Terminal({ children }: { children: ReactNode }) {
      return <TerminalPerson value={employeeId}>{children}</TerminalPerson>;
    };

  it('goes by the PIN sign-in on a paired terminal, not by the staff list', () => {
    const { result } = renderHook(useTillHold, { wrapper: at('emp-karim') });
    expect(result.current(karims)).toBe('run');
    expect(state.keys).toEqual([null]);
  });

  it('finds the signed-in person in the staff list elsewhere', () => {
    const { result } = renderHook(useTillHold);
    expect(result.current(karims)).toBe('close');
    expect(result.current({ id: 's2', cashier_id: 'emp-samir' })).toBe('run');
  });

  it('reads no staff list for somebody who manages every till', () => {
    state.grants = ['pos:approve', 'pos:manage'];
    const { result } = renderHook(useTillHold);
    expect(result.current(karims)).toBe('run');
    expect(state.keys).toEqual([null]);
  });
});
