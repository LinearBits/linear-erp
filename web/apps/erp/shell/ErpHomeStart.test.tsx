/**
 * @vitest-environment happy-dom
 */
import { cleanup, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ErpHomeStart } from './ErpHomeStart';
import { decidableLeave, openTillRequests } from './waitingApprovals';

const state = vi.hoisted(() => ({
  grants: [] as string[],
  ready: true,
  counts: {} as Record<string, number>,
  keys: [] as string[],
}));
const can = (permission: string | undefined) => !permission || state.grants.includes(permission);

vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => can,
  useErpBootstrap: () => ({ data: undefined }),
  useErpSession: () => ({ status: state.ready ? 'ready' : 'none' }),
}));
vi.mock('@erp/hooks/useErpViewerAccess', () => ({
  useErpViewerAccess: () => ({ canViewModule: () => true, canViewPage: () => true }),
}));
vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: (key: string | null) => {
    if (key) state.keys.push(key);
    return { data: key ? state.counts[key] : undefined, reload: vi.fn() };
  },
}));

const TILL = 'entity:ApprovalWorkflow:waiting-at-till';
const LEAVE = 'entity:LeaveRequest:waiting-for-me';

function tiles(): string[] {
  render(
    <MemoryRouter>
      <ErpHomeStart />
    </MemoryRouter>,
  );
  return screen.queryAllByRole('link').map((link) => link.getAttribute('href') ?? '');
}

beforeEach(() => {
  Object.assign(state, { grants: [], ready: true, counts: {}, keys: [] });
});
afterEach(cleanup);

describe('ErpHomeStart', () => {
  it.each([
    ['somebody with no till', [], ['/erp/hr/me']],
    ['a cashier', ['sale:create', 'cashier_sessions:view'], ['/erp/pos/sell', '/erp/hr/me']],
    [
      'a supervisor',
      ['sale:create', 'cashier_sessions:view', 'pos:approve'],
      ['/erp/pos/sell', '/erp/pos/tills', '/erp/hr/me'],
    ],
    [
      'a company admin',
      [
        'sale:create',
        'cashier_sessions:view',
        'pos:approve',
        'user:create',
        'users:view',
        'companies:view',
      ],
      [
        '/erp/pos/sell',
        '/erp/pos/tills',
        '/erp/access/people',
        '/erp/access/directory',
        '/erp/hr/me',
      ],
    ],
    ['an inventory manager', ['inventory:adjust', 'product:view'], ['/erp/catalog', '/erp/hr/me']],
  ])('starts %s where they work', (_, grants, want) => {
    state.grants = grants;
    expect(tiles()).toEqual(want);
  });

  it('puts what waits for a decision first', () => {
    state.grants = ['sale:create', 'pos:approve', 'leave_requests:approve'];
    state.counts = { [TILL]: 1, [LEAVE]: 3 };
    expect(tiles().slice(0, 3)).toEqual([
      '/erp/pos/approvals',
      '/erp/hr/approvals',
      '/erp/pos/sell',
    ]);
    expect(screen.getByText('1 till request')).toBeTruthy();
    expect(screen.getByText('3 leave requests')).toBeTruthy();
  });

  it('reads no requests for somebody who decides none, or outside a workspace', () => {
    state.grants = ['sale:create'];
    tiles();
    expect(state.keys).toEqual([]);
    cleanup();
    state.grants = ['pos:approve', 'leave_requests:approve'];
    state.ready = false;
    expect(tiles()).toEqual([]);
    expect(state.keys).toEqual([]);
  });
});

describe('what counts as waiting', () => {
  it('drops till requests that ran out', () => {
    const now = Date.parse('2026-12-21T10:00:00Z');
    const at = (iso: string) => ({ created_at: iso });
    expect(
      openTillRequests([at('2026-12-21T09:55:00Z'), at('2026-12-21T09:49:59Z'), {}], now),
    ).toBe(2);
  });

  it('counts only the leave this person decides', () => {
    expect(
      decidableLeave([
        { decision: 'direct' },
        { decision: 'workflow' },
        { decision: 'none' },
        null,
      ]),
    ).toBe(2);
    expect(decidableLeave(null)).toBe(0);
  });
});
