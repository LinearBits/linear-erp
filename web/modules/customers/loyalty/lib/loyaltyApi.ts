import { localDayStart } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { erpRequest, listEntities } from '@erp-platform/api/client';
import { ErpApiError, unwrapData } from '@erp-platform/api/http';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { pointValueOf } from './loyaltyHub';

/** The hub's reads: the ledger over a window, a sample of accounts, and the programs. */

const LEDGER_PAGE = 200;
const LEDGER_PAGES = 5;
/** The most ledger entries the hub reads for a window. */
export const LEDGER_CAP = LEDGER_PAGE * LEDGER_PAGES;
/** The newest accounts the hub ranks and splits by tier. */
export const ACCOUNT_SAMPLE = 200;

/** Every ledger entry since `from`, a page at a time up to the cap. */
async function loadLedger(from: string, signal: AbortSignal) {
  const rows: ErpRecord[] = [];
  for (let page = 1; page <= LEDGER_PAGES; page += 1) {
    const batch = await listEntities('LoyaltyLedger', {
      filter: { created_at: { $gte: localDayStart(from) } },
      sort: '-created_at',
      page,
      size: LEDGER_PAGE,
      fields: [
        'id',
        'customer_id',
        'transaction_type',
        'points',
        'reference_type',
        'awarded_at',
        'created_at',
      ],
      signal,
    });
    rows.push(...batch.items);
    if (batch.items.length < LEDGER_PAGE || rows.length >= batch.total) {
      return { rows, capped: false };
    }
  }
  return { rows, capped: true };
}

/** The points ledger since `from` (when the viewer may read it). */
export function useHubLedger(from: string, enabled: boolean) {
  return useErpResource(enabled ? `entity:LoyaltyLedger:hub:${from}` : null, (signal) =>
    loadLedger(from, signal),
  );
}

/** The newest accounts, every account, and the active ones. */
export function useHubAccounts() {
  return useErpResource('entity:LoyaltyAccount:hub', async (signal) => {
    const [sample, active] = await Promise.all([
      listEntities('LoyaltyAccount', {
        sort: '-created_at',
        size: ACCOUNT_SAMPLE,
        fields: [
          'id',
          'customer_id',
          'tier',
          'tier_id',
          'total_points',
          'total_earned',
          'total_redeemed',
          'status',
        ],
        signal,
      }),
      listEntities('LoyaltyAccount', {
        filter: { status: 'active' },
        size: 1,
        fields: ['id'],
        signal,
      }),
    ]);
    return { sample: sample.items, total: sample.total, active: active.total };
  });
}

/**
 * The first programs by name, and what a point is worth: the value of the
 * oldest active program that gives points one, as checkout prices them (0
 * when none does). Read when the viewer may read programs.
 */
export function useHubPrograms(enabled: boolean) {
  return useErpResource(enabled ? 'entity:LoyaltyProgram:hub' : null, async (signal) => {
    const [listed, active] = await Promise.all([
      listEntities('LoyaltyProgram', {
        sort: 'name',
        size: 10,
        fields: ['id', 'name', 'points_per_unit', 'redemption_rate', 'status'],
        signal,
      }),
      listEntities('LoyaltyProgram', {
        filter: { status: 'active' },
        sort: 'created_at',
        size: 50,
        fields: ['id', 'redemption_rate', 'status', 'created_at'],
        signal,
      }),
    ]);
    return { items: listed.items, total: listed.total, pointValue: pointValueOf(active.items) };
  });
}

/** Membership tiers for the ladder, by name (when memberships is enabled and readable). */
export function useLadderTiers(enabled = true) {
  return useErpResource(enabled ? 'entity:MembershipTier:loyalty-ladder' : null, (signal) =>
    listEntities('MembershipTier', {
      sort: 'name',
      size: 50,
      fields: ['id', 'name', 'points_required', 'discount_percent', 'status'],
      signal,
    }),
  );
}

/** The customer's points balance (`GET /loyalty/points/{id}`); null when not enrolled. */
async function fetchBalance(customerId: string, signal: AbortSignal): Promise<number | null> {
  try {
    const raw = unwrapData<Record<string, unknown> | null>(
      await erpRequest(`/api/v1/loyalty/points/${encodeURIComponent(customerId)}`, { signal }),
    );
    const points = Number(raw?.['total_points']);
    return Number.isFinite(points) ? points : null;
  } catch (err) {
    if (err instanceof ErpApiError && err.status === 404) return null;
    throw err;
  }
}

/** One customer's balance while `enabled` (the adjust sheet is open on them). */
export function usePointsBalance(customerId: string, enabled: boolean) {
  return useErpResource(
    enabled && customerId ? `loyalty:adjust-balance:${customerId}` : null,
    (signal) => fetchBalance(customerId, signal),
  );
}
