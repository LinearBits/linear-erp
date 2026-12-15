import { canAccessPermission } from '@linearbits/sdk';
import type { ErpActionInput, ErpRecord } from '@erp/kit/entity';
import { callErpFunction, fetchErpBootstrap } from '@erp-platform/api/client';

/** Redeeming a reward takes `loyaltyreward:edit`; one that costs points also spends them. */
export const REWARD_POINTS_PERMISSION = 'loyalty:edit';

export const NO_POINTS_PERMISSION =
  'This reward costs points, and spending a customer’s points needs permission to edit loyalty points.';

export function rewardCostsPoints(reward: ErpRecord): boolean {
  return Number(reward['points_cost']) > 0;
}

export const REWARD_EXPIRED =
  'This reward has passed its expiry date and can no longer be redeemed.';

/** The server refuses a reward once its `expires_at` has passed, whatever its status still says. */
export function rewardExpired(reward: ErpRecord, now: Date): boolean {
  const raw = reward['expires_at'];
  if (typeof raw !== 'string' || !raw.trim()) return false;
  const at = Date.parse(raw);
  return Number.isFinite(at) && now.getTime() >= at;
}

/**
 * Redeems a reward (`redeemReward`). The action shows to anyone who may edit
 * rewards; a reward that costs points also needs `loyalty:edit`, so without
 * it the redemption stops here with the reason instead of failing on the
 * server. Without a permission payload (older tenants) the server decides.
 */
export async function redeemReward(reward: ErpRecord, input: ErpActionInput): Promise<unknown> {
  if (rewardCostsPoints(reward)) {
    const { permissions } = await fetchErpBootstrap();
    if (permissions && !canAccessPermission(permissions, REWARD_POINTS_PERMISSION)) {
      throw new Error(NO_POINTS_PERMISSION);
    }
  }
  return callErpFunction('redeemReward', {
    id: String(reward.id),
    ...(typeof input.value === 'string' && input.value ? { customer_id: input.value } : {}),
  });
}
