import { afterEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({
  call: vi.fn(),
  bootstrap: vi.fn(),
}));

vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: mocks.call,
  fetchErpBootstrap: mocks.bootstrap,
}));

import type { ErpActionContext } from '@erp/kit/actionRules';
import loyaltyModule from '../module';
import { NO_POINTS_PERMISSION, redeemReward } from './rewards';

const grants = (rows: Record<string, Record<string, boolean>>) => ({ permissions: rows });

afterEach(() => {
  vi.clearAllMocks();
});

describe('redeemReward', () => {
  it('stops a reward that costs points when the viewer may not spend points', async () => {
    mocks.bootstrap.mockResolvedValue(grants({ loyaltyreward: { edit: true } }));
    await expect(redeemReward({ id: 'r1', points_cost: 200 }, { value: 'c1' })).rejects.toThrow(
      NO_POINTS_PERMISSION,
    );
    expect(mocks.call).not.toHaveBeenCalled();
  });

  it('redeems a reward that costs points when the viewer holds both permissions', async () => {
    mocks.bootstrap.mockResolvedValue(
      grants({ loyaltyreward: { edit: true }, loyalty: { edit: true } }),
    );
    mocks.call.mockResolvedValue({ id: 'r1' });
    await redeemReward({ id: 'r1', points_cost: 200 }, { value: 'c1' });
    expect(mocks.call).toHaveBeenCalledWith('redeemReward', { id: 'r1', customer_id: 'c1' });
  });

  it('redeems a free reward on the reward permission alone, without reading permissions', async () => {
    mocks.call.mockResolvedValue({ id: 'r2' });
    await redeemReward({ id: 'r2', points_cost: 0 }, {});
    expect(mocks.bootstrap).not.toHaveBeenCalled();
    expect(mocks.call).toHaveBeenCalledWith('redeemReward', { id: 'r2' });
  });

  it('leaves the decision to the server when the workspace sends no permissions', async () => {
    mocks.bootstrap.mockResolvedValue({ permissions: null });
    await redeemReward({ id: 'r3', points_cost: 5 }, { value: 'c1' });
    expect(mocks.call).toHaveBeenCalledTimes(1);
  });

  it('is the rewards surface’s redeem action', () => {
    const rewards = loyaltyModule.entities?.find((surface) => surface.id === 'rewards');
    const redeem = rewards?.actions?.find((action) => action.id === 'redeem');
    expect(redeem?.permission).toBe('loyaltyreward:edit');
    expect(redeem?.run).toBe(redeemReward);
  });

  it('is not offered once the reward has passed its expiry, which the server refuses', () => {
    const rewards = loyaltyModule.entities?.find((surface) => surface.id === 'rewards');
    const redeem = rewards?.actions?.find((action) => action.id === 'redeem');
    const ctx: ErpActionContext = {
      userId: 'u1',
      employeeIds: [],
      roles: [],
      now: new Date('2026-12-13T12:00:00Z'),
    };
    const reward = (expires_at: string | null) => ({ id: 'r1', status: 'available', expires_at });
    expect(redeem?.whenFields).toContain('expires_at');
    expect(redeem?.when?.(reward('2026-12-13T11:59:00Z'), ctx)).toBe(false);
    expect(redeem?.when?.(reward('2026-12-13T12:00:00Z'), ctx)).toBe(false);
    expect(redeem?.when?.(reward('2026-12-14T00:00:00Z'), ctx)).toBe(true);
    expect(redeem?.when?.(reward(null), ctx)).toBe(true);
  });
});
