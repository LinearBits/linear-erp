import { beforeEach, describe, expect, it, vi } from 'vitest';
import {
  fetchTillApprovers,
  grantableTillRoles,
  tillRoleName,
  tillStaffMember,
  tillTier,
  whyNotManaged,
} from './tillStaff';

const token = vi.fn<() => string | null>();
const posUsers = vi.fn();
const bundle = vi.fn();
vi.mock('@erp-platform/api/session', () => ({ currentTerminalBearerToken: () => token() }));
vi.mock('./posRegisterApi', () => ({ fetchPosUsers: () => posUsers() as unknown }));
vi.mock('./terminalAuth', () => ({ fetchTerminalCashiers: () => bundle() as unknown }));

beforeEach(() => {
  token.mockReturnValue(null);
  posUsers.mockReset();
  bundle.mockReset();
});

describe('till roles', () => {
  it.each([
    ['pos_admin', 'admin', 'Admin'],
    ['company_admin', 'admin', 'Admin'],
    ['manager', 'supervisor', 'Manager'],
    ['supervisor', 'supervisor', 'Supervisor'],
    ['cashier', 'cashier', 'Cashier'],
    ['inventory_clerk', 'cashier', 'Stock clerk'],
    ['shift_lead', 'cashier', 'Cashier'],
    [undefined, 'cashier', 'Cashier'],
  ])('%s is tier %s, read as %s', (role, tier, name) => {
    expect(tillTier(role)).toBe(tier);
    expect(tillRoleName(role)).toBe(name);
  });
});

describe('who may manage whom at the till', () => {
  it.each([
    ['tenant_admin', ['cashier', 'supervisor', 'manager', 'pos_admin']],
    ['company_admin', ['cashier', 'supervisor', 'manager']],
    ['manager', ['cashier', 'supervisor']],
    ['supervisor', ['cashier']],
    ['cashier', []],
    [undefined, []],
  ])('%s gives only the roles below their own', (caller, roles) => {
    expect(grantableTillRoles(caller).map((r) => r.value)).toEqual(roles);
  });

  const member = (pos_role: string, extra = {}) =>
    tillStaffMember({ id: 'e1', user_id: 'u1', full_name: 'Sara', pos_role, ...extra });

  it.each([
    ['manager', 'cashier', true],
    ['manager', 'supervisor', true],
    ['manager', 'manager', false],
    ['supervisor', 'supervisor', false],
    ['supervisor', 'manager', false],
    ['company_admin', 'pos_admin', true],
    ['tenant_admin', 'tenant_admin', false],
    ['manager', 'shift_lead', true],
  ])('%s and a %s: %s', (caller, role, may) => {
    expect(whyNotManaged(caller, member(role)) === null).toBe(may);
  });

  it('leaves somebody their own access to Me, whatever their role', () => {
    expect(whyNotManaged('tenant_admin', member('cashier', { is_you: true }))).toMatch(/Me page/);
  });

  it('reads a lockout only while it lasts', () => {
    const now = Date.parse('2026-12-21T10:00:00Z');
    const until = (at: string) =>
      tillStaffMember({ id: 'e1', pos_role: 'cashier', pin_locked_until: at }, now).lockedUntil;
    expect(until('2026-12-21T10:05:00Z')).toBe('2026-12-21T10:05:00Z');
    expect(until('2026-12-21T09:55:00Z')).toBeNull();
  });
});

describe('fetchTillApprovers', () => {
  it('offers, on a signed-in till, the supervisors and above who set a PIN', async () => {
    posUsers.mockResolvedValue([
      { id: 'e1', user_id: 'u1', full_name: 'Mona', pos_role: 'manager', has_pin: true },
      { id: 'e2', user_id: 'u2', full_name: 'Samir', pos_role: 'supervisor', has_pin: false },
      { id: 'e3', user_id: 'u3', full_name: 'Karim', pos_role: 'cashier', has_pin: true },
      { id: 'e4', user_id: '', full_name: 'No account', pos_role: 'manager', has_pin: true },
    ]);
    expect(await fetchTillApprovers()).toEqual([
      { employeeId: 'e1', name: 'Mona', role: 'Manager' },
    ]);
    expect(bundle).not.toHaveBeenCalled();
  });

  it('offers, on a paired terminal, the staff its own register lists', async () => {
    token.mockReturnValue('cashier-token');
    bundle.mockResolvedValue([
      { userId: 'u1', employeeId: 'e1', fullName: 'Omar', roleTier: 'pos_admin', badgeIds: [] },
      { userId: 'u3', employeeId: 'e3', fullName: 'Karim', roleTier: 'cashier', badgeIds: [] },
    ]);
    expect(await fetchTillApprovers()).toEqual([{ employeeId: 'e1', name: 'Omar', role: 'Admin' }]);
    expect(posUsers).not.toHaveBeenCalled();
  });
});
